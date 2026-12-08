package tasks

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/mirror"
	runtimeport "github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/runtime"
)

type mirrorEnvironmentProvider struct{ binary string }

func (p mirrorEnvironmentProvider) Prepare(_ context.Context, command runtimeport.Command) (runtimeport.Command, error) {
	return command, nil
}
func (p mirrorEnvironmentProvider) PrepareCLI(_ context.Context, command runtimeport.Command) (runtimeport.Command, error) {
	command.Argv = []string{p.binary}
	command.Env = []string{"PATH=/bin", "GOPROXY=https://project.internal"}
	return command, nil
}

func TestToolEnvironmentUsesPreparedDefaults(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX executable")
	}
	dir := t.TempDir()
	binary := filepath.Join(dir, "mise")
	if err := os.WriteFile(binary, []byte("#!/bin/sh\nprintf '{}'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	s := Service{Provider: mirrorEnvironmentProvider{binary}}
	env, err := s.toolEnvironment(t.Context(), Task{Directory: dir}, []string{"GOPROXY=https://parent.internal"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(env, "GOPROXY=https://project.internal") || slices.Contains(env, "GOPROXY=https://parent.internal") {
		t.Fatalf("environment restored parent defaults: %q", env)
	}
}

type captureComposeInstallProvider struct {
	installEnv []string
}

func (p *captureComposeInstallProvider) Prepare(_ context.Context, command runtimeport.Command) (runtimeport.Command, error) {
	return command, nil
}
func (p *captureComposeInstallProvider) PrepareCLI(_ context.Context, command runtimeport.Command) (runtimeport.Command, error) {
	if len(command.Argv) > 0 && command.Argv[0] == "install" {
		p.installEnv = append([]string{}, command.Env...)
		return runtimeport.Command{}, os.ErrPermission
	}
	return runtimeport.Command{}, os.ErrNotExist
}

func TestPrepareComposeStripsGitHubCredentialsForGHProxy(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ONE_HOME", t.TempDir())
	if _, err := mirror.Select(t.Context(), mirror.ToolsGroup, "gh-proxy", false); err != nil {
		t.Fatal(err)
	}
	provider := &captureComposeInstallProvider{}
	s := Service{Provider: provider}
	_, _ = s.prepareCompose(t.Context(), t.TempDir(), []string{"PATH=" + t.TempDir(), "GITHUB_TOKEN=secret-value"}, io.Discard)
	if len(provider.installEnv) == 0 {
		t.Fatal("prepareCompose did not invoke PrepareCLI install")
	}
	joined := strings.Join(provider.installEnv, "\n")
	if strings.Contains(joined, "GITHUB_TOKEN=") {
		t.Fatalf("prepareCompose leaked GITHUB_TOKEN: %s", joined)
	}
	if !strings.Contains(joined, "MISE_GITHUB_GH_CLI_TOKENS=false") || !strings.Contains(joined, "MISE_NETRC=false") {
		t.Fatalf("prepareCompose did not disable ambient mise credentials: %s", joined)
	}
}
