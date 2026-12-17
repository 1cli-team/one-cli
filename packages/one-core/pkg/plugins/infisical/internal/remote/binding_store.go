package infisical

import (
	"context"
	"database/sql"
	"errors"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
)

// GlobalLocation records the active Infisical shared-credentials project for an
// authenticated (site, user, organization) identity in One's local SQLite store.
type GlobalLocation struct {
	SiteURL            string `json:"siteUrl"`
	UserID             string `json:"userId"`
	OrganizationID     string `json:"organizationId"`
	ProjectID          string `json:"projectId"`
	ProjectName        string `json:"projectName"`
	DefaultEnvironment string `json:"defaultEnvironment"`
}

const bindingTableSchema = `
CREATE TABLE IF NOT EXISTS credential_bindings(
	site TEXT NOT NULL,
	user_id TEXT NOT NULL,
	organization TEXT NOT NULL,
	project_id TEXT NOT NULL,
	project_name TEXT NOT NULL,
	environment TEXT NOT NULL,
	active INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY(site,user_id,organization)
);
CREATE UNIQUE INDEX IF NOT EXISTS active_binding ON credential_bindings(active) WHERE active=1;
`

func ensureBindingTable(ctx context.Context, q localdb.Queryer) error {
	_, err := q.ExecContext(ctx, bindingTableSchema)
	return err
}

func loadBinding(ctx context.Context, site, user, org string) (*GlobalLocation, error) {
	var binding *GlobalLocation
	err := localdb.WithDB(ctx, func(db *sql.DB) error {
		if err := ensureBindingTable(ctx, db); err != nil {
			return err
		}
		var readErr error
		binding, readErr = readBinding(ctx, db, site, user, org)
		return readErr
	})
	return binding, err
}

func readBinding(ctx context.Context, q localdb.Queryer, site, user, org string) (*GlobalLocation, error) {
	var b GlobalLocation
	var err error
	if site != "" && user != "" {
		// Authenticated lookups match only the exact identity so switching
		// accounts or organizations never falls back to another user's binding.
		err = q.QueryRowContext(ctx, `SELECT site,user_id,organization,project_id,project_name,environment FROM credential_bindings
 WHERE site=? AND user_id=? AND organization=? LIMIT 1`, site, user, org).
			Scan(&b.SiteURL, &b.UserID, &b.OrganizationID, &b.ProjectID, &b.ProjectName, &b.DefaultEnvironment)
	} else {
		err = q.QueryRowContext(ctx, `SELECT site,user_id,organization,project_id,project_name,environment FROM credential_bindings
 WHERE active=1 LIMIT 1`).
			Scan(&b.SiteURL, &b.UserID, &b.OrganizationID, &b.ProjectID, &b.ProjectName, &b.DefaultEnvironment)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func saveBinding(ctx context.Context, b GlobalLocation) error {
	return localdb.WithDB(ctx, func(db *sql.DB) error {
		return localdb.Transaction(ctx, db, func(tx *sql.Tx) error {
			if err := ensureBindingTable(ctx, tx); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, "UPDATE credential_bindings SET active=0 WHERE active=1"); err != nil {
				return err
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO credential_bindings(site,user_id,organization,project_id,project_name,environment,active) VALUES(?,?,?,?,?,?,1)
 ON CONFLICT(site,user_id,organization) DO UPDATE SET project_id=excluded.project_id,project_name=excluded.project_name,environment=excluded.environment,active=1`,
				b.SiteURL, b.UserID, b.OrganizationID, b.ProjectID, b.ProjectName, b.DefaultEnvironment)
			return err
		})
	})
}
