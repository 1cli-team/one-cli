package tasks

import "github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/execution"

// VisibleCatalog returns non-hidden tasks from the static catalog without running mise.
func VisibleCatalog(w execution.Workspace) ([]Task, error) {
	catalog, err := Catalog(w)
	visible := []Task{}
	for _, task := range catalog {
		if !task.hidden {
			visible = append(visible, task)
		}
	}
	return visible, err
}
