//go:build linux

package media

import (
	"context"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

func referenceCommand(ctx context.Context, limiter, binary string, cpu int, args []string) (*exec.Cmd, error) {
	a := []string{"--cpu=" + strconv.Itoa(cpu) + ":" + strconv.Itoa(cpu), "--as=1073741824:1073741824", "--fsize=134217728:134217728", "--", binary}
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
