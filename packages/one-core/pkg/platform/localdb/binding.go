package localdb

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

type Binding struct {
	SiteURL            string `json:"siteUrl"`
	UserID             string `json:"userId"`
	OrganizationID     string `json:"organizationId"`
	ProjectID          string `json:"projectId"`
	ProjectName        string `json:"projectName"`
	DefaultEnvironment string `json:"defaultEnvironment"`
}

func LoadBinding(ctx context.Context, site, user, org string) (*Binding, error) {
	var binding *Binding
	err := WithDB(ctx, func(db *sql.DB) error {
		var readErr error
		binding, readErr = readBinding(ctx, db, site, user, org)
		return readErr
	})
	return binding, err
}

func readBinding(ctx context.Context, q Queryer, site, user, org string) (*Binding, error) {
	var b Binding
	err := q.QueryRowContext(ctx, `SELECT site,user_id,organization,project_id,project_name,environment FROM credential_bindings
 WHERE (site=? AND user_id=? AND organization=?) OR active=1 ORDER BY (site=? AND user_id=? AND organization=?) DESC LIMIT 1`, site, user, org, site, user, org).Scan(&b.SiteURL, &b.UserID, &b.OrganizationID, &b.ProjectID, &b.ProjectName, &b.DefaultEnvironment)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}
func writeBinding(ctx context.Context, tx *sql.Tx, b Binding, active bool) error {
	if active {
		if _, err := tx.ExecContext(ctx, "UPDATE credential_bindings SET active=0 WHERE active=1"); err != nil {
			return err
		}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO credential_bindings(site,user_id,organization,project_id,project_name,environment,active) VALUES(?,?,?,?,?,?,?)
 ON CONFLICT(site,user_id,organization) DO UPDATE SET project_id=excluded.project_id,project_name=excluded.project_name,environment=excluded.environment,active=excluded.active`, b.SiteURL, b.UserID, b.OrganizationID, b.ProjectID, b.ProjectName, b.DefaultEnvironment, active)
	return err
}
func SaveBinding(ctx context.Context, b Binding) error {
	return WithDB(ctx, func(db *sql.DB) error {
		return Transaction(ctx, db, func(tx *sql.Tx) error { return writeBinding(ctx, tx, b, true) })
	})
}

// The old file repeats the selected binding at the top level. Merge it with
// the per-account history, then verify each identity before committing.
func importBindings(ctx context.Context, tx *sql.Tx, raw []byte) error {
	var config struct {
		Binding
		Bindings []Binding `json:"bindings"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		return i18n.Errorf("storage.invalid_binding")
	}
	expected := make(map[[3]string]Binding)
	for _, b := range append(config.Bindings, config.Binding) {
		if b.ProjectID == "" {
			return i18n.Errorf("storage.invalid_binding")
		}
		expected[[3]string{b.SiteURL, b.UserID, b.OrganizationID}] = b
	}
	for _, b := range expected {
		if err := writeBinding(ctx, tx, b, b == config.Binding); err != nil {
			return err
		}
	}
	for _, b := range expected {
		restored, err := readBinding(ctx, tx, b.SiteURL, b.UserID, b.OrganizationID)
		if err != nil {
			return err
		}
		if restored == nil || *restored != b {
			return i18n.Errorf("storage.invalid_binding")
		}
	}
	return nil
}
