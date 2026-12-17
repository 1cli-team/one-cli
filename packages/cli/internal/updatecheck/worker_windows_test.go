//go:build windows

package updatecheck

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestDetachWorkerUsesHiddenConsole(t *testing.T) {
	t.Parallel()

	cmd := exec.Command("one.exe", workerCommand, `C:\one.exe`, "42")
	detachWorker(cmd)

	if cmd.SysProcAttr == nil {
		t.Fatal("expected SysProcAttr to be set")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Error("expected HideWindow to be true")
	}
	wantFlags := uint32(windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP)
	if cmd.SysProcAttr.CreationFlags != wantFlags {
		t.Errorf("CreationFlags = %#x; want %#x", cmd.SysProcAttr.CreationFlags, wantFlags)
	}
	if cmd.SysProcAttr.CreationFlags&windows.DETACHED_PROCESS != 0 {
		t.Error("DETACHED_PROCESS must not be set because child probes inherit no console and flash a window")
	}
}

func TestProbeCommandHidesWindow(t *testing.T) {
	t.Parallel()

	cmd := probeCommand(context.Background(), `C:\one.exe`)
	if cmd.SysProcAttr == nil {
		t.Fatal("expected SysProcAttr to be set")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Error("expected HideWindow to be true")
	}
	if cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW == 0 {
		t.Errorf("expected CREATE_NO_WINDOW in %#x", cmd.SysProcAttr.CreationFlags)
	}
	if cmd.SysProcAttr.CreationFlags&windows.DETACHED_PROCESS != 0 {
		t.Errorf("unexpected DETACHED_PROCESS in %#x", cmd.SysProcAttr.CreationFlags)
	}
	if !slices.Contains(cmd.Env, "CI=true") {
		t.Error("expected CI=true in probe environment")
	}
}

func TestDetachedWorkerPipeAndChildProbe(t *testing.T) {
	t.Parallel()

	cmd := exec.Command(os.Args[0], "-test.run=^TestDetachedWorkerHelper$")
	cmd.Env = append(os.Environ(), "ONE_UPDATECHECK_HELPER=worker")
	detachWorker(cmd)

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe failed: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	raw, readErr := io.ReadAll(stdout)
	waitErr := cmd.Wait()
	if readErr != nil {
		t.Fatalf("read stdout failed: %v", readErr)
	}
	if waitErr != nil {
		t.Fatalf("detached worker failed: %v (output=%q)", waitErr, string(raw))
	}
	if got := strings.TrimSpace(string(raw)); got != "v1.2.3" {
		t.Errorf("worker output = %q; want %q", got, "v1.2.3")
	}
}

func TestDetachedWorkerHelper(t *testing.T) {
	switch os.Getenv("ONE_UPDATECHECK_HELPER") {
	case "worker":
		child := exec.Command(os.Args[0], "-test.run=^TestDetachedWorkerHelper$")
		child.Env = append(os.Environ(), "ONE_UPDATECHECK_HELPER=probe")
		probe := probeCommand(context.Background(), child.Path)
		probe.Args = child.Args
		probe.Env = append(probe.Env, "ONE_UPDATECHECK_HELPER=probe")
		out, err := probe.Output()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		_, _ = os.Stdout.Write(out)
		os.Exit(0)
	case "probe":
		fmt.Println("v1.2.3")
		os.Exit(0)
	}
}
