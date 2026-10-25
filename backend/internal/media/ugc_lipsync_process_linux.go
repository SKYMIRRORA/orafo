//go:build linux

package media

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

func ugcLipsyncCommand(ctx context.Context, limiter, binary string, args []string) (*exec.Cmd, error) {
	a := []string{"--cpu=600:600", "--as=17179869184:17179869184", "--fsize=104857600:104857600", "--nproc=128:128", "--", binary}
	a = append(a, args...)
	cmd := exec.CommandContext(ctx, limiter, a...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}
