package mirror

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
)

func TestCheckRejectsLoginPagesAndValidatesRealContent(t *testing.T) {
	for _, tc := range []struct {
		name, target, kind, filename, content string
		code                                  int
		want                                  string
	}{
		{"login instead of archive", "go", "artifact", "", "<html>login</html>", 200, "failed"},
		{"archive", "go", "artifact", "", "\x1f\x8b\x08\x00data", 206, "ok"},
		{"bad checksum", "go", "checksum", "", "<html>login</html>", 200, "failed"},
		{"checksum", "go", "checksum", "", strings.Repeat("a", 64), 200, "ok"},
		{"node checksum filename", "node", "checksum", "node.tar.xz", strings.Repeat("a", 64) + "  wrong.tar.xz", 200, "failed"},
		{"node checksum", "node", "checksum", "node.tar.xz", strings.Repeat("a", 64) + "  node.tar.xz", 200, "ok"},
		{"mise checksum relative path", "mise", "checksum", "mise.tar.gz", strings.Repeat("a", 64) + "  ./mise.tar.gz", 200, "ok"},
		{"compose release list", "process-compose", "metadata", "", `[{"tag_name":"v1.122.0","assets":[{"name":"process-compose_darwin_arm64.tar.gz"}]}]`, 200, "ok"},
		{"compose empty list", "process-compose", "metadata", "", `[]`, 200, "failed"},
		{"registry", "npm", "metadata", "", `{"name":"pnpm","version":"12.3.4"}`, 200, "ok"},
		{"empty registry", "npm", "metadata", "", `{}`, 200, "failed"},
		{"missing", "npm", "metadata", "", "missing", 404, "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.kind == "artifact" && r.Header.Get("Range") == "" {
					t.Error("archive request is unbounded")
				}
				w.WriteHeader(tc.code)
				fmt.Fprint(w, tc.content)
			}))
			defer server.Close()
			result := checkEndpoint(context.Background(), server.Client(), probe{tc.target, tc.kind, server.URL, tc.filename})
			if result.Status != tc.want {
				t.Fatalf("got %+v, want %s", result, tc.want)
			}
		})
	}
}

func TestCheckCancellationAndTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	client := server.Client()
	client.Timeout = 20 * time.Millisecond
	r := checkEndpoint(t.Context(), client, probe{target: "npm", kind: "metadata", url: server.URL})
	if r.Status != "failed" || r.Detail == "" {
		t.Fatalf("timeout = %+v", r)
	}
}

func TestProbesCoverPaginatedComposeAndPlatformNodeExt(t *testing.T) {
	toolChecks := toolProbes(Presets(ToolsGroup)[0].Sources)
	foundPaginated := false
	for _, p := range toolChecks {
		if p.target == "process-compose" && strings.Contains(p.url, "releases?per_page=100") {
			foundPaginated = true
		}
	}
	if !foundPaginated {
		t.Fatalf("toolProbes missing paginated releases check: %+v", toolChecks)
	}
	envChecks := probes(Presets(EnvGroup)[0].Sources)
	for _, p := range envChecks {
		if p.target == "node" && p.kind == "artifact" {
			if runtime.GOOS == "darwin" && !strings.HasSuffix(p.url, ".tar.gz") {
				t.Fatalf("darwin node artifact probe = %s, want .tar.gz", p.url)
			}
		}
	}
}

func TestCheckSourcesOfficialAndCredentialDetailAndCancelledURL(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ONE_HOME", t.TempDir())
	if _, err := Select(t.Context(), EnvGroup, "public", false); err != nil {
		t.Fatal(err)
	}
	if _, err := Select(t.Context(), ToolsGroup, "gh-proxy", false); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".pip"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".pip", "pip.conf"), []byte("[global]\nindex-url = https://pip.internal/simple\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Official preset can be probed without resetting preferences.
	officialChecks, err := CheckSources(ctx, home, []string{"PATH=/bin"}, "", "official", time.Second)
	if err != context.Canceled {
		t.Fatalf("official checks err = %v, want context.Canceled", err)
	}
	if len(officialChecks) == 0 {
		t.Fatal("expected official checks")
	}
	for _, c := range officialChecks {
		if c.URL == "" {
			t.Fatalf("cancelled check missing URL: %+v", c)
		}
	}

	// Only pip is preserved (uv is active), so pypi must NOT be skipped;
	// process-compose is bypassed due to GITHUB_TOKEN and reports credential detail.
	checks, err := CheckSources(ctx, home, []string{"PATH=/bin", "GITHUB_TOKEN=example-secret"}, "", "", time.Second)
	if err != context.Canceled {
		t.Fatalf("current checks err = %v, want context.Canceled", err)
	}
	var sawPyPI, sawComposeCred bool
	for _, c := range checks {
		if c.Target == "pypi" {
			sawPyPI = true
			if c.Status == "skipped" {
				t.Fatalf("pypi check should not be skipped when uv is active: %+v", c)
			}
		}
		if c.Target == "process-compose" {
			if c.Status == "skipped" && c.Detail == i18n.T("mirror.check_credentials") {
				sawComposeCred = true
			}
		}
	}
	if !sawPyPI {
		t.Fatal("missing pypi check")
	}
	if !sawComposeCred {
		t.Fatalf("expected process-compose skipped with credential detail: %+v", checks)
	}
}
