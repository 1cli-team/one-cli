package workspace

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/torchstellar-team/one-cli/packages/one-core/internal/platform/configedit"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/fsutil"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

// EnsureManifest creates an empty manifest if missing and returns whatever
// is on disk.
func EnsureManifest(projectRoot string) (*Manifest, error) {
	if !HasManifest(projectRoot) {
		m := emptyManifest()
		if err := WriteManifest(projectRoot, m); err != nil {
			return nil, err
		}
		return m, nil
	}
	return ReadManifest(projectRoot)
}

// MarshalManifest renders TOML, preserving existing comments and unrelated formatting.
// Fresh manifests contain only configuration, with no generated comments.
func MarshalManifest(m *Manifest) ([]byte, error) {
	copy := *m
	copy.Version = ManifestVersion
	m = &copy
	if err := ValidateManifest(m); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "version = %d\n", ManifestVersion)
	table := func(header string, value any) error {
		raw, err := toml.Marshal(value)
		if err != nil {
			return err
		}
		fmt.Fprintf(&out, "\n[%s]\n", header)
		out.Write(raw)
		return nil
	}
	if m.Workspace != nil {
		if err := table("workspace", m.Workspace); err != nil {
			return nil, err
		}
	}
	if m.Env != nil {
		if err := table("env.infisical", m.Env); err != nil {
			return nil, err
		}
	}
	for _, p := range sortByRelativeDir(m.Projects) {
		key, _ := toml.Marshal(map[string]int{p.Name: 0})
		name := strings.TrimSpace(strings.SplitN(string(key), " = ", 2)[0])
		if err := table("projects."+name, manifestProjectDocument{Path: p.RelativeDir, Toolchain: p.Toolchain}); err != nil {
			return nil, err
		}
	}
	groups := append([]ManifestGroup(nil), m.Groups...)
	sort.Slice(groups, func(i, j int) bool { return groups[i].Name < groups[j].Name })
	for _, group := range groups {
		key, _ := toml.Marshal(map[string]int{group.Name: 0})
		name := strings.TrimSpace(strings.SplitN(string(key), " = ", 2)[0])
		if err := table("groups."+name, manifestGroupDocument{Projects: group.Projects}); err != nil {
			return nil, err
		}
	}
	if len(m.source) > 0 {
		return configedit.UpdateTOML(m.source, out.Bytes())
	}
	return out.Bytes(), nil
}

// WriteManifest persists the TOML manifest atomically while preserving
// existing file permissions.
func WriteManifest(projectRoot string, m *Manifest) error {
	b, err := MarshalManifest(m)
	if err != nil {
		return err
	}
	path := ManifestPath(projectRoot)
	mode := fs.FileMode(0o644)
	info, err := os.Stat(path)
	switch {
	case err == nil:
		mode = info.Mode().Perm()
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("stat manifest before atomic write: %w", err)
	}
	return fsutil.WriteAtomic(path, b, mode)
}

// InitWorkspaceEnv persists the workspace's [env.infisical] binding and
// environment list in one atomic manifest write.
func InitWorkspaceEnv(projectRoot string, env *EnvironmentConfig) error {
	m, err := EnsureManifest(projectRoot)
	if err != nil {
		return err
	}
	if env == nil {
		m.Env = nil
	} else {
		next := *env
		if len(next.Environments) == 0 {
			next.Environments = append([]string(nil), DefaultEnvironments...)
		} else {
			next.Environments = append([]string(nil), next.Environments...)
		}
		m.Env = &next
	}
	return WriteManifest(projectRoot, m)
}

func EnsureEnvironment(projectRoot, name string) (bool, error) {
	m, err := ReadManifest(projectRoot)
	if err != nil {
		return false, err
	}
	if m.Env == nil {
		return false, i18n.Errorf("infisical.binding_missing")
	}
	for _, env := range m.Env.Environments {
		if env == name {
			return false, nil
		}
	}
	m.Env.Environments = append(m.Env.Environments, name)
	return true, WriteManifest(projectRoot, m)
}

func sortByRelativeDir(in []ManifestProject) []ManifestProject {
	out := append([]ManifestProject{}, in...)
	sort.Slice(out, func(i, j int) bool {
		return out[i].RelativeDir < out[j].RelativeDir
	})
	return out
}
