package infisical

import "strings"

// NormalizePath canonicalises a user-supplied Infisical folder path.
// Always returns a leading slash and no trailing slash (except the root /).
// "." / "" → "/", "//x///y/" → "/x/y", "x/y" → "/x/y".
func NormalizePath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.ReplaceAll(p, "\\", "/")
	if p == "" || p == "." || p == "/" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	// collapse repeated slashes and trim trailing
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	if len(p) > 1 {
		p = strings.TrimRight(p, "/")
	}
	return p
}

// PathResolution holds the resolved Infisical path for a subproject and the
// chain of parent paths to merge in order.
type PathResolution struct {
	Path  string   // e.g. "/services/user-api"
	Chain []string // root → ancestors → self, for merge order
}

// ResolveSubprojectPath derives the remote folder inheritance chain from a
// workspace-relative POSIX path (empty for workspace root).
func ResolveSubprojectPath(relativeDir string) PathResolution {
	if strings.TrimSpace(relativeDir) == "" {
		return PathResolution{Path: "/", Chain: []string{"/"}}
	}
	path := NormalizePath("/" + relativeDir)
	return PathResolution{Path: path, Chain: pathInheritanceChain(path)}
}

// pathInheritanceChain returns the merge order from "/" down to path so
// a key at /services overrides /, and /services/user-api overrides /services.
func pathInheritanceChain(path string) []string {
	path = NormalizePath(path)
	if path == "/" {
		return []string{"/"}
	}
	chain := []string{"/"}
	rel := strings.TrimPrefix(path, "/")
	cur := "/"
	for _, p := range strings.Split(rel, "/") {
		if p == "" {
			continue
		}
		if cur == "/" {
			cur = "/" + p
		} else {
			cur = cur + "/" + p
		}
		chain = append(chain, cur)
	}
	return chain
}
