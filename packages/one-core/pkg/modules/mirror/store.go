package mirror

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"strings"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
)

type Selection struct {
	Preset  string            `json:"preset"`
	Sources map[string]string `json:"sources"`
}

type Config struct {
	Version int        `json:"version"`
	Env     *Selection `json:"env,omitempty"`
	Tools   *Selection `json:"tools,omitempty"`
}

func Path() (string, error) { return localdb.Path() }
func Load() (*Config, error) {
	ctx := context.Background()
	raw, err := localdb.Get(ctx, "mirrors")
	return loadSelection(raw, err)
}
func loadSelection(raw []byte, err error) (*Config, error) {
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, wrapConfigReadError(err)
	}
	c, err := decodeConfig(raw)
	if err != nil {
		return nil, wrapConfigReadError(err)
	}
	return c, nil
}
func wrapConfigReadError(err error) error {
	path, pathErr := Path()
	if pathErr != nil || path == "" {
		return err
	}
	return i18n.Errorf("mirror.config_read", path, err)
}
func decodeConfig(raw []byte) (*Config, error) {
	var c Config
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	if c.Version == 1 {
		var old struct {
			Preset  string            `json:"preset"`
			Sources map[string]string `json:"sources"`
		}
		if err := json.Unmarshal(raw, &old); err != nil {
			return nil, err
		}
		sources := old.Sources
		mise, ok := sources["mise"]
		if !ok {
			return nil, i18n.Errorf("mirror.config_invalid")
		}
		delete(sources, "mise")
		c = Config{Version: 2, Env: &Selection{Preset: old.Preset, Sources: sources}}
		// Preserve the previous bootstrap URL without silently enabling a proxy.
		defaults := Current(nil, ToolsGroup)
		defaults.Sources["mise"] = mise
		c.Tools = &Selection{Preset: defaults.ID, Sources: defaults.Sources}
	}
	if err := validate(c); err != nil {
		return nil, err
	}
	return &c, nil
}

func validate(c Config) error {
	if c.Version != 2 {
		return i18n.Errorf("mirror.config_invalid")
	}
	for _, group := range []string{EnvGroup, ToolsGroup} {
		s := selection(&c, group)
		if s == nil {
			continue
		}
		p, ok := preset(group, s.Preset)
		if group == ToolsGroup && s.Preset == "official" {
			p, ok = Current(nil, group), true
		}
		if !ok || len(s.Sources) == 0 {
			return i18n.Errorf("mirror.config_invalid")
		}
		for key, rawValue := range s.Sources {
			if _, known := p.Sources[key]; !known {
				return i18n.Errorf("mirror.config_invalid")
			}
			value := rawValue
			if key == "goproxy" {
				value = strings.TrimSuffix(value, ",direct")
			}
			u, err := url.Parse(value)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(value, "\r\n\x00") {
				return i18n.Errorf("mirror.source_invalid", key)
			}
		}
		// Only these verified public origins are eligible for automatic tool rewrites.
		if group == ToolsGroup {
			allowed := Current(nil, group).Sources
			if s.Preset == "gh-proxy" {
				allowed = p.Sources
			}
			for key, value := range s.Sources {
				if value != allowed[key] && !(s.Preset == "official" && key == "mise" && value == "https://mise.jdx.dev") {
					return i18n.Errorf("mirror.source_invalid", key)
				}
			}
		}
	}
	return nil
}

// Select changes only one group in a database transaction. Both operations are offline.
func Select(ctx context.Context, group, id string, dryRun bool) (*Config, error) {
	p, ok := preset(group, id)
	if !ok {
		return nil, i18n.Errorf("mirror.preset_unknown", id)
	}
	return changeGroup(ctx, group, &Selection{Preset: p.ID, Sources: p.Sources}, dryRun)
}

func Reset(ctx context.Context, group string, dryRun bool) error {
	if group != "" && !validGroup(group) {
		return i18n.Errorf("mirror.group_unknown", group)
	}
	if group != "" {
		_, err := changeGroup(ctx, group, nil, dryRun)
		return err
	}
	if dryRun {
		return nil
	}
	return localdb.Set(ctx, "mirrors", nil)
}

func changeGroup(ctx context.Context, group string, next *Selection, dryRun bool) (*Config, error) {
	if dryRun {
		path, err := Path()
		if err != nil {
			return nil, err
		}
		var c *Config
		if _, statErr := os.Stat(path); statErr == nil {
			c, err = Load()
			if err != nil {
				return nil, err
			}
		} else if !errors.Is(statErr, os.ErrNotExist) {
			return nil, wrapConfigReadError(statErr)
		}
		if c == nil {
			c = &Config{Version: 2}
		}
		if group == EnvGroup {
			c.Env = next
		} else {
			c.Tools = next
		}
		return c, nil
	}
	var result *Config
	err := localdb.WithDB(ctx, func(db *sql.DB) error {
		return localdb.Transaction(ctx, db, func(tx *sql.Tx) error {
			c, e := loadSelection(localdb.ReadState(ctx, tx, "mirrors"))
			if e != nil {
				return e
			}
			if c == nil {
				c = &Config{Version: 2}
			}
			if group == EnvGroup {
				c.Env = next
			} else {
				c.Tools = next
			}
			result = c
			if c.Env == nil && c.Tools == nil {
				return localdb.PutState(ctx, tx, "mirrors", nil)
			}
			raw, e := json.Marshal(c)
			if e != nil {
				return e
			}
			return localdb.PutState(ctx, tx, "mirrors", raw)
		})
	})
	return result, err
}
