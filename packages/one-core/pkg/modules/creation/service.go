// Package creation owns the complete Template-to-Workspace/Project lifecycle.
// Cobra owns prompts and rendering.
package creation

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	catalog "github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/backend"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/hooks"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/miseconfig"
	skillsmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/skills"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/fsutil"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	runtimeport "github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/runtime"
)

type Service struct {
	catalog  *catalog.Catalog
	Runtime  runtimeport.Provider
	Skills   SkillInstaller
	observer WorkspaceObserver
}

type SkillInstaller interface {
	Install(context.Context, string, []skillsmodule.Selection) []string
}

// WorkspaceObserver records each newly created workspace in the machine-local
// registry. A registry failure must never roll back an otherwise valid workspace.
type WorkspaceObserver func(context.Context, string, string) error

func NewService(
	backendCatalog *catalog.Catalog,
	observer WorkspaceObserver,
) (*Service, error) {
	if observer == nil {
		return nil, errors.New(i18n.T("creation.workspace_observer_required"))
	}
	return &Service{catalog: backendCatalog, observer: observer}, nil
}

// EnvironmentBackend returns the first installed backend that supports workspace scaffolding.
func (s *Service) EnvironmentBackend() string {
	for _, backend := range s.catalog.All() {
		if backend.ID.Domain == catalog.DomainEnv && backend.Has(catalog.CapabilityScaffold) {
			return backend.ID.Name
		}
	}
	return ""
}

type WorkspaceInput struct {
	TargetDir      string
	DisplayPath    string
	Name           string
	EnvBackend     string
	CreatedInPlace bool
	SkipSkills     bool
}

type WorkspaceResult struct {
	Name            string
	TargetDir       string
	CreatedInPlace  bool
	PackageManager  string
	EnvBackend      string
	InfisicalBound  bool
	EnvironmentWarn error
	RegistryWarn    error
	MiseTrustWarn   error
	HooksWarn       error
	SkillsWarnings  []string
}

// ValidateWorkspaceTarget performs the same final safety check used by
// CreateWorkspace. Cobra may call it while a form is open for early feedback;
// the mutation path always rechecks it to avoid stale validation.
func (s *Service) ValidateWorkspaceTarget(targetDir string) error {
	return validateWorkspaceTarget(targetDir, targetDir)
}

// EnclosingWorkspace reports the nearest existing One workspace for target.
// It is exposed only so Cobra can fail before opening an interactive form;
// CreateWorkspace performs the authoritative check again.
func (s *Service) EnclosingWorkspace(targetDir string) string {
	return enclosingWorkspace(targetDir)
}

func validateWorkspaceTarget(targetDir, displayPath string) error {
	if err := validateEmptyTarget(targetDir, displayPath); err != nil {
		return err
	}

	if enclosing := enclosingWorkspace(targetDir); enclosing != "" {
		return cliErrors.New(
			cliErrors.WORKSPACE_NESTED_FORBIDDEN,
			i18n.Tf("creation.nested_workspace", enclosing),
		).WithContext(map[string]any{
			"target_path": targetDir, "enclosing_workspace": enclosing,
		})
	}
	return nil
}

// CreateWorkspace owns the complete workspace-creation mutation.
func (s *Service) CreateWorkspace(ctx context.Context, input WorkspaceInput) (WorkspaceResult, error) {
	result := WorkspaceResult{
		Name: input.Name, TargetDir: input.TargetDir, CreatedInPlace: input.CreatedInPlace,
		EnvBackend: strings.TrimSpace(input.EnvBackend),
	}
	if !workspace.IsValidProjectName(input.Name) {
		return result, cliErrors.New(
			cliErrors.INVALID_NAME,
			i18n.Tf("creation.workspace_name_invalid", input.Name),
		)
	}
	if result.EnvBackend == "" {
		result.EnvBackend = s.EnvironmentBackend()
	}
	if _, ok := s.catalog.Lookup(catalog.DomainEnv, result.EnvBackend); result.EnvBackend != "" && !ok {
		return result, cliErrors.New(
			cliErrors.BACKEND_ID_UNKNOWN,
			i18n.Tf("env.provider_invalid", result.EnvBackend),
		)
	}
	displayPath := input.DisplayPath
	if displayPath == "" {
		displayPath = input.TargetDir
	}
	if err := validateWorkspaceTarget(input.TargetDir, displayPath); err != nil {
		return result, err
	}

	_, statErr := os.Stat(input.TargetDir)
	createdFromScratch := os.IsNotExist(statErr)
	if err := generateWorkspaceFiles(input.TargetDir, workspaceFilesOptions{
		ProjectName: input.Name,
	}); err != nil {
		if createdFromScratch && !input.CreatedInPlace {
			_ = os.RemoveAll(input.TargetDir)
		}
		return result, err
	}

	// Remote environment binding is created explicitly by env operations.
	manifest, err := workspace.ReadManifest(input.TargetDir)
	if err != nil {
		return result, err
	}
	// Register the durable workspace before preparing local tooling and skills.
	result.RegistryWarn = s.observer(ctx, input.TargetDir, "create")

	files := fsutil.NewFilePlan(input.TargetDir)
	if err := hooks.PlanFiles(files, manifest); err != nil {
		return result, err
	}
	if err := files.Apply(ctx); err != nil {
		return result, err
	}

	plan, err := miseconfig.Build(input.TargetDir, miseconfig.Options{})
	if err == nil {
		err = plan.Apply(ctx)
	}
	if err != nil {
		return result, cliErrors.New(cliErrors.ONE_CLI_ERROR,
			i18n.Tf("creation.mise_warning", err)).
			WithContext(map[string]any{"workspace": input.TargetDir, "partial_state": "mise_configuration_incomplete"})
	}
	result.MiseTrustWarn = plan.TrustGenerated(ctx, s.Runtime)
	if pkg, err := workspace.ReadPackageJSON(input.TargetDir); err == nil && pkg != nil {
		result.PackageManager, _, _ = strings.Cut(pkg.PackageManager, "@")
	}
	if err := initGitRepo(input.TargetDir); err != nil {
		result.HooksWarn = i18n.Errorf("creation.git_failed", err)
	} else if shared, err := hasSharedGitDirectory(input.TargetDir); err != nil {
		result.HooksWarn = err
	} else if shared {
		result.HooksWarn = errors.New(i18n.T("creation.shared_hooks_skipped"))
	} else {
		install, err := hooks.PlanInstall(ctx, input.TargetDir, "", false)
		if err == nil {
			err = install.Apply(ctx)
		}
		result.HooksWarn = err
	}
	if !input.SkipSkills && s.Skills != nil {
		result.SkillsWarnings = s.Skills.Install(ctx, input.TargetDir, skillsmodule.Defaults("", ""))
	}
	return result, nil
}

type AddProjectResult struct {
	Project ProjectResult
}

func (s *Service) AddProject(
	ctx context.Context,
	projectRoot string,
	input ProjectInput,
) (AddProjectResult, error) {
	project, err := materializeProject(ctx, projectRoot, input)
	if err != nil {
		return AddProjectResult{}, err
	}
	if s.Runtime != nil && miseconfig.Enabled(projectRoot) {
		plan, trustErr := miseconfig.Build(projectRoot, miseconfig.Options{})
		if trustErr == nil {
			trustErr = plan.TrustGenerated(ctx, s.Runtime)
		}
		if trustErr != nil {
			project.Warnings = append(project.Warnings, i18n.Tf("creation.mise_trust_warning", trustErr))
		}
	}
	if !input.SkipSkills && s.Skills != nil {
		project.Warnings = append(project.Warnings, s.Skills.Install(ctx, projectRoot,
			skillsmodule.Defaults(input.Template.ID, input.Template.Repo))...)
	}
	return AddProjectResult{
		Project: project,
	}, nil
}

func enclosingWorkspace(targetDir string) string {
	current := filepath.Clean(targetDir)
	if abs, err := filepath.Abs(current); err == nil {
		current = abs
	}
	for {
		if workspace.HasManifest(current) {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			return ""
		}
		current = parent
	}
}
