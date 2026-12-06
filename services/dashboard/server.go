// Package dashboard serves the embedded workspace UI and its same-origin API.
package dashboard

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/plugins/infisical/authentication"
)

// Run serves a single browser session until the caller cancels its context.
func Run(ctx context.Context, opts MuxOpts, host string, port int, entryID string, ready func(string)) error {
	if host == "localhost" {
		host = "127.0.0.1"
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return i18n.Errorf("serve.host_invalid")
	}
	if port < 0 || port > 65535 {
		return i18n.Errorf("serve.port_invalid")
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if err != nil {
		return err
	}
	defer ln.Close()
	address := ln.Addr().String()
	origin := "http://" + address
	opts.ExpectedHosts = map[string]struct{}{address: {}}
	opts.session = &browserSession{origin: origin, ticket: rand.Text(), token: rand.Text(), proof: rand.Text(), cookieName: "one_dashboard_" + strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)}
	opts.Lifecycle = ctx
	shared := authentication.NewSharedCredentialsService()
	opts.SharedCredentials = shared
	authCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); shared.Run(authCtx) }()
	defer func() { cancel(); <-done }()
	server := &http.Server{Handler: buildMux(opts), BaseContext: func(net.Listener) context.Context { return ctx }, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	defer server.Close()
	path := "/workspaces"
	if entryID != "" {
		path += "/" + url.PathEscape(entryID)
	}
	launchURL := origin + path + "#launch=" + opts.session.ticket
	serving := make(chan error, 1)
	go func() { serving <- server.Serve(ln) }()
	ready(launchURL)
	select {
	case <-ctx.Done():
		drain, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		return server.Shutdown(drain)
	case err := <-serving:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
