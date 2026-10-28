package artboard

import (
	"os/exec"
	"syscall"
	"time"
)

func configureCancellation(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
}

func runRendererCommand(cmd *exec.Cmd) error {
	configureCancellation(cmd)
	return cmd.Run()
}
