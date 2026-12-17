package localdb

import (
	"context"
	"database/sql"
	"time"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
)

func ReadRegistry(ctx context.Context, tx *sql.Tx) (workspace.Registry, error) {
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
func WriteRegistry(ctx context.Context, tx *sql.Tx, reg workspace.Registry) error {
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
