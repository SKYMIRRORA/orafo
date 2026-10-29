package artboard

import (
	"os"
	"path/filepath"
	"runtime"

	"orafo/internal/domain"
)

// FixedNodeRenderer selects the deployment's native runtime, never a command
// supplied by a request, PATH or a provider environment variable. The CLI's
// existing profile validation checks the actual executable and resource hashes.
func FixedNodeRenderer(directory string) (Renderer, error) {
	if !filepath.IsAbs(directory) {
		return Renderer{}, domain.E("artboard_runtime_unavailable", "渲染器需要固定的绝对路径")
	}
	r := Renderer{NodePath: "/usr/local/bin/node", Directory: filepath.Clean(directory)}
	if runtime.GOOS == "windows" {
		r.NodePath = filepath.Join(r.Directory, "runtime", "node.exe")
		entry, err := os.Lstat(r.NodePath)
		if err != nil || !entry.Mode().IsRegular() || entry.Mode()&os.ModeSymlink != 0 {
			return Renderer{}, domain.E("artboard_runtime_unavailable", "固定的本机渲染运行程序不可用")
		}
		r.Env = windowsNodeEnv(r.NodePath)
	}
	return r, nil
}
