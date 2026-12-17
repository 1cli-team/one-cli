package localdb

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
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
