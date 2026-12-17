package workspace

// overview.go builds the workspace-shaped payload consumed by the Dashboard
// Overview page from one.manifest.toml without returning credential values.

import "strings"

// OverviewSchema is the JSON envelope version stamp.
const OverviewSchema = "one-cli/workspace-overview/v1"

// Project kinds derived from RelativeDir prefix.
const (
	ProjectKindApp     = "app"
	ProjectKindService = "service"
	ProjectKindPackage = "package"
)

// Overview is the response shape for GET /api/workspaces/{entryId}/overview. Present is
// false when there is no manifest at the captured root; in that case all
// other fields are zero.
type Overview struct {
	Schema      string             `json:"schema"`
	Present     bool               `json:"present"`
	Root        string             `json:"root,omitempty"`
	Environment string             `json:"environment,omitempty"`
	Workspace   *OverviewWorkspace `json:"workspace,omitempty"`
	Projects    []OverviewProject  `json:"projects,omitempty"`
}

// OverviewWorkspace surfaces workspace-level identity and declared environments.
type OverviewWorkspace struct {
	ID                 string   `json:"id,omitempty"`
	Name               string   `json:"name,omitempty"`
	ManifestVersion    int      `json:"manifestVersion"`
	DefaultEnvironment string   `json:"defaultEnvironment,omitempty"`
	Environments       []string `json:"environments,omitempty"`
}

// OverviewProject is one entry in manifest.projects[].
type OverviewProject struct {
	Name        string `json:"name"`
	RelativeDir string `json:"relativeDir"`
	Kind        string `json:"kind"`
	Toolchain   string `json:"toolchain,omitempty"`
}

// BuildOverview reads the manifest at root and produces the Overview
// payload. Empty root or missing manifest is not an error — returns
// {Present: false}. Any malformed-manifest error from ReadManifest bubbles
// up unchanged so the handler can return a proper error envelope.
func BuildOverview(root string, environments ...string) (Overview, error) {
	environment := ""
	if len(environments) > 0 {
		environment = strings.TrimSpace(environments[0])
	}
	if strings.TrimSpace(root) == "" {
		return Overview{Schema: OverviewSchema, Present: false, Environment: environment}, nil
	}
	m, err := ReadManifest(root)
	if err != nil {
		return Overview{Schema: OverviewSchema, Present: false}, err
	}
	if m == nil || !HasManifest(root) {
		return Overview{Schema: OverviewSchema, Present: false}, nil
	}

	ov := Overview{
		Schema:      OverviewSchema,
		Present:     true,
		Root:        root,
		Environment: environment,
		Workspace:   buildWorkspaceSummary(m),
		Projects:    make([]OverviewProject, 0, len(m.Projects)),
	}

	for i := range m.Projects {
		ov.Projects = append(ov.Projects, buildProject(&m.Projects[i]))
	}
	return ov, nil
}

func buildWorkspaceSummary(m *Manifest) *OverviewWorkspace {
	s := &OverviewWorkspace{ManifestVersion: m.Version}
	if m.Workspace != nil {
		s.ID = m.Workspace.ID
		s.Name = m.Workspace.Name
	}
	s.DefaultEnvironment = "dev"
	s.Environments = EnvironmentNames(m)
	return s
}

func buildProject(p *ManifestProject) OverviewProject {
	return OverviewProject{
		Name:        p.Name,
		RelativeDir: p.RelativeDir,
		Kind:        ProjectKindFromDir(p.RelativeDir),
		Toolchain:   p.Toolchain,
	}
}

// ProjectKindFromDir maps a manifest RelativeDir to a coarse "app /
// service / package" label.
func ProjectKindFromDir(relativeDir string) string {
	dir := strings.TrimSpace(relativeDir)
	dir = strings.TrimPrefix(dir, "./")
	switch {
	case strings.HasPrefix(dir, "apps/") || dir == "apps":
		return ProjectKindApp
	case strings.HasPrefix(dir, "services/") || dir == "services":
		return ProjectKindService
	case strings.HasPrefix(dir, "packages/") || dir == "packages":
		return ProjectKindPackage
	default:
		return ProjectKindApp
	}
}
