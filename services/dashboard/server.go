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
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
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
	defer localdb.Pin()()
	ln, err := net.Listen("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
	if err != nil {
		return err
	}
	defer ln.Close()
	tcpAddr := ln.Addr().(*net.TCPAddr)
	address := ln.Addr().String()
	expectedHosts := map[string]struct{}{address: {}}
	origin := "http://" + address
	if tcpAddr.Port == 80 {
		hostOnly := ip.String()
		if ip.To4() == nil {
			hostOnly = "[" + hostOnly + "]"
		}
		expectedHosts[hostOnly] = struct{}{}
		origin = "http://" + hostOnly
	}
	opts.ExpectedHosts = expectedHosts
	opts.session = &browserSession{origin: origin, ticket: rand.Text(), token: rand.Text(), proof: rand.Text(), cookieName: "one_dashboard_" + strconv.Itoa(tcpAddr.Port)}
	opts.Lifecycle = ctx
	// Keep BaseContext uncanceled so server.Shutdown(drain) gives in-flight writes
	// the full 5-second grace window instead of aborting r.Context() immediately.
	handler, stopPlugins, err := buildMux(opts)
	if err != nil {
		return err
	}
	defer stopPlugins()
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      3 * time.Minute,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	defer server.Close()
	path := "/workspaces"
	if entryID != "" {
		path += "/" + url.PathEscape(entryID)
	}
	launchURL := origin + path + "#launch=" + opts.session.ticket
	serving := make(chan error, 1)
	go func() { serving <- server.Serve(ln) }()
	if ready != nil {
		ready(launchURL)
	}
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
