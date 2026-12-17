// Package local provides the machine-local workspace registry.
package local

import (
	"context"
	"database/sql"
	"time"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
)

type Store struct{ path string }

func Path() (string, error) { return localdb.Path() }
func New() (*Store, error) {
	path, err := Path()
	if err != nil {
		return nil, err
	}
	return &Store{path: path}, nil
}
func NewAt(path string) *Store {
	return &Store{path: path}
}
func (s *Store) Path() string { return s.path }
func (s *Store) Load(ctx context.Context) (workspace.Registry, error) {
	var reg workspace.Registry
	err := localdb.WithDBAt(ctx, s.path, func(db *sql.DB) error {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return err
		}
		defer tx.Rollback()
		reg, err = readRegistry(ctx, tx)
		return err
	})
	return reg, err
}
func (s *Store) Update(ctx context.Context, mutate func(*workspace.Registry) error) error {
	return localdb.WithDBAt(ctx, s.path, func(db *sql.DB) error {
		return localdb.Transaction(ctx, db, func(tx *sql.Tx) error {
			reg, err := readRegistry(ctx, tx)
			if err != nil {
				return err
			}
			if err = mutate(&reg); err != nil {
				return err
			}
			return writeRegistry(ctx, tx, reg)
		})
	})
}

func readRegistry(ctx context.Context, tx *sql.Tx) (workspace.Registry, error) {
	reg := workspace.Registry{Version: workspace.RegistrySchemaVersion, Workspaces: []workspace.RegistryEntry{}}
	rows, err := tx.QueryContext(ctx, "SELECT entry_id,workspace_id,name,root,registered_at,last_seen_at,last_seen_by,git_common_dir FROM workspaces ORDER BY position")
	if err != nil {
		return reg, err
	}
	defer rows.Close()
	for rows.Next() {
		var entry workspace.RegistryEntry
		var registered, seen string
		if err = rows.Scan(&entry.EntryID, &entry.WorkspaceID, &entry.Name, &entry.Root, &registered, &seen, &entry.LastSeenBy, &entry.GitCommonDir); err != nil {
			return reg, err
		}
		if entry.RegisteredAt, err = time.Parse(time.RFC3339Nano, registered); err != nil {
			return reg, err
		}
		if entry.LastSeenAt, err = time.Parse(time.RFC3339Nano, seen); err != nil {
			return reg, err
		}
		reg.Workspaces = append(reg.Workspaces, entry)
	}
	return reg, rows.Err()
}

// The registry port publishes one consistent snapshot. Its update callback and
// replacement run in the same immediate transaction as the initial read.
func writeRegistry(ctx context.Context, tx *sql.Tx, reg workspace.Registry) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM workspaces"); err != nil {
		return err
	}
	for pos, e := range reg.Workspaces {
		if _, err := tx.ExecContext(ctx, "INSERT INTO workspaces(entry_id,position,workspace_id,name,root,registered_at,last_seen_at,last_seen_by,git_common_dir) VALUES(?,?,?,?,?,?,?,?,?)", e.EntryID, pos, e.WorkspaceID, e.Name, e.Root, e.RegisteredAt.Format(time.RFC3339Nano), e.LastSeenAt.Format(time.RFC3339Nano), e.LastSeenBy, e.GitCommonDir); err != nil {
			return err
		}
	}
	return nil
}
