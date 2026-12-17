package envcmd

import (
	"github.com/spf13/cobra"

	"github.com/torchstellar-team/one-cli/packages/cli/internal/i18ncobra"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/output"
	environmentmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/environment"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

func newListCmd(deps Dependencies) *cobra.Command {
	var project, environment string
	cmd := &cobra.Command{
		Use:   "list",
		Short: i18n.T("env.list.short"),
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := deps.Service.List(cmd.Context(), environmentmodule.ListInput{
				Scope: commandScope(cmd), Environment: environment,
				Project: project,
			})
			if err != nil {
				return err
			}
			output.Emit(listOutput{result})
			return nil
		},
	}
	cmd.Flags().StringVarP(&project, "project", "p", "", i18n.T("env.flag.project"))
	i18ncobra.MarkFlagUsage(cmd, "project", "env.flag.project")
	cmd.Flags().StringVar(&environment, "env", "", i18n.T("env.flag.environment"))
	i18ncobra.MarkFlagUsage(cmd, "env", "env.flag.environment")
	i18ncobra.MarkShort(cmd, "env.list.short")
	return cmd
}
