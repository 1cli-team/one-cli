package creation

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	catalog "github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/backend"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/template"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
)

func TestCreateWorkspaceAndAddProjectPreserveUserConfigs(t *testing.T) {
	backendCatalog, err := catalog.New()
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(backendCatalog, func(context.Context, string, string) error { return nil })
	if err != nil {
		t.Fatal(err)
	}

	root := filepath.Join(t.TempDir(), "demo-workspace")
	if _, err := svc.CreateWorkspace(context.Background(), WorkspaceInput{
		TargetDir:  root,
		Name:       "demo-workspace",
		SkipSkills: true,
	}); err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	for _, rel := range []string{
		workspace.ManagedMiseConfigFilename,
		workspace.ManagedHooksConfigFilename,
		workspace.HooksConfigFilename,
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Fatalf("expected %s to exist after CreateWorkspace: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, workspace.MiseConfigFilename)); !os.IsNotExist(err) {
		t.Fatalf("CreateWorkspace should not generate root mise.toml, stat err: %v", err)
	}

	// Simulate user customizations in root mise.toml and .config/hk.pkl.
	userMise := "[tasks.custom]\nrun = \"echo user\"\n"
	userHK := "amends \"./hk.one.pkl\"\n\nsteps {\n  [\"user:check\"] {\n    check = \"echo user\"\n  }\n}\n"
	if err := os.WriteFile(filepath.Join(root, workspace.MiseConfigFilename), []byte(userMise), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(workspace.HooksConfigFilename)), []byte(userHK), 0o644); err != nil {
		t.Fatal(err)
	}

	registry, err := template.Fetch(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	var goAPI *template.Template
	for i := range registry.Templates {
		if registry.Templates[i].ID == "go-api" {
			goAPI = &registry.Templates[i]
			break
		}
	}
	if goAPI == nil {
		t.Fatal("missing built-in template go-api")
	}

	if _, err := svc.AddProject(context.Background(), root, ProjectInput{
		Template:   goAPI,
		Name:       "billing",
		SkipSkills: true,
	}); err != nil {
		t.Fatalf("AddProject failed: %v", err)
	}

	gotMise, err := os.ReadFile(filepath.Join(root, workspace.MiseConfigFilename))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotMise) != userMise {
		t.Fatalf("AddProject modified user mise.toml:\ngot:\n%s", gotMise)
	}
	gotHK, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workspace.HooksConfigFilename)))
	if err != nil {
		t.Fatal(err)
	}
	if string(gotHK) != userHK {
		t.Fatalf("AddProject modified user .config/hk.pkl:\ngot:\n%s", gotHK)
	}

	managedMise, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workspace.ManagedMiseConfigFilename)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(managedMise), "billing:build") || strings.Contains(string(managedMise), "one:managed-v1") {
		t.Fatalf("unexpected managed mise config:\n%s", managedMise)
	}

	managedHK, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(workspace.ManagedHooksConfigFilename)))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(managedHK), `["billing:format"]`) || strings.Contains(string(managedHK), "one:managed-v1") {
		t.Fatalf("unexpected managed hk config:\n%s", managedHK)
	}
}
