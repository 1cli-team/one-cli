package mirror

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
)

func TestSelectionIsOfflineAndResetPreservesOtherSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ONE_HOME", home)
	dir := filepath.Join(home, "config")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	preferences := filepath.Join(dir, "preferences.json")
	if err := os.WriteFile(preferences, []byte(`{"locale":"zh-CN"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Select(t.Context(), EnvGroup, "public", true); err != nil {
		t.Fatal(err)
	}
	if cfg, err := Load(); cfg != nil || err != nil {
		t.Fatalf("dry run wrote config: %+v, %v", cfg, err)
	}
	if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil || cfg.Env.Preset != "public" {
		t.Fatalf("config = %+v, %v", cfg, err)
	}
	if err := Reset(t.Context(), "", false); err != nil {
		t.Fatal(err)
	}
	if cfg, err := Load(); cfg != nil || err != nil {
		t.Fatalf("reset: %+v, %v", cfg, err)
	}
	if raw, err := os.ReadFile(preferences); err != nil || string(raw) != `{"locale":"zh-CN"}` {
		t.Fatalf("preferences changed: %s, %v", raw, err)
	}
}

func TestEnvironmentPreservesExplicitSources(t *testing.T) {
	root := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ONE_HOME", t.TempDir())
	if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".pip"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".pip", "pip.conf"), []byte("[global]\nindex-url = https://pip.internal/simple\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"mise.local.toml": "[settings.node]\nmirror_url = 'https://node.internal/'\n",
		".npmrc":          "@company:registry=https://company.invalid/\nregistry=https://npm.internal/\n",
		"pyproject.toml":  "[[tool.uv.index]]\nurl = 'https://python.internal/simple'\ndefault = true\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	result, err := Resolve(root, []string{"GOPROXY=https://go.internal", "PATH=/bin"})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"MISE_NODE_MIRROR_URL", "npm_config_registry", "PIP_INDEX_URL", "UV_DEFAULT_INDEX"} {
		if _, ok := lookup(result.Env, key); ok {
			t.Errorf("overrode explicit configuration using %s", key)
		}
	}
	if value, _ := lookup(result.Env, "GOPROXY"); value != "https://go.internal" {
		t.Fatalf("GOPROXY = %s", value)
	}
	if value, _ := lookup(result.Env, "PUB_HOSTED_URL"); value != "https://pub.flutter-io.cn" {
		t.Fatalf("pub = %s", value)
	}
}

func TestChinaMirrorChildUsesPublicDefaultsWithoutSaving(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ONE_HOME", t.TempDir())
	dir := t.TempDir()
	if _, err := Select(t.Context(), EnvGroup, "huawei", false); err != nil {
		t.Fatal(err)
	}
	base := []string{"npm_config_registry=https://npm.internal/"}
	result, err := Resolve(dir, append(base, ChinaMirrorEnv+"=1"))
	if err != nil {
		t.Fatal(err)
	}
	node, _ := lookup(result.Env, "MISE_NODE_MIRROR_URL")
	npm, _ := lookup(result.Env, "npm_config_registry")
	if node != Current(result.Config, EnvGroup).Sources["node"] || result.Config.Env.Preset != "public" || npm != "https://npm.internal/" {
		t.Fatalf("effective preset = %s, Node = %s, npm = %s", result.Config.Env.Preset, node, npm)
	}
	local, err := Resolve(dir, base)
	if err != nil {
		t.Fatal(err)
	}
	if local.Config.Env.Preset != "huawei" {
		t.Fatalf("local selection changed: %+v", local.Config)
	}
}

func TestGoRewriteRetainsOfficialChecksum(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ONE_HOME", t.TempDir())
	if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
		t.Fatal(err)
	}
	result, err := Resolve(t.TempDir(), []string{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := lookup(result.Env, "MISE_URL_REPLACEMENTS")
	var replacements map[string]string
	if err := json.Unmarshal([]byte(raw), &replacements); err != nil {
		t.Fatal(err)
	}
	if replacements[goArchivePattern] == "" {
		t.Fatalf("rewrites: %s", raw)
	}
	if replacements[flutterPrefix] == "" {
		t.Fatal("Go rewrite suppressed Flutter rewrite")
	}
	if _, ok := lookup(result.Env, "MISE_GO_DOWNLOAD_MIRROR"); ok {
		t.Fatal("Go checksum would incorrectly use the archive mirror")
	}
}

func TestPNPMBackendUsesRegistryUnlessExplicitlyPinned(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ONE_HOME", t.TempDir())
	if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, file, data string
		env              []string
		want             string
	}{
		{name: "default", want: "npm:pnpm"},
		{name: "environment", env: []string{"MISE_BACKENDS_PNPM=aqua:pnpm/pnpm"}, want: "aqua:pnpm/pnpm"},
		{name: "alias", file: "mise.toml", data: "[tool_alias]\npnpm='aqua:pnpm/pnpm'"},
		{name: "lock", file: "mise.lock", data: "[tools]\npnpm=[{version='12.3.4',backend='aqua:pnpm/pnpm'}]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.file != "" {
				if err := os.WriteFile(filepath.Join(dir, tc.file), []byte(tc.data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r, err := Resolve(dir, append([]string{}, tc.env...))
			if err != nil {
				t.Fatal(err)
			}
			got, _ := lookup(r.Env, "MISE_BACKENDS_PNPM")
			if got != tc.want {
				t.Fatalf("backend=%q want=%q", got, tc.want)
			}
		})
	}
}

func TestNestedResolutionDropsParentDefaultsAndKeepsUserRules(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ONE_HOME", t.TempDir())
	if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	child := filepath.Join(root, "child")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	parent, err := Resolve(root, []string{`MISE_URL_REPLACEMENTS={"https://example.org/":"https://mirror.internal/"}`})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, ".npmrc"), []byte("registry=https://npm.internal/"), 0o600); err != nil {
		t.Fatal(err)
	}
	nested, err := Resolve(child, parent.Env)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := lookup(nested.Env, "npm_config_registry"); ok {
		t.Fatal("parent defaults overrode child registry")
	}
	if err := Reset(t.Context(), "", false); err != nil {
		t.Fatal(err)
	}
	reset, err := Resolve(child, nested.Env)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range managedKeys() {
		if key == "MISE_URL_REPLACEMENTS" {
			continue
		}
		if _, ok := lookup(reset.Env, key); ok {
			t.Errorf("reset retained %s", key)
		}
	}
	rules, _ := lookup(reset.Env, "MISE_URL_REPLACEMENTS")
	if rules != `{"https://example.org/":"https://mirror.internal/"}` {
		t.Fatalf("user rules changed: %s", rules)
	}
}

func TestResetStopsInjectionAndInvalidConfigIsActionable(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ONE_HOME", t.TempDir())
	root := t.TempDir()
	if _, err := Select(context.Background(), EnvGroup, "public", false); err != nil {
		t.Fatal(err)
	}
	r, err := Resolve(root, []string{"PATH=/bin"})
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := lookup(r.Env, "npm_config_registry"); value != "https://registry.npmmirror.com/" {
		t.Fatalf("public registry = %q", value)
	}
	if _, err := Select(t.Context(), EnvGroup, "huawei", false); err != nil {
		t.Fatal(err)
	}
	r, err = Resolve(root, r.Env)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"MISE_NODE_MIRROR_URL": "https://mirrors.huaweicloud.com/repository/toolkit/nodejs/",
		"npm_config_registry":  "https://mirrors.huaweicloud.com/repository/npm/",
		"GOPROXY":              "https://mirrors.huaweicloud.com/repository/goproxy/,direct",
		"PIP_INDEX_URL":        "https://mirrors.huaweicloud.com/repository/pypi/simple/",
		"UV_DEFAULT_INDEX":     "https://mirrors.huaweicloud.com/repository/pypi/simple/",
		"PUB_HOSTED_URL":       "https://pub.flutter-io.cn",
	} {
		if value, _ := lookup(r.Env, key); value != want {
			t.Errorf("after switching to huawei: %s = %q, want %q", key, value, want)
		}
	}
	if err := Reset(t.Context(), "", false); err != nil {
		t.Fatal(err)
	}
	r, err = Resolve(root, r.Env)
	if err != nil || len(r.Env) != 1 {
		t.Fatalf("reset injection: %+v %v", r, err)
	}
	path, _ := Path()
	if err := localdb.Set(t.Context(), "mirrors", []byte("broken")); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(root, nil); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("invalid config error = %v", err)
	}
	if err := Reset(t.Context(), "", false); err != nil {
		t.Fatal(err)
	}
}

func TestPipAndUVPreservationAreIndependent(t *testing.T) {
	t.Run("pip.conf preserves pip while uv still receives mirror", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("ONE_HOME", t.TempDir())
		if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(home, ".pip"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".pip", "pip.conf"), []byte("[global]\nindex-url = https://pip.internal/simple\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r, err := Resolve(t.TempDir(), []string{"PATH=/bin"})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := lookup(r.Env, "PIP_INDEX_URL"); ok {
			t.Fatal("overrode explicit pip.conf")
		}
		if got, _ := lookup(r.Env, "UV_DEFAULT_INDEX"); got != "https://mirrors.tuna.tsinghua.edu.cn/pypi/web/simple/" {
			t.Fatalf("UV_DEFAULT_INDEX = %q, want public mirror", got)
		}
	})

	t.Run("pip.conf unrelated section does not suppress pip mirror", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv("ONE_HOME", t.TempDir())
		if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(home, ".pip"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(home, ".pip", "pip.conf"), []byte("[search]\nindex-url = https://search.internal/simple\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r, err := Resolve(t.TempDir(), []string{"PATH=/bin"})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := lookup(r.Env, "PIP_INDEX_URL"); got != "https://mirrors.tuna.tsinghua.edu.cn/pypi/web/simple/" {
			t.Fatalf("PIP_INDEX_URL = %q, want public mirror", got)
		}
	})

	t.Run("pyproject uv index preserves uv while pip still receives mirror", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("ONE_HOME", t.TempDir())
		if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
			t.Fatal(err)
		}
		root := t.TempDir()
		if err := os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte("[[tool.uv.index]]\nurl = 'https://uv.internal/simple'\ndefault = true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r, err := Resolve(root, []string{"PATH=/bin"})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := lookup(r.Env, "UV_DEFAULT_INDEX"); ok {
			t.Fatal("overrode explicit pyproject.toml uv index")
		}
		if got, _ := lookup(r.Env, "PIP_INDEX_URL"); got != "https://mirrors.tuna.tsinghua.edu.cn/pypi/web/simple/" {
			t.Fatalf("PIP_INDEX_URL = %q, want public mirror", got)
		}
		foundUV := false
		for _, entry := range r.Entries {
			if entry.Target == "uv" {
				foundUV = true
				if entry.Status != "preserved" || entry.URL != "https://uv.internal/simple" {
					t.Fatalf("uv entry = %+v", entry)
				}
			}
		}
		if !foundUV {
			t.Fatal("missing uv entry")
		}
	})

	t.Run("extra index env vars do not suppress primary mirror", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("ONE_HOME", t.TempDir())
		if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
			t.Fatal(err)
		}
		r, err := Resolve(t.TempDir(), []string{"PIP_EXTRA_INDEX_URL=https://extra.internal/simple", "UV_EXTRA_INDEX_URL=https://extra.internal/simple"})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := lookup(r.Env, "PIP_INDEX_URL"); got == "" {
			t.Fatal("PIP_EXTRA_INDEX_URL suppressed PIP_INDEX_URL")
		}
		if got, _ := lookup(r.Env, "UV_DEFAULT_INDEX"); got == "" {
			t.Fatal("UV_EXTRA_INDEX_URL suppressed UV_DEFAULT_INDEX")
		}
	})
}

func TestReconcileOverridesHandlesAliasesAndCredentials(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ONE_HOME", t.TempDir())
	if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
		t.Fatal(err)
	}
	if _, err := Select(t.Context(), ToolsGroup, "gh-proxy", false); err != nil {
		t.Fatal(err)
	}
	r, err := Resolve(t.TempDir(), []string{"PATH=/bin"})
	if err != nil {
		t.Fatal(err)
	}
	overrides := map[string]string{
		"UV_INDEX_URL":            "https://private.uv/simple/",
		"NPM_CONFIG_REGISTRY":     "https://private.npm/",
		"NODE_BUILD_MIRROR_URL":   "https://private.node/",
		"MISE_GO_DOWNLOAD_MIRROR": "https://private.go/",
		"GITHUB_TOKEN":            "example-secret",
	}
	merged := append([]string{}, r.Env...)
	for k, v := range overrides {
		merged = set(merged, k, v)
	}
	reconciled := ReconcileOverrides(merged, overrides)
	for _, dropped := range []string{"UV_DEFAULT_INDEX", "npm_config_registry", "MISE_NODE_MIRROR_URL"} {
		if got, ok := lookup(reconciled, dropped); ok {
			t.Errorf("mirror default %s=%q remained after alias override", dropped, got)
		}
	}
	rawRules, ok := lookup(reconciled, "MISE_URL_REPLACEMENTS")
	if !ok {
		t.Fatal("expected flutter rule to survive go and github-token overrides")
	}
	var rules map[string]string
	if err := json.Unmarshal([]byte(rawRules), &rules); err != nil {
		t.Fatal(err)
	}
	if _, present := rules[goArchivePattern]; present {
		t.Fatalf("go rewrite survived MISE_GO_DOWNLOAD_MIRROR override: %s", rawRules)
	}
	if strings.Contains(rawRules, "gh-proxy") {
		t.Fatalf("gh-proxy rewrite survived GITHUB_TOKEN override: %s", rawRules)
	}
	if rules[flutterPrefix] == "" {
		t.Fatalf("flutter rewrite should remain active: %s", rawRules)
	}
}

func TestInspectEdgeCasesAndDryRunNoCreateDB(t *testing.T) {
	home := t.TempDir()
	oneHome := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ONE_HOME", oneHome)

	// Dry run on a fresh ONE_HOME must not create one.db.
	if _, err := Select(t.Context(), EnvGroup, "public", true); err != nil {
		t.Fatal(err)
	}
	dbPath, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("dry-run created database file %s: %v", dbPath, err)
	}

	if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
		t.Fatal(err)
	}
	// Empty env vars must not fail inspection or suppress mirrors.
	project := filepath.Join(home, "workspace", "app")
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".npmrc"), []byte("registry=https://home.npm/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	customNPMRC := filepath.Join(t.TempDir(), "custom.npmrc")
	if err := os.WriteFile(customNPMRC, []byte("registry=https://custom.npm/\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "mise.toml"), []byte("[env]\nGOPROXY = false\nUV_DEFAULT_INDEX = 'https://uv.project/simple/'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{
		"PATH=/bin",
		"GOPROXY=",
		"MISE_CONFIG_DIR=",
		"MISE_OVERRIDE_CONFIG_FILENAMES=",
		"MISE_DEFAULT_CONFIG_FILENAME=",
		"NPM_CONFIG_USERCONFIG=" + customNPMRC,
		"MISE_BACKENDS_PNPM=aqua:pnpm/pnpm",
		`MISE_URL_REPLACEMENTS={"https://example.org/":"https://mirror.internal/"}`,
	}
	r, err := Resolve(project, env)
	if err != nil {
		t.Fatalf("Resolve failed on edge-case env: %v", err)
	}
	if got, _ := lookup(r.Env, "GOPROXY"); got != "https://goproxy.cn,direct" {
		t.Fatalf("empty GOPROXY / mise unset suppressed mirror: got %q", got)
	}
	entries := map[string]Entry{}
	for _, e := range r.Entries {
		entries[e.Target] = e
	}
	if entries["npm"].URL != "https://custom.npm/" || entries["npm"].Source != customNPMRC {
		t.Fatalf("HOME/.npmrc overrode NPM_CONFIG_USERCONFIG: %+v", entries["npm"])
	}
	if entries["uv"].URL != "https://uv.project/simple/" {
		t.Fatalf("mise.toml UV_DEFAULT_INDEX display URL lost: %+v", entries["uv"])
	}
	if entries["pnpm"].URL != "aqua:pnpm/pnpm" || entries["pnpm"].Status != "preserved" {
		t.Fatalf("pnpm preserved backend display lost: %+v", entries["pnpm"])
	}
	if entries["go"].Source != "environment:MISE_URL_REPLACEMENTS" {
		t.Fatalf("go replacement source = %q, want environment:MISE_URL_REPLACEMENTS", entries["go"].Source)
	}

	// Partial snapshot (simulating an older DB before a new target was added) stays valid and Current fills missing keys.
	partial := `{"version":2,"env":{"preset":"public","sources":{"node":"https://npmmirror.com/mirrors/node/","npm":"https://registry.npmmirror.com/"}}}`
	if err := localdb.Set(t.Context(), "mirrors", []byte(partial)); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatalf("partial snapshot rejected: %v", err)
	}
	cur := Current(cfg, EnvGroup)
	if cur.Sources["node"] != "https://npmmirror.com/mirrors/node/" || cur.Sources["goproxy"] == "" {
		t.Fatalf("Current did not backfill missing keys: %+v", cur)
	}
}
