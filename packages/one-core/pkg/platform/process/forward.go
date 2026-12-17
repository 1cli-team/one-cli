package process

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"
)

// ExitStatus preserves application exit codes without terminating the CLI before cleanup.
type ExitStatus struct{ Code int }

func (e *ExitStatus) Error() string { return "child process exited unsuccessfully" }

const forwardGracePeriod = 3 * time.Second

func RunForwarded(ctx context.Context, child *exec.Cmd) error {
	if err := child.Start(); err != nil {
		return err
	}
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	done := make(chan struct{})
	defer close(done)
	go func() {
		signaled := false
		for {
			select {
			case sig := <-signals:
				if runtime.GOOS != "windows" {
					_ = child.Process.Signal(sig)
					signaled = true
				} else {
					_ = StopTree(child.Process)
					return
				}
			case <-ctx.Done():
				if child.Cancel != nil {
					_ = child.Cancel()
					return
				}
				if runtime.GOOS == "windows" {
					_ = TerminateTree(child.Process, forwardGracePeriod)
					return
				}
				if !signaled {
					if sig := signalFromCause(context.Cause(ctx)); sig != nil {
						_ = child.Process.Signal(sig)
					} else {
						_ = TerminateTree(child.Process, forwardGracePeriod)
						return
					}
				}
				// Wait for the child to exit cleanly after the forwarded signal;
				// a second signal or grace timeout escalates to StopTree.
				timer := time.NewTimer(forwardGracePeriod)
				defer timer.Stop()
				select {
				case <-done:
				case <-signals:
					_ = StopTree(child.Process)
				case <-timer.C:
					_ = StopTree(child.Process)
				}
				return
			case <-done:
				return
			}
		}
	}()
	return WaitExitStatus(child.Wait())
}

// WaitExitStatus translates exec.ExitError (including signal exits) into ExitStatus.
func WaitExitStatus(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code := exit.ExitCode()
		if code < 0 {
			code = signalExitCode(exit)
		}
		return &ExitStatus{Code: code}
	}
	return err
}

func signalFromCause(cause error) os.Signal {
	var status *ExitStatus
	if !errors.As(cause, &status) {
		return nil
	}
	switch status.Code {
	case 130:
		return os.Interrupt
	case 143:
		return syscall.SIGTERM
	default:
		return nil
	}
}

// ExitCode preserves signal exits as well as explicit process exit statuses.
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var status *ExitStatus
	if errors.As(err, &status) {
		return status.Code
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if code := exit.ExitCode(); code >= 0 {
			return code
		}
		return signalExitCode(exit)
	}
	if errors.Is(err, context.Canceled) {
		return 130
	}
	return 1
}
