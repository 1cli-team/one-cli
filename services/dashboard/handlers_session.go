package dashboard

import (
	"net/http"
	"strings"
	"sync"

	remote "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical"
	session "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical/session"
)

func registerSessionRoutes(mux *http.ServeMux, opts MuxOpts) {
	var mu sync.Mutex
	var attempt *session.Attempt
	var attemptSite string
	mux.HandleFunc("GET /session", func(w http.ResponseWriter, r *http.Request) {
		setNoStore(w)
		info, e := session.Status()
		if e != nil {
			writeServiceError(w, e)
			return
		}
		result := map[string]any{"session": info, "sharedCredentials": opts.SharedCredentials.State(info)}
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
		writeJSON(w, http.StatusOK, result)
	})
	mux.HandleFunc("POST /session/login", func(w http.ResponseWriter, r *http.Request) {
		setNoStore(w)
		var body struct {
			SiteURL string `json:"siteUrl"`
		}
		if e := decodeJSON(r, &body); e != nil {
			writeDecodeError(w, e)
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
				writeJSON(w, http.StatusOK, map[string]string{"url": url})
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
		a, e := session.Start(opts.Lifecycle, body.SiteURL)
		if e != nil {
			writeServiceError(w, e)
			return
		}
		mu.Lock()
		var superseded *session.Attempt
		if attempt != nil {
			_, _, done := attempt.Result()
			if !done {
				superseded = a
				a = attempt
			} else {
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
		writeJSON(w, http.StatusOK, map[string]string{"url": url})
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
		setNoStore(w)
		writeJSON(w, http.StatusOK, map[string]bool{"cancelled": true})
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
			writeServiceError(w, e)
			return
		}
		opts.SharedCredentials.Stop()
		setNoStore(w)
		writeJSON(w, http.StatusOK, map[string]bool{"loggedIn": false})
	})
	mux.HandleFunc("GET /infisical/projects", func(w http.ResponseWriter, r *http.Request) {
		setNoStore(w)
		p, e := remote.Projects(r.Context())
		if e != nil {
			writeServiceError(w, e)
			return
		}
		writeJSON(w, 200, p)
	})
	mux.HandleFunc("POST /infisical/projects", func(w http.ResponseWriter, r *http.Request) {
		setNoStore(w)
		var body struct {
			Name string `json:"name"`
		}
		if err := decodeJSON(r, &body); err != nil {
			writeBadPayload(w, err.Error())
			return
		}
		project, err := remote.CreateRemoteProject(r.Context(), body.Name)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, project)
	})
	mux.HandleFunc("GET /infisical/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		setNoStore(w)
		p, e := remote.Project(r.Context(), r.PathValue("id"))
		if e != nil {
			writeServiceError(w, e)
			return
		}
		writeJSON(w, 200, p)
	})
}
func registerGlobalRoutes(mux *http.ServeMux, opts MuxOpts) {
	mux.HandleFunc("POST /global-env/location/default", func(w http.ResponseWriter, r *http.Request) {
		setNoStore(w)
		state, err := opts.SharedCredentials.Retry(opts.Lifecycle)
		if err != nil {
			writeServiceError(w, err)
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]any{"sharedCredentials": state})
	})
	mux.HandleFunc("GET /global-env/secrets", func(w http.ResponseWriter, r *http.Request) {
		setNoStore(w)
		l, e := remote.ListGlobal(r.Context(), r.URL.Query().Get("env"), r.URL.Query().Get("path"))
		if e != nil {
			writeServiceError(w, e)
			return
		}
		writeJSON(w, 200, l)
	})
	for _, method := range []string{"GET", "POST", "PUT", "DELETE"} {
		mux.HandleFunc(method+" /global-env/secrets/{key}", func(w http.ResponseWriter, r *http.Request) {
			setNoStore(w)
			action := map[string]string{"GET": "get", "POST": "create", "PUT": "update", "DELETE": "unset"}[r.Method]
			var b struct {
				Value string `json:"value"`
			}
			if r.Method == "POST" || r.Method == "PUT" {
				if e := decodeJSON(r, &b); e != nil {
					writeBadPayload(w, e.Error())
					return
				}
			}
			result, e := remote.GlobalSecret(r.Context(), action, r.URL.Query().Get("env"), r.URL.Query().Get("path"), r.PathValue("key"), b.Value)
			if e != nil {
				writeServiceError(w, e)
				return
			}
			writeJSON(w, 200, result)
		})
	}
	mux.HandleFunc("POST /global-env/folders", func(w http.ResponseWriter, r *http.Request) {
		setNoStore(w)
		var b struct {
			Name string `json:"name"`
		}
		if e := decodeJSON(r, &b); e != nil {
			writeBadPayload(w, e.Error())
			return
		}
		if e := remote.CreateGlobalFolder(r.Context(), r.URL.Query().Get("env"), r.URL.Query().Get("path"), b.Name); e != nil {
			writeServiceError(w, e)
			return
		}
		writeJSON(w, 201, map[string]string{"name": b.Name})
	})
}
