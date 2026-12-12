package process

import (
	"os"
	"os/exec"
	"time"
)

func CancelProcessTree(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		_ = taskkillCommand(cmd.Process.Pid).Run()
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = 5 * time.Second
}
