package createcmd

import "path/filepath"

// resolveTargetPath turns a user-supplied target ("." | "./foo" | absolute |
// relative) into an absolute path rooted at cwd. Used by both the pre-form
// validator and the post-form scaffold step so they always agree on what
// directory we're talking about.
func resolveTargetPath(cwd, raw string) string {
	switch raw {
	case ".", "./":
		return cwd
	}
	if filepath.IsAbs(raw) {
		return raw
	}
	return filepath.Join(cwd, raw)
}
