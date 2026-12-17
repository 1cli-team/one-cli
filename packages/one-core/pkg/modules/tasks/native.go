package tasks

import (
	"context"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/execution"
)

// Listing, planning and execution use the same static catalog, without running mise tasks.
func (s Service) Catalog(_ context.Context, w execution.Workspace) ([]Task, error) {
	catalog, err := Catalog(w)
	visible := []Task{}
	for _, task := range catalog {
		if !task.hidden {
			visible = append(visible, task)
		}
	}
	return visible, err
}
