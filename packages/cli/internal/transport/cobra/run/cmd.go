// Package runcmd exposes named workspace tasks through Process Compose.
package runcmd

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/i18ncobra"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/output"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/taskui"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/execution"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/tasks"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	process "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/process"
	runtimeport "github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/runtime"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/ports/secrets"
)

type taskUIAdapter struct{}

func (taskUIAdapter) Mode(request string, count int, in io.Reader, out io.Writer) string {
	return taskui.Mode(request, count, in, out)
}

func (taskUIAdapter) ColorEnvironment(env []string) []string {
	return taskui.ColorEnvironment(env)
}

func (taskUIAdapter) Run(ctx context.Context, cancel context.CancelFunc, child *exec.Cmd, graph tasks.UIGraph, in io.Reader, out io.Writer, snapshot func() []tasks.UIState) error {
	uiGraph := taskui.Graph{
		Entries: graph.Entries,
		Tasks:   make([]taskui.Task, len(graph.Tasks)),
	}
	for i, task := range graph.Tasks {
		uiGraph.Tasks[i] = taskui.Task{
			Name:         task.Name,
			Dependencies: task.Dependencies,
			WaitFor:      task.WaitFor,
		}
	}
	var source taskui.StateSource
	if snapshot != nil {
		source = func() []taskui.State {
			raw := snapshot()
			out := make([]taskui.State, len(raw))
			for i, state := range raw {
				out[i] = taskui.State{
					Name:      state.Name,
					Status:    state.Status,
					StartedAt: state.StartedAt,
					EndedAt:   state.EndedAt,
					ExitCode:  state.ExitCode,
				}
			}
			return out
		}
	}
	return taskui.Run(ctx, cancel, child, uiGraph, in, out, source)
}

func Commands(loaders *secrets.Registry, provider runtimeport.Provider) []*cobra.Command {
	service := tasks.Service{Provider: provider, Loaders: loaders, UI: taskUIAdapter{}}
	return []*cobra.Command{command(service), processWorker()}
}
func command(service tasks.Service) *cobra.Command {
	opts := tasks.Options{UI: "auto"}
	var list, dry, verbose bool
	cmd := &cobra.Command{Use: "run [task]", Args: cobra.ArbitraryArgs, Example: "  one run\n  one run build -p web\n  one run test -p api\n  one run build --dry-run", RunE: func(cmd *cobra.Command, args []string) (resultErr error) {
		dash := cmd.ArgsLenAtDash()
		if dash >= 0 {
			opts.Arguments = args[dash:]
			args = args[:dash]
		}
		if len(args) > 1 {
			return i18n.Errorf("tasks.one_name")
		}
		if len(args) == 1 {
			opts.Name = args[0]
		}
		w, err := execution.ResolveWorkspace(cmd.Context())
		if err != nil {
			return err
		}
		if list || opts.Name == "" {
			if len(opts.Arguments) > 0 {
				return i18n.Errorf("tasks.one_name")
			}
			catalog, err := tasks.VisibleCatalog(w)
			if err != nil {
				return err
			}
			selected := map[string]bool{}
			if len(opts.Projects) > 0 {
				names, err := w.SelectProjects(opts.Projects)
				if err != nil {
					return err
				}
				for _, name := range names {
					selected[name] = true
				}
			}
			visible := []tasks.Task{}
			for _, task := range catalog {
				if len(selected) == 0 || selected[task.Project] {
					visible = append(visible, task)
				}
			}
			if output.IsStructured() {
				output.Emit(tasks.MarshalCatalog(visible))
			} else {
				renderCatalog(cmd.OutOrStdout(), visible, verbose)
			}
			return nil
		}
		if err := tasks.ValidateOptions(opts); err != nil {
			return err
		}
		ctx := cmd.Context()
		defer func() {
			if ctx.Err() != nil {
				resultErr = &process.ExitStatus{Code: process.ExitCode(context.Cause(ctx))}
			}
		}()
		if !dry {
			fmt.Fprintln(cmd.ErrOrStderr(), i18n.T("tasks.preparing"))
		}
		plan, err := tasks.NewPlan(w, opts)
		if err != nil {
			return err
		}
		if dry {
			output.Emit(plan)
			return nil
		}
		opts.Structured = output.IsStructured()
		result, err := service.Execute(ctx, w, plan, opts, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr())
		if result != nil {
			output.Emit(result)
		}
		return err
	}}
	cmd.Flags().StringArrayVarP(&opts.Projects, "project", "p", nil, "")
	cmd.Flags().StringVar(&opts.Environment, "env", "", "")
	cmd.Flags().StringVar(&opts.UI, "ui", "auto", "")
	cmd.Flags().BoolVar(&opts.Force, "force", false, "")
	cmd.Flags().BoolVar(&dry, "dry-run", false, "")
	cmd.Flags().BoolVar(&list, "list", false, "")
	cmd.Flags().BoolVar(&verbose, "verbose", false, "")
	for _, name := range []string{"project", "env", "ui", "force", "dry-run", "list", "verbose"} {
		i18ncobra.MarkFlagUsage(cmd, name, "tasks.flag."+strings.ReplaceAll(name, "-", "_"))
	}
	i18ncobra.MarkShort(cmd, "tasks.run.short")
	i18ncobra.MarkLong(cmd, "tasks.run.long")
	return cmd
}
