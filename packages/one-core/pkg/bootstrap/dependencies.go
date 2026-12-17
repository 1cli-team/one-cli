package bootstrap

import (
	"context"

	miseruntime "github.com/torchstellar-team/one-cli/packages/one-core/internal/adapters/runtime/mise"
	workspaceregistrylocal "github.com/torchstellar-team/one-cli/packages/one-core/internal/adapters/workspaceregistry/local"
	workspaceapp "github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/workspace"
	creationmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/creation"
	environmentmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/environment"
	skillsmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/skills"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/prompt"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins"
	runtimeport "github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/runtime"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/secrets"
)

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
	pluginRegistry, err := plugins.New(installed...)
	if err != nil {
		return Dependencies{}, err
	}
	environments := pluginRegistry.Environments
	registry := mustWorkspaceRegistryService()
	creation := mustCreationService(registry, environments.Backends())

	return Dependencies{
		Runtime:      miseruntime.Provider{},
		Creation:     creation,
		Environments: environments,
		Loaders:      pluginRegistry.Loaders,
		Global:       pluginRegistry.Global,
		Workspaces:   workspaceapp.NewService(),
		Registry:     registry,
	}, nil
}

func mustWorkspaceRegistryService() *workspaceapp.RegistryService {
	repository, err := workspaceregistrylocal.New()
	if err != nil {
		panic(err)
	}
	service, err := workspaceapp.NewRegistryService(repository, workspaceapp.RegistryOptions{
		Git: workspaceregistrylocal.InspectWorkspaceRepository,
	})
	if err != nil {
		panic(err)
	}
	return service
}

func mustCreationService(
	registry *workspaceapp.RegistryService,
	envBackends []string,
) *creationmodule.Service {
	observe := creationmodule.WorkspaceObserver(func(ctx context.Context, root, source string) error {
		_, err := registry.Observe(ctx, root, source)
		return err
	})
	service, err := creationmodule.NewService(observe, envBackends...)
	if err != nil {
		panic(err)
	}
	service.Runtime = miseruntime.Provider{}
	skillsRunner := skillsmodule.Runner{Runtime: service.Runtime}
	service.Skills = skillsmodule.Installer{Run: skillsRunner.Run, Hash: skillsRunner.Hash, Inspect: skillsRunner.Inspect, InstallGroup: skillsRunner.InstallGroup, Progress: prompt.ReportProgress}
	return service
}
