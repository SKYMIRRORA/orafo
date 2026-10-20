//go:build !linux

package comicrender

import "os/exec"

// Production validation uses the pinned Linux runtime. Other platforms can
// compile and validate requests but are not a supported rendering profile.
func configureCancellation(cmd *exec.Cmd) {}
