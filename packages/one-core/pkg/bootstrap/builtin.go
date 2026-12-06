package bootstrap

import "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical"

// Compose preserves the default product composition for CLI and Dashboard.
func Compose() Dependencies {
	deps, err := ComposePlugins(infisical.New())
	if err != nil {
		panic(err)
	}
	return deps
}
