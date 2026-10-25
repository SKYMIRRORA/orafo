//go:build !linux

package media

import (
	"context"
	"orafo/internal/domain"
	"os/exec"
)

func videoEnhancementCommand(context.Context, string, string, []string) (*exec.Cmd, error) {
	return nil, domain.E("capability_unavailable", "AI视频处理要求Linux进程组和硬资源限制")
}
