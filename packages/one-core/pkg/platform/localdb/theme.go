package localdb

import (
	"os"
	"path/filepath"

	"github.com/syndtr/goleveldb/leveldb"
	"github.com/syndtr/goleveldb/leveldb/opt"
)

// Chromium localStorage prefixes Latin-1 strings with 1 and separates the
// serialized origin from the key with NUL. Read only the former theme key.
func legacyTheme() string {
	profile := os.Getenv("ONE_DESKTOP_USER_DATA")
	if profile == "" {
		if os.Getenv("ONE_HOME") != "" {
			return ""
		}
		cfg, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		profile = filepath.Join(cfg, "One Desktop")
	}
	dir := filepath.Join(profile, "Local Storage", "leveldb")
	if _, err := os.Stat(filepath.Join(dir, "CURRENT")); err != nil {
		return ""
	}
	db, err := leveldb.OpenFile(dir, &opt.Options{ReadOnly: true, ErrorIfMissing: true})
	if err != nil {
		return ""
	}
	defer db.Close()
	for _, origin := range []string{"one-desktop://app", "one-desktop://app/", "http://127.0.0.1:5173"} {
		value, err := db.Get([]byte("_"+origin+"\x00\x01app_theme_mode"), nil)
		if err == nil && (string(value) == "\x01light" || string(value) == "\x01dark") {
			return string(value[1:])
		}
	}
	return ""
}
