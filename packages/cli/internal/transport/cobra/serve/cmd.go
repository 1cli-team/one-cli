package servecmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/pkg/browser"
	"github.com/spf13/cobra"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/bootstrap"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/core/workspace"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/output"
	"github.com/torchstellar-team/one-cli/services/dashboard"
)

type result struct {
	Schema string `json:"schema"`
	URL    string `json:"url"`
}

func (r result) RenderTTY(w io.Writer) { fmt.Fprintln(w, r.URL) }

var browserStreamsOnce sync.Once

func Commands(deps bootstrap.Dependencies) []*cobra.Command {
	var host string
	var port int
	var open bool
	cmd := &cobra.Command{Use: "serve", Args: i18n.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		ctx, cancel := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		opts := dashboard.MuxOpts{Catalog: deps.Catalog, ManifestService: deps.Manifest, CreationService: deps.Creation, EnvironmentService: deps.Environments, WorkspaceService: deps.Workspaces, RegistryService: deps.Registry}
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
	i18n.MarkShort(cmd, "serve.short")
	cmd.Flags().StringVar(&host, "host", "127.0.0.1", i18n.T("serve.host"))
	cmd.Flags().IntVar(&port, "port", 0, i18n.T("serve.port"))
	cmd.Flags().BoolVar(&open, "open", true, i18n.T("serve.open"))
	for _, name := range []string{"host", "port", "open"} {
		i18n.MarkFlagUsage(cmd, name, "serve."+name)
	}
	return []*cobra.Command{cmd}
}
