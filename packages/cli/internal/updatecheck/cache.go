package updatecheck

// Cache I/O for the update-check result stored in the shared SQLite database.
//
// All errors here are silent — this is opportunistic plumbing. If the
// cache can't be read the worst case is "we recheck a bit more often";
// if it can't be written the worst case is "we recheck on every command".
// Neither warrants surfacing a real error to the user.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/userdirs"
)

// Cache is the on-disk shape of the cached check result. Schema v1 keeps
// the door open for future additions (release notes URL, breaking-change
// flag, channel) without forcing a migration today.
type Cache struct {
	Schema              string    `json:"schema"`
	LastChecked         time.Time `json:"last_checked"`
	LatestVersion       string    `json:"latest_version,omitempty"`
	CurrentVersion      string    `json:"current_version,omitempty"`
	TargetPath          string    `json:"target_path,omitempty"`
	Status              string    `json:"status,omitempty"`
	InstalledVersion    string    `json:"installed_version,omitempty"`
	Error               string    `json:"error,omitempty"`
	NotificationPending bool      `json:"notification_pending,omitempty"`
}

const cacheSchema = "one-cli/update-check/v1"

// The file lock covers the updater's download and executable replacement as well as state changes.
func workerLockPath() (string, error) {
	dir, err := userdirs.Cache()
	return filepath.Join(dir, "update-check.json.lock"), err
}
func loadCache() (*Cache, error) {
	raw, err := localdb.Get(context.Background(), "update-check")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var c Cache
	if err = json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	return &c, nil
}
func saveCache(c *Cache) error {
	if c == nil {
		return errors.New("updatecheck: nil cache")
	}
	c.Schema = cacheSchema
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return localdb.Set(context.Background(), "update-check", raw)
}
