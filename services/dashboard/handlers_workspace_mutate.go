package dashboard

import (
	"errors"
	"net/http"
	"strings"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/execution"
	workspaceapp "github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/workspace"
	environmentmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/environment"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

func handleBindWorkspaceEnvironment(opts MuxOpts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		setNoStore(w)
		if opts.WorkspaceRoot == "" {
			writeNoWorkspace(w)
			return
		}
		var input struct {
			Revision  string `json:"revision"`
			ProjectID string `json:"projectId"`
			Create    bool   `json:"create"`
		}
		if err := decodeJSON(r, &input); err != nil {
			writeDecodeError(w, err)
			return
		}
		projectID := strings.TrimSpace(input.ProjectID)
		if strings.TrimSpace(input.Revision) == "" || (input.Create == (projectID != "")) {
			writeBadPayload(w, i18n.T("env.bind.request_invalid"))
			return
		}
		binding, err := opts.EnvironmentService.BindWorkspace(r.Context(), environmentmodule.BindWorkspaceInput{
			Scope: execution.NewScope(r.Context(), opts.WorkspaceRoot), Revision: input.Revision,
			ProjectID: projectID, Create: input.Create,
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, binding)
	}
}

func writeWorkspaceMutationErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, workspaceapp.ErrInvalidInput):
		writeBadPayload(w, err.Error())
	case errors.Is(err, workspaceapp.ErrProjectNotFound):
		writeNotFound(w, err.Error())
	default:
		writeManifestErr(w, err)
	}
}

func writeNoWorkspace(w http.ResponseWriter) {
	writeError(w, http.StatusConflict, cliErrors.NOT_ONE_PROJECT,
		i18n.T("serve.workspace_required"),
		nil)
}

func writeBadPayload(w http.ResponseWriter, message string) {
	writeError(w, http.StatusBadRequest, cliErrors.SERVE_PAYLOAD_INVALID, message, nil)
}

func writeNotFound(w http.ResponseWriter, message string) {
	writeError(w, http.StatusNotFound, cliErrors.ONE_CLI_ERROR, message, nil)
}

func writeManifestErr(w http.ResponseWriter, err error) {
	message := err.Error()
	writeError(w, http.StatusInternalServerError, cliErrors.MANIFEST_INVALID, message, nil)
}
