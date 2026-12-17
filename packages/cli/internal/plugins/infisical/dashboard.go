package infisical

import (
	"context"
	"net/http"
	"strings"
	"sync"

	remote "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical/authentication"
	session "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical/session"
	"github.com/torchstellar-team/one-cli/services/dashboard"
)

// Mount installs the Infisical session, project, and shared-credentials routes
// on the local Dashboard API and owns their background lifecycle.
func (*Plugin) Mount(ctx context.Context, mux *http.ServeMux, api dashboard.RouteAPI) (func(), error) {
	shared := authentication.NewSharedCredentialsService()
	authCtx, cancelAuth := context.WithCancel(ctx)
	authDone := make(chan struct{})
	go func() {
		defer close(authDone)
		shared.Run(authCtx)
	}()

	var mu sync.Mutex
	var attempt *session.Attempt
	var attemptSite string
	stop := func() {
		mu.Lock()
		prev := attempt
		attempt = nil
		attemptSite = ""
		mu.Unlock()
		if prev != nil {
			prev.Cancel()
			_, _ = prev.Wait()
		}
		cancelAuth()
		<-authDone
	}

	mux.HandleFunc("GET /session", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		info, e := session.Status()
		if e != nil {
			api.WriteServiceError(w, e)
			return
		}
		result := map[string]any{"session": info, "sharedCredentials": shared.State(info)}
		mu.Lock()
		currentAttempt := attempt
		if currentAttempt != nil {
			_, err, done := currentAttempt.Result()
			if done && ((err == nil && !info.LoggedIn) || (err != nil && info.LoggedIn)) {
				// Reconcile stale attempt after an external CLI login or logout.
				attempt = nil
				attemptSite = ""
				currentAttempt = nil
			}
		}
		mu.Unlock()
		if currentAttempt != nil {
			_, err, done := currentAttempt.Result()
			state := "waiting"
			if done {
				state = "complete"
			}
			if err != nil {
				state = "failed"
				result["error"] = err.Error()
			}
			result["login"] = map[string]string{"status": state, "url": currentAttempt.URL}
		}
		api.WriteJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /session/login", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		var body struct {
			SiteURL string `json:"siteUrl"`
		}
		if e := api.DecodeJSON(r, &body); e != nil {
			api.WriteDecodeError(w, e)
			return
		}
		requestedSite := strings.TrimSpace(body.SiteURL)
		var prev *session.Attempt
		mu.Lock()
		if attempt != nil {
			_, _, done := attempt.Result()
			if !done && attemptSite == requestedSite {
				url := attempt.URL
				mu.Unlock()
				api.WriteJSON(w, http.StatusOK, map[string]string{"url": url})
				return
			}
			if !done {
				prev = attempt
				attempt = nil
				attemptSite = ""
			}
		}
		mu.Unlock()
		if prev != nil {
			prev.Cancel()
			_, _ = prev.Wait()
		}
		a, e := session.Start(ctx, body.SiteURL)
		if e != nil {
			api.WriteServiceError(w, e)
			return
		}
		mu.Lock()
		var superseded *session.Attempt
		if attempt != nil {
			_, _, done := attempt.Result()
			if !done && attemptSite == requestedSite {
				superseded = a
				a = attempt
			} else {
				if !done {
					superseded = attempt
				}
				attempt = a
				attemptSite = requestedSite
			}
		} else {
			attempt = a
			attemptSite = requestedSite
		}
		url := a.URL
		mu.Unlock()
		if superseded != nil {
			superseded.Cancel()
			_, _ = superseded.Wait()
		}
		api.WriteJSON(w, http.StatusOK, map[string]string{"url": url})
	})

	mux.HandleFunc("DELETE /session/login", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		prev := attempt
		attempt = nil
		attemptSite = ""
		mu.Unlock()
		if prev != nil {
			prev.Cancel()
			_, _ = prev.Wait()
		}
		api.SetNoStore(w)
		api.WriteJSON(w, http.StatusOK, map[string]bool{"cancelled": true})
	})

	mux.HandleFunc("DELETE /session", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		prev := attempt
		attempt = nil
		attemptSite = ""
		mu.Unlock()
		if prev != nil {
			prev.Cancel()
			_, _ = prev.Wait()
		}
		if e := session.Logout(); e != nil {
			api.WriteServiceError(w, e)
			return
		}
		shared.Stop()
		api.SetNoStore(w)
		api.WriteJSON(w, http.StatusOK, map[string]bool{"loggedIn": false})
	})

	mux.HandleFunc("GET /infisical/projects", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		p, e := remote.Projects(r.Context())
		if e != nil {
			api.WriteServiceError(w, e)
			return
		}
		api.WriteJSON(w, http.StatusOK, p)
	})

	mux.HandleFunc("POST /infisical/projects", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		var body struct {
			Name string `json:"name"`
		}
		if err := api.DecodeJSON(r, &body); err != nil {
			api.WriteDecodeError(w, err)
			return
		}
		project, err := remote.CreateRemoteProject(r.Context(), body.Name)
		if err != nil {
			api.WriteServiceError(w, err)
			return
		}
		api.WriteJSON(w, http.StatusCreated, project)
	})

	mux.HandleFunc("GET /infisical/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		p, e := remote.Project(r.Context(), r.PathValue("id"))
		if e != nil {
			api.WriteServiceError(w, e)
			return
		}
		api.WriteJSON(w, http.StatusOK, p)
	})

	mux.HandleFunc("POST /global-env/location/default", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		state, err := shared.Retry(ctx)
		if err != nil {
			api.WriteServiceError(w, err)
			return
		}
		api.WriteJSON(w, http.StatusAccepted, map[string]any{"sharedCredentials": state})
	})

	mux.HandleFunc("GET /global-env/secrets", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		l, e := remote.ListGlobal(r.Context(), r.URL.Query().Get("env"), r.URL.Query().Get("path"))
		if e != nil {
			api.WriteServiceError(w, e)
			return
		}
		api.WriteJSON(w, http.StatusOK, l)
	})

	mux.HandleFunc("GET /global-env/secrets/{key}", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		result, e := remote.GetGlobalSecret(r.Context(), r.URL.Query().Get("env"), r.URL.Query().Get("path"), r.PathValue("key"))
		if e != nil {
			api.WriteServiceError(w, e)
			return
		}
		api.WriteJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /global-env/secrets/{key}", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		var b struct {
			Value string `json:"value"`
		}
		if e := api.DecodeJSON(r, &b); e != nil {
			api.WriteDecodeError(w, e)
			return
		}
		result, e := remote.CreateGlobalSecret(r.Context(), r.URL.Query().Get("env"), r.URL.Query().Get("path"), r.PathValue("key"), b.Value)
		if e != nil {
			api.WriteServiceError(w, e)
			return
		}
		api.WriteJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("PUT /global-env/secrets/{key}", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		var b struct {
			Value string `json:"value"`
		}
		if e := api.DecodeJSON(r, &b); e != nil {
			api.WriteDecodeError(w, e)
			return
		}
		result, e := remote.UpdateGlobalSecret(r.Context(), r.URL.Query().Get("env"), r.URL.Query().Get("path"), r.PathValue("key"), b.Value)
		if e != nil {
			api.WriteServiceError(w, e)
			return
		}
		api.WriteJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("DELETE /global-env/secrets/{key}", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		result, e := remote.DeleteGlobalSecret(r.Context(), r.URL.Query().Get("env"), r.URL.Query().Get("path"), r.PathValue("key"))
		if e != nil {
			api.WriteServiceError(w, e)
			return
		}
		api.WriteJSON(w, http.StatusOK, result)
	})

	mux.HandleFunc("POST /global-env/folders", func(w http.ResponseWriter, r *http.Request) {
		api.SetNoStore(w)
		var b struct {
			Name string `json:"name"`
		}
		if e := api.DecodeJSON(r, &b); e != nil {
			api.WriteDecodeError(w, e)
			return
		}
		if e := remote.CreateGlobalFolder(r.Context(), r.URL.Query().Get("env"), r.URL.Query().Get("path"), b.Name); e != nil {
			api.WriteServiceError(w, e)
			return
		}
		api.WriteJSON(w, http.StatusCreated, map[string]string{"name": b.Name})
	})

	return stop, nil
}

var _ dashboard.Plugin = (*Plugin)(nil)
