package authcmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/pkg/browser"
	"github.com/spf13/cobra"

	"github.com/torchstellar-team/one-cli/packages/cli/internal/i18ncobra"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/output"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/prompt"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	authentication "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical/authentication"
	session "github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical/session"
)

func Commands() []*cobra.Command {
	var site string
	var noBrowser bool
	login := &cobra.Command{Use: "login", Short: i18n.T("auth.login.short"), Long: i18n.T("auth.login.tip"), Args: i18ncobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		manual := noBrowser || (!c.Flags().Changed("no-browser") && isSSH())
		if manual && !output.CanPrompt() {
			return i18n.Errorf("auth.login.terminal_required")
		}
		ctx, cancel := context.WithTimeout(c.Context(), 10*time.Minute)
		defer cancel()
		a, e := session.Start(ctx, site)
		if e != nil {
			return e
		}
		defer func() {
			a.Cancel()
			_, _ = a.Wait()
		}()
		if !manual {
			fmt.Fprintf(c.ErrOrStderr(), i18n.T("auth.login.browser"), a.URL)
			if err := browser.OpenURL(a.URL); err != nil {
				if !output.CanPrompt() {
					return i18n.Errorf("auth.login.browser_failed", err)
				}
				manual = true
			}
		}
		if manual {
			fmt.Fprintf(c.ErrOrStderr(), i18n.T("auth.login.remote"), a.URL)
			promptCtx, stopPrompt := context.WithCancel(ctx)
			defer stopPrompt()
			go func() {
				_, _ = a.Wait()
				stopPrompt()
			}()
			token, err := prompt.PasswordContext(promptCtx, i18n.T("auth.login.browser_token"), nil)
			if _, resultErr, done := a.Result(); done {
				// A local browser or SSH tunnel may still deliver the callback.
				if resultErr != nil {
					return resultErr
				}
			} else if err != nil {
				if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					return i18n.Errorf("auth.login_timeout")
				}
				return err
			} else if err := a.SubmitBrowserToken(token); err != nil {
				return err
			}
		}
		info, e := a.Wait()
		if e != nil {
			return e
		}
		fmt.Fprintln(c.ErrOrStderr(), i18n.T("auth.shared_preparing"))
		shared := authentication.PrepareAfterLogin(c.Context(), info)
		if shared.Status == "failed" {
			fmt.Fprintln(c.ErrOrStderr(), i18n.Tf("auth.shared_failed", shared.Error))
		}
		output.Emit(struct {
			session.Info
			SharedCredentials authentication.SharedCredentialsState `json:"sharedCredentials"`
		}{info, shared})
		return nil
	}}
	i18ncobra.MarkShort(login, "auth.login.short")
	i18ncobra.MarkLong(login, "auth.login.tip")
	login.Flags().StringVar(&site, "site-url", session.DefaultSiteURL, i18n.T("auth.flag.site"))
	login.Flags().BoolVar(&noBrowser, "no-browser", false, i18n.T("auth.flag.no_browser"))
	i18ncobra.MarkFlagUsage(login, "site-url", "auth.flag.site")
	i18ncobra.MarkFlagUsage(login, "no-browser", "auth.flag.no_browser")
	who := &cobra.Command{Use: "whoami", Short: i18n.T("auth.whoami.short"), Args: i18ncobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		info, e := session.Status()
		if e != nil {
			return e
		}
		output.Emit(info)
		return nil
	}}
	i18ncobra.MarkShort(who, "auth.whoami.short")
	logout := &cobra.Command{Use: "logout", Short: i18n.T("auth.logout.short"), Args: i18ncobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		if e := session.Logout(); e != nil {
			return e
		}
		output.Emit(map[string]any{"loggedIn": false})
		return nil
	}}
	i18ncobra.MarkShort(logout, "auth.logout.short")
	return []*cobra.Command{login, who, logout}
}

func isSSH() bool {
	return os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_CLIENT") != "" || os.Getenv("SSH_TTY") != ""
}
