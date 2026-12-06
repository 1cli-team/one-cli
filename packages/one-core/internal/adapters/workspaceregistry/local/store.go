// Package local provides the machine-local workspace registry.
package local

import (
	"context"
	"database/sql"
	"path/filepath"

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
	if filepath.Ext(path) == ".json" {
		path = filepath.Join(filepath.Dir(path), "one.db")
	}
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
		reg, err = localdb.ReadRegistry(ctx, tx)
		return err
	})
	return reg, err
}
func (s *Store) Update(ctx context.Context, mutate func(*workspace.Registry) error) error {
	return localdb.WithDBAt(ctx, s.path, func(db *sql.DB) error {
		return localdb.Transaction(ctx, db, func(tx *sql.Tx) error {
			reg, err := localdb.ReadRegistry(ctx, tx)
			if err != nil {
				return err
			}
			if err = mutate(&reg); err != nil {
				return err
			}
			return localdb.WriteRegistry(ctx, tx, reg)
		})
	})
}
