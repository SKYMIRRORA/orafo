//go:build !linux

package media

import (
	"context"
	"orafo/internal/domain"
	"os/exec"
)

func referenceCommand(context.Context, string, string, int, []string) (*exec.Cmd, error) {
	return nil, domain.E("capability_unavailable", "参考视频本地分析要求Linux进程组与prlimit硬资源限制")
}
