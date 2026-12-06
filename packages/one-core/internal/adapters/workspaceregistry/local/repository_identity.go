package local

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/process"
	registryport "github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/workspaceregistry"
)

// InspectWorkspaceRepository identifies local checkouts for workspace registration.
func InspectWorkspaceRepository(ctx context.Context, root string) (*registryport.GitRepository, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	common, err := revParse(ctx, root, "--git-common-dir")
	if err != nil {
		return nil, err
	}
	common, err = filepath.EvalSymlinks(common)
	if err != nil {
		return nil, err
	}
	inside, err := revParse(ctx, root, "--is-inside-work-tree")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(inside) != "true" {
		return &registryport.GitRepository{CommonDir: common, Root: common, Bare: true}, nil
	}
	top, err := revParse(ctx, root, "--show-toplevel")
	if err != nil {
		return nil, err
	}
	top, err = filepath.EvalSymlinks(top)
	if err != nil {
		return nil, err
	}
	return &registryport.GitRepository{CommonDir: common, Root: top}, nil
}

func revParse(ctx context.Context, root, flag string) (string, error) {
	cmd := process.CommandContext(ctx, "git", "rev-parse", "--path-format=absolute", flag)
	cmd.Dir = root
	// A CLI launched from a Git hook must still inspect the selected directory.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(value string) bool {
		key, _, _ := strings.Cut(value, "=")
		switch strings.ToUpper(key) {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY",
			"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_OPTIONAL_LOCKS", "GIT_TERMINAL_PROMPT":
			return true
		}
		return false
	})
	cmd.Env = append(cmd.Env, "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0")
	output, err := cmd.Output()
	return strings.TrimSuffix(string(output), "\n"), err
}
