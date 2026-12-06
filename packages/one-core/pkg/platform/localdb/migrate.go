package localdb

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	app "github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/workspace"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/userdirs"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/workspaceregistry"
)

func legacyFile(directory, name string) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(directory, name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return data, err
}
func importLegacy(ctx context.Context, tx *sql.Tx, p userdirs.Paths, standard bool) error {
	if err := importRegistry(ctx, tx, p.Config); err != nil {
		return fmt.Errorf("workspaces.json: %w", err)
	}
	var prefs struct {
		Version               int
		Locale, TaskUI, Theme string
	}
	raw, err := legacyFile(p.Config, "preferences.json")
	if err != nil {
		return err
	}
	if raw != nil {
		if err = json.Unmarshal(raw, &prefs); err != nil {
			return fmt.Errorf("preferences.json: %w", err)
		}
		if prefs.Version > 1 {
			return i18n.Errorf("preferences.schema_newer")
		}
	}
	if prefs.Theme == "" && standard {
		prefs.Theme = legacyTheme()
	}
	for key, value := range map[string]string{"locale": prefs.Locale, "taskUI": prefs.TaskUI, "theme": prefs.Theme} {
		if value != "" {
			if _, err = tx.ExecContext(ctx, "INSERT INTO settings VALUES(?,?)", key, value); err != nil {
				return err
			}
		}
	}
	raw, err = legacyFile(p.Config, "global-env.json")
	if err != nil {
		return err
	}
	if raw != nil {
		if err := importBindings(ctx, tx, raw); err != nil {
			return err
		}
	}
	raw, err = legacyFile(p.Config, "mirrors.json")
	if err != nil {
		return err
	}
	if raw != nil {
		// Preserve old settings verbatim so mirror status and reset handle invalid selections.
		if err = PutState(ctx, tx, "mirrors", raw); err != nil {
			return err
		}
	}
	if raw, err = legacyFile(p.Config, "login-generation"); err != nil {
		return err
	} else if raw != nil {
		if err = PutState(ctx, tx, "login-generation", raw); err != nil {
			return err
		}
	}
	if raw, err = legacyFile(p.Config, "session.json"); err != nil {
		return err
	} else if raw != nil {
		// Old clients treat an unreadable session as signed out. Only consume a
		// credential file after a usable session has been committed to SQLite.
		var session struct{ Token string }
		if json.Unmarshal(raw, &session) == nil && session.Token != "" {
			if err = PutState(ctx, tx, "account-session", raw); err != nil {
				return err
			}
			digest := sha256.Sum256(raw)
			if err = PutState(ctx, tx, "legacy-session-digest", digest[:]); err != nil {
				return err
			}
		}
	}
	if err := importDependencyFingerprints(ctx, tx, filepath.Join(p.Cache, "dependencies")); err != nil {
		return err
	}
	if raw, err = legacyFile(p.Cache, "update-check.json"); err != nil {
		return err
	} else if json.Valid(raw) {
		return PutState(ctx, tx, "update-check", raw)
	}
	return nil
}

func importDependencyFingerprints(ctx context.Context, tx *sql.Tx, dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !isSHA256(entry.Name()) {
			continue
		}
		value, err := legacyFile(dir, entry.Name())
		if err != nil {
			return err
		}
		if isSHA256(string(value)) {
			if err := PutState(ctx, tx, "node-dependencies/"+entry.Name(), value); err != nil {
				return err
			}
		}
	}
	return nil
}

func isSHA256(value string) bool {
	if len(value) != 2*sha256.Size {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func importRegistry(ctx context.Context, tx *sql.Tx, dir string) error {
	raw, err := legacyFile(dir, "workspaces.json")
	if err != nil {
		return err
	}
	reg := workspace.Registry{Version: workspace.RegistrySchemaVersion}
	if raw != nil {
		if err := json.Unmarshal(raw, &reg); err != nil {
			return err
		}
		if reg.Version != workspace.RegistrySchemaVersion {
			return i18n.Errorf("storage.registry_version", reg.Version)
		}
	}
	ids := make(map[string]bool, len(reg.Workspaces))
	for _, e := range reg.Workspaces {
		if strings.TrimSpace(e.EntryID) == "" || strings.TrimSpace(e.Root) == "" || ids[e.EntryID] {
			return i18n.Errorf("storage.invalid_workspace", e.EntryID)
		}
		ids[e.EntryID] = true
	}
	var repos []workspaceregistry.LegacyRepository
	if !reg.GitRepositoriesImported {
		legacy, err := readRepositoryRegistry(filepath.Join(dir, "git", "repositories.json"))
		if err != nil {
			return err
		}
		repos = legacy.Repositories
	}
	if err = app.UpgradeLegacyRegistry(&reg, repos); err != nil {
		return err
	}
	if err = WriteRegistry(ctx, tx, reg); err != nil {
		return err
	}
	// Validate every restored principal and alias before committing the migration marker.
	restored, err := ReadRegistry(ctx, tx)
	if err != nil {
		return err
	}
	if len(restored.Workspaces) != len(reg.Workspaces) {
		return i18n.Errorf("storage.registry_incomplete")
	}
	for i, w := range restored.Workspaces {
		original := reg.Workspaces[i]
		if w.EntryID != original.EntryID || w.Root != original.Root || len(w.Aliases) != len(original.Aliases) {
			return i18n.Errorf("storage.registry_incomplete")
		}
		for j, a := range w.Aliases {
			if a != original.Aliases[j] {
				return i18n.Errorf("storage.registry_incomplete")
			}
		}
	}
	return nil
}

// A committed marker also finishes cleanup after a crash between the SQLite
// commit and unlink. An old process writing a different token is never erased.
func finishSessionImport(ctx context.Context, db *sql.DB, dir string) error {
	digest, err := ReadState(ctx, db, "legacy-session-digest")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	raw, err := legacyFile(dir, "session.json")
	if err != nil {
		return err
	}
	if raw != nil {
		sum := sha256.Sum256(raw)
		if !bytes.Equal(sum[:], digest) {
			return i18n.Errorf("storage.session_changed", filepath.Join(dir, "session.json"))
		}
		if err = os.Remove(filepath.Join(dir, "session.json")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return PutState(ctx, db, "legacy-session-digest", nil)
}
