package local_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	local "github.com/torchstellar-team/one-cli/packages/one-core/internal/adapters/workspaceregistry/local"
	workspaceapp "github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/workspace"
)

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestIndependentCloneStillConflicts(t *testing.T) {
	t.Setenv("ONE_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	git(t, root, "init", "-b", "main")
	manifest := "version = 2\n[workspace]\nid = \"test-workspace\"\nname = \"Test\"\n"
	if err := os.WriteFile(filepath.Join(root, "one.manifest.toml"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", "initial")
	registry, err := workspaceapp.NewRegistryService(local.NewAt(filepath.Join(t.TempDir(), "workspaces.json")), workspaceapp.RegistryOptions{Git: local.InspectWorkspaceRepository})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	main, err := registry.Observe(ctx, root, "test")
	if err != nil {
		t.Fatal(err)
	}
	clone := filepath.Join(t.TempDir(), "clone")
	git(t, root, "clone", root, clone)
	copy, err := registry.Observe(ctx, clone, "test")
	if err != nil {
		t.Fatal(err)
	}
	if copy.Status != "identity-conflict" {
		t.Fatalf("clone status: %s", copy.Status)
	}
	if _, err := registry.Resolve(ctx, main.EntryID); err == nil {
		t.Fatal("independent clone escaped conflict detection")
	}
}
