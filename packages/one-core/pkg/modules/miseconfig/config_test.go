package miseconfig

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
)

func TestBuildWritesManagedConfDAndLeavesRootMiseUntouched(t *testing.T) {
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

	mustWrite(workspace.ManifestFilename, `version = 2

[projects.web]
path = "apps/web"
toolchain = "node"
`)
	mustWrite("package.json", `{"name":"demo","private":true,"packageManager":"pnpm@12.3.4"}`+"\n")
	mustWrite("apps/web/package.json", `{"name":"web","scripts":{"build":"vite build","dev":"vite"}}`+"\n")

	plan, err := Build(root, Options{NodeVersion: "24.21.0"})
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	if len(plan.generated) != 1 || plan.generated[0].Path != workspace.ManagedMiseConfigFilename {
		t.Fatalf("expected managed config eligible for auto-trust when no user mise.toml exists, got: %+v", plan.generated)
	}
	if err := plan.Apply(context.Background()); err != nil {
		t.Fatalf("Apply failed: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workspace.ManagedMiseConfigFilename)))
	if err != nil {
		t.Fatalf("read managed config: %v", err)
	}
	if strings.Contains(string(raw), "one:managed-v1") {
		t.Fatalf("managed config must not contain one:managed-v1 comment:\n%s", raw)
	}
	if _, err := os.Stat(filepath.Join(root, workspace.MiseConfigFilename)); !os.IsNotExist(err) {
		t.Fatalf("expected no root mise.toml to be generated, stat err: %v", err)
	}

	// Re-running Build is idempotent and preserves pinned versions.
	plan, err = Build(root, Options{})
	if err != nil {
		t.Fatalf("second Build failed: %v", err)
	}
	if len(plan.Changes) != 0 {
		t.Fatalf("expected idempotent Build, got changes: %+v", plan.Changes)
	}

	// User overrides in root mise.toml survive untouched and prevent implicit auto-trust.
	userMise := "[tools]\nnode = \"22.0.0\"\n\n[tasks.\"web:build\"]\nrun = \"echo custom\"\n"
	mustWrite(workspace.MiseConfigFilename, userMise)

	// Removing the module from manifest cleans up stale tasks in .config/mise/conf.d/one.toml.
	mustWrite(workspace.ManifestFilename, "version = 2\n")
	plan, err = Build(root, Options{})
	if err != nil {
		t.Fatalf("Build after module removal failed: %v", err)
	}
	if len(plan.generated) != 0 {
		t.Fatalf("must not auto-trust when user mise.toml exists, got: %+v", plan.generated)
	}
	if err := plan.Apply(context.Background()); err != nil {
		t.Fatalf("Apply after module removal failed: %v", err)
	}

	gotUser, err := os.ReadFile(filepath.Join(root, workspace.MiseConfigFilename))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotUser) != userMise {
		t.Fatalf("user mise.toml was modified:\ngot:\n%s\nwant:\n%s", gotUser, userMise)
	}
	gotManaged, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workspace.ManagedMiseConfigFilename)))
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Tasks map[string]any `toml:"tasks"`
	}
	if err := toml.Unmarshal(gotManaged, &parsed); err != nil {
		t.Fatal(err)
	}
	if _, ok := parsed.Tasks["web:build"]; ok {
		t.Fatalf("stale task web:build was not removed:\n%s", gotManaged)
	}
}
