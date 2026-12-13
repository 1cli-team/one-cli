//go:build windows

package process

import (
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

func TestHideWindow(t *testing.T) {
	t.Parallel()

	t.Run("nil command is safe", func(t *testing.T) {
		t.Parallel()
		HideWindow(nil)
	})

	tests := []struct {
		name      string
		initial   *syscall.SysProcAttr
		wantLine  string
		wantFlags uint32
	}{
		{
			name:      "allocates SysProcAttr",
			initial:   nil,
			wantFlags: windows.CREATE_NO_WINDOW,
		},
		{
			name: "preserves CmdLine and compatible flags",
			initial: &syscall.SysProcAttr{
				CmdLine:       `cmd.exe /d /s /c "echo hi"`,
				CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
			},
			wantLine:  `cmd.exe /d /s /c "echo hi"`,
			wantFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP,
		},
		{
			name: "clears mutually exclusive DETACHED_PROCESS",
			initial: &syscall.SysProcAttr{
				CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
			},
			wantFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command("cmd.exe", "/c", "echo", "ok")
			cmd.SysProcAttr = tt.initial

			HideWindow(cmd)

			if cmd.SysProcAttr == nil {
				t.Fatal("expected SysProcAttr to be initialized")
			}
			if !cmd.SysProcAttr.HideWindow {
				t.Error("expected HideWindow to be true")
			}
			if cmd.SysProcAttr.CreationFlags != tt.wantFlags {
				t.Errorf("CreationFlags = %#x; want %#x", cmd.SysProcAttr.CreationFlags, tt.wantFlags)
			}
			if cmd.SysProcAttr.CreationFlags&windows.DETACHED_PROCESS != 0 {
				t.Error("expected DETACHED_PROCESS to be cleared")
			}
			if cmd.SysProcAttr.CmdLine != tt.wantLine {
				t.Errorf("CmdLine = %q; want %q", cmd.SysProcAttr.CmdLine, tt.wantLine)
			}
		})
	}
}

func TestTaskkillCommandHidesWindow(t *testing.T) {
	t.Parallel()

	cmd := taskkillCommand(12345)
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
}

func TestHideWindowCapturesOutput(t *testing.T) {
	t.Parallel()

	cmd := Command("cmd.exe", "/d", "/s", "/c", "echo hidden-ok")
	HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("hidden command failed: %v", err)
	}
	if got := strings.TrimSpace(string(out)); got != "hidden-ok" {
		t.Errorf("output = %q; want %q", got, "hidden-ok")
	}
}
