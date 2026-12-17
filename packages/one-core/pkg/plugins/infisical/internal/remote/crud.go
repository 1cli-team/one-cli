package infisical

import (
	"context"
	"errors"
	"sort"
	"strings"

	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/secrets"
)

// SetInput captures `env set` flags. Path is empty when the user wants
// the resolver to derive it from cwd (subproject-aware default).
type SetInput struct {
	Env       string
	Path      string
	Key       string
	Value     string
	Overwrite bool // matches the legacy `--yes` semantics

	// Cfg / Creds let callers forward a pre-resolved binding and session. When
	// nil, resolveCfgAndCreds reads the workspace binding and active session.
	Cfg   *WorkspaceConfig
	Creds *Credentials
}

// SetResult is the JSON envelope for `env set`. Action is one of
// "created" / "updated" / "unchanged" so agents can short-circuit retry
// loops.
type SetResult struct {
	Schema string `json:"schema"`
	Env    string `json:"env"`
	Path   string `json:"path"`
	Key    string `json:"key"`
	Action string `json:"action"`
}

// Set writes a single key into Infisical. Auto-detects whether the key
// already exists and routes to Update vs Create accordingly. Returns
// ENV_SET_OVERWRITE_REQUIRED when an existing key would be modified
// without --yes.
func Set(ctx context.Context, projectRoot string, in SetInput) (*SetResult, error) {
	cfg, creds, err := resolveCfgAndCreds(projectRoot, in.Cfg, in.Creds)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Key) == "" {
		return nil, cliErrors.New(cliErrors.ENV_SET_KEY_REQUIRED,
			i18n.T("env.key_required"))
	}
	if err := secrets.AssertValidKey(in.Key); err != nil {
		return nil, err
	}
	env, err := secrets.ValidateEnvName(envOrDefault(in.Env, DefaultEnvironment))
	if err != nil {
		return nil, err
	}

	client, err := NewClient(ctx, cfg, creds)
	if err != nil {
		return nil, err
	}

	path := NormalizePath(in.Path)

	// Probe existing value first. If absent, Create; if present and
	// identical, return action="unchanged"; if present and different,
	// require --yes to overwrite.
	existing, err := client.RetrieveSecret(env, path, in.Key)
	if err != nil {
		var cErr *cliErrors.Error
		if errors.As(err, &cErr) && cErr.Code == string(cliErrors.ENV_KEY_NOT_FOUND) {
			// Infisical's secret-create requires the parent folder to
			// exist; without this, `env set -p some/new/dir KEY V`
			// surfaces a confusing 404. Auto-provision the chain.
			if err := client.EnsureFolder(env, path); err != nil {
				return nil, err
			}
			if _, err := client.CreateSecret(env, path, in.Key, in.Value); err != nil {
				return nil, err
			}
			return &SetResult{
				Schema: "one-cli/env-set/v1",
				Env:    env, Path: path, Key: in.Key, Action: "created",
			}, nil
		}
		return nil, err
	}
	if existing.SecretValue == in.Value {
		return &SetResult{
			Schema: "one-cli/env-set/v1",
			Env:    env, Path: path, Key: in.Key, Action: "unchanged",
		}, nil
	}
	if !in.Overwrite {
		return nil, cliErrors.New(cliErrors.ENV_SET_OVERWRITE_REQUIRED,
			i18n.Tf("env.key_overwrite_target", in.Key, cfg.ProjectID, env, path)).
			WithContext(map[string]any{
				"env": env, "path": path, "key": in.Key, "project_id": cfg.ProjectID,
			})
	}
	if _, err := client.UpdateSecret(env, path, in.Key, in.Value); err != nil {
		return nil, err
	}
	return &SetResult{
		Schema: "one-cli/env-set/v1",
		Env:    env, Path: path, Key: in.Key, Action: "updated",
	}, nil
}

// GetInput describes an explicit Dashboard secret read.
type GetInput struct {
	Env  string
	Path string
	Key  string

	Cfg   *WorkspaceConfig
	Creds *Credentials
}

// GetResult carries a value for explicit Dashboard reveal/copy requests only.
type GetResult struct {
	Schema string `json:"schema"`
	Env    string `json:"env"`
	Path   string `json:"path"`
	Key    string `json:"key"`
	Value  string `json:"value"`
}

// Get reads a single key. Returns ENV_KEY_NOT_FOUND when absent.
func Get(ctx context.Context, projectRoot string, in GetInput) (*GetResult, error) {
	cfg, creds, err := resolveCfgAndCreds(projectRoot, in.Cfg, in.Creds)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Key) == "" {
		return nil, cliErrors.New(cliErrors.ENV_SET_KEY_REQUIRED,
			i18n.T("env.key_required"))
	}
	env, err := secrets.ValidateEnvName(envOrDefault(in.Env, DefaultEnvironment))
	if err != nil {
		return nil, err
	}
	client, err := NewClient(ctx, cfg, creds)
	if err != nil {
		return nil, err
	}
	path := NormalizePath(in.Path)
	secret, err := client.RetrieveSecret(env, path, in.Key)
	if err != nil {
		return nil, err
	}
	return &GetResult{
		Schema: "one-cli/env-get/v1",
		Env:    env, Path: path, Key: in.Key, Value: secret.SecretValue,
	}, nil
}

// ListInput captures `env list` flags.
type ListInput struct {
	Env  string
	Path string

	Cfg   *WorkspaceConfig
	Creds *Credentials
}

// ListResult is the JSON envelope. Values are deliberately omitted —
// listing a folder must never dump secret values.
type ListResult struct {
	Schema string   `json:"schema"`
	Env    string   `json:"env"`
	Path   string   `json:"path"`
	Keys   []string `json:"keys"`
	Total  int      `json:"total"`
}

type DeleteInput struct {
	Env  string
	Path string
	Key  string

	Cfg   *WorkspaceConfig
	Creds *Credentials
}

type DeleteResult struct {
	Schema string `json:"schema"`
	Env    string `json:"env"`
	Path   string `json:"path"`
	Key    string `json:"key"`
	Status string `json:"status"`
}

// Delete removes one key from the exact requested folder. It never removes a
// folder and never walks inherited paths, which prevents a project-scoped UI
// action from deleting a workspace-shared value.
func Delete(ctx context.Context, projectRoot string, in DeleteInput) (*DeleteResult, error) {
	cfg, creds, err := resolveCfgAndCreds(projectRoot, in.Cfg, in.Creds)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Key) == "" {
		return nil, cliErrors.New(cliErrors.ENV_SET_KEY_REQUIRED, i18n.T("env.name_required"))
	}
	if err := secrets.AssertValidKey(in.Key); err != nil {
		return nil, err
	}
	env, err := secrets.ValidateEnvName(envOrDefault(in.Env, DefaultEnvironment))
	if err != nil {
		return nil, err
	}
	client, err := NewClient(ctx, cfg, creds)
	if err != nil {
		return nil, err
	}
	path := NormalizePath(in.Path)
	if _, err := client.DeleteSecret(env, path, in.Key); err != nil {
		return nil, err
	}
	return &DeleteResult{
		Schema: "one-cli/env-delete/v1", Env: env, Path: path, Key: in.Key, Status: "deleted",
	}, nil
}

// List returns the keys at a given path/env (without values).
func List(ctx context.Context, projectRoot string, in ListInput) (*ListResult, error) {
	cfg, creds, err := resolveCfgAndCreds(projectRoot, in.Cfg, in.Creds)
	if err != nil {
		return nil, err
	}
	env, err := secrets.ValidateEnvName(envOrDefault(in.Env, DefaultEnvironment))
	if err != nil {
		return nil, err
	}
	client, err := NewClient(ctx, cfg, creds)
	if err != nil {
		return nil, err
	}
	path := NormalizePath(in.Path)
	secrets, err := client.ListSecrets(env, path)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(secrets))
	for _, s := range secrets {
		keys = append(keys, s.SecretKey)
	}
	sort.Strings(keys)
	return &ListResult{
		Schema: "one-cli/env-list/v1",
		Env:    env, Path: path, Keys: keys, Total: len(keys),
	}, nil
}

// ListTreeInput captures a workspace-wide recursive secret key listing.
type ListTreeInput struct {
	Env string

	Cfg   *WorkspaceConfig
	Creds *Credentials
}

// TreeEntry is one variable key/description pair without its secret value.
type TreeEntry struct {
	Key         string `json:"key"`
	Description string `json:"description,omitempty"`
}

// TreeScope groups variable keys stored at one Infisical folder path.
type TreeScope struct {
	Path      string      `json:"path"`
	Variables []TreeEntry `json:"variables"`
}

// TreeResult carries all workspace scopes and key names in one recursive call
// while keeping every secret value off the wire.
type TreeResult struct {
	Schema string      `json:"schema"`
	Env    string      `json:"env"`
	Scopes []TreeScope `json:"scopes"`
	Total  int         `json:"total"`
}

// ListTree reads every key across the workspace in one recursive Infisical call.
func ListTree(ctx context.Context, projectRoot string, in ListTreeInput) (*TreeResult, error) {
	cfg, creds, err := resolveCfgAndCreds(projectRoot, in.Cfg, in.Creds)
	if err != nil {
		return nil, err
	}
	env, err := secrets.ValidateEnvName(envOrDefault(in.Env, DefaultEnvironment))
	if err != nil {
		return nil, err
	}
	client, err := NewClient(ctx, cfg, creds)
	if err != nil {
		return nil, err
	}
	items, err := client.listSecrets(env, "/", false, true)
	if err != nil {
		return nil, err
	}
	byPath := map[string][]TreeEntry{}
	for _, item := range items {
		folder := NormalizePath(item.SecretPath)
		byPath[folder] = append(byPath[folder], TreeEntry{
			Key:         item.SecretKey,
			Description: item.SecretComment,
		})
	}
	paths := make([]string, 0, len(byPath))
	for folder := range byPath {
		paths = append(paths, folder)
	}
	sort.Slice(paths, func(i, j int) bool {
		if paths[i] == "/" {
			return true
		}
		if paths[j] == "/" {
			return false
		}
		return paths[i] < paths[j]
	})
	scopes := make([]TreeScope, 0, len(paths))
	total := 0
	for _, folder := range paths {
		vars := byPath[folder]
		sort.Slice(vars, func(i, j int) bool { return vars[i].Key < vars[j].Key })
		total += len(vars)
		scopes = append(scopes, TreeScope{Path: folder, Variables: vars})
	}
	return &TreeResult{
		Schema: "one-cli/env-tree/v1",
		Env:    env,
		Scopes: scopes,
		Total:  total,
	}, nil
}

func envOrDefault(env, fallback string) string {
	if strings.TrimSpace(env) == "" {
		return fallback
	}
	return env
}
