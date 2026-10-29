package artboard

import "os/exec"

// RunControlledProcess reuses the existing renderer's process-tree containment
// for a fixed local renderer entry point. Callers still supply a stripped env.
func RunControlledProcess(command *exec.Cmd) error { return runRendererCommand(command) }
