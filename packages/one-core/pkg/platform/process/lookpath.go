package process

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// LookPathIn resolves tools using the child's PATH without changing process globals.
func LookPathIn(name, dir string, env []string) (string, error) {
	if strings.ContainsAny(name, `/\`) {
		if !filepath.IsAbs(name) {
			name = filepath.Join(dir, name)
		}
		return exec.LookPath(name)
	}
	path := ""
	for _, entry := range env {
		key, value, ok := strings.Cut(entry, "=")
		if ok && (key == "PATH" || runtime.GOOS == "windows" && strings.EqualFold(key, "PATH")) {
			path = value
		}
	}
	for _, part := range filepath.SplitList(path) {
		if part == "" {
			continue
		}
		if !filepath.IsAbs(part) {
			part = filepath.Join(dir, part)
		}
		joined := filepath.Join(part, name)
		// Ensure exec.LookPath treats the candidate as a path rather than falling
		// back to the parent process's global PATH when dir == "" and part == ".".
		if !strings.ContainsAny(joined, `/\`) {
			joined = "." + string(filepath.Separator) + joined
		}
		candidate, err := exec.LookPath(joined)
		if err == nil {
			return candidate, nil
		}
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}
