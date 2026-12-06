package infisical

import (
	"context"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
	infisical "github.com/infisical/go-sdk"
	foldersapi "github.com/infisical/go-sdk/packages/api/folders"
	secretsapi "github.com/infisical/go-sdk/packages/api/secrets"
	"github.com/infisical/go-sdk/packages/models"
	"github.com/infisical/go-sdk/packages/util"

	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	session "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical/session"
)

const remoteRequestTimeout = 30 * time.Second

// sharedHTTPTransport reuses TCP/TLS connections across Infisical requests
// without leaking a fresh http.Transport pool per operation.
var sharedHTTPTransport = http.DefaultTransport.(*http.Transport).Clone()

func newRestyClient(ctx context.Context, siteURL, token string) *resty.Client {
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
	return resty.NewWithClient(httpClient).
		SetBaseURL(util.AppendAPIEndpoint(siteURL)).
		SetHeader("User-Agent", "one-cli/"+clientVersion).
		SetAuthToken(token).
		SetRedirectPolicy(resty.NoRedirectPolicy()).
		OnBeforeRequest(func(_ *resty.Client, request *resty.Request) error {
			request.SetContext(ctx)
			return ctx.Err()
		})
}

// Client wraps the Infisical REST endpoints with context cancellation,
// bounded timeouts, no-redirect protection, and connection pooling.
type Client struct {
	ctx         context.Context
	http        *resty.Client
	cfg         *WorkspaceConfig
	credentials *Credentials
	accessToken string
}

func NewClient(ctx context.Context, cfg *WorkspaceConfig, creds *Credentials) (*Client, error) {
	if creds == nil || creds.AccessToken == "" {
		return nil, session.Missing()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return &Client{
		ctx:         ctx,
		http:        newRestyClient(ctx, cfg.SiteURLOrDefault(), creds.AccessToken),
		cfg:         cfg,
		credentials: creds,
		accessToken: creds.AccessToken,
	}, nil
}

// clientVersion is overridden at link-time via -ldflags. We don't bother
// reading the binary version because the cobra layer is the only place
// that has it, and the secrets layer doesn't need it for any decision.
var clientVersion = "0.0.0-dev"

// ListSecrets reads every key at the given path/environment, optionally
// recursively when the caller requests a folder subtree.
func (c *Client) ListSecrets(env, secretPath string, recursive bool) ([]models.Secret, error) {
	return c.listSecrets(env, secretPath, recursive, true)
}

func (c *Client) listSecrets(env, secretPath string, recursive, expandReferences bool) ([]models.Secret, error) {
	res, err := secretsapi.CallListSecretsV3(nil, c.http, secretsapi.ListSecretsV3RawRequest{
		ProjectID:              c.cfg.ProjectID,
		Environment:            env,
		SecretPath:             secretPath,
		ExpandSecretReferences: expandReferences,
		Recursive:              recursive,
	})
	if err != nil {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		return nil, mapAPIError(err)
	}
	secrets := res.Secrets
	if recursive {
		util.EnsureUniqueSecretsByKey(&secrets, false)
	}
	return util.SortSecretsByKeys(secrets), nil
}

// RetrieveSecret reads a single key. Returns ENV_KEY_NOT_FOUND when
// the key does not exist (mapped from the SDK's 404).
func (c *Client) RetrieveSecret(env, secretPath, key string) (*models.Secret, error) {
	res, err := secretsapi.CallRetrieveSecretV3(nil, c.http, secretsapi.RetrieveSecretV3RawRequest{
		ProjectID:              c.cfg.ProjectID,
		Environment:            env,
		SecretPath:             secretPath,
		SecretKey:              key,
		ExpandSecretReferences: true,
	})
	if err != nil {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		if folder, folderEnv := parseFolderNotFound(err); folder != "" {
			return nil, cliErrors.New(cliErrors.INFISICAL_FOLDER_NOT_FOUND, i18n.Tf("infisical.folder_missing", folderEnv, folder))
		}
		if isNotFound(err) {
			return nil, cliErrors.New(cliErrors.ENV_KEY_NOT_FOUND,
				i18n.Tf("env.key_missing", key))
		}
		return nil, mapAPIError(err)
	}
	out := res.Secret
	return &out, nil
}

func (c *Client) listFolders(env, folderPath string) ([]models.Folder, error) {
	res, err := foldersapi.CallListFoldersV1(c.http, foldersapi.ListFoldersV1Request{
		ProjectID:   c.cfg.ProjectID,
		Environment: env,
		Path:        folderPath,
	})
	if err != nil {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		return nil, mapAPIError(err)
	}
	return res.Folders, nil
}

func (c *Client) createFolder(env, folderPath, name string) error {
	_, err := foldersapi.CallCreateFolderV1(c.http, foldersapi.CreateFolderV1Request{
		ProjectID:   c.cfg.ProjectID,
		Environment: env,
		Path:        folderPath,
		Name:        name,
	})
	if err != nil {
		if c.ctx.Err() != nil {
			return c.ctx.Err()
		}
		return err
	}
	return nil
}

// folderStep is one (name, parent) pair the EnsureFolder walker emits
// per path segment. Extracted as a named type so the segment-splitting
// logic is unit-testable without an SDK mock.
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
func (c *Client) CreateSecret(env, secretPath, key, value string) (*models.Secret, error) {
	res, err := secretsapi.CallCreateSecretV3(c.http, secretsapi.CreateSecretV3RawRequest{
		ProjectID:   c.cfg.ProjectID,
		Environment: env,
		SecretPath:  secretPath,
		SecretKey:   key,
		SecretValue: value,
	})
	if err != nil {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		return nil, mapAPIError(err)
	}
	out := res.Secret
	return &out, nil
}

// UpdateSecret writes a new value to an existing key.
func (c *Client) UpdateSecret(env, secretPath, key, value string) (*models.Secret, error) {
	res, err := secretsapi.CallUpdateSecretV3(c.http, secretsapi.UpdateSecretV3RawRequest{
		ProjectID:      c.cfg.ProjectID,
		Environment:    env,
		SecretPath:     secretPath,
		SecretKey:      key,
		NewSecretValue: value,
	})
	if err != nil {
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
func (c *Client) DeleteSecret(env, secretPath, key string) (*models.Secret, error) {
	res, err := secretsapi.CallDeleteSecretV3(c.http, secretsapi.DeleteSecretV3RawRequest{
		ProjectID:   c.cfg.ProjectID,
		Environment: env,
		SecretPath:  secretPath,
		SecretKey:   key,
	})
	if err != nil {
		if c.ctx.Err() != nil {
			return nil, c.ctx.Err()
		}
		if folder, folderEnv := parseFolderNotFound(err); folder != "" {
			return nil, cliErrors.New(cliErrors.INFISICAL_FOLDER_NOT_FOUND, i18n.Tf("infisical.folder_missing", folderEnv, folder))
		}
		if isNotFound(err) {
			return nil, cliErrors.New(cliErrors.ENV_KEY_NOT_FOUND, i18n.Tf("env.key_missing", key))
		}
		return nil, mapAPIError(err)
	}
	out := res.Secret
	return &out, nil
}

// VerifyProjectExists is what `env init` calls after a successful
// auth to confirm the projectId is reachable. We use a List on env=dev,
// path="/" — which always exists if the project does — and translate
// 404 into a typed error.
func (c *Client) VerifyProjectExists(env string) error {
	_, err := secretsapi.CallListSecretsV3(nil, c.http, secretsapi.ListSecretsV3RawRequest{
		ProjectID:   c.cfg.ProjectID,
		Environment: env,
		SecretPath:  "/",
	})
	if err == nil {
		return nil
	}
	if c.ctx.Err() != nil {
		return c.ctx.Err()
	}
	if isNotFound(err) {
		return cliErrors.New(cliErrors.INFISICAL_PROJECT_NOT_FOUND,
			i18n.Tf("infisical.project_missing", c.cfg.ProjectID)).
			WithContext(map[string]any{"project_id": c.cfg.ProjectID, "site_url": c.cfg.SiteURLOrDefault()})
	}
	return mapAPIError(err)
}

// ----- error helpers below -----

func mapAPIError(err error) error {
	if err == nil {
		return nil
	}
	if isNetworkError(err) {
		return cliErrors.New(cliErrors.INFISICAL_NETWORK_ERROR, i18n.T("infisical.network"))
	}
	// The SDK exposes the HTTP status. Error strings also contain URLs and
	// request IDs, whose digits must not determine authentication state.
	var response *infisical.APIError
	if errors.As(err, &response) && response.StatusCode == http.StatusUnauthorized {
		return cliErrors.New(cliErrors.INFISICAL_AUTH_FAILED, i18n.T("infisical.relogin"))
	}
	if folder, env := parseFolderNotFound(err); folder != "" {
		return cliErrors.New(cliErrors.INFISICAL_FOLDER_NOT_FOUND, i18n.Tf("infisical.folder_missing", env, folder))
	}
	return cliErrors.New(cliErrors.INFISICAL_API_ERROR, i18n.T("infisical.request_failed"))
}

// folderNotFoundRE matches Infisical's folder-404 message shape:
//
//	Folder with path '/apps' in environment 'prod' was not found.
//
// Captures (path, environment). The SDK error wraps this verbatim inside
// its multi-line APIError dump, so we just regex-search the whole string.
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
	var response *infisical.APIError
	if errors.As(err, &response) {
		return response.StatusCode == http.StatusNotFound
	}
	return strings.Contains(strings.ToLower(err.Error()), "not found")
}

// isAlreadyExistsError reports whether an Infisical SDK error indicates the
// resource we tried to create is already present. Infisical signals this with
// an HTTP 400 + a message containing "already exists" / "duplicate" or HTTP 409.
// EnsureFolder swallows these so the helper stays idempotent across re-invocations.
func isAlreadyExistsError(err error) bool {
	if err == nil {
		return false
	}
	var response *infisical.APIError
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
