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

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/userdirs"
	_ "modernc.org/sqlite"
)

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
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	if err := restrictAccess(dir, true); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = f.Close(); err != nil {
		return nil, err
	}
	if err = restrictAccess(path, false); err != nil {
		return nil, err
	}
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
	if err = prepare(ctx, db, path); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func prepare(ctx context.Context, db *sql.DB, path string) error {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version > schemaVersion {
		return i18n.Errorf("storage.schema_version", version)
	}
	sources, err := userdirs.Resolve()
	if err != nil {
		return err
	}
	standard := filepath.Clean(path) == filepath.Join(sources.Data, "one.db")
	if !standard {
		sources.Config = filepath.Dir(path)
		sources.Cache = filepath.Join(sources.Config, "cache")
	}
	if version == 0 {
		if _, err = db.ExecContext(ctx, "PRAGMA journal_mode=WAL"); err != nil {
			return err
		}
		err = Transaction(ctx, db, func(tx *sql.Tx) error {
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
	db, err := Open(ctx)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	return ReadState(ctx, db, key)
}
func Set(ctx context.Context, key string, data []byte) error {
	db, err := Open(ctx)
	if err != nil {
		return err
	}
	defer db.Close()
	return PutState(ctx, db, key, data)
}
