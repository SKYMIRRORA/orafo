//go:build linux

package media

import (
	"context"
	"os/exec"
	"syscall"
	"time"
)

func videoEnhancementCommand(ctx context.Context, limiter, binary string, args []string) (*exec.Cmd, error) {
	// AI inference needs a larger address space than the read-only video probe.
	a := []string{"--cpu=600:600", "--as=8589934592:8589934592", "--fsize=104857600:104857600", "--nproc=128:128", "--", binary}
	a = append(a, args...)
	c := exec.CommandContext(ctx, limiter, a...)
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	c.Cancel = func() error {
		if c.Process == nil {
			return nil
		}
		return syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
	}
	c.WaitDelay = 2 * time.Second
	return c, nil
}
