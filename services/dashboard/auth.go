package dashboard

import (
	"crypto/subtle"
	"net/http"
	"sync"

	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

type browserSession struct {
	origin, cookieName, token, proof string
	mu                               sync.Mutex
	ticket                           string
}

func (s *browserSession) hasCookie(r *http.Request) bool {
	cookie, err := r.Cookie(s.cookieName)
	return err == nil && subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(s.token)) == 1
}
func (s *browserSession) exchange(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != s.origin {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	var body struct {
		Ticket string `json:"ticket"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	if err := decodeJSON(r, &body); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ticket == "" || subtle.ConstantTimeCompare([]byte(body.Ticket), []byte(s.ticket)) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	s.ticket = ""
	http.SetCookie(w, &http.Cookie{Name: s.cookieName, Value: s.token, Path: "/api/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
	writeJSON(w, http.StatusOK, map[string]string{"proof": s.proof})
}
func (s *browserSession) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		origin := r.Header.Get("Origin")
		if (origin != "" && origin != s.origin) || (r.Method != http.MethodGet && r.Method != http.MethodHead && origin != s.origin) {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if !s.hasCookie(r) || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-One-Dashboard")), []byte(s.proof)) != 1 {
			writeError(w, http.StatusUnauthorized, cliErrors.SERVE_BIND_FORBIDDEN, i18n.T("serve.session_required"), nil)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
		next.ServeHTTP(w, r)
	})
}
