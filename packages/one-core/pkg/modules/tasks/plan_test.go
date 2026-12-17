package tasks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/execution"
)

func setupPlanTestWorkspace(t *testing.T, miseTOML string) execution.Workspace {
	t.Helper()
	root := t.TempDir()
	for _, dir := range []string{"apps/dashboard", "services/dashboard"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `version = 2

[workspace]
id = "ws-test-outputs"
name = "ws-test"
`
	if err := os.WriteFile(filepath.Join(root, "one.manifest.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "mise.toml"), []byte(miseTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := execution.ResolveWorkspaceScope(execution.NewScope(t.Context(), root))
	if err != nil {
		t.Fatalf("ResolveWorkspaceScope: %v", err)
	}
	return ws
}

func TestPlanAllowsCrossModuleOutputsInsideWorkspace(t *testing.T) {
	ws := setupPlanTestWorkspace(t, `
[tasks.build-web]
dir = "apps/dashboard"
run = "echo build"
outputs = ["../../services/dashboard/dist/index.html", "../../services/dashboard/dist/assets"]
`)
	plan, err := NewPlan(ws, Options{Name: "build-web"})
	if err != nil {
		t.Fatalf("expected cross-module workspace output to succeed, got: %v", err)
	}
	if len(plan.Tasks) != 1 || plan.Tasks[0].Name != "//:build-web" {
		t.Fatalf("unexpected plan tasks: %+v", plan.Tasks)
	}
}

func TestPlanRejectsOutputsEscapingWorkspace(t *testing.T) {
	cases := []struct {
		name   string
		output string
	}{
		{name: "relative escape", output: "../../../outside/index.html"},
		{name: "workspace root itself", output: "../.."},
		{name: "glob followed by parent traversal", output: "dist/*/../../../../outside.txt"},
		{name: "absolute path", output: filepath.Join(t.TempDir(), "out.txt")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := setupPlanTestWorkspace(t, `
[tasks.build-web]
dir = "apps/dashboard"
run = "echo build"
outputs = [`+strconvQuote(tc.output)+`]
`)
			_, err := NewPlan(ws, Options{Name: "build-web"})
			if err == nil {
				t.Fatalf("expected output %q to be rejected", tc.output)
			}
			if !strings.Contains(err.Error(), tc.output) {
				t.Fatalf("expected error to mention %q, got: %v", tc.output, err)
			}
		})
	}
}

func TestPlanDetectsCrossModuleOutputConflict(t *testing.T) {
	ws := setupPlanTestWorkspace(t, `
[tasks.build-web]
dir = "apps/dashboard"
run = "echo build-web"
outputs = ["../../services/dashboard/dist"]

[tasks.copy-assets]
dir = "services/dashboard"
run = "echo copy-assets"
outputs = ["dist/index.html"]

[tasks.all]
depends = ["build-web", "copy-assets"]
run = "echo all"
`)
	_, err := NewPlan(ws, Options{Name: "all"})
	if err == nil {
		t.Fatal("expected overlapping cross-module outputs to fail")
	}
}

func TestCatalogRootMiseOverridesManagedConfig(t *testing.T) {
	root := t.TempDir()
	manifest := "version = 2\n"
	if err := os.WriteFile(filepath.Join(root, "one.manifest.toml"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	managedDir := filepath.Join(root, ".config", "mise", "conf.d")
	if err := os.MkdirAll(managedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	managedTOML := `monorepo_root = true

[monorepo]
config_roots = []

[tasks.build]
run = "echo managed-build"

[tasks.only-managed]
run = "echo managed-only"
`
	if err := os.WriteFile(filepath.Join(managedDir, "one.toml"), []byte(managedTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	userTOML := `[tasks.build]
run = "echo custom-build"
`
	if err := os.WriteFile(filepath.Join(root, "mise.toml"), []byte(userTOML), 0o644); err != nil {
		t.Fatal(err)
	}
	ws, err := execution.ResolveWorkspaceScope(execution.NewScope(t.Context(), root))
	if err != nil {
		t.Fatalf("ResolveWorkspaceScope: %v", err)
	}
	catalog, _, err := Catalog(ws)
	if err != nil {
		t.Fatalf("Catalog failed: %v", err)
	}
	byName := map[string]Task{}
	for _, task := range catalog {
		byName[task.Name] = task
	}
	if byName["//:build"].Run != "echo custom-build" {
		t.Fatalf("expected root mise.toml to override //:build, got: %+v", byName["//:build"])
	}
	if byName["//:only-managed"].Run != "echo managed-only" {
		t.Fatalf("expected managed task //:only-managed to load, got: %+v", byName["//:only-managed"])
	}
}

func strconvQuote(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}
