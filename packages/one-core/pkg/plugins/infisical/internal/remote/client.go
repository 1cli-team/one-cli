package infisical

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	session "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical/session"
)

const remoteRequestTimeout = 30 * time.Second

// sharedHTTPTransport reuses TCP/TLS connections across Infisical requests
// without leaking a fresh http.Transport pool per operation.
var sharedHTTPTransport = http.DefaultTransport.(*http.Transport).Clone()

// Secret mirrors the subset of Infisical's v3 secret JSON payload used by One.
type Secret struct {
	SecretKey     string `json:"secretKey"`
	SecretValue   string `json:"secretValue"`
	SecretComment string `json:"secretComment"`
	SecretPath    string `json:"secretPath,omitempty"`
}

// Folder mirrors the subset of Infisical's v1 folder JSON payload used by One.
type Folder struct {
	Name string `json:"name"`
}

type apiError struct {
	StatusCode   int
	ErrorMessage string
}

func (e *apiError) Error() string {
	if e.ErrorMessage != "" {
		return fmt.Sprintf("infisical API error (%d): %s", e.StatusCode, e.ErrorMessage)
	}
	return fmt.Sprintf("infisical API error (%d)", e.StatusCode)
}

func appendAPIEndpoint(siteURL string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(siteURL), "/")
	if strings.HasSuffix(trimmed, "/api") {
		return trimmed
	}
	return trimmed + "/api"
}

// Client wraps the Infisical REST endpoints with context cancellation,
// bounded timeouts, no-redirect protection, and connection pooling.
type Client struct {
	ctx         context.Context
	http        *http.Client
	baseURL     string
	cfg         *WorkspaceConfig
	accessToken string
}

func NewClient(ctx context.Context, cfg *WorkspaceConfig, creds *Credentials) (*Client, error) {
	if creds == nil || creds.AccessToken == "" {
		return nil, session.Missing()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	httpClient := &http.Client{
		Transport: sharedHTTPTransport,
		Timeout:   remoteRequestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &Client{
		ctx:         ctx,
		http:        httpClient,
		baseURL:     appendAPIEndpoint(cfg.SiteURLOrDefault()),
		cfg:         cfg,
		accessToken: creds.AccessToken,
	}, nil
}

const userAgent = "one-cli/infisical"

func (c *Client) doJSON(method, endpoint string, query url.Values, payload, out any) error {
	target := c.baseURL + endpoint
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(c.ctx, method, target, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.accessToken)
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return &apiError{StatusCode: resp.StatusCode, ErrorMessage: strings.TrimSpace(string(errBody))}
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(out)
}

// ListSecrets reads every key at the given path/environment.
func (c *Client) ListSecrets(env, secretPath string) ([]Secret, error) {
	return c.listSecrets(env, secretPath, true, false)
}

func (c *Client) listSecrets(env, secretPath string, expandReferences, recursive bool) ([]Secret, error) {
	if secretPath == "" {
		secretPath = "/"
	}
	query := url.Values{
		"workspaceId":            {c.cfg.ProjectID},
		"environment":            {env},
		"secretPath":             {secretPath},
		"expandSecretReferences": {strconv.FormatBool(expandReferences)},
		"include_imports":        {"false"},
		"recursive":              {strconv.FormatBool(recursive)},
	}
	var res struct {
		Secrets []Secret `json:"secrets"`
	}
	if err := c.doJSON(http.MethodGet, "/v3/secrets/raw", query, nil, &res); err != nil {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		return nil, mapAPIError(err)
	}
	slices.SortFunc(res.Secrets, func(a, b Secret) int {
		return cmp.Compare(a.SecretKey, b.SecretKey)
	})
	return res.Secrets, nil
}

func (c *Client) retrieveSecretRaw(env, secretPath, key string, expandReferences bool) (*Secret, error) {
	if secretPath == "" {
		secretPath = "/"
	}
	query := url.Values{
		"workspaceId":            {c.cfg.ProjectID},
		"environment":            {env},
		"secretPath":             {secretPath},
		"expandSecretReferences": {strconv.FormatBool(expandReferences)},
		"include_imports":        {"false"},
		"type":                   {"shared"},
	}
	var res struct {
		Secret Secret `json:"secret"`
	}
	if err := c.doJSON(http.MethodGet, "/v3/secrets/raw/"+url.PathEscape(key), query, nil, &res); err != nil {
		return nil, err
	}
	out := res.Secret
	return &out, nil
}

// RetrieveSecret reads a single key. Returns ENV_KEY_NOT_FOUND when
// the key does not exist (mapped from 404).
func (c *Client) RetrieveSecret(env, secretPath, key string) (*Secret, error) {
	secret, err := c.retrieveSecretRaw(env, secretPath, key, true)
	if err != nil {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		if folder, folderEnv := parseFolderNotFound(err); folder != "" {
			return nil, cliErrors.New(cliErrors.INFISICAL_FOLDER_NOT_FOUND, i18n.Tf("infisical.folder_missing", folderEnv, folder)).
				WithContext(map[string]any{"folder": folder, "environment": folderEnv})
		}
		if isNotFound(err) {
			return nil, cliErrors.New(cliErrors.ENV_KEY_NOT_FOUND,
				i18n.Tf("env.key_missing", key))
		}
		return nil, mapAPIError(err)
	}
	return secret, nil
}

func (c *Client) listFolders(env, folderPath string) ([]Folder, error) {
	query := url.Values{
		"workspaceId": {c.cfg.ProjectID},
		"environment": {env},
	}
	if folderPath != "" {
		query.Set("path", folderPath)
	}
	var res struct {
		Folders []Folder `json:"folders"`
	}
	if err := c.doJSON(http.MethodGet, "/v1/folders", query, nil, &res); err != nil {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		return nil, mapAPIError(err)
	}
	return res.Folders, nil
}

func (c *Client) createFolder(env, folderPath, name string) error {
	body := struct {
		ProjectID   string `json:"workspaceId"`
		Environment string `json:"environment"`
		Name        string `json:"name"`
		Path        string `json:"path,omitempty"`
	}{
		ProjectID:   c.cfg.ProjectID,
		Environment: env,
		Name:        name,
		Path:        folderPath,
	}
	if err := c.doJSON(http.MethodPost, "/v1/folders", nil, body, nil); err != nil {
		if c.ctx.Err() != nil {
			return c.ctx.Err()
		}
		return err
	}
	return nil
}

// folderStep is one (name, parent) pair the EnsureFolder walker emits
// per path segment. Extracted as a named type so the segment-splitting
// logic is unit-testable without an HTTP mock.
type folderStep struct {
	Name   string
	Parent string
}

// folderStepsFor returns the ordered (name, parent) pairs needed to
// idempotently materialize secretPath as nested Infisical folders. Root
// produces an empty slice — the root always exists.
func folderStepsFor(secretPath string) []folderStep {
	norm := NormalizePath(secretPath)
	if norm == "/" {
		return nil
	}
	parts := strings.Split(strings.TrimPrefix(norm, "/"), "/")
	out := make([]folderStep, 0, len(parts))
	parent := "/"
	for _, name := range parts {
		if name == "" {
			continue
		}
		out = append(out, folderStep{Name: name, Parent: parent})
		if parent == "/" {
			parent = "/" + name
		} else {
			parent = parent + "/" + name
		}
	}
	return out
}

// EnsureFolder makes sure every path segment in secretPath exists as a
// folder under the project's environment. Infisical's secret-create API
// requires the parent folder to exist; without this helper, the first
// `one env set -p some/new/dir KEY V` against a brand-new path
// surfaces a confusing 404. Segments are created top-down and "already
// exists" responses are swallowed so the helper is idempotent.
func (c *Client) EnsureFolder(env, secretPath string) error {
	for _, step := range folderStepsFor(secretPath) {
		err := c.createFolder(env, step.Parent, step.Name)
		if err != nil {
			if c.ctx.Err() != nil {
				return c.ctx.Err()
			}
			if !isAlreadyExistsError(err) {
				return mapAPIError(err)
			}
		}
	}
	return nil
}

// CreateSecret inserts a new key. Caller should already know the key
// doesn't exist; if it does, Infisical returns 409 and we surface that
// as INFISICAL_API_ERROR (callers can then retry with Update).
func (c *Client) CreateSecret(env, secretPath, key, value string) (*Secret, error) {
	body := struct {
		ProjectID   string `json:"workspaceId"`
		Environment string `json:"environment"`
		SecretPath  string `json:"secretPath,omitempty"`
		SecretValue string `json:"secretValue"`
	}{
		ProjectID:   c.cfg.ProjectID,
		Environment: env,
		SecretPath:  secretPath,
		SecretValue: value,
	}
	var res struct {
		Secret Secret `json:"secret"`
	}
	if err := c.doJSON(http.MethodPost, "/v3/secrets/raw/"+url.PathEscape(key), nil, body, &res); err != nil {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		return nil, mapAPIError(err)
	}
	out := res.Secret
	return &out, nil
}

// UpdateSecret writes a new value to an existing key.
func (c *Client) UpdateSecret(env, secretPath, key, value string) (*Secret, error) {
	body := struct {
		ProjectID   string `json:"workspaceId"`
		Environment string `json:"environment"`
		SecretPath  string `json:"secretPath,omitempty"`
		SecretValue string `json:"secretValue"`
	}{
		ProjectID:   c.cfg.ProjectID,
		Environment: env,
		SecretPath:  secretPath,
		SecretValue: value,
	}
	var res struct {
		Secret Secret `json:"secret"`
	}
	if err := c.doJSON(http.MethodPatch, "/v3/secrets/raw/"+url.PathEscape(key), nil, body, &res); err != nil {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		return nil, mapAPIError(err)
	}
	out := res.Secret
	return &out, nil
}

// DeleteSecret removes one key from an exact Infisical folder. A missing key
// is mapped to ENV_KEY_NOT_FOUND so Dashboard and CLI transports can present
// the same stable error contract as Get.
func (c *Client) DeleteSecret(env, secretPath, key string) (*Secret, error) {
	body := struct {
		ProjectID   string `json:"workspaceId"`
		Environment string `json:"environment"`
		SecretPath  string `json:"secretPath,omitempty"`
	}{
		ProjectID:   c.cfg.ProjectID,
		Environment: env,
		SecretPath:  secretPath,
	}
	var res struct {
		Secret Secret `json:"secret"`
	}
	if err := c.doJSON(http.MethodDelete, "/v3/secrets/raw/"+url.PathEscape(key), nil, body, &res); err != nil {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		if folder, folderEnv := parseFolderNotFound(err); folder != "" {
			return nil, cliErrors.New(cliErrors.INFISICAL_FOLDER_NOT_FOUND, i18n.Tf("infisical.folder_missing", folderEnv, folder)).
				WithContext(map[string]any{"folder": folder, "environment": folderEnv})
		}
		if isNotFound(err) {
			return nil, cliErrors.New(cliErrors.ENV_KEY_NOT_FOUND, i18n.Tf("env.key_missing", key))
		}
		return nil, mapAPIError(err)
	}
	out := res.Secret
	return &out, nil
}

// ----- error helpers below -----

func mapAPIError(err error) error {
	if err == nil {
		return nil
	}
	if isNetworkError(err) {
		return cliErrors.New(cliErrors.INFISICAL_NETWORK_ERROR, i18n.T("infisical.network"))
	}
	var response *apiError
	if errors.As(err, &response) && response.StatusCode == http.StatusUnauthorized {
		return cliErrors.New(cliErrors.INFISICAL_AUTH_FAILED, i18n.T("infisical.relogin"))
	}
	if folder, env := parseFolderNotFound(err); folder != "" {
		return cliErrors.New(cliErrors.INFISICAL_FOLDER_NOT_FOUND, i18n.Tf("infisical.folder_missing", env, folder)).
			WithContext(map[string]any{"folder": folder, "environment": env})
	}
	return cliErrors.New(cliErrors.INFISICAL_API_ERROR, i18n.T("infisical.request_failed"))
}

// folderNotFoundRE matches Infisical's folder-404 message shape:
//
//	Folder with path '/apps' in environment 'prod' was not found.
//
// Captures (path, environment).
var folderNotFoundRE = regexp.MustCompile(`Folder with path '([^']+)' in environment '([^']+)'`)

func parseFolderNotFound(err error) (folder, env string) {
	if err == nil {
		return "", ""
	}
	m := folderNotFoundRE.FindStringSubmatch(err.Error())
	if len(m) != 3 {
		return "", ""
	}
	return m[1], m[2]
}

func isNetworkError(err error) bool {
	if err == nil {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "connection reset by peer") ||
		strings.Contains(msg, "i/o timeout") ||
		strings.Contains(msg, "dial tcp") ||
		strings.Contains(msg, "unexpected eof")
}

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	var response *apiError
	if errors.As(err, &response) {
		return response.StatusCode == http.StatusNotFound
	}
	return strings.Contains(strings.ToLower(err.Error()), "not found")
}

// isAlreadyExistsError reports whether an Infisical API error indicates the
// resource we tried to create is already present. Infisical signals this with
// an HTTP 400 + a message containing "already exists" / "duplicate" or HTTP 409.
// EnsureFolder swallows these so the helper stays idempotent across re-invocations.
func isAlreadyExistsError(err error) bool {
	if err == nil {
		return false
	}
	var response *apiError
	if errors.As(err, &response) {
		if response.StatusCode == http.StatusConflict {
			return true
		}
		if response.StatusCode != http.StatusBadRequest {
			return false
		}
		msg := strings.ToLower(response.ErrorMessage)
		return strings.Contains(msg, "already exist") ||
			strings.Contains(msg, "duplicate") ||
			strings.Contains(msg, "conflict")
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "already exist") ||
		strings.Contains(msg, "duplicate") ||
		strings.Contains(msg, "conflict")
}
