package environment

type Summary struct {
	Schema                string   `json:"schema"`
	Source                string   `json:"source"`
	DefaultEnvironment    string   `json:"default_environment"`
	AvailableEnvironments []string `json:"available_environments"`
	Scope                 string   `json:"scope"`
	Project               string   `json:"project,omitempty"`
	Commands              []string `json:"commands"`
}

type GetResult struct {
	Schema      string `json:"schema"`
	Environment string `json:"env,omitempty"`
	Path        string `json:"path,omitempty"`
	Key         string `json:"key"`
	Value       string `json:"value"`
}

type ListResult struct {
	Schema      string   `json:"schema"`
	Environment string   `json:"env,omitempty"`
	Path        string   `json:"path,omitempty"`
	Keys        []string `json:"keys"`
	Total       *int     `json:"total,omitempty"`
}

type SecretEntry struct {
	Key         string `json:"key"`
	Description string `json:"description,omitempty"`
}

type SecretScope struct {
	Path      string        `json:"path"`
	Variables []SecretEntry `json:"variables"`
}

type TreeResult struct {
	Schema      string        `json:"schema"`
	Environment string        `json:"env"`
	Scopes      []SecretScope `json:"scopes"`
	Total       int           `json:"total"`
}

type BindingResult struct {
	ProjectID     string `json:"project_id"`
	ProjectName   string `json:"project_name"`
	Created       bool   `json:"created"`
	RequestedName string `json:"requested_name,omitempty"`
}

type WorkspaceBindingResult struct {
	BindingResult
	Schema       string   `json:"schema"`
	Environments []string `json:"environments"`
	WrittenTo    string   `json:"written_to"`
}

type SetResult struct {
	Schema             string `json:"schema"`
	Environment        string `json:"env,omitempty"`
	Path               string `json:"path,omitempty"`
	Key                string `json:"key"`
	Action             string `json:"action"`
	CreatedEnvironment bool   `json:"created_environment,omitempty"`
}
