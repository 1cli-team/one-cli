package bootstrap

import (
	"context"
	"io"

	miseruntime "github.com/torchstellar-team/one-cli/packages/one-core/internal/adapters/runtime/mise"
	workspaceregistrylocal "github.com/torchstellar-team/one-cli/packages/one-core/internal/adapters/workspaceregistry/local"
	workspaceapp "github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/workspace"
	creationmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/creation"
	environmentmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/environment"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/mirror"
	skillsmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/skills"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins"
	runtimeport "github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/runtime"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/secrets"
)

// ComposeOptions customizes transport-specific hooks when composing core services.
type ComposeOptions struct {
	RuntimeOut     io.Writer
	SkillsProgress func(context.Context, string)
}

// Dependencies is the process composition graph. Transports receive
// application services, cohesive feature modules, or narrow real ports;
// vertical modules may compose their built-in adapters internally.
type Dependencies struct {
	Runtime      runtimeport.Provider
	Creation     *creationmodule.Service
	Environments *environmentmodule.Service
	Loaders      *secrets.Registry
	Global       secrets.GlobalLoader
	Workspaces   *workspaceapp.Service
	Registry     *workspaceapp.RegistryService
}

// ComposePlugins builds an isolated application from explicitly installed plugins.
func ComposePlugins(installed ...plugins.Plugin) (Dependencies, error) {
	return ComposePluginsWithOptions(ComposeOptions{}, installed...)
}

// ComposePluginsWithOptions builds an isolated application with optional
// transport hooks (such as CLI stderr diagnostics and progress reporting).
func ComposePluginsWithOptions(opts ComposeOptions, installed ...plugins.Plugin) (Dependencies, error) {
	pluginRegistry, err := plugins.New(installed...)
	if err != nil {
		return Dependencies{}, err
	}
	runtimeProvider := miseruntime.Provider{
		ResolveEnv: func(directory string, env []string) ([]string, string, error) {
			resolved, err := mirror.Resolve(directory, env)
			if err != nil {
				return nil, "", err
			}
			return resolved.Env, resolved.MiseSource, nil
		},
		Out: opts.RuntimeOut,
	}
	registry, err := newWorkspaceRegistryService()
	if err != nil {
		return Dependencies{}, err
	}
	creation, err := newCreationService(registry, runtimeProvider, opts.SkillsProgress)
	if err != nil {
		return Dependencies{}, err
	}

	return Dependencies{
		Runtime:      runtimeProvider,
		Creation:     creation,
		Environments: pluginRegistry.Environments,
		Loaders:      pluginRegistry.Loaders,
		Global:       pluginRegistry.Global,
		Workspaces:   workspaceapp.NewService(),
		Registry:     registry,
	}, nil
}

func newWorkspaceRegistryService() (*workspaceapp.RegistryService, error) {
	repository, err := workspaceregistrylocal.New()
	if err != nil {
		return nil, err
	}
	return workspaceapp.NewRegistryService(repository, workspaceapp.RegistryOptions{
		Git: workspaceregistrylocal.InspectWorkspaceRepository,
	})
}

func newCreationService(
	registry *workspaceapp.RegistryService,
	runtimeProvider runtimeport.Provider,
	progress func(context.Context, string),
) (*creationmodule.Service, error) {
	observe := creationmodule.WorkspaceObserver(func(ctx context.Context, root, source string) error {
		_, err := registry.Observe(ctx, root, source)
		return err
	})
	service, err := creationmodule.NewService(observe)
	if err != nil {
		return nil, err
	}
	service.Runtime = runtimeProvider
	skillsRunner := skillsmodule.Runner{Runtime: service.Runtime}
	service.Skills = skillsmodule.Installer{
		Run:          skillsRunner.Run,
		Hash:         skillsRunner.Hash,
		Inspect:      skillsRunner.Inspect,
		InstallGroup: skillsRunner.InstallGroup,
		Progress:     progress,
	}
	return service, nil
}
