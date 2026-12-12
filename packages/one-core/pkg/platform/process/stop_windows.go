package process

import (
	"os"
	"os/exec"
	"strconv"
)

func taskkillCommand(pid int) *exec.Cmd {
	cmd := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(pid))
	HideWindow(cmd)
	return cmd
}

func StopTree(parent *os.Process) error {
	_ = taskkillCommand(parent.Pid).Run()
	return parent.Kill()
}
