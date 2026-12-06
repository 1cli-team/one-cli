package dashboard

import (
	"net/http"
	"strings"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/execution"
	environmentmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/environment"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

type createSecretRequest struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type updateSecretRequest struct {
	Value string `json:"value"`
}

func handleListSecrets(opts MuxOpts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireSecretWorkspace(w, opts) {
			return
		}
		if !requireInfisicalSecretBackend(w, r, opts) {
			return
		}
		setNoStore(w)
		result, err := opts.EnvironmentService.List(r.Context(), environmentmodule.ListInput{
			Scope:       execution.NewScope(r.Context(), opts.WorkspaceRoot),
			Environment: r.URL.Query().Get("env"), Project: secretProject(r),
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func handleGetSecret(opts MuxOpts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireSecretWorkspace(w, opts) {
			return
		}
		if !requireInfisicalSecretBackend(w, r, opts) {
			return
		}
		setNoStore(w)
		result, err := opts.EnvironmentService.Get(r.Context(), environmentmodule.GetInput{
			Scope:       execution.NewScope(r.Context(), opts.WorkspaceRoot),
			Environment: r.URL.Query().Get("env"), Project: secretProject(r),
			Key: r.PathValue("key"),
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func handleCreateSecret(opts MuxOpts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireSecretWorkspace(w, opts) {
			return
		}
		if !requireInfisicalSecretBackend(w, r, opts) {
			return
		}
		setNoStore(w)
		var body createSecretRequest
		if err := decodeJSON(r, &body); err != nil {
			writeDecodeError(w, err)
			return
		}
		if strings.TrimSpace(body.Key) == "" {
			writeBadPayload(w, i18n.T("serve.secret_key_required"))
			return
		}
		applySecretSet(w, r, opts, body.Key, body.Value, false)
	}
}

func handleUpdateSecret(opts MuxOpts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireSecretWorkspace(w, opts) {
			return
		}
		if !requireInfisicalSecretBackend(w, r, opts) {
			return
		}
		setNoStore(w)
		var body updateSecretRequest
		if err := decodeJSON(r, &body); err != nil {
			writeDecodeError(w, err)
			return
		}
		applySecretSet(w, r, opts, r.PathValue("key"), body.Value, true)
	}
}

func applySecretSet(
	w http.ResponseWriter,
	r *http.Request,
	opts MuxOpts,
	key, value string,
	overwrite bool,
) {
	project := secretProject(r)
	plan, err := opts.EnvironmentService.PlanSet(environmentmodule.PlanSetInput{
		Scope:       execution.NewScope(r.Context(), opts.WorkspaceRoot),
		Environment: r.URL.Query().Get("env"), Project: project,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	plan = plan.WithProject(project)
	result, err := opts.EnvironmentService.Set(r.Context(), environmentmodule.SetInput{
		Plan: plan, Key: key, Value: value, Overwrite: overwrite, RepositoryReadOnly: true,
	})
	if err != nil {
		writeServiceError(w, err)
		return
	}
	status := http.StatusOK
	if result.Action == "created" {
		status = http.StatusCreated
	}
	writeJSON(w, status, result)
}

func handleDeleteSecret(opts MuxOpts) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireSecretWorkspace(w, opts) {
			return
		}
		if !requireInfisicalSecretBackend(w, r, opts) {
			return
		}
		setNoStore(w)
		result, err := opts.EnvironmentService.Delete(r.Context(), environmentmodule.DeleteInput{
			Scope:       execution.NewScope(r.Context(), opts.WorkspaceRoot),
			Environment: r.URL.Query().Get("env"), Project: secretProject(r),
			Key: r.PathValue("key"),
		})
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func requireSecretWorkspace(w http.ResponseWriter, opts MuxOpts) bool {
	if opts.WorkspaceRoot == "" {
		writeNoWorkspace(w)
		return false
	}
	return true
}

func requireInfisicalSecretBackend(
	w http.ResponseWriter,
	r *http.Request,
	opts MuxOpts,
) bool {
	if err := opts.EnvironmentService.RequireBackend(
		execution.NewScope(r.Context(), opts.WorkspaceRoot),
		r.URL.Query().Get("env"),
	); err != nil {
		writeServiceError(w, err)
		return false
	}
	return true
}

func secretProject(r *http.Request) string { return strings.TrimSpace(r.URL.Query().Get("project")) }

func setNoStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
}
