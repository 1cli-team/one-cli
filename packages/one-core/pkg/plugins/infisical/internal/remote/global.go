package infisical

import (
	"context"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"

	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	session "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical/session"
)

type RemoteEnvironment struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
}
type RemoteProject struct {
	ID             string              `json:"id"`
	LegacyID       string              `json:"_id,omitempty"`
	Name           string              `json:"name"`
	Type           string              `json:"type"`
	OrganizationID string              `json:"orgId"`
	Environments   []RemoteEnvironment `json:"environments"`
}

func Projects(ctx context.Context) ([]RemoteProject, error) {
	s, e := session.Require()
	if e != nil {
		return nil, e
	}
	return projectsFor(ctx, s)
}
func projectsFor(ctx context.Context, s *session.Session) ([]RemoteProject, error) {
	var result struct {
		Projects []RemoteProject `json:"workspaces"`
	}
	if e := session.Request(ctx, s, http.MethodGet, "/api/v1/workspace", nil, &result); e != nil {
		return nil, e
	}
	projects := []RemoteProject{}
	for _, p := range result.Projects {
		if p.ID == "" {
			p.ID = p.LegacyID
		}
		p.LegacyID = ""
		if p.Type == "secret-manager" && (s.OrganizationID == "" || p.OrganizationID == s.OrganizationID) {
			projects = append(projects, p)
		}
	}
	sort.Slice(projects, func(i, j int) bool { return projects[i].Name < projects[j].Name })
	return projects, nil
}
func Project(ctx context.Context, id string) (*RemoteProject, error) {
	s, e := session.Require()
	if e != nil {
		return nil, e
	}
	return projectFor(ctx, s, id)
}

// ProjectWithSession keeps metadata reads scoped to the binding's session.
func ProjectWithSession(ctx context.Context, s *session.Session, id string) (*RemoteProject, error) {
	return projectFor(ctx, s, id)
}

func projectFor(ctx context.Context, s *session.Session, id string) (*RemoteProject, error) {
	if strings.TrimSpace(id) == "" {
		return nil, cliErrors.New(cliErrors.INVALID_INPUT, i18n.T("infisical.project_required"))
	}
	var result struct {
		Project RemoteProject `json:"workspace"`
	}
	if e := session.Request(ctx, s, http.MethodGet, "/api/v1/workspace/"+url.PathEscape(id), nil, &result); e != nil {
		return nil, e
	}
	p := result.Project
	if p.ID == "" {
		p.ID = p.LegacyID
	}
	p.LegacyID = ""
	if p.ID != id {
		return nil, i18n.Errorf("infisical.project_response_invalid")
	}
	if s.OrganizationID != "" && p.OrganizationID != s.OrganizationID {
		return nil, cliErrors.New(cliErrors.INFISICAL_CONFLICT, i18n.T("infisical.organization_mismatch"))
	}
	if p.Type != "secret-manager" {
		return nil, cliErrors.New(cliErrors.INVALID_INPUT, i18n.T("infisical.secret_manager_required"))
	}
	return &p, nil
}

func LoadGlobalLocation() (*GlobalLocation, error) {
	var site, user, org string
	if current, err := session.Require(); err == nil {
		site, user, org = current.SiteURL, current.UserID, current.OrganizationID
	}
	return loadBinding(context.Background(), site, user, org)
}
func BindGlobal(ctx context.Context, projectID, env string) (*GlobalLocation, error) {
	return withLocationLock(ctx, func() (*GlobalLocation, error) {
		s, e := session.Require()
		if e != nil {
			return nil, e
		}
		return bindGlobalFor(ctx, s, projectID, env)
	})
}
func bindGlobalFor(ctx context.Context, s *session.Session, projectID, env string) (*GlobalLocation, error) {
	p, e := projectFor(ctx, s, projectID)
	if e != nil {
		return nil, e
	}
	return saveGlobalBinding(ctx, s, p, env)
}

func saveGlobalBinding(ctx context.Context, s *session.Session, p *RemoteProject, env string) (*GlobalLocation, error) {
	if e := validateRemoteEnvironment(p, env); e != nil {
		return nil, e
	}
	location := &GlobalLocation{SiteURL: s.SiteURL, UserID: s.UserID, OrganizationID: p.OrganizationID, ProjectID: p.ID, ProjectName: p.Name, DefaultEnvironment: env}
	if err := session.WithUnchanged(s, func() error { return saveBinding(ctx, *location) }); err != nil {
		return nil, err
	}
	return location, nil
}
func validateRemoteEnvironment(p *RemoteProject, env string) error {
	for _, v := range p.Environments {
		if v.Slug == env {
			return nil
		}
	}
	return sharedBindingError("global.environment_missing", p.Name, env)
}
func ValidateGlobalPath(raw string) (string, error) {
	if raw == "" {
		raw = "/"
	}
	if !strings.HasPrefix(raw, "/") || strings.ContainsAny(raw, "\\\x00\r\n") {
		return "", cliErrors.New(cliErrors.INVALID_INPUT, i18n.T("global.path_absolute"))
	}
	for _, part := range strings.Split(raw, "/") {
		if part == ".." || part == "." {
			return "", cliErrors.New(cliErrors.INVALID_INPUT, i18n.T("global.path_segments"))
		}
	}
	return path.Clean(raw), nil
}
func globalClient(ctx context.Context, env string) (*Client, *GlobalLocation, *RemoteProject, string, error) {
	s, e := session.Require()
	if e != nil {
		return nil, nil, nil, "", e
	}
	location, e := LoadGlobalLocation()
	if e != nil {
		return nil, nil, nil, "", e
	}
	if location == nil {
		return nil, nil, nil, "", cliErrors.New(cliErrors.INFISICAL_NOT_CONFIGURED, i18n.T("global.location_required"))
	}
	if location.SiteURL != s.SiteURL || location.UserID != s.UserID || (s.OrganizationID != "" && location.OrganizationID != s.OrganizationID) {
		return nil, nil, nil, "", cliErrors.New(cliErrors.INFISICAL_CONFLICT, i18n.T("global.location_mismatch"))
	}
	p, e := projectFor(ctx, s, location.ProjectID)
	if e != nil {
		return nil, nil, nil, "", e
	}
	if p.OrganizationID != location.OrganizationID {
		return nil, nil, nil, "", cliErrors.New(cliErrors.INFISICAL_CONFLICT, i18n.T("global.organization_changed"))
	}
	if env == "" {
		env = location.DefaultEnvironment
	}
	if e = validateRemoteEnvironment(p, env); e != nil {
		return nil, nil, nil, "", e
	}
	c, e := NewClient(ctx, &WorkspaceConfig{SiteURL: s.SiteURL, ProjectID: p.ID}, &Credentials{AccessToken: s.Token})
	return c, location, p, env, e
}

type GlobalEntry struct {
	Key         string `json:"key"`
	Description string `json:"description,omitempty"`
}
type GlobalListing struct {
	Location    *GlobalLocation `json:"location"`
	Environment string          `json:"environment"`
	Path        string          `json:"path"`
	Folders     []string        `json:"folders"`
	Variables   []GlobalEntry   `json:"variables"`
}

func ListGlobal(ctx context.Context, env, folder string) (*GlobalListing, error) {
	folder, e := ValidateGlobalPath(folder)
	if e != nil {
		return nil, e
	}
	c, l, _, env, e := globalClient(ctx, env)
	if e != nil {
		return nil, e
	}
	dirs, e := c.listFolders(env, folder)
	if e != nil {
		return nil, e
	}
	values, e := c.listSecrets(env, folder, false, false)
	if e != nil {
		return nil, e
	}
	result := &GlobalListing{Location: l, Environment: env, Path: folder, Folders: []string{}, Variables: []GlobalEntry{}}
	for _, d := range dirs {
		result.Folders = append(result.Folders, path.Join(folder, d.Name))
	}
	for _, v := range values {
		result.Variables = append(result.Variables, GlobalEntry{Key: v.SecretKey, Description: v.SecretComment})
	}
	sort.Strings(result.Folders)
	sort.Slice(result.Variables, func(i, j int) bool { return result.Variables[i].Key < result.Variables[j].Key })
	return result, nil
}

var envKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// GlobalSecretValue is the revealed value of one shared-credentials key.
type GlobalSecretValue struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	Environment string `json:"environment"`
	Path        string `json:"path"`
}

// GlobalSecretMutation reports the outcome of creating, updating, or deleting one
// shared-credentials key.
type GlobalSecretMutation struct {
	Key         string `json:"key"`
	Environment string `json:"environment"`
	Path        string `json:"path"`
	Action      string `json:"action"`
}

func prepareGlobalSecretOp(ctx context.Context, env, folder, key string) (*Client, string, string, error) {
	if !envKey.MatchString(key) {
		return nil, "", "", cliErrors.New(cliErrors.ENV_INVALID_KEY, i18n.T("global.key_format"))
	}
	folder, err := ValidateGlobalPath(folder)
	if err != nil {
		return nil, "", "", err
	}
	c, _, _, env, err := globalClient(ctx, env)
	if err != nil {
		return nil, "", "", err
	}
	return c, env, folder, nil
}

func GetGlobalSecret(ctx context.Context, env, folder, key string) (*GlobalSecretValue, error) {
	c, env, folder, err := prepareGlobalSecretOp(ctx, env, folder, key)
	if err != nil {
		return nil, err
	}
	v, err := c.retrieveGlobalSecret(env, folder, key)
	if err != nil {
		return nil, err
	}
	return &GlobalSecretValue{Key: key, Value: v.SecretValue, Environment: env, Path: folder}, nil
}

func CreateGlobalSecret(ctx context.Context, env, folder, key, value string) (*GlobalSecretMutation, error) {
	c, env, folder, err := prepareGlobalSecretOp(ctx, env, folder, key)
	if err != nil {
		return nil, err
	}
	if _, err := c.CreateSecret(env, folder, key, value); err != nil {
		return nil, err
	}
	return &GlobalSecretMutation{Key: key, Environment: env, Path: folder, Action: "create"}, nil
}

func UpdateGlobalSecret(ctx context.Context, env, folder, key, value string) (*GlobalSecretMutation, error) {
	c, env, folder, err := prepareGlobalSecretOp(ctx, env, folder, key)
	if err != nil {
		return nil, err
	}
	if _, err := c.UpdateSecret(env, folder, key, value); err != nil {
		return nil, err
	}
	return &GlobalSecretMutation{Key: key, Environment: env, Path: folder, Action: "update"}, nil
}

func DeleteGlobalSecret(ctx context.Context, env, folder, key string) (*GlobalSecretMutation, error) {
	c, env, folder, err := prepareGlobalSecretOp(ctx, env, folder, key)
	if err != nil {
		return nil, err
	}
	if _, err := c.DeleteSecret(env, folder, key); err != nil {
		return nil, err
	}
	return &GlobalSecretMutation{Key: key, Environment: env, Path: folder, Action: "unset"}, nil
}
func CreateGlobalFolder(ctx context.Context, env, folder, name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00\r\n") {
		return cliErrors.New(cliErrors.INVALID_INPUT, i18n.T("global.folder_invalid"))
	}
	folder, e := ValidateGlobalPath(folder)
	if e != nil {
		return e
	}
	c, _, _, env, e := globalClient(ctx, env)
	if e != nil {
		return e
	}
	if e = c.createFolder(env, folder, name); e != nil {
		if c.ctx.Err() != nil {
			return c.ctx.Err()
		}
		return mapAPIError(e)
	}
	return nil
}
func GlobalValues(ctx context.Context, env, folder string, keys []string) (map[string]string, error) {
	if env == "" || folder == "" {
		return nil, cliErrors.New(cliErrors.INVALID_INPUT, i18n.T("global.scope_required"))
	}
	folder, e := ValidateGlobalPath(folder)
	if e != nil {
		return nil, e
	}
	c, _, _, env, e := globalClient(ctx, env)
	if e != nil {
		return nil, e
	}
	vars := map[string]string{}
	// Selected keys are fetched individually; other values never enter this process.
	if len(keys) > 0 {
		for _, k := range keys {
			if !envKey.MatchString(k) {
				return nil, cliErrors.New(cliErrors.ENV_INVALID_KEY, i18n.T("global.key_invalid"))
			}
			v, e := c.retrieveGlobalSecret(env, folder, k)
			if e != nil {
				return nil, e
			}
			vars[k] = v.SecretValue
		}
		return vars, nil
	}
	values, e := c.listSecrets(env, folder, false, false)
	if e != nil {
		return nil, e
	}
	for _, v := range values {
		vars[v.SecretKey] = v.SecretValue
	}
	return vars, nil
}

func (c *Client) retrieveGlobalSecret(env, folder, key string) (*Secret, error) {
	secret, err := c.retrieveSecretRaw(env, folder, key, false)
	if err != nil {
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
	return secret, nil
}
func GlobalSummary(ctx context.Context) (*GlobalLocation, []RemoteEnvironment, error) {
	_, location, project, _, err := globalClient(ctx, "")
	if err != nil {
		return nil, nil, err
	}
	return location, project.Environments, nil
}
