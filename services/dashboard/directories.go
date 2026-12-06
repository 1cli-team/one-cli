package dashboard

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/userdirs"
)

func registerDirectoryRoutes(mux *http.ServeMux, opts MuxOpts) {
	mux.HandleFunc("POST /workspaces", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Path string `json:"path"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeError(w, 400, cliErrors.SERVE_PAYLOAD_INVALID, err.Error(), nil)
			return
		}
		if !filepath.IsAbs(body.Path) {
			writeError(w, http.StatusBadRequest, cliErrors.SERVE_PAYLOAD_INVALID, i18n.T("serve.absolute_path"), nil)
			return
		}
		entry, err := opts.RegistryService.Observe(r.Context(), body.Path, "serve")
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, 201, entry)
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
		if !filepath.IsAbs(dir) {
			writeError(w, 400, cliErrors.SERVE_PAYLOAD_INVALID, i18n.T("serve.absolute_path"), nil)
			return
		}
		dir = filepath.Clean(dir)
		entries, err := os.ReadDir(dir)
		if err != nil {
			writeError(w, 400, cliErrors.SERVE_PAYLOAD_INVALID, err.Error(), nil)
			return
		}
		children := []string{}
		for _, entry := range entries {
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
				p := string(drive) + ":\\"
				if info, e := os.Stat(p); e == nil && info.IsDir() {
					roots = append(roots, p)
				}
			}
		}
		writeJSON(w, 200, map[string]any{"path": dir, "parent": parent, "directories": children, "roots": roots})
	})
}
