package execution

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	runtimeport "github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/runtime"
)

func TestRuntimeKindDetectsManagedAndRootMiseConfigs(t *testing.T) {
	t.Setenv("ONE_RUNTIME", "")

	emptyRoot := t.TempDir()
	got, err := RuntimeKind(emptyRoot)
	if err != nil || got != runtimeport.Builtin {
		t.Fatalf("empty root: got (%q, %v), want (%q, nil)", got, err, runtimeport.Builtin)
	}

	managedRoot := t.TempDir()
	managedPath := filepath.Join(managedRoot, filepath.FromSlash(workspace.ManagedMiseConfigFilename))
	if err := os.MkdirAll(filepath.Dir(managedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managedPath, []byte("min_version = \"2026.9.7\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = RuntimeKind(managedRoot)
	if err != nil || got != runtimeport.Mise {
		t.Fatalf("managed mise root: got (%q, %v), want (%q, nil)", got, err, runtimeport.Mise)
	}

	userRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(userRoot, workspace.MiseConfigFilename), []byte("min_version = \"2026.9.7\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err = RuntimeKind(userRoot)
	if err != nil || got != runtimeport.Mise {
		t.Fatalf("user mise.toml root: got (%q, %v), want (%q, nil)", got, err, runtimeport.Mise)
	}
}
