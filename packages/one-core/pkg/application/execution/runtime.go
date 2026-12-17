package execution

import (
	"os"
	"path/filepath"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	runtimeport "github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/runtime"
)

// RuntimeKind selects mise when the workspace has a One-managed or root mise
// configuration, otherwise falls back to the built-in runtime.
// ONE_RUNTIME is an escape hatch for diagnostics and compatibility tests.
func RuntimeKind(root string) (string, error) {
	if override := os.Getenv("ONE_RUNTIME"); override != "" {
		if err := runtimeport.Validate(override); err != nil {
			return "", err
		}
		return override, nil
	}
	for _, rel := range []string{workspace.ManagedMiseConfigFilename, workspace.MiseConfigFilename} {
		_, err := os.Stat(filepath.Join(root, rel))
		if err == nil {
			return runtimeport.Mise, nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}
	}
	return runtimeport.Builtin, nil
}
