// Package plugins composes built-in integrations without global registration.
package plugins

import (
	"fmt"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/environment"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/secrets"
)

// Plugin describes capabilities contributed by one compiled integration.
// Constructors and Contributions must not open stores or contact remote APIs.
type Plugin interface {
	ID() string
	Contributions() Contributions
}

type Contributions struct {
	Environments []environment.Backend
	Loaders      []secrets.Loader
	Global       secrets.GlobalLoader
}

type Registry struct {
	Environments *environment.Service
	Loaders      *secrets.Registry
	Global       secrets.GlobalLoader
}

func New(installed ...Plugin) (*Registry, error) {
	seen := make(map[string]bool, len(installed))
	var environments []environment.Backend
	var loaders []secrets.Loader
	var global secrets.GlobalLoader
	for _, plugin := range installed {
		if plugin == nil || plugin.ID() == "" {
			return nil, fmt.Errorf("plugins: missing identity")
		}
		if seen[plugin.ID()] {
			return nil, fmt.Errorf("plugins: duplicate plugin %q", plugin.ID())
		}
		seen[plugin.ID()] = true
		contributions := plugin.Contributions()
		environments = append(environments, contributions.Environments...)
		loaders = append(loaders, contributions.Loaders...)
		if contributions.Global != nil {
			if global != nil {
				return nil, fmt.Errorf("plugins: shared credentials registered twice")
			}
			global = contributions.Global
		}
	}
	environmentService, err := environment.NewService(environments...)
	if err != nil {
		return nil, err
	}
	registry, err := secrets.NewRegistry(loaders...)
	if err != nil {
		return nil, err
	}
	return &Registry{Environments: environmentService, Loaders: registry, Global: global}, nil
}
