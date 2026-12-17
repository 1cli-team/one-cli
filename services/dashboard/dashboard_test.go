package dashboard

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

func newTestHandler(t *testing.T, opts MuxOpts) (http.Handler, *browserSession, string) {
	t.Helper()
	t.Setenv("ONE_HOME", t.TempDir())
	t.Cleanup(func() { _ = i18n.Init("en-US") })
	host := "127.0.0.1:41234"
	origin := "http://" + host
	sess := &browserSession{
		origin:     origin,
		cookieName: "one_dashboard_41234",
		ticket:     "test-ticket-1",
		token:      "test-token-1",
		proof:      "test-proof-1",
	}
	opts.ExpectedHosts = map[string]struct{}{host: {}}
	opts.session = sess
	h, stop, err := buildMux(opts)
	if err != nil {
		t.Fatalf("buildMux failed: %v", err)
	}
	t.Cleanup(stop)
	return h, sess, host
}

func exchangeSession(t *testing.T, h http.Handler, host, origin, ticket string) (*http.Cookie, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, origin+"/api/browser-session", strings.NewReader(`{"ticket":"`+ticket+`"}`))
	req.Host = host
	req.Header.Set("Origin", origin)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("exchange status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	var body struct {
		Proof string `json:"proof"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Proof == "" {
		t.Fatalf("exchange body = %s, err = %v", rec.Body.String(), err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected session cookies: %+v", cookies)
	}
	return cookies[0], body.Proof
}

func TestHostCheckAndSessionExchangeSecurity(t *testing.T) {
	h, sess, host := newTestHandler(t, MuxOpts{})

	// Wrong Host rejected with 421 and security headers.
	badHost := httptest.NewRequest(http.MethodGet, "http://evil.example/api/preferences", nil)
	badHost.Host = "evil.example"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, badHost)
	if rec.Code != http.StatusMisdirectedRequest {
		t.Fatalf("bad host status = %d, want 421", rec.Code)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("missing security headers on 421: %v", rec.Header())
	}

	// Wrong Origin rejected with 403.
	badOrigin := httptest.NewRequest(http.MethodPost, sess.origin+"/api/browser-session", strings.NewReader(`{"ticket":"test-ticket-1"}`))
	badOrigin.Host = host
	badOrigin.Header.Set("Origin", "http://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, badOrigin)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("bad origin status = %d, want 403", rec.Code)
	}

	// Valid ticket succeeds once, second attempt fails with 401.
	cookie, proof := exchangeSession(t, h, host, sess.origin, "test-ticket-1")

	replay := httptest.NewRequest(http.MethodPost, sess.origin+"/api/browser-session", strings.NewReader(`{"ticket":"test-ticket-1"}`))
	replay.Host = host
	replay.Header.Set("Origin", sess.origin)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, replay)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("ticket replay status = %d, want 401", rec.Code)
	}

	// Missing proof header rejected with 401.
	unauth := httptest.NewRequest(http.MethodGet, sess.origin+"/api/preferences", nil)
	unauth.Host = host
	unauth.AddCookie(cookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, unauth)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing proof status = %d, want 401", rec.Code)
	}

	// Cookie tossing: bogus same-name cookie precedes real cookie -> still authenticates.
	tossed := httptest.NewRequest(http.MethodGet, sess.origin+"/api/preferences", nil)
	tossed.Host = host
	tossed.AddCookie(&http.Cookie{Name: cookie.Name, Value: "bogus-from-sibling-port"})
	tossed.AddCookie(cookie)
	tossed.Header.Set("X-One-Dashboard", proof)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, tossed)
	if rec.Code != http.StatusOK {
		t.Fatalf("cookie tossing status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("missing API security headers: %v", rec.Header())
	}
}

func TestNilRegistryFailsClosedWithoutPanic(t *testing.T) {
	h, sess, host := newTestHandler(t, MuxOpts{})
	cookie, proof := exchangeSession(t, h, host, sess.origin, "test-ticket-1")

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/workspaces", `{"path":"/tmp"}`},
		{http.MethodPut, "/api/workspaces/missing/location", `{"path":"/tmp"}`},
		{http.MethodPost, "/api/workspaces/missing/initialize", `{"name":"demo"}`},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, sess.origin+tc.path, strings.NewReader(tc.body))
		req.Host = host
		req.Header.Set("Origin", sess.origin)
		req.Header.Set("X-One-Dashboard", proof)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s with nil registry: status = %d, want 404 (body=%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}

func TestDirectoriesRejectsUNCAndRelativePathsAndListsLocalDir(t *testing.T) {
	h, sess, host := newTestHandler(t, MuxOpts{})
	cookie, proof := exchangeSession(t, h, host, sess.origin, "test-ticket-1")

	for _, bad := range []string{"relative/path", `\\attacker\share`, "//attacker/share"} {
		req := httptest.NewRequest(http.MethodGet, sess.origin+"/api/directories?path="+bad, nil)
		req.Host = host
		req.Header.Set("X-One-Dashboard", proof)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("GET /api/directories?path=%q: status = %d, want 400", bad, rec.Code)
		}
	}

	root := t.TempDir()
	child := filepath.Join(root, "alpha")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, sess.origin+"/api/directories?path="+root, nil)
	req.Host = host
	req.Header.Set("X-One-Dashboard", proof)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/directories status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "alpha") {
		t.Fatalf("expected child directory in response: %s", rec.Body.String())
	}
}

func TestOversizedBodyReturns413AndConcurrentPreferencesStayConsistent(t *testing.T) {
	h, sess, host := newTestHandler(t, MuxOpts{})
	cookie, proof := exchangeSession(t, h, host, sess.origin, "test-ticket-1")

	huge := `{"theme":"` + strings.Repeat("a", 3<<20) + `"}`
	req := httptest.NewRequest(http.MethodPut, sess.origin+"/api/preferences", bytes.NewBufferString(huge))
	req.Host = host
	req.Header.Set("Origin", sess.origin)
	req.Header.Set("X-One-Dashboard", proof)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body status = %d, want 413 (body=%s)", rec.Code, rec.Body.String())
	}

	var wg sync.WaitGroup
	for _, locale := range []string{"zh-CN", "en-US", "zh-CN", "en-US"} {
		wg.Add(1)
		go func(loc string) {
			defer wg.Done()
			r := httptest.NewRequest(http.MethodPut, sess.origin+"/api/preferences", strings.NewReader(`{"locale":"`+loc+`"}`))
			r.Host = host
			r.Header.Set("Origin", sess.origin)
			r.Header.Set("X-One-Dashboard", proof)
			r.AddCookie(cookie)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusOK {
				t.Errorf("PUT /api/preferences(%s) status = %d", loc, w.Code)
			}
		}(locale)
	}
	wg.Wait()
}

func TestStaticFilesSetNoCacheAndAllowHeader(t *testing.T) {
	h, sess, host := newTestHandler(t, MuxOpts{})

	req := httptest.NewRequest(http.MethodGet, sess.origin+"/workspaces", nil)
	req.Host = host
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("SPA index status=%d cache-control=%q", rec.Code, rec.Header().Get("Cache-Control"))
	}

	post := httptest.NewRequest(http.MethodPost, sess.origin+"/workspaces", nil)
	post.Host = host
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, post)
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("POST static status=%d allow=%q", rec.Code, rec.Header().Get("Allow"))
	}
}
