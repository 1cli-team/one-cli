package dashboard

// handlers_workspaces.go exposes the machine-local Workspace registry. The
// routes resolve an opaque registry entry ID before passing its validated root
// to workspace handlers. A request cannot select an arbitrary filesystem path.

import (
	"errors"
	"net/http"
	"path/filepath"

	workspaceapp "github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/workspace"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

func registerWorkspacesRoutes(mux *http.ServeMux, opts MuxOpts) {
	mux.HandleFunc("GET /workspaces", handleListWorkspaces(opts))
	mux.HandleFunc("DELETE /workspaces/{entryId}", handleForgetWorkspace(opts))
	mux.HandleFunc("PUT /workspaces/{entryId}/location", func(w http.ResponseWriter, r *http.Request) {
		entryID := r.PathValue("entryId")
		if opts.RegistryService == nil {
			writeWorkspaceRegistryErr(w, entryID, workspaceapp.ErrRegistryEntryNotFound)
			return
		}
		var input struct {
			Path string `json:"path"`
		}
		if err := decodeJSON(r, &input); err != nil {
			writeDecodeError(w, err)
			return
		}
		if isUNCPath(input.Path) {
			writeError(w, http.StatusBadRequest, cliErrors.SERVE_PAYLOAD_INVALID, i18n.T("serve.unc_path_forbidden"), nil)
			return
		}
		if !filepath.IsAbs(input.Path) {
			writeError(w, http.StatusBadRequest, cliErrors.SERVE_PAYLOAD_INVALID, i18n.T("serve.absolute_path"), nil)
			return
		}
		result, err := opts.RegistryService.Relocate(r.Context(), entryID, input.Path)
		if err != nil {
			writeWorkspaceRegistryErr(w, entryID, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
	mux.HandleFunc("POST /workspaces/{entryId}/initialize", func(w http.ResponseWriter, r *http.Request) {
		entryID := r.PathValue("entryId")
		if opts.RegistryService == nil {
			writeWorkspaceRegistryErr(w, entryID, workspaceapp.ErrRegistryEntryNotFound)
			return
		}
		var input struct {
			Name string `json:"name"`
		}
		if err := decodeJSON(r, &input); err != nil {
			writeDecodeError(w, err)
			return
		}
		result, err := opts.RegistryService.Initialize(r.Context(), entryID, input.Name)
		if err != nil {
			writeWorkspaceRegistryErr(w, entryID, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("GET /workspaces/{entryId}/overview",
		handleResolvedWorkspaceRead(opts, handleGetWorkspaceOverview))
	mux.HandleFunc("GET /workspaces/{entryId}/environment",
		handleResolvedWorkspaceRead(opts, handleGetWorkspaceEnvironment))
	mux.HandleFunc("POST /workspaces/{entryId}/environment/bind",
		handleResolvedWorkspace(opts, handleBindWorkspaceEnvironment))
	mux.HandleFunc("POST /workspaces/{entryId}/projects",
		handleResolvedWorkspace(opts, handleCreateProject))
	mux.HandleFunc("GET /workspaces/{entryId}/projects/{name}",
		handleResolvedWorkspaceRead(opts, handleGetWorkspaceProject))

	mux.HandleFunc("PUT /workspaces/{entryId}/manifest",
		handleResolvedWorkspace(opts, handlePutWorkspaceManifest))
	mux.HandleFunc("POST /workspaces/{entryId}/manifest/preview",
		handleResolvedWorkspace(opts, handlePreviewWorkspaceManifest))
	mux.HandleFunc("GET /workspaces/{entryId}/secrets",
		handleResolvedWorkspace(opts, handleListSecrets))
	mux.HandleFunc("POST /workspaces/{entryId}/secrets",
		handleResolvedWorkspace(opts, handleCreateSecret))
	mux.HandleFunc("GET /workspaces/{entryId}/secrets/{key}",
		handleResolvedWorkspace(opts, handleGetSecret))
	mux.HandleFunc("PUT /workspaces/{entryId}/secrets/{key}",
		handleResolvedWorkspace(opts, handleUpdateSecret))
	mux.HandleFunc("DELETE /workspaces/{entryId}/secrets/{key}",
		handleResolvedWorkspace(opts, handleDeleteSecret))
}

func handleListWorkspaces(opts MuxOpts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if opts.RegistryService == nil {
			// Backward-compatible composition: older embedders do not have a
			// registry. Keep the endpoint stable and explicit instead of
			// constructing a repository with ambient machine state here.
			writeJSON(w, http.StatusOK, map[string]any{
				"schema":     workspaceapp.WorkspaceRegistrySchema,
				"workspaces": []any{},
			})
			return
		}
		response, err := opts.RegistryService.List(r.Context(), opts.WorkspaceRoot)
		if err != nil {
			writeError(w, http.StatusInternalServerError, cliErrors.ONE_CLI_ERROR,
				err.Error(), nil)
			return
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func handleForgetWorkspace(opts MuxOpts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		entryID := r.PathValue("entryId")
		if opts.RegistryService == nil {
			writeWorkspaceRegistryErr(w, entryID, workspaceapp.ErrRegistryEntryNotFound)
			return
		}
		if err := opts.RegistryService.Forget(r.Context(), entryID); err != nil {
			writeWorkspaceRegistryErr(w, entryID, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

type workspaceHandlerFactory func(MuxOpts) http.HandlerFunc

func handleResolvedWorkspaceRead(opts MuxOpts, factory workspaceHandlerFactory) http.HandlerFunc {
	return handleResolvedWorkspaceWithMode(opts, factory, true)
}

// handleResolvedWorkspace is the only gateway from an entryId to a root. It
// deliberately resolves on every request: RegistryService re-reads the
// manifest before a handler gets the selected root. Read-only projections may
// inspect an identity conflict; mutations fail closed until it is repaired.
func handleResolvedWorkspace(opts MuxOpts, factory workspaceHandlerFactory) http.HandlerFunc {
	return handleResolvedWorkspaceWithMode(opts, factory, false)
}

func handleResolvedWorkspaceWithMode(
	opts MuxOpts,
	factory workspaceHandlerFactory,
	readOnly bool,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		entryID := r.PathValue("entryId")
		if opts.RegistryService == nil {
			writeWorkspaceRegistryErr(w, entryID, workspaceapp.ErrRegistryEntryNotFound)
			return
		}
		var resolved workspaceapp.ResolvedWorkspace
		var err error
		if readOnly {
			resolved, err = opts.RegistryService.ResolveRead(r.Context(), entryID)
		} else {
			resolved, err = opts.RegistryService.Resolve(r.Context(), entryID)
		}
		if err != nil {
			writeWorkspaceRegistryErr(w, entryID, err)
			return
		}
		scoped := opts
		scoped.WorkspaceRoot = resolved.Root
		factory(scoped).ServeHTTP(w, r)
	}
}

func writeWorkspaceRegistryErr(w http.ResponseWriter, entryID string, err error) {
	context := map[string]any{"entryId": entryID}
	switch {
	case errors.Is(err, workspaceapp.ErrRegistryEntryNotFound):
		writeError(w, http.StatusNotFound, cliErrors.ONE_CLI_ERROR,
			i18n.T("serve.workspace_not_found"), context)
	case errors.Is(err, workspaceapp.ErrRegistryUnavailable),
		errors.Is(err, workspaceapp.ErrRegistryIdentityConflict):
		writeError(w, http.StatusConflict, cliErrors.ONE_CLI_ERROR, err.Error(), context)
	default:
		writeError(w, http.StatusInternalServerError, cliErrors.ONE_CLI_ERROR, err.Error(), context)
	}
}
