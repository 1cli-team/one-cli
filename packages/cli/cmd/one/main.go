// Command one is the AI Native monorepo workspace orchestrator. This is the
// thin CLI entry point — the actual command handlers live in internal/bootstrap/cli.
package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/torchstellar-team/one-cli/packages/cli/internal/bootstrap/cli"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/updatecheck"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	platformprocess "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/process"
)

// version is overridden at build time via -ldflags. Keep the source fallback
// deliberately non-release; release versions come from the release input/tag.
var version = "0.0.0-dev"

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println(version)
		return
	}
	if err := cli.InitializeStorage(os.Args[1:]); err != nil {
		os.Exit(1)
	}
	if updatecheck.RunWorker(version, os.Args[1:]) {
		return
	}
	if err := cli.Execute(version, os.Args[1:]); err != nil {
		var exit *platformprocess.ExitStatus
		if errors.As(err, &exit) {
			os.Exit(exit.Code)
		}
		// cli.Execute already emits the structured error envelope; we only
		// need to surface the non-zero exit status here.
		var cliErr *cliErrors.Error
		if errors.As(err, &cliErr) && cliErr.Exit0 {
			// Cooperative cancel (e.g. Ctrl-C or "configure later") is
			// intentionally quiet and successful.
			return
		}
		os.Exit(1)
	}
}
