// Package localdb owns the machine-local database shared by One commands and the Dashboard.
package localdb

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/userdirs"
	_ "modernc.org/sqlite"
)

type preparedEntry struct {
	info os.FileInfo
}

type pinnedEntry struct {
	db   *sql.DB
	info os.FileInfo
}

var (
	initMu        sync.Mutex
	preparedMu    sync.RWMutex
	preparedPaths = map[string]preparedEntry{}

	poolMu     sync.Mutex
	pinCount   int
	pinnedPool = map[string]pinnedEntry{}
)

// Pin enables in-process SQLite connection reuse for long-lived processes such
// as `one serve`. Short-lived CLI invocations and tests do not retain idle file
// handles across temporary directory cleanup.
func Pin() func() {
	poolMu.Lock()
	pinCount++
	poolMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			poolMu.Lock()
			pinCount--
			var toClose []*sql.DB
			if pinCount == 0 {
				for key, entry := range pinnedPool {
					toClose = append(toClose, entry.db)
					delete(pinnedPool, key)
				}
			}
			poolMu.Unlock()
			for _, db := range toClose {
				_ = db.Close()
			}
		})
	}
}

func isPrepared(path string, info os.FileInfo) bool {
	if info == nil {
		return false
	}
	preparedMu.RLock()
	entry, ok := preparedPaths[path]
	preparedMu.RUnlock()
	return ok && os.SameFile(entry.info, info)
}

func markPrepared(path string) {
	if info, err := os.Stat(path); err == nil {
		preparedMu.Lock()
		preparedPaths[path] = preparedEntry{info: info}
		preparedMu.Unlock()
	}
}

// WithDB executes fn against the user-wide database, reusing a pinned
// connection when active.
func WithDB(ctx context.Context, fn func(*sql.DB) error) error {
	path, err := Path()
	if err != nil {
		return err
	}
	return WithDBAt(ctx, path, fn)
}

// WithDBAt executes fn against the SQLite database at path, reusing a pinned
// connection when active.
func WithDBAt(ctx context.Context, path string, fn func(*sql.DB) error) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	absPath = filepath.Clean(absPath)

	poolMu.Lock()
	if pinCount > 0 {
		if entry, ok := pinnedPool[absPath]; ok {
			if info, statErr := os.Stat(absPath); statErr == nil && os.SameFile(entry.info, info) {
				poolMu.Unlock()
				return fn(entry.db)
			}
			old := entry.db
			delete(pinnedPool, absPath)
			poolMu.Unlock()
			_ = old.Close()
		} else {
			poolMu.Unlock()
		}
		db, openErr := OpenAt(ctx, absPath)
		if openErr != nil {
			return openErr
		}
		info, statErr := os.Stat(absPath)
		poolMu.Lock()
		if pinCount > 0 && statErr == nil {
			if existing, ok := pinnedPool[absPath]; ok {
				poolMu.Unlock()
				_ = db.Close()
				return fn(existing.db)
			}
			pinnedPool[absPath] = pinnedEntry{db: db, info: info}
			poolMu.Unlock()
			return fn(db)
		}
		poolMu.Unlock()
		defer db.Close()
		return fn(db)
	}
	poolMu.Unlock()

	db, err := OpenAt(ctx, absPath)
	if err != nil {
		return err
	}
	defer db.Close()
	return fn(db)
}

const schemaVersion = 1
const schema = `
CREATE TABLE settings(name TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE state(name TEXT PRIMARY KEY, value BLOB NOT NULL);
CREATE TABLE workspaces(
 entry_id TEXT PRIMARY KEY CHECK(trim(entry_id) <> ''), position INTEGER NOT NULL UNIQUE,
 workspace_id TEXT NOT NULL, name TEXT NOT NULL, root TEXT NOT NULL CHECK(trim(root) <> ''),
 registered_at TEXT NOT NULL, last_seen_at TEXT NOT NULL, last_seen_by TEXT NOT NULL, git_common_dir TEXT NOT NULL
);
CREATE TABLE workspace_aliases(workspace TEXT NOT NULL REFERENCES workspaces(entry_id) ON DELETE CASCADE,
 position INTEGER NOT NULL, entry_id TEXT NOT NULL, checkout_id TEXT NOT NULL, PRIMARY KEY(workspace,position));
CREATE TABLE credential_bindings(site TEXT NOT NULL, user_id TEXT NOT NULL, organization TEXT NOT NULL,
 project_id TEXT NOT NULL, project_name TEXT NOT NULL, environment TEXT NOT NULL, active INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(site,user_id,organization));
CREATE UNIQUE INDEX active_binding ON credential_bindings(active) WHERE active=1;
`

func Path() (string, error) {
	p, err := userdirs.Resolve()
	if err != nil {
		return "", err
	}
	return filepath.Join(p.Data, "one.db"), nil
}
func Open(ctx context.Context) (*sql.DB, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}
	return OpenAt(ctx, path)
}

// OpenAt supports isolated stores in addition to the user-wide database.
func OpenAt(ctx context.Context, path string) (*sql.DB, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	path = filepath.Clean(absPath)
	dir := filepath.Dir(path)

	standard := false
	var sources userdirs.Paths
	if resolved, resolveErr := userdirs.Resolve(); resolveErr == nil {
		sources = resolved
		standard = path == filepath.Clean(filepath.Join(sources.Data, "one.db"))
	}
	if !standard {
		sources.Config = dir
		sources.Cache = filepath.Join(dir, "cache")
	}

	existingInfo, statErr := os.Stat(path)
	alreadyPrepared := statErr == nil && isPrepared(path, existingInfo)
	if !alreadyPrepared {
		if err := ensureInitialized(ctx, path, dir, sources, standard); err != nil {
			return nil, err
		}
	}
	db, err := openHandle(path)
	if err != nil {
		return nil, err
	}
	return db, nil
}

func openHandle(path string) (*sql.DB, error) {
	name := filepath.ToSlash(path)
	if !strings.HasPrefix(name, "/") {
		name = "/" + name
	}
	u := url.URL{Scheme: "file", Path: name}
	q := url.Values{"_pragma": {"busy_timeout(5000)", "foreign_keys(ON)", "secure_delete(ON)"}, "_txlock": {"immediate"}}
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

func ensureInitialized(ctx context.Context, path, dir string, sources userdirs.Paths, standard bool) error {
	initMu.Lock()
	defer initMu.Unlock()
	if info, err := os.Stat(path); err == nil && isPrepared(path, info) {
		return nil
	}
	_, dirStatErr := os.Stat(dir)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Only restrict directory access for the standard One data directory or
	// a newly created directory; never mutate ACLs on shared parent folders.
	if standard || errors.Is(dirStatErr, os.ErrNotExist) {
		if err := restrictAccess(dir, true); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = restrictAccess(path, false); err != nil {
		return err
	}
	db, err := openHandle(path)
	if err != nil {
		return err
	}
	defer db.Close()
	if err = prepare(ctx, db, path, sources, standard); err != nil {
		return err
	}
	markPrepared(path)
	return nil
}

func enableWAL(ctx context.Context, db *sql.DB) error {
	var err error
	for attempt := range 20 {
		if _, err = db.ExecContext(ctx, "PRAGMA journal_mode=WAL"); err == nil {
			return nil
		}
		if !strings.Contains(strings.ToLower(err.Error()), "locked") && !strings.Contains(strings.ToLower(err.Error()), "busy") {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 25 * time.Millisecond):
		}
	}
	return err
}

func prepare(ctx context.Context, db *sql.DB, path string, sources userdirs.Paths, standard bool) error {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > schemaVersion {
		return i18n.Errorf("storage.schema_version", version)
	}
	if version == 0 {
		if err := enableWAL(ctx, db); err != nil {
			return err
		}
		err := Transaction(ctx, db, func(tx *sql.Tx) error {
			if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
				return err
			}
			if version == schemaVersion {
				return nil
			}
			if version != 0 {
				return i18n.Errorf("storage.schema_version", version)
			}
			if _, err := tx.ExecContext(ctx, schema); err != nil {
				return err
			}
			if err := importLegacy(ctx, tx, sources, standard); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", schemaVersion))
			return err
		})
		if err != nil {
			return err
		}
	}
	return finishSessionImport(ctx, db, sources.Config)
}

func Transaction(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

type Queryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func ReadState(ctx context.Context, q Queryer, key string) ([]byte, error) {
	var raw []byte
	err := q.QueryRowContext(ctx, "SELECT value FROM state WHERE name=?", key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, os.ErrNotExist
	}
	return raw, err
}
func PutState(ctx context.Context, q Queryer, key string, data []byte) error {
	if data == nil {
		_, err := q.ExecContext(ctx, "DELETE FROM state WHERE name=?", key)
		return err
	}
	_, err := q.ExecContext(ctx, "INSERT INTO state(name,value) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET value=excluded.value", key, data)
	return err
}
func Get(ctx context.Context, key string) ([]byte, error) {
	var raw []byte
	err := WithDB(ctx, func(db *sql.DB) error {
		var readErr error
		raw, readErr = ReadState(ctx, db, key)
		return readErr
	})
	return raw, err
}
func Set(ctx context.Context, key string, data []byte) error {
	return WithDB(ctx, func(db *sql.DB) error {
		return PutState(ctx, db, key, data)
	})
}
