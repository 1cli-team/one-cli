package template

import (
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

// Resolve returns the registry entry matching id or TEMPLATE_NOT_FOUND.
func (r *Registry) Resolve(id string) (*Template, error) {
	ids := make([]string, 0, len(r.Templates))
	for i := range r.Templates {
		entry := &r.Templates[i]
		if entry.ID == id {
			return entry, nil
		}
		ids = append(ids, entry.ID)
	}
	return nil, cliErrors.New(cliErrors.TEMPLATE_NOT_FOUND, i18n.Tf("add.template_missing", id)).
		WithContext(map[string]any{"requested_template": id, "available_templates": ids})
}
