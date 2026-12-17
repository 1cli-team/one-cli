package servecmd

import (
	"errors"
	"fmt"
	"io"
	"sync"

	"github.com/pkg/browser"
	"github.com/spf13/cobra"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/i18ncobra"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/output"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/bootstrap"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	skillsmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/skills"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
	"github.com/torchstellar-team/one-cli/services/dashboard"
)

type result struct {
	Schema string `json:"schema"`
	URL    string `json:"url"`
}

func (r result) RenderTTY(w io.Writer) { fmt.Fprintln(w, r.URL) }

var browserStreamsOnce sync.Once

func Commands(deps bootstrap.Dependencies, plugins ...dashboard.Plugin) []*cobra.Command {
	var host string
	var port int
	var open bool
	cmd := &cobra.Command{Use: "serve", Args: i18ncobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		ctx := cmd.Context()
		creationSvc := deps.Creation
		if creationSvc != nil {
			cloned := *creationSvc
			if installer, ok := cloned.Skills.(skillsmodule.Installer); ok {
				installer.Progress = nil
				cloned.Skills = installer
			}
			creationSvc = &cloned
		}
		opts := dashboard.MuxOpts{
			CreationService:    creationSvc,
			EnvironmentService: deps.Environments,
			WorkspaceService:   deps.Workspaces,
			RegistryService:    deps.Registry,
			Plugins:            plugins,
		}
		entryID := ""
		root, err := workspace.WalkUpToManifest("")
		if err == nil {
			entry, e := deps.Registry.Observe(ctx, root, "serve")
			if e != nil {
				return e
			}
			entryID = entry.EntryID
			opts.WorkspaceRoot = root
		} else {
			var coded interface{ ErrorCode() string }
			if !errors.As(err, &coded) || coded.ErrorCode() != string(cliErrors.NOT_ONE_PROJECT) {
				return err
			}
			db, err := localdb.Open(ctx)
			if err != nil {
				return err
			}
			if err := db.Close(); err != nil {
				return err
			}
		}
		var openWG sync.WaitGroup
		defer openWG.Wait()
		return dashboard.Run(ctx, opts, host, port, entryID, func(link string) {
			output.Emit(result{"one-cli/serve/v1", link})
			if open && output.IsTTY() {
				browserStreamsOnce.Do(func() {
					browser.Stdout = io.Discard
					browser.Stderr = io.Discard
				})
				errOut := cmd.ErrOrStderr()
				openWG.Add(1)
				go func() {
					defer openWG.Done()
					if e := browser.OpenURL(link); e != nil {
						fmt.Fprintln(errOut, i18n.T("serve.open_failed"))
					}
				}()
			}
		})
	}}
	i18ncobra.MarkShort(cmd, "serve.short")
	cmd.Flags().StringVar(&host, "host", "127.0.0.1", i18n.T("serve.host"))
	cmd.Flags().IntVar(&port, "port", 0, i18n.T("serve.port"))
	cmd.Flags().BoolVar(&open, "open", true, i18n.T("serve.open"))
	for _, name := range []string{"host", "port", "open"} {
		i18ncobra.MarkFlagUsage(cmd, name, "serve."+name)
	}
	return []*cobra.Command{cmd}
}
