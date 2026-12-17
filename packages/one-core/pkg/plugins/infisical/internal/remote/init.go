package infisical

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"path/filepath"
	"strings"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/fsutil"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	session "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical/session"
)

// InitInput captures the auto-bind inputs for an Infisical workspace.
//
// All fields are optional. The default flow auto-creates an Infisical
// project named after the workspace (manifest.workspace.name);
// ProjectID binds to an existing project; ProjectName overrides the desired
// display name when creating one. Names are never used to find an existing ID.
//
// Authentication uses the single browser session stored in One's local config.
// Only project metadata is persisted in the workspace manifest.
type InitInput struct {
	ProjectID    string
	ProjectName  string
	Environments []string
	// Session pins all remote work to the caller's snapshot. When omitted, Init
	// captures the current session once before contacting Infisical.
	Session *session.Session
	// BeforeWrite rejects stale Dashboard requests after remote work and before
	// publishing any local changes. The caller holds the manifest lock.
	BeforeWrite func() error
}

// InitResult captures the Infisical binding written to one.manifest.toml.
type InitResult struct {
	ProjectID    string
	ProjectName  string
	Environments []string
	Created      bool
	WrittenTo    string
}

// maxCreateProjectRetries allows one attempt with the original name followed
// by at most four attempts with independently generated 4-character hex suffixes.
const maxCreateProjectRetries = 5

// Init writes (or updates) the workspace's Infisical configuration under
// [env.infisical] in one.manifest.toml.
//
// Two branches:
//
//  1. in.ProjectID is set — bind to the caller-verified Infisical project.
//  2. in.ProjectID empty — auto-create on Infisical using
//     manifest.workspace.name (or the ProjectName override), retrying with
//     a short random suffix on name collisions, and persist the resolved id.
func Init(ctx context.Context, projectRoot string, in InitInput) (*InitResult, error) {
	if !workspace.HasManifest(projectRoot) {
		return nil, cliErrors.New(cliErrors.NOT_ONE_PROJECT,
			i18n.T("workspace.manifest_required"))
	}
	manifest, err := workspace.ReadManifest(projectRoot)
	if err != nil {
		return nil, err
	}
	if len(in.Environments) == 0 {
		in.Environments = workspace.EnvironmentNames(manifest)
	}
	cfg := &WorkspaceConfig{
		ProjectID:    strings.TrimSpace(in.ProjectID),
		ProjectName:  strings.TrimSpace(in.ProjectName),
		Environments: dedupeStrings(in.Environments),
	}

	created := false
	current := in.Session
	if current == nil {
		current, err = session.Require()
		if err != nil {
			return nil, err
		}
	}
	cfg.SiteURL = current.SiteURL
	client, err := NewClient(ctx, cfg, &Credentials{AccessToken: current.Token})
	if err != nil {
		return nil, err
	}

	if cfg.ProjectID == "" {
		desiredName, err := resolveProjectName(projectRoot, cfg.ProjectName)
		if err != nil {
			return nil, err
		}
		id, resolvedName, err := createWithRetryContext(ctx, client, desiredName)
		if err != nil {
			return nil, err
		}
		cfg.ProjectID = id
		cfg.ProjectName = resolvedName
		created = true
	}
	publish := func() error {
		unlockManifest, err := fsutil.WorkspaceLock(ctx, projectRoot, "manifest")
		if err != nil {
			return err
		}
		defer unlockManifest()
		if in.BeforeWrite != nil {
			if err := in.BeforeWrite(); err != nil {
				return err
			}
		}
		return workspace.InitWorkspaceEnv(projectRoot, &workspace.EnvironmentConfig{
			SiteURL:      cfg.SiteURL,
			ProjectID:    cfg.ProjectID,
			Environments: cfg.Environments,
		})
	}
	err = session.WithUnchanged(current, publish)
	if err != nil {
		if created {
			return nil, bindingWriteError(projectRoot, cfg, err)
		}
		return nil, err
	}

	return &InitResult{
		ProjectID:    cfg.ProjectID,
		ProjectName:  cfg.ProjectName,
		Environments: cfg.Environments,
		Created:      created,
		WrittenTo:    workspace.ManifestPath(projectRoot),
	}, nil
}

// resolveProjectName picks the Infisical project name when auto-creating a
// remote project. Precedence: explicit override → manifest.workspace.name →
// package.json#name → workspace folder basename.
func resolveProjectName(projectRoot, override string) (string, error) {
	if v := strings.TrimSpace(override); v != "" {
		return v, nil
	}
	m, err := workspace.ReadManifest(projectRoot)
	if err == nil && m != nil && m.Workspace != nil && strings.TrimSpace(m.Workspace.Name) != "" {
		return strings.TrimSpace(m.Workspace.Name), nil
	}
	if pkg, err := workspace.ReadPackageJSON(projectRoot); err == nil && pkg != nil && strings.TrimSpace(pkg.Name) != "" {
		return strings.TrimSpace(pkg.Name), nil
	}
	if base := strings.TrimSpace(filepath.Base(projectRoot)); base != "" && base != "." && base != "/" {
		return base, nil
	}
	return "", cliErrors.New(cliErrors.INFISICAL_NOT_CONFIGURED,
		i18n.T("infisical.init.name_required"))
}

func createWithRetryContext(ctx context.Context, client *Client, baseName string) (string, string, error) {
	candidate := baseName
	for attempt := 0; attempt < maxCreateProjectRetries; attempt++ {
		id, resolved, err := client.CreateProjectContext(ctx, candidate)
		if err == nil {
			return id, resolved, nil
		}
		var typed *cliErrors.Error
		if errors.As(err, &typed) && typed.Code == string(cliErrors.INFISICAL_PROJECT_NAME_TAKEN) {
			candidate = baseName + "-" + randomSuffix(4)
			continue
		}
		return "", "", err
	}
	return "", "", cliErrors.New(cliErrors.INFISICAL_PROJECT_NAME_TAKEN,
		i18n.Tf("infisical.init.name_conflicts",
			baseName, maxCreateProjectRetries))
}

// randomSuffix returns a hex string of n chars using crypto/rand. Falls back
// to all-zero on the (extremely unlikely) read error so the retry loop still
// makes forward progress.
func randomSuffix(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return strings.Repeat("0", n)
	}
	return hex.EncodeToString(buf)[:n]
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, v := range in {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func bindingWriteError(root string, cfg *WorkspaceConfig, err error) error {
	code := cliErrors.ONE_CLI_ERROR
	var original *cliErrors.Error
	if errors.As(err, &original) {
		switch original.Code {
		case string(cliErrors.SERVE_MANIFEST_CONFLICT), string(cliErrors.INFISICAL_AUTH_MISSING), string(cliErrors.INFISICAL_AUTH_FAILED):
			code = cliErrors.Code(original.Code)
		}
	}
	return cliErrors.New(code,
		i18n.Errorf("infisical.init.binding_write_failed", cfg.ProjectName, cfg.ProjectID, workspace.ManifestPath(root), err).Error()).
		WithContext(map[string]any{"project_id": cfg.ProjectID, "project_name": cfg.ProjectName, "partial_state": "project_created_binding_unsaved"}).WithCause(err)
}
