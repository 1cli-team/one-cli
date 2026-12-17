package mirrorcmd

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/i18ncobra"
	"github.com/torchstellar-team/one-cli/packages/cli/internal/output"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/modules/mirror"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/i18n"
	"github.com/torchstellar-team/one-cli/packages/one-core/pkg/platform/localdb"
)

func TestCommandLifecycleWithoutMiseOrWorkspace(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ONE_HOME", t.TempDir())
	t.Setenv("PATH", t.TempDir())
	t.Chdir(t.TempDir())
	output.SetMode(output.ModeJSON)
	t.Cleanup(func() { output.SetMode(output.ModeAuto) })
	for _, args := range [][]string{{"use", "public", "--dry-run"}, {"use", "public"}, {"status"}, {"list"}, {"use", "huawei"}, {"reset"}} {
		cmd := Command()
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("%q: %v", args, err)
		}
		cfg, err := mirror.Load()
		if err != nil {
			t.Fatal(err)
		}
		if args[0] == "reset" || len(args) == 3 {
			if cfg != nil {
				t.Fatalf("unexpected configuration: %+v", cfg)
			}
		} else if args[0] == "use" && (cfg == nil || cfg.Env == nil || cfg.Env.Preset != args[1]) {
			t.Fatalf("selected configuration = %+v, want %s", cfg, args[1])
		}
	}
	if err := localdb.Set(t.Context(), "mirrors", []byte("invalid")); err != nil {
		t.Fatal(err)
	}
	cmd := Command()
	cmd.SetArgs([]string{"reset"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	db, err := localdb.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err := db.QueryRow("SELECT count(*) FROM settings").Scan(&count); err != nil || count != 0 {
		t.Fatalf("unexpected preference count %d, error %v", count, err)
	}
}

func TestMirrorHelpRefreshesBothLanguages(t *testing.T) {
	t.Cleanup(func() { _ = i18n.Init("en-US") })
	root := &cobra.Command{Use: "one"}
	cmd := Command()
	root.AddCommand(cmd)
	for _, test := range []struct{ locale, short, flag string }{
		{"en-US", "Manage download mirror presets", "Preview without changing"},
		{"zh-CN", "管理下载镜像预设", "预览变更"},
		{"en-US", "Manage download mirror presets", "Preview without changing"},
	} {
		if err := i18n.Init(test.locale); err != nil {
			t.Fatal(err)
		}
		i18ncobra.RefreshTree(root)
		use, _, _ := cmd.Find([]string{"use"})
		check, _, _ := cmd.Find([]string{"test"})
		toolUse, _, _ := cmd.Find([]string{"tools", "use"})
		envUse, _, _ := cmd.Find([]string{"env", "use"})
		if strings.Join(use.ValidArgs, ",") != "public,huawei" || strings.Join(check.ValidArgs, ",") != "public,huawei" {
			t.Fatalf("unexpected presets: use=%v test=%v", use.ValidArgs, check.ValidArgs)
		}
		if strings.Join(toolUse.ValidArgs, ",") != "gh-proxy" || strings.Join(envUse.ValidArgs, ",") != "public,huawei" {
			t.Fatalf("group presets: tools=%v env=%v", toolUse.ValidArgs, envUse.ValidArgs)
		}
		if !strings.Contains(cmd.Short, test.short) || !strings.Contains(use.Flags().Lookup("dry-run").Usage, test.flag) {
			t.Fatalf("help did not refresh to %s", test.locale)
		}
	}
}

func TestRenderCredentialBypassAndTestGroupLayout(t *testing.T) {
	t.Cleanup(func() { _ = i18n.Init("en-US") })
	for _, locale := range []string{"en-US", "zh-CN"} {
		if err := i18n.Init(locale); err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		r := &result{
			Schema: "one-cli/mirror/v2",
			Action: "status",
			Groups: map[string]string{mirror.EnvGroup: "public", mirror.ToolsGroup: "gh-proxy"},
			Entries: []mirror.Entry{
				{Group: mirror.EnvGroup, Target: "pip", URL: "https://pip.internal/simple", Source: "/tmp/pip.conf", Status: "preserved"},
				{Group: mirror.EnvGroup, Target: "uv", URL: "https://mirrors.tuna.tsinghua.edu.cn/pypi/web/simple/", Source: "preset", Status: "active"},
				{Group: mirror.ToolsGroup, Target: "process-compose", URL: "https://github.com/F1bonacc1/process-compose/releases/download", Source: "/tmp/hosts.yml", Status: "preserved", Reason: "credentials"},
			},
		}
		r.RenderTTY(&buf)
		out := buf.String()
		if !strings.Contains(out, i18n.T("mirror.target.pip")) || !strings.Contains(out, i18n.T("mirror.target.uv")) {
			t.Fatalf("%s missing split pip/uv labels:\n%s", locale, out)
		}
		if !strings.Contains(out, "https://github.com/F1bonacc1/process-compose/releases/download") {
			t.Fatalf("%s missing fallback official compose URL:\n%s", locale, out)
		}
		if strings.Contains(out, i18n.Tf("mirror.preserved", "/tmp/hosts.yml")) {
			t.Fatalf("%s used misleading explicit-config wording for credential bypass:\n%s", locale, out)
		}

		var testBuf bytes.Buffer
		testResult := &result{
			Schema: "one-cli/mirror/v2",
			Action: "test",
			Group:  mirror.EnvGroup,
			Preset: "public",
			Checks: []mirror.Check{{Group: mirror.EnvGroup, Target: "node", Kind: "metadata", Status: "ok", Milliseconds: 10}},
		}
		testResult.RenderTTY(&testBuf)
		if strings.Contains(testBuf.String(), i18n.T("mirror.group.tools")) {
			t.Fatalf("%s rendered empty tools heading for env-only test:\n%s", locale, testBuf.String())
		}
	}
}

func TestUseEnvJSONIncludesPNPMTarget(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("ONE_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	output.SetMode(output.ModeJSON)
	t.Cleanup(func() { output.SetMode(output.ModeAuto) })

	origStdout := os.Stdout
	rPipe, wPipe, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = wPipe
	defer func() { os.Stdout = origStdout }()

	cmd := Command()
	cmd.SetArgs([]string{"use", "public", "--dry-run"})
	execErr := cmd.Execute()
	wPipe.Close()
	raw, readErr := io.ReadAll(rPipe)
	rPipe.Close()
	if execErr != nil {
		t.Fatal(execErr)
	}
	if readErr != nil {
		t.Fatal(readErr)
	}
	var got result
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal %s: %v", string(raw), err)
	}
	foundPNPM := false
	for _, entry := range got.Entries {
		if entry.Target == "pnpm" && entry.URL == "npm:pnpm" {
			foundPNPM = true
		}
	}
	if !foundPNPM {
		t.Fatalf("use JSON missing pnpm entry: %+v", got.Entries)
	}
}
