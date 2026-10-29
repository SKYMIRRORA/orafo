//go:build !linux && !windows

package artboard

import "os/exec"

// Production validation uses the pinned Linux runtime. Other platforms can
// compile and validate requests but are not a supported rendering profile.
func configureCancellation(cmd *exec.Cmd) {}

func runRendererCommand(cmd *exec.Cmd) error { return cmd.Run() }
