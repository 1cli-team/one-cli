// Package createcmd contributes `one create` to the explicit root command.
// It scaffolds a new workspace (one.manifest.toml + folder skeleton),
// workspace tooling, and development tasks without a remote binding.
package createcmd

import (
	"github.com/spf13/cobra"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/helpui"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/i18ncobra"
	creationmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/creation"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

type Dependencies struct {
	Creation *creationmodule.Service
}

func Commands(deps Dependencies) []*cobra.Command {
	return []*cobra.Command{newCreateCmd(deps)}
}

type createFlags struct {
	name       string
	yes        bool
	skipSkills bool
}

func newCreateCmd(deps Dependencies) *cobra.Command {
	flags := &createFlags{}
	cmd := &cobra.Command{
		Use:     "create [dir]",
		Long:    i18n.T("create.tip"),
		Example: "  one create demo\n  one create .\n  one create demo --yes",
		Args:    i18ncobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := ""
			if len(args) > 0 {
				dir = args[0]
			}
			return runCreate(deps, cmd, dir, flags)
		},
	}
	cmd.Flags().StringVarP(&flags.name, "name", "n", "", i18n.T("create.flag.name"))
	cmd.Flags().BoolVarP(&flags.yes, "yes", "y", false, i18n.T("create.flag.yes"))
	cmd.Flags().BoolVar(&flags.skipSkills, "skip-skills", false, i18n.T("skills.flag.skip"))
	i18ncobra.MarkFlagUsage(cmd, "skip-skills", "skills.flag.skip")
	i18ncobra.MarkFlagUsage(cmd, "name", "create.flag.name")
	i18ncobra.MarkFlagUsage(cmd, "yes", "create.flag.yes")
	helpui.MarkAdvanced(cmd, "name")
	i18ncobra.MarkShort(cmd, "create.short")
	i18ncobra.MarkLong(cmd, "create.tip")
	return cmd
}
