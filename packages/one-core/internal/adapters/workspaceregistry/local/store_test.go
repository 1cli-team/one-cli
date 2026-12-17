package local

import (
	"context"
	"testing"
	"time"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
)

func TestStoreRoundTrip(t *testing.T) {
	t.Setenv("ONE_HOME", t.TempDir())
	ctx := context.Background()
	store, err := New()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	entry := workspace.RegistryEntry{
		EntryID:      "wsr_1",
		WorkspaceID:  "demo-123456",
		Name:         "Demo",
		Root:         "/tmp/demo",
		RegisteredAt: now,
		LastSeenAt:   now,
		LastSeenBy:   "cli",
	}
	if err := store.Update(ctx, func(reg *workspace.Registry) error {
		reg.Workspaces = append(reg.Workspaces, entry)
		return nil
	}); err != nil {
		t.Fatalf("Update failed: %v", err)
	}
	got, err := store.Load(ctx)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if len(got.Workspaces) != 1 || got.Workspaces[0].EntryID != "wsr_1" {
		t.Fatalf("Load mismatch: %+v", got)
	}
}
