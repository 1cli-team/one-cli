package dashboard

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	workspaceapp "github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/workspace"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/userdirs"
)

const maxListedDirectories = 2000

func isUNCPath(p string) bool {
	return strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//")
}

func registerDirectoryRoutes(mux *http.ServeMux, opts MuxOpts) {
	mux.HandleFunc("POST /workspaces", func(w http.ResponseWriter, r *http.Request) {
		if opts.RegistryService == nil {
			writeWorkspaceRegistryErr(w, "", workspaceapp.ErrRegistryEntryNotFound)
			return
		}
		var body struct {
			Path string `json:"path"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeDecodeError(w, err)
			return
		}
		if isUNCPath(body.Path) {
			writeError(w, http.StatusBadRequest, cliErrors.SERVE_PAYLOAD_INVALID, i18n.T("serve.unc_path_forbidden"), nil)
			return
		}
		if !filepath.IsAbs(body.Path) {
			writeError(w, http.StatusBadRequest, cliErrors.SERVE_PAYLOAD_INVALID, i18n.T("serve.absolute_path"), nil)
			return
		}
		entry, err := opts.RegistryService.Observe(r.Context(), body.Path, "serve")
		if err != nil {
			writeWorkspaceRegistryErr(w, "", err)
			return
		}
		writeJSON(w, http.StatusCreated, entry)
	})
	mux.HandleFunc("GET /directories", func(w http.ResponseWriter, r *http.Request) {
		dir := r.URL.Query().Get("path")
		if dir == "" {
			var err error
			dir, err = userdirs.Home()
			if err != nil {
				writeServiceError(w, err)
				return
			}
		}
		if isUNCPath(dir) {
			writeError(w, http.StatusBadRequest, cliErrors.SERVE_PAYLOAD_INVALID, i18n.T("serve.unc_path_forbidden"), nil)
			return
		}
		if !filepath.IsAbs(dir) {
			writeError(w, http.StatusBadRequest, cliErrors.SERVE_PAYLOAD_INVALID, i18n.T("serve.absolute_path"), nil)
			return
		}
		dir = filepath.Clean(dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			writeError(w, http.StatusBadRequest, cliErrors.SERVE_PAYLOAD_INVALID, err.Error(), nil)
			return
		}
		children := []string{}
		for _, entry := range entries {
			if r.Context().Err() != nil {
				return
			}
			if len(children) >= maxListedDirectories {
				break
			}
			p := filepath.Join(dir, entry.Name())
			if entry.IsDir() {
				children = append(children, p)
			} else if entry.Type()&os.ModeSymlink != 0 {
				if info, e := os.Stat(p); e == nil && info.IsDir() {
					children = append(children, p)
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			parent = ""
		}
		roots := []string{}
		if runtime.GOOS == "windows" {
			for drive := 'A'; drive <= 'Z'; drive++ {
				if r.Context().Err() != nil {
					return
				}
				p := string(drive) + ":\\"
				if info, e := os.Stat(p); e == nil && info.IsDir() {
					roots = append(roots, p)
				}
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"path": dir, "parent": parent, "directories": children, "roots": roots})
	})
}
