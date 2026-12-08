package mirror

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/userdirs"
)

// Allow only numeric pagination query parameters on public release/tag lists.
// Queries with tokens or unknown parameters still never match the proxy.
const composePaginationQuery = `(?:\?(?:(?:per_page|page)=[0-9]+)(?:&(?:per_page|page)=[0-9]+)*)?`

// No broad github.com rule: only public Process Compose artifacts and metadata
// can pass through this proxy. Credentials and arbitrary queries do not match.
func composeReplacements(base string) map[string]string {
	proxy := strings.TrimSuffix(base, composeReleases)
	return map[string]string{
		`regex:^https://github\.com/F1bonacc1/process-compose/releases/download/(v[^/?#]+/[^/?#]+)$`:                                                strings.TrimRight(base, "/") + "/$1",
		`regex:^https://api\.github\.com/repos/F1bonacc1/process-compose/((?:releases|tags)` + composePaginationQuery + `|releases/tags/v[^/?#]+)$`: proxy + "https://api.github.com/repos/F1bonacc1/process-compose/$1",
		`regex:^https://raw\.githubusercontent\.com/aquaproj/aqua-registry/([^/?#]+)/pkgs/F1bonacc1/process-compose/registry\.yaml$`:                proxy + "https://raw.githubusercontent.com/aquaproj/aqua-registry/$1/pkgs/F1bonacc1/process-compose/registry.yaml",
	}
}

var githubCredentialKeys = []string{"MISE_GITHUB_TOKEN", "GITHUB_API_TOKEN", "GITHUB_TOKEN", "GH_TOKEN", "MISE_GITHUB_ENTERPRISE_TOKEN", "GH_ENTERPRISE_TOKEN", "MISE_GITHUB_CREDENTIAL_COMMAND", "MISE_GITHUB_USE_GIT_CREDENTIALS", "MISE_GITHUB_RELAY_SOCKET", "NETRC", "NETRC_FILE"}

var githubTokenEnvKeys = []string{"MISE_GITHUB_TOKEN", "GITHUB_API_TOKEN", "GITHUB_TOKEN", "GH_TOKEN", "MISE_GITHUB_ENTERPRISE_TOKEN", "GH_ENTERPRISE_TOKEN", "MISE_GITHUB_CREDENTIAL_COMMAND", "MISE_GITHUB_RELAY_SOCKET", "NETRC", "NETRC_FILE"}

func parseMiseBool(raw string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true, true
	case "0", "false", "no", "off":
		return false, true
	default:
		return false, false
	}
}

func effectiveBool(env []string, key string, setInConfig, configValue, defaultValue bool) bool {
	enabled := defaultValue
	if setInConfig {
		enabled = configValue
	}
	if raw, ok := lookup(env, key); ok && strings.TrimSpace(raw) != "" {
		if parsed, ok := parseMiseBool(raw); ok {
			return parsed
		}
		return true
	}
	return enabled
}

// ComposeInstallEnv prepares an anonymous environment for One's own
// `mise install process-compose` invocation when the tools gh-proxy preset is
// active. Disabling ambient GitHub credentials lets the public tool install
// safely through gh-proxy without exposing user tokens, while keeping general
// command environments untouched.
func ComposeInstallEnv(base []string) ([]string, error) {
	c, err := Load()
	if err != nil {
		return nil, err
	}
	env := slices.Clone(base)
	if env == nil {
		env = os.Environ()
	}
	if selection(c, ToolsGroup) == nil || Current(c, ToolsGroup).ID != "gh-proxy" {
		return env, nil
	}
	for _, key := range githubTokenEnvKeys {
		env = remove(env, key)
	}
	env = set(env, "MISE_GITHUB_GH_CLI_TOKENS", "false")
	env = set(env, "MISE_NETRC", "false")
	env = set(env, "MISE_GITHUB_USE_GIT_CREDENTIALS", "false")
	return env, nil
}

// Be conservative when credentials might be resolved outside the environment.
// Read only existence/config keys, never credential values or helper output.
func toolCredentials(env []string, existing inspection) (string, error) {
	if existing.credentials {
		if existing.credentialsSource != "" {
			return existing.credentialsSource, nil
		}
		return "mise", nil
	}
	ghCLITokensEnabled := effectiveBool(env, "MISE_GITHUB_GH_CLI_TOKENS", existing.ghCLITokensSet, existing.ghCLITokensEnabled, true)
	netrcEnabled := effectiveBool(env, "MISE_NETRC", existing.netrcSet, existing.netrcEnabled, true)
	useGitCredsEnabled := effectiveBool(env, "MISE_GITHUB_USE_GIT_CREDENTIALS", existing.useGitCredsSet, existing.useGitCredsEnabled, false)

	for _, key := range githubCredentialKeys {
		value, ok := lookup(env, key)
		if !ok || strings.TrimSpace(value) == "" {
			continue
		}
		switch key {
		case "MISE_GITHUB_USE_GIT_CREDENTIALS":
			if !useGitCredsEnabled {
				continue
			}
		case "NETRC", "NETRC_FILE":
			if !netrcEnabled {
				continue
			}
		}
		return "environment:" + key, nil
	}
	home, err := userdirs.Home()
	if err != nil {
		return "", err
	}
	dirs, err := userdirs.Resolve()
	if err != nil {
		return "", err
	}
	xdg, _ := lookup(env, "XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	var paths []string
	if netrcEnabled {
		paths = append(paths, filepath.Join(home, ".netrc"), filepath.Join(home, "_netrc"))
	}
	if useGitCredsEnabled {
		paths = append(paths, filepath.Join(home, ".git-credentials"), filepath.Join(xdg, "git", "credentials"))
	}
	if ghCLITokensEnabled {
		paths = append(paths, filepath.Join(xdg, "gh", "hosts.yml"))
		if root, ok := lookup(env, "GH_CONFIG_DIR"); ok && root != "" {
			paths = append(paths, filepath.Join(root, "hosts.yml"))
		}
		if appdata, _ := lookup(env, "APPDATA"); appdata != "" {
			paths = append(paths, filepath.Join(appdata, "GitHub CLI", "hosts.yml"))
		}
	}
	for _, root := range []string{filepath.Join(xdg, "mise"), filepath.Join(dirs.Config, "mise")} {
		paths = append(paths, filepath.Join(root, "github_tokens.toml"))
	}
	stateHome, _ := lookup(env, "XDG_STATE_HOME")
	if stateHome == "" {
		stateHome = filepath.Join(home, ".local", "state")
	}
	for _, root := range []string{filepath.Join(stateHome, "mise"), filepath.Join(dirs.State, "mise")} {
		paths = append(paths, filepath.Join(root, "github-oauth-tokens.toml"))
	}
	if root, ok := lookup(env, "MISE_STATE_DIR"); ok && root != "" {
		paths = append(paths, filepath.Join(root, "github-oauth-tokens.toml"))
	}
	if root, ok := lookup(env, "MISE_CONFIG_DIR"); ok && root != "" {
		paths = append(paths, filepath.Join(root, "github_tokens.toml"))
	}
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return path, nil
		} else if !os.IsNotExist(err) {
			return "", i18n.Errorf("mirror.inspect_failed", path, err)
		}
	}
	return "", nil
}
