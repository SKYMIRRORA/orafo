package artboard

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Only the isolated Linux test container is scanned; no host/service process is queried.
func rendererProcesses(t *testing.T) []string {
	t.Helper()
	entries, e := os.ReadDir("/proc")
	if e != nil {
		t.Fatal(e)
	}
	out := []string{}
	for _, entry := range entries {
		if _, e := strconv.Atoi(entry.Name()); e != nil {
			continue
		}
		b, e := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
		if e != nil || len(b) == 0 {
			continue
		}
		line := string(b)
		if strings.Contains(line, "/opt/orafo-renderer/cli.mjs") || strings.Contains(line, "/chrome-headless-shell-linux64/chrome-headless-shell") {
			out = append(out, entry.Name()+":"+strings.ReplaceAll(line, "\x00", " "))
		}
	}
	return out
}
