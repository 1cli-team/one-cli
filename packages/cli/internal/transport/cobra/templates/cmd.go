// Package templatescmd contributes the `one templates` command to the root CLI.
package templatescmd

import (
	"github.com/spf13/cobra"

	"github.com/torchstellar-team/one-cli/packages/cli/internal/i18ncobra"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/output"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/template"
)

func Commands() []*cobra.Command {
	parent := &cobra.Command{
		Use:  "templates",
		RunE: runList,
	}
	list := &cobra.Command{
		Use:  "list",
		RunE: runList,
	}
	i18ncobra.MarkShort(list, "templates.list.short")
	parent.AddCommand(list)
	i18ncobra.MarkShort(parent, "templates.short")
	return []*cobra.Command{parent}
}

func runList(_ *cobra.Command, _ []string) error {
	result, err := template.List()
	if err != nil {
		return err
	}
	output.Emit(result)
	return nil
}
