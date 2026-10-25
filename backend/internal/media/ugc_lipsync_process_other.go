//go:build !linux

package media

import (
	"context"
	"orafo/internal/domain"
	"os/exec"
)

func ugcLipsyncCommand(context.Context, string, string, []string) (*exec.Cmd, error) {
	return nil, domain.E("capability_unavailable", "本地口型同步需要Linux资源限制环境")
}
