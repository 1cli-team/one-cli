// Package preferences manages user-wide settings shared by the CLI and browser Dashboard.
package preferences

import (
	"context"
	"database/sql"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
)

const SchemaVersion = 1
const (
	LocaleAuto = "auto"
	LocaleZhCN = "zh-CN"
	LocaleEnUS = "en-US"
)

type Preferences struct {
	Version  int    `json:"version"`
	Locale   string `json:"locale"`
	TaskUI   string `json:"taskUI,omitempty"`
	Theme    string `json:"theme,omitempty"`
	original map[string]string
}

func IsValidLocale(s string) bool { return s == LocaleAuto || s == LocaleZhCN || s == LocaleEnUS }
func IsValidTheme(s string) bool  { return s == "" || s == "light" || s == "dark" }
func Path() (string, error)       { return localdb.Path() }
func Load() (*Preferences, error) {
	ctx := context.Background()
	fields := map[string]string{}
	err := localdb.WithDB(ctx, func(db *sql.DB) error {
		rows, err := db.QueryContext(ctx, "SELECT name,value FROM settings")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k, v string
			if err = rows.Scan(&k, &v); err != nil {
				return err
			}
			fields[k] = v
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	rawLocale, rawTaskUI, rawTheme := fields["locale"], fields["taskUI"], fields["theme"]
	locale, taskUI, theme := rawLocale, rawTaskUI, rawTheme
	if !IsValidLocale(locale) {
		locale = LocaleAuto
	}
	if taskUI != "tui" && taskUI != "stream" {
		taskUI = ""
	}
	if !IsValidTheme(theme) {
		theme = ""
	}
	// Preserve the raw database values in original so invalid stored entries
	// are rewritten when normalized back to defaults and saved.
	return &Preferences{
		Version: SchemaVersion, Locale: locale, TaskUI: taskUI, Theme: theme,
		original: map[string]string{"locale": rawLocale, "taskUI": rawTaskUI, "theme": rawTheme},
	}, nil
}
func Save(p *Preferences) error {
	if p == nil {
		return i18n.Errorf("preferences.missing")
	}
	if !IsValidLocale(p.Locale) {
		return i18n.Errorf("preferences.locale_invalid")
	}
	if p.TaskUI != "" && p.TaskUI != "tui" && p.TaskUI != "stream" {
		return i18n.Errorf("preferences.task_ui_invalid")
	}
	if !IsValidTheme(p.Theme) {
		return i18n.Errorf("preferences.theme_invalid")
	}
	ctx := context.Background()
	fields := map[string]string{"locale": p.Locale, "taskUI": p.TaskUI, "theme": p.Theme}
	err := localdb.WithDB(ctx, func(db *sql.DB) error {
		return localdb.Transaction(ctx, db, func(tx *sql.Tx) error {
			for key, value := range fields {
				if p.original != nil && p.original[key] == value {
					continue
				}
				if _, err := tx.ExecContext(ctx, "INSERT INTO settings(name,value) VALUES(?,?) ON CONFLICT(name) DO UPDATE SET value=excluded.value", key, value); err != nil {
					return err
				}
			}
			return nil
		})
	})
	if err == nil {
		p.original = fields
	}
	return err
}
