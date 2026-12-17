// Package infisicalsession owns One's single browser-authenticated user session.
// Tokens live in a private local database, never in command output or manifests.
package infisicalsession

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofrs/flock"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/userdirs"
)

const DefaultSiteURL = "https://app.infisical.com"

type Info struct {
	LoggedIn       bool      `json:"loggedIn"`
	SiteURL        string    `json:"siteUrl,omitempty"`
	Email          string    `json:"email,omitempty"`
	UserID         string    `json:"userId,omitempty"`
	OrganizationID string    `json:"organizationId,omitempty"`
	ExpiresAt      time.Time `json:"expiresAt,omitempty"`
	Expired        bool      `json:"expired"`
}
type Session struct {
	Info
	Token string `json:"token"`
}

func Missing() error {
	return cliErrors.New(cliErrors.INFISICAL_AUTH_MISSING, i18n.T("auth.login_required"))
}
func Load() (*Session, error) {
	raw, err := readSessionSecret()
	if errors.Is(err, os.ErrNotExist) {
		return nil, Missing()
	}
	if err != nil {
		return nil, i18n.Errorf("auth.store_read_failed", err)
	}
	var s Session
	if json.Unmarshal(raw, &s) != nil || s.Token == "" {
		return nil, Missing()
	}
	s.Expired = s.ExpiresAt.IsZero() || !time.Now().Before(s.ExpiresAt)
	s.LoggedIn = !s.Expired
	return &s, nil
}
func Require() (*Session, error) {
	s, err := Load()
	if err != nil {
		return nil, err
	}
	if s.Expired {
		return nil, cliErrors.New(cliErrors.INFISICAL_AUTH_FAILED, i18n.T("auth.session_expired"))
	}
	return s, nil
}
func Status() (Info, error) {
	s, err := Load()
	var coded interface{ ErrorCode() string }
	if errors.As(err, &coded) && coded.ErrorCode() == string(cliErrors.INFISICAL_AUTH_MISSING) {
		return Info{}, nil
	}
	if err != nil {
		return Info{}, err
	}
	return s.Info, nil
}
func save(s *Session) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err = writeSessionSecret(raw); err != nil {
		return i18n.Errorf("auth.store_write_failed", err)
	}
	return nil
}
func sessionLock(fn func() error) error {
	p, e := ConfigPath("session.lock")
	if e != nil {
		return e
	}
	if e = os.MkdirAll(filepath.Dir(p), 0700); e != nil {
		return e
	}
	lock := flock.New(p)
	if e = lock.Lock(); e != nil {
		return e
	}
	defer lock.Unlock()
	return fn()
}

// WithUnchanged serializes a local commit with login and logout. Remote work
// must finish before calling it; fn must not acquire the session lock again.
func WithUnchanged(expected *Session, fn func() error) error {
	return sessionLock(func() error {
		current, err := Require()
		if err != nil {
			return err
		}
		if expected == nil || current.SiteURL != expected.SiteURL || current.UserID != expected.UserID ||
			current.OrganizationID != expected.OrganizationID || current.Token != expected.Token {
			return cliErrors.New(cliErrors.INFISICAL_AUTH_FAILED, i18n.T("auth.session_changed"))
		}
		return fn()
	})
}

func Logout() error {
	err := sessionLock(func() error {
		ctx := context.Background()
		db, err := localdb.Open(ctx)
		if err != nil {
			return err
		}
		defer db.Close()
		return localdb.Transaction(ctx, db, func(tx *sql.Tx) error {
			if err := localdb.PutState(ctx, tx, "login-generation", []byte(time.Now().UTC().Format(time.RFC3339Nano))); err != nil {
				return err
			}
			return localdb.PutState(ctx, tx, "account-session", nil)
		})
	})
	if err != nil {
		return i18n.Errorf("auth.store_delete_failed", err)
	}
	return nil
}

func ConfigPath(name string) (string, error) {
	p, e := userdirs.Config()
	return filepath.Join(p, name), e
}

func NormalizeSite(raw string) (string, error) {
	if raw == "" {
		raw = DefaultSiteURL
	}
	u, e := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if e != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return "", cliErrors.New(cliErrors.INVALID_INPUT, i18n.T("auth.site_root_required"))
	}
	local := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", cliErrors.New(cliErrors.INVALID_INPUT, i18n.T("auth.https_required"))
	}
	u.Path = ""
	return u.String(), nil
}

type requestFailure struct {
	cause error
	key   string
	args  []any
}

func (e *requestFailure) Error() string { return i18n.Tf(e.key, e.args...) }
func (e *requestFailure) Unwrap() error { return e.cause }

// Request never follows redirects with bearer credentials, and never exposes
// upstream response bodies in errors: those can contain secret values.
func Request(ctx context.Context, s *Session, method, path string, body io.Reader, out any) error {
	req, e := http.NewRequestWithContext(ctx, method, s.SiteURL+path, body)
	if e != nil {
		return e
	}
	req.Header.Set("Authorization", "Bearer "+s.Token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return networkFailure(req, e)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode == 401 {
		return &requestFailure{cause: cliErrors.New(cliErrors.INFISICAL_AUTH_FAILED, i18n.T("infisical.relogin")), key: "infisical.relogin"}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &requestFailure{cause: cliErrors.New(cliErrors.INFISICAL_API_ERROR, i18n.Tf("auth.api_failed", resp.StatusCode)), key: "auth.api_failed", args: []any{resp.StatusCode}}
	}
	if out == nil {
		return nil
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out) != nil {
		return &requestFailure{cause: cliErrors.New(cliErrors.INFISICAL_API_ERROR, i18n.T("auth.response_invalid")), key: "auth.response_invalid"}
	}
	return nil
}

func networkFailure(req *http.Request, err error) error {
	// net/http wraps transport failures in url.Error. Its URL may contain query
	// credentials, so render only the transport reason and a sanitized endpoint.
	detail := err
	for {
		var requestErr *url.Error
		if !errors.As(detail, &requestErr) {
			break
		}
		detail = requestErr.Err
	}
	endpoint := *req.URL
	endpoint.User, endpoint.RawQuery, endpoint.Fragment, endpoint.RawFragment = nil, "", "", ""
	endpoint.ForceQuery = false
	args := []any{req.Method, endpoint.String(), detail.Error()}
	return &requestFailure{
		cause: cliErrors.New(cliErrors.INFISICAL_NETWORK_ERROR, i18n.Tf("auth.network_failed", args...)).WithCause(err),
		key:   "auth.network_failed",
		args:  args,
	}
}

func verifiedSession(ctx context.Context, site, token, email string) (*Session, error) {
	s := &Session{Info: Info{SiteURL: site, Email: email, LoggedIn: true}, Token: token}
	if token == "" {
		return nil, Missing()
	}
	if e := Request(ctx, s, http.MethodPost, "/api/v1/auth/checkAuth", nil, nil); e != nil {
		return nil, e
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, cliErrors.New(cliErrors.INFISICAL_AUTH_FAILED, i18n.T("auth.token_format_invalid"))
	}
	raw, e := base64.RawURLEncoding.DecodeString(parts[1])
	if e != nil {
		return nil, cliErrors.New(cliErrors.INFISICAL_AUTH_FAILED, i18n.T("auth.token_format_invalid"))
	}
	var claims struct {
		UserID            string `json:"userId"`
		OrganizationID    string `json:"organizationId"`
		SubOrganizationID string `json:"subOrganizationId"`
		Exp               int64  `json:"exp"`
	}
	if json.Unmarshal(raw, &claims) != nil || claims.UserID == "" || claims.Exp <= time.Now().Unix() {
		return nil, cliErrors.New(cliErrors.INFISICAL_AUTH_FAILED, i18n.T("auth.token_expired"))
	}
	s.UserID = claims.UserID
	s.OrganizationID = claims.OrganizationID
	if claims.SubOrganizationID != "" {
		s.OrganizationID = claims.SubOrganizationID
	}
	s.ExpiresAt = time.Unix(claims.Exp, 0).UTC()
	return s, nil
}
