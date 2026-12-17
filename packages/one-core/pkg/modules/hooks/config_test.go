package hooks

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/fsutil"
)

func TestPlanFilesSplitsManagedAndUserHkConfig(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("apps/web/package.json", `{"name":"web","devDependencies":{"oxlint":"^1.0.0","oxfmt":"^1.0.0"}}`+"\n")
	manifest := &workspace.Manifest{
		Version: workspace.ManifestVersion,
		Projects: []workspace.ManifestProject{
			{Name: "api", RelativeDir: "services/api", Toolchain: "go"},
			{Name: "web", RelativeDir: "apps/web", Toolchain: "node"},
		},
	}

	plan := fsutil.NewFilePlan(root)
	if err := PlanFiles(plan, manifest); err != nil {
		t.Fatalf("PlanFiles failed: %v", err)
	}
	if err := plan.Apply(context.Background()); err != nil {
		t.Fatalf("Apply failed: %v", err)
	}

	managedRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workspace.ManagedHooksConfigFilename)))
	if err != nil {
		t.Fatalf("read managed hk config: %v", err)
	}
	for _, forbidden := range []string{"one:managed-v1", "one:begin", "one:end", "one:insert"} {
		if strings.Contains(string(managedRaw), forbidden) {
			t.Fatalf("managed hk config must not contain %q:\n%s", forbidden, managedRaw)
		}
	}
	for _, want := range []string{`["api:format"]`, `["web:lint"]`, `["web:format"]`} {
		if !strings.Contains(string(managedRaw), want) {
			t.Fatalf("managed hk config missing %s:\n%s", want, managedRaw)
		}
	}

	userRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workspace.HooksConfigFilename)))
	if err != nil {
		t.Fatalf("read user hk config: %v", err)
	}
	if !strings.Contains(string(userRaw), `amends "./hk.one.pkl"`) {
		t.Fatalf("expected .config/hk.pkl to amend ./hk.one.pkl, got:\n%s", userRaw)
	}

	// Customizations in .config/hk.pkl survive untouched when modules change.
	customUser := "amends \"./hk.one.pkl\"\n\nsteps {\n  [\"custom:check\"] {\n    check = \"echo ok\"\n  }\n}\n"
	mustWrite(workspace.HooksConfigFilename, customUser)

	manifest.Projects = []workspace.ManifestProject{
		{Name: "api", RelativeDir: "services/api", Toolchain: "go"},
	}
	plan = fsutil.NewFilePlan(root)
	if err := PlanFiles(plan, manifest); err != nil {
		t.Fatalf("second PlanFiles failed: %v", err)
	}
	if err := plan.Apply(context.Background()); err != nil {
		t.Fatalf("second Apply failed: %v", err)
	}

	gotUser, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workspace.HooksConfigFilename)))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotUser) != customUser {
		t.Fatalf("user .config/hk.pkl was modified:\ngot:\n%s\nwant:\n%s", gotUser, customUser)
	}
	gotManaged, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workspace.ManagedHooksConfigFilename)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(gotManaged), `["web:lint"]`) {
		t.Fatalf("removed module step still present in .config/hk.one.pkl:\n%s", gotManaged)
	}
}

func TestPlanFilesRejectsRootHkConfig(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "hk.pkl"), []byte("min_hk_version = \"2.0.0\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan := fsutil.NewFilePlan(root)
	if err := PlanFiles(plan, &workspace.Manifest{Version: workspace.ManifestVersion}); err == nil {
		t.Fatal("expected root hk.pkl conflict")
	}
}

func TestConfigureInstallsLaunchersAndManagedConfigs(t *testing.T) {
	root := t.TempDir()
	cmd := exec.Command("git", "init")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init failed: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(root, workspace.ManifestFilename), []byte("version = 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := Configure(context.Background(), root, "/usr/local/bin/one", false)
	if err != nil {
		t.Fatalf("Configure failed: %v", err)
	}
	if len(res.Warnings) != 0 {
		t.Fatalf("unexpected warnings: %+v", res.Warnings)
	}
	for _, rel := range []string{
		workspace.ManagedHooksConfigFilename,
		workspace.HooksConfigFilename,
		workspace.ManagedMiseConfigFilename,
		".git/hooks/pre-commit",
		".git/hooks/commit-msg",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s to exist: %v", rel, err)
		}
	}
	miseRaw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workspace.ManagedMiseConfigFilename)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(miseRaw), workspace.HKTool) {
		t.Fatalf("expected managed mise config to include hk tool:\n%s", miseRaw)
	}
}
