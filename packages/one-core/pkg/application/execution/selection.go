package execution

import (
	"strings"

	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

// SelectProjects resolves names and paths once, preserving selection order.
// An empty selection denotes all projects.
func (w Workspace) SelectProjects(args []string) ([]string, error) {
	var names []string
	seen := map[string]bool{}
	for _, selector := range args {
		p, ok := w.Project(strings.TrimSpace(selector))
		if !ok {
			return nil, cliErrors.New(cliErrors.SUBPROJECT_NOT_FOUND, i18n.Tf("workspace.unknown_project", selector)).WithContext(map[string]any{"selector": selector, "available_projects": w.ProjectNames()})
		}
		if !seen[p.Name] {
			names = append(names, p.Name)
			seen[p.Name] = true
		}
	}
	return names, nil
}
