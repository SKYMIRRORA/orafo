//go:build !linux && !windows

package artboard

import "testing"

func rendererProcesses(t *testing.T) []string {
	t.Helper()
	t.Skip("actual renderer process containment requires Linux or Windows")
	return nil
}
