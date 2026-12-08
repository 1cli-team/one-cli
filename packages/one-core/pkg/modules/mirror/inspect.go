package mirror

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/userdirs"
	"gopkg.in/yaml.v3"
)

type configured struct{ value, source string }
type inspection struct {
	values             map[string]configured
	replacements       bool
	replacementsSource string
	credentials        bool
	credentialsSource  string
	ghCLITokensSet     bool
	ghCLITokensEnabled bool
	netrcSet           bool
	netrcEnabled       bool
	useGitCredsSet     bool
	useGitCredsEnabled bool
}

func inspect(directory string, env []string) (inspection, error) {
	i := inspection{values: map[string]configured{}}
	directory, err := absDirectory(directory)
	if err != nil {
		return i, err
	}
	home, err := userdirs.Home()
	if err != nil {
		return i, err
	}
	paths, err := userdirs.Resolve()
	if err != nil {
		return i, err
	}
	xdg, _ := lookup(env, "XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	profiles := miseProfiles(env)
	// Both external and One-managed mise configuration can apply. Treat an
	// explicit setting conservatively instead of overriding an unknown layer.
	global := []string{filepath.Join(xdg, "mise"), filepath.Join(paths.Config, "mise"), "/etc/mise"}
	if dir, ok := lookup(env, "MISE_CONFIG_DIR"); ok && dir != "" {
		global = append(global, dir)
	}
	for _, root := range global {
		files, err := filepath.Glob(filepath.Join(root, "conf.d", "*.toml"))
		if err != nil {
			return i, err
		}
		files = append(files, filepath.Join(root, "config.toml"), filepath.Join(root, "config.local.toml"))
		for _, name := range profiles {
			files = append(files,
				filepath.Join(root, "config."+name+".toml"),
				filepath.Join(root, "config."+name+".local.toml"),
			)
		}
		for _, file := range files {
			if err := i.mise(file); err != nil {
				return i, err
			}
		}
	}
	if file, ok := lookup(env, "MISE_GLOBAL_CONFIG_FILE"); ok && file != "" {
		if err := i.mise(file); err != nil {
			return i, err
		}
	}
	if file, ok := lookup(env, "MISE_SYSTEM_CONFIG_FILE"); ok && file != "" {
		if err := i.mise(file); err != nil {
			return i, err
		}
	}
	dataHome, _ := lookup(env, "XDG_DATA_HOME")
	if dataHome == "" {
		dataHome = filepath.Join(home, ".local", "share")
	}
	dataRoots := []string{filepath.Join(dataHome, "mise"), filepath.Join(paths.Data, "mise")}
	if data, ok := lookup(env, "MISE_DATA_DIR"); ok && data != "" {
		dataRoots = append(dataRoots, data)
	}
	for _, dataRoot := range dataRoots {
		if _, err := os.Stat(filepath.Join(dataRoot, "plugins", "pnpm")); err == nil {
			i.preserve("pnpm", "", filepath.Join(dataRoot, "plugins", "pnpm"))
		}
	}
	var dirs []string
	for dir := directory; ; dir = filepath.Dir(dir) {
		dirs = append(dirs, dir)
		if filepath.Dir(dir) == dir {
			break
		}
	}
	for index := len(dirs) - 1; index >= 0; index-- {
		dir := dirs[index]
		if err := i.lock(filepath.Join(dir, "mise.lock")); err != nil {
			return i, err
		}
		patterns := []string{".config/mise/conf.d/*.toml", ".config/mise/config.toml", ".config/mise/mise.toml", ".config/mise.toml", ".mise/conf.d/*.toml", ".mise/config.toml", "mise/conf.d/*.toml", "mise/config.toml", "mise.toml", ".mise.toml", "mise.local.toml", ".mise.local.toml", ".config/mise/config.local.toml"}
		if custom, ok := lookup(env, "MISE_OVERRIDE_CONFIG_FILENAMES"); ok && custom != "" {
			var filtered []string
			for _, part := range strings.Split(custom, ":") {
				if part = strings.TrimSpace(part); part != "" {
					filtered = append(filtered, part)
				}
			}
			if len(filtered) > 0 {
				patterns = filtered
			}
		}
		if custom, ok := lookup(env, "MISE_DEFAULT_CONFIG_FILENAME"); ok && strings.TrimSpace(custom) != "" {
			patterns = append(patterns, strings.TrimSpace(custom))
		}
		for _, name := range profiles {
			for _, stem := range []string{"mise.", ".mise.", ".config/mise/config.", ".config/mise.", "mise/config.", ".mise/config."} {
				patterns = append(patterns, stem+name+".toml", stem+name+".local.toml")
			}
		}
		for _, pattern := range patterns {
			files, err := filepath.Glob(filepath.Join(dir, pattern))
			if err != nil {
				return i, err
			}
			for _, file := range files {
				if err := i.mise(file); err != nil {
					return i, err
				}
			}
		}
	}
	// Load package-manager defaults before nearest project overrides.
	homeNPMRC := filepath.Clean(filepath.Join(home, ".npmrc"))
	npmrc := homeNPMRC
	customUserNPMRC := false
	for _, key := range []string{"NPM_CONFIG_USERCONFIG", "npm_config_userconfig"} {
		if file, ok := lookup(env, key); ok && file != "" {
			npmrc = file
			customUserNPMRC = true
		}
	}
	if err := i.npm(npmrc); err != nil {
		return i, err
	}
	goenv, _ := lookup(env, "GOENV")
	if goenv == "" {
		switch runtime.GOOS {
		case "darwin":
			goenv = filepath.Join(home, "Library", "Application Support", "go", "env")
		case "windows":
			if appdata, ok := lookup(env, "APPDATA"); ok && appdata != "" {
				goenv = filepath.Join(appdata, "go", "env")
			}
		default:
			goenv = filepath.Join(xdg, "go", "env")
		}
	}
	if goenv != "" && goenv != "off" {
		if err := i.goEnv(goenv); err != nil {
			return i, err
		}
	}
	for _, file := range []string{filepath.Join(xdg, "pip", "pip.conf"), filepath.Join(home, ".pip", "pip.conf")} {
		if err := i.pip(file); err != nil {
			return i, err
		}
	}
	if appdata, ok := lookup(env, "APPDATA"); ok && appdata != "" {
		if err := i.pip(filepath.Join(appdata, "pip", "pip.ini")); err != nil {
			return i, err
		}
		if err := i.python(filepath.Join(appdata, "uv", "uv.toml"), false); err != nil {
			return i, err
		}
	}
	if file, ok := lookup(env, "PIP_CONFIG_FILE"); ok && file != "" {
		if err := i.pip(file); err != nil {
			return i, err
		}
	}
	for _, file := range []string{filepath.Join(xdg, "uv", "uv.toml")} {
		if err := i.python(file, false); err != nil {
			return i, err
		}
	}
	if file, ok := lookup(env, "UV_CONFIG_FILE"); ok && file != "" {
		if err := i.python(file, false); err != nil {
			return i, err
		}
	}
	for index := len(dirs) - 1; index >= 0; index-- {
		dir := dirs[index]
		projectNPMRC := filepath.Clean(filepath.Join(dir, ".npmrc"))
		if projectNPMRC != homeNPMRC || (!customUserNPMRC && filepath.Clean(dir) == filepath.Clean(directory)) {
			if err := i.npm(projectNPMRC); err != nil {
				return i, err
			}
		}
		if err := i.pnpm(filepath.Join(dir, "pnpm-workspace.yaml")); err != nil {
			return i, err
		}
		if err := i.python(filepath.Join(dir, "pyproject.toml"), true); err != nil {
			return i, err
		}
		if err := i.python(filepath.Join(dir, "uv.toml"), false); err != nil {
			return i, err
		}
	}
	return i, nil
}

func miseProfiles(env []string) []string {
	profile, _ := lookup(env, "MISE_ENV")
	if profile == "" {
		profile, _ = lookup(env, "MISE_ENVIRONMENT")
	}
	var out []string
	for _, name := range strings.Split(profile, ",") {
		name = strings.TrimSpace(name)
		if name == "" || strings.ContainsAny(name, `/\`) {
			continue
		}
		out = append(out, name)
	}
	return out
}

func readOptional(file string) ([]byte, error) {
	data, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, i18n.Errorf("mirror.inspect_failed", file, err)
	}
	return data, nil
}

func (i *inspection) preserve(id, value, file string) { i.values[id] = configured{value, file} }

func miseEnvValue(raw any) (string, bool) {
	switch v := raw.(type) {
	case bool:
		// mise uses `KEY = false` to unset an environment variable.
		return "", false
	case string:
		if strings.TrimSpace(v) == "" {
			return "", false
		}
		return v, true
	case map[string]any:
		if val, ok := v["value"].(string); ok && strings.TrimSpace(val) != "" {
			return val, true
		}
		return "", true
	default:
		return "", raw != nil
	}
}

func (i *inspection) mise(file string) error {
	data, err := readOptional(file)
	if err != nil || data == nil {
		return err
	}
	var doc struct {
		Settings  map[string]any `toml:"settings"`
		Env       map[string]any `toml:"env"`
		ToolAlias map[string]any `toml:"tool_alias"`
		Alias     map[string]any `toml:"alias"`
		Plugins   map[string]any `toml:"plugins"`
		Tools     map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal(data, &doc); err != nil {
		return i18n.Errorf("mirror.inspect_failed", file, err)
	}
	for _, t := range targets() {
		parts := strings.Split(t.setting, ".")
		if len(parts) == 2 {
			if group, ok := doc.Settings[parts[0]].(map[string]any); ok {
				if value, ok := group[parts[1]]; ok {
					if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
						i.preserve(t.id, text, file)
					}
				}
			}
		}
		for _, key := range append([]string{t.variable}, t.aliases...) {
			if key != "" {
				if raw, ok := doc.Env[key]; ok {
					if text, active := miseEnvValue(raw); active {
						i.preserve(t.id, text, file)
					}
				}
			}
		}
	}
	if raw, ok := doc.Settings["url_replacements"]; ok {
		if m, isMap := raw.(map[string]any); !isMap || len(m) > 0 {
			i.replacements = true
			i.replacementsSource = file
		}
	}
	if raw, ok := doc.Env["MISE_URL_REPLACEMENTS"]; ok {
		if _, active := miseEnvValue(raw); active {
			i.replacements = true
			i.replacementsSource = file
		}
	}
	for _, key := range githubCredentialKeys {
		if raw, ok := doc.Env[key]; ok {
			text, active := miseEnvValue(raw)
			if !active {
				continue
			}
			if key == "MISE_GITHUB_USE_GIT_CREDENTIALS" {
				if enabled, parsed := parseMiseBool(text); parsed {
					i.useGitCredsSet = true
					i.useGitCredsEnabled = enabled
					if enabled {
						i.credentials = true
						i.credentialsSource = file
					}
					continue
				}
			}
			i.credentials = true
			i.credentialsSource = file
		}
	}
	if raw, ok := doc.Env["MISE_GITHUB_GH_CLI_TOKENS"]; ok {
		if text, active := miseEnvValue(raw); active {
			if enabled, parsed := parseMiseBool(text); parsed {
				i.ghCLITokensSet = true
				i.ghCLITokensEnabled = enabled
			}
		}
	}
	if raw, ok := doc.Env["MISE_NETRC"]; ok {
		if text, active := miseEnvValue(raw); active {
			if enabled, parsed := parseMiseBool(text); parsed {
				i.netrcSet = true
				i.netrcEnabled = enabled
			}
		}
	}
	if value, ok := doc.Settings["netrc"].(bool); ok {
		i.netrcSet = true
		i.netrcEnabled = value
	}
	if github, ok := doc.Settings["github"].(map[string]any); ok {
		if value, ok := github["credential_command"].(string); ok && strings.TrimSpace(value) != "" {
			i.credentials = true
			i.credentialsSource = file
		}
		if value, ok := github["use_git_credentials"].(bool); ok {
			i.useGitCredsSet = true
			i.useGitCredsEnabled = value
			if value {
				i.credentials = true
				i.credentialsSource = file
			}
		}
		if value, ok := github["gh_cli_tokens"].(bool); ok {
			i.ghCLITokensSet = true
			i.ghCLITokensEnabled = value
		}
	}
	for _, key := range []string{"go_download_mirror", "node_mirror_url"} {
		if value, ok := doc.Settings[key]; ok {
			if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
				id := "go"
				if key == "node_mirror_url" {
					id = "node"
				}
				i.preserve(id, text, file)
			}
		}
	}
	for _, entries := range []map[string]any{doc.ToolAlias, doc.Alias, doc.Plugins} {
		if _, ok := entries["pnpm"]; ok {
			i.preserve("pnpm", "", file)
		}
	}
	for tool := range doc.Tools {
		if strings.HasSuffix(tool, ":pnpm") || strings.Contains(tool, ":pnpm/") {
			i.preserve("pnpm", tool, file)
		}
	}
	return nil
}

func (i *inspection) lock(file string) error {
	data, err := readOptional(file)
	if err != nil || data == nil {
		return err
	}
	var doc struct {
		Tools map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal(data, &doc); err != nil {
		return i18n.Errorf("mirror.inspect_failed", file, err)
	}
	for tool := range doc.Tools {
		if tool == "pnpm" || strings.HasSuffix(tool, ":pnpm") || strings.Contains(tool, ":pnpm/") {
			i.preserve("pnpm", "", file)
		}
	}
	return nil
}

func assignments(data []byte) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok {
			value = strings.Trim(strings.TrimSpace(value), `"'`)
			if value != "" {
				out[strings.ToLower(strings.TrimSpace(key))] = value
			}
		}
	}
	return out
}

func (i *inspection) npm(file string) error {
	data, err := readOptional(file)
	if err != nil {
		return err
	}
	if value, ok := assignments(data)["registry"]; ok {
		i.preserve("npm", value, file)
	}
	return nil
}

func (i *inspection) goEnv(file string) error {
	data, err := readOptional(file)
	if err != nil {
		return err
	}
	if value, ok := assignments(data)["goproxy"]; ok {
		i.preserve("goproxy", value, file)
	}
	return nil
}

func (i *inspection) pip(file string) error {
	data, err := readOptional(file)
	if err != nil || data == nil {
		return err
	}
	section := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.TrimSpace(line[1 : len(line)-1]))
			continue
		}
		switch section {
		case "", "global", "install", "download", "wheel":
		default:
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok {
			key = strings.ToLower(strings.TrimSpace(key))
			value = strings.Trim(strings.TrimSpace(value), `"'`)
			if key == "index-url" && value != "" {
				i.preserve("pip", value, file)
			}
		}
	}
	return nil
}

func (i *inspection) pnpm(file string) error {
	data, err := readOptional(file)
	if err != nil || data == nil {
		return err
	}
	var doc struct {
		Registry string `yaml:"registry"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return i18n.Errorf("mirror.inspect_failed", file, err)
	}
	if strings.TrimSpace(doc.Registry) != "" {
		i.preserve("npm", strings.TrimSpace(doc.Registry), file)
	}
	return nil
}

func (i *inspection) python(file string, project bool) error {
	data, err := readOptional(file)
	if err != nil || data == nil {
		return err
	}
	var doc map[string]any
	if err := toml.Unmarshal(data, &doc); err != nil {
		return i18n.Errorf("mirror.inspect_failed", file, err)
	}
	if project {
		tools, _ := doc["tool"].(map[string]any)
		doc, _ = tools["uv"].(map[string]any)
	}
	if doc == nil {
		return nil
	}
	if value, ok := doc["index-url"].(string); ok && strings.TrimSpace(value) != "" {
		i.preserve("uv", strings.TrimSpace(value), file)
	}
	if raw, ok := doc["index"]; ok {
		url := extractUVDefaultIndex(raw)
		i.preserve("uv", url, file)
	}
	return nil
}

func extractUVDefaultIndex(raw any) string {
	list, ok := raw.([]any)
	if !ok {
		return ""
	}
	fallback := ""
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		u, _ := m["url"].(string)
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		if isDefault, ok := m["default"].(bool); ok && isDefault {
			return u
		}
		if fallback == "" {
			fallback = u
		}
	}
	return fallback
}
