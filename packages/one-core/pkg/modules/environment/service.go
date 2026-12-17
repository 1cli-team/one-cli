// Package environment owns the complete environment-variable feature slice.
// Registered plugin backends own vendor operations; this package owns workspace policy.
package environment

import (
	"fmt"
	"slices"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/execution"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/secrets"
)

type Service struct {
	backends map[string]Backend
	order    []string
}

func NewService(backends ...Backend) (*Service, error) {
	registered := make(map[string]Backend, len(backends))
	order := make([]string, 0, len(backends))
	for _, provider := range backends {
		if provider == nil || provider.ID() == "" {
			return nil, fmt.Errorf("environment: missing backend identity")
		}
		if _, exists := registered[provider.ID()]; exists {
			return nil, fmt.Errorf("environment: duplicate backend %q", provider.ID())
		}
		registered[provider.ID()] = provider
		order = append(order, provider.ID())
	}
	return &Service{backends: registered, order: order}, nil
}

// Backends returns registered backend IDs in plugin installation order.
func (s *Service) Backends() []string {
	if s == nil {
		return nil
	}
	return slices.Clone(s.order)
}

type resolveInput struct {
	Scope        execution.Scope
	Requested    string
	AllowUnknown bool
}

type resolution struct {
	Workspace execution.Workspace
	Scope     execution.Scope
	Declared  []string
}

func (s *Service) resolve(input resolveInput) (resolution, error) {
	activeWorkspace, err := execution.ResolveWorkspaceScope(input.Scope)
	if err != nil {
		return resolution{}, err
	}
	root := activeWorkspace.Root()
	manifest := activeWorkspace.Manifest()
	backendName := workspace.EnvBackend(manifest)
	if backendName == "" && len(s.order) > 0 {
		backendName = s.order[0]
	}
	if _, ok := s.backends[backendName]; !ok {
		return resolution{}, cliErrors.New(
			cliErrors.ENV_BACKEND_INVALID,
			i18n.Tf("env.backend_unknown", backendName),
		)
	}
	environment, declared, err := secrets.ResolveEnvName(root, input.Requested, input.AllowUnknown)
	if err != nil {
		return resolution{}, err
	}
	resolved := activeWorkspace.Scope().Derive(execution.ScopePatch{
		Environment: environment,
		Backend:     backendName,
	})
	return resolution{
		Workspace: activeWorkspace,
		Scope:     resolved,
		Declared:  declared,
	}, nil
}

func (s *Service) Summary(scope execution.Scope) (*Summary, error) {
	resolution, err := s.resolve(resolveInput{Scope: scope, AllowUnknown: true})
	if err != nil {
		return nil, err
	}
	manifest := resolution.Workspace.Manifest()
	source := workspace.EnvBackend(manifest)
	defaultEnvironment := "dev"
	environments := workspace.EnvironmentNames(manifest)
	result := &Summary{
		Schema:                "one-cli/env-summary/v1",
		Source:                source,
		DefaultEnvironment:    defaultEnvironment,
		AvailableEnvironments: environments,
		Scope:                 "workspace",
		Commands:              []string{"one env bind", "one env set <KEY>", "one env list", "one exec -- <command>"},
	}
	if project, ok := resolution.Workspace.ProjectFromWorkingDirectory(); ok {
		result.Scope = "project"
		result.Project = project.Name
	}
	return result, nil
}

func (s *Service) backend(resolved resolution) (Backend, error) {
	id := resolved.Scope.Backend()
	provider := s.backends[id]
	if provider == nil {
		return nil, cliErrors.New(cliErrors.ENV_BACKEND_INVALID, i18n.Tf("env.backend_unknown", id))
	}
	return provider, nil
}
