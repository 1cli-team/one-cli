package dashboard

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"

	workspaceapp "github.com/torchstellar-team/one-cli/packages/one-core/pkg/application/workspace"
	creationmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/creation"
	environmentmodule "github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/environment"
	cliErrors "github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/errors"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

// MuxOpts supplies the core services and optional route plugins for one running Dashboard.
type MuxOpts struct {
	Lifecycle     context.Context
	ExpectedHosts map[string]struct{}
	session       *browserSession
	// WorkspaceRoot identifies the launch workspace in registry listings.
	// Scoped handlers receive the root resolved from each request's entry ID.
	WorkspaceRoot string
	// CreationService reuses the CLI template-to-project workflow.
	CreationService *creationmodule.Service
	// EnvironmentService powers workspace secret operations through injected plugin backends.
	EnvironmentService *environmentmodule.Service
	// WorkspaceService owns read-only manifest projections.
	WorkspaceService *workspaceapp.Service
	// RegistryService owns the persisted machine-local Workspace index. When
	// absent in minimal test harnesses, scoped routes fail closed instead of
	// accepting a client-supplied filesystem path.
	RegistryService *workspaceapp.RegistryService
	// Plugins contribute optional vendor routes and background lifecycle.
	Plugins []Plugin
}

func buildMux(opts MuxOpts) (http.Handler, func(), error) {
	if opts.Lifecycle == nil {
		opts.Lifecycle = context.Background()
	}
	if opts.WorkspaceService == nil {
		opts.WorkspaceService = workspaceapp.NewService()
	}
	if opts.EnvironmentService == nil {
		service, err := environmentmodule.NewService()
		if err != nil {
			return nil, nil, err
		}
		opts.EnvironmentService = service
	}
	if opts.CreationService == nil {
		observe := func(ctx context.Context, root, source string) error {
			if opts.RegistryService == nil {
				return errors.New(i18n.T("creation.workspace_observer_required"))
			}
			_, err := opts.RegistryService.Observe(ctx, root, source)
			return err
		}
		service, err := creationmodule.NewService(observe)
		if err != nil {
			return nil, nil, err
		}
		opts.CreationService = service
	}
	api := http.NewServeMux()
	api.HandleFunc("GET /project-templates", handleProjectTemplates())
	registerPreferencesRoutes(api, opts)
	registerWorkspacesRoutes(api, opts)
	registerDirectoryRoutes(api, opts)

	seenPlugins := make(map[string]bool, len(opts.Plugins))
	var stops []func()
	stopAll := func() {
		for i := len(stops) - 1; i >= 0; i-- {
			stops[i]()
		}
	}
	for _, plugin := range opts.Plugins {
		if plugin == nil || plugin.ID() == "" {
			stopAll()
			return nil, nil, fmt.Errorf("dashboard: plugin missing identity")
		}
		if seenPlugins[plugin.ID()] {
			stopAll()
			return nil, nil, fmt.Errorf("dashboard: duplicate plugin %q", plugin.ID())
		}
		seenPlugins[plugin.ID()] = true
		stop, err := plugin.Mount(opts.Lifecycle, api, RouteAPI{})
		if err != nil {
			stopAll()
			return nil, nil, err
		}
		if stop != nil {
			stops = append(stops, stop)
		}
	}

	if opts.session == nil {
		opts.session = &browserSession{ticket: rand.Text(), token: rand.Text(), proof: rand.Text(), cookieName: "one_dashboard"}
	}
	root := http.NewServeMux()
	root.Handle("/api/", opts.session.authenticate(http.StripPrefix("/api", api)))
	root.HandleFunc("POST /api/browser-session", opts.session.exchange)
	root.Handle("/", dashboardFiles())

	return hostCheck(opts, root), stopAll, nil
}

// hostCheck rejects requests whose Host header isn't in the allowlist.
// 421 Misdirected Request is the spec-correct status for "you reached us
// but the Host doesn't match what we serve" — distinguishes from generic
// 400/403 in logs.
func hostCheck(opts MuxOpts, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := opts.ExpectedHosts[r.Host]; !ok {
			setAPISecurityHeaders(w)
			writeError(w, http.StatusMisdirectedRequest, cliErrors.SERVE_BIND_FORBIDDEN,
				i18n.T("serve.host_invalid"), map[string]any{"got": r.Host})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// writeError renders an error envelope matching pkg/platform/errors's wire shape
// so the UI and HTTP clients see the same localized `{ schema, error: { ... } }`
// payload as CLI commands.
func writeError(w http.ResponseWriter, status int, code cliErrors.Code, msg string, ctx map[string]any) {
	localized := cliErrors.New(code, msg).WithContext(ctx)
	writeJSON(w, status, localized.Envelope())
}
