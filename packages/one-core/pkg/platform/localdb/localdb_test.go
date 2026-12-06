package localdb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
)

func TestOpenAtHandlesRelativePath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	rel := filepath.Join("nested", "isolated.db")
	db, err := OpenAt(t.Context(), rel)
	if err != nil {
		t.Fatalf("OpenAt relative path failed: %v", err)
	}
	defer db.Close()

	if err := PutState(t.Context(), db, "probe", []byte("ok")); err != nil {
		t.Fatalf("PutState failed: %v", err)
	}
	got, err := ReadState(t.Context(), db, "probe")
	if err != nil || string(got) != "ok" {
		t.Fatalf("ReadState = (%q, %v), want (\"ok\", nil)", string(got), err)
	}
	if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
		t.Fatalf("expected db at relative path %s: %v", rel, err)
	}
}

func TestConcurrentInitializationAndPinnedReuse(t *testing.T) {
	t.Setenv("ONE_HOME", t.TempDir())
	release := Pin()
	defer release()

	const workers = 12
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := range workers {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := "concurrent-" + string(rune('a'+id))
			if err := Set(t.Context(), key, []byte("val")); err != nil {
				errs <- err
				return
			}
			got, err := Get(t.Context(), key)
			if err != nil {
				errs <- err
				return
			}
			if string(got) != "val" {
				errs <- errors.New("unexpected state value")
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent access failed: %v", err)
	}
}

func TestLegacyMigrationImportsAndCleansSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ONE_HOME", home)
	cfgDir := filepath.Join(home, "config")
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "preferences.json"), []byte(`{"version":1,"locale":"zh-CN","theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "session.json"), []byte(`{"siteUrl":"https://app.infisical.com","token":"secret-tok"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	raw, err := Get(t.Context(), "account-session")
	if err != nil {
		t.Fatalf("Get account-session failed: %v", err)
	}
	var sess struct{ Token string }
	if err := json.Unmarshal(raw, &sess); err != nil || sess.Token != "secret-tok" {
		t.Fatalf("imported session = %q, err = %v", string(raw), err)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, "session.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected legacy session.json to be removed after commit, stat err = %v", err)
	}
}

func TestRegistryAndBindingRoundTrip(t *testing.T) {
	t.Setenv("ONE_HOME", t.TempDir())
	ctx := context.Background()

	now := time.Now().UTC().Truncate(time.Millisecond)
	want := workspace.Registry{
		Version:                 workspace.RegistrySchemaVersion,
		GitRepositoriesImported: true,
		Workspaces: []workspace.RegistryEntry{
			{
				EntryID:      "wsr_1",
				WorkspaceID:  "demo-123456",
				Name:         "Demo",
				Root:         "/tmp/demo",
				RegisteredAt: now,
				LastSeenAt:   now,
				LastSeenBy:   "cli",
				Aliases:      []workspace.RegistryAlias{{EntryID: "wsr_old", LegacyWorktreeID: "wt_1"}},
			},
		},
	}

	err := WithDB(ctx, func(db *sql.DB) error {
		return Transaction(ctx, db, func(tx *sql.Tx) error {
			return WriteRegistry(ctx, tx, want)
		})
	})
	if err != nil {
		t.Fatalf("WriteRegistry failed: %v", err)
	}

	var got workspace.Registry
	err = WithDB(ctx, func(db *sql.DB) error {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return err
		}
		defer tx.Rollback()
		got, err = ReadRegistry(ctx, tx)
		return err
	})
	if err != nil {
		t.Fatalf("ReadRegistry failed: %v", err)
	}
	if len(got.Workspaces) != 1 || got.Workspaces[0].EntryID != "wsr_1" || len(got.Workspaces[0].Aliases) != 1 {
		t.Fatalf("ReadRegistry mismatch: %+v", got)
	}

	b1 := Binding{SiteURL: "https://a.example", UserID: "u1", OrganizationID: "o1", ProjectID: "p1", ProjectName: "P1", DefaultEnvironment: "dev"}
	b2 := Binding{SiteURL: "https://b.example", UserID: "u2", OrganizationID: "o2", ProjectID: "p2", ProjectName: "P2", DefaultEnvironment: "prod"}
	if err := SaveBinding(ctx, b1); err != nil {
		t.Fatalf("SaveBinding b1 failed: %v", err)
	}
	if err := SaveBinding(ctx, b2); err != nil {
		t.Fatalf("SaveBinding b2 failed: %v", err)
	}
	loaded, err := LoadBinding(ctx, b1.SiteURL, b1.UserID, b1.OrganizationID)
	if err != nil || loaded == nil || *loaded != b1 {
		t.Fatalf("LoadBinding b1 = (%+v, %v), want %+v", loaded, err, b1)
	}
}
