package artboard

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestArtboardPublicErrorsHideNativeDiagnostics(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("actual Node runtime required", err)
	}
	node, err = filepath.Abs(node)
	if err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=/tmp", "TMPDIR=/tmp", "TMP=/tmp", "LANG=C.UTF-8", "LC_ALL=C.UTF-8"}
	if runtime.GOOS == "windows" {
		env = windowsNodeEnv(node)
	}
	t.Setenv("NODE_OPTIONS", "--parent-hook-must-not-reach-node")
	t.Setenv("DATABASE_URL", "synthetic-private-db-not-a-real-credential")
	t.Setenv("ORAFO_TEXT_API_KEY", "synthetic-provider-secret-not-a-real-key")
	for _, kind := range []string{"raw-stack", "spawn-error", "controlled-json-code"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			witness := filepath.Join(dir, "environment.json")
			diagnostic := "Error: synthetic-private-diagnostic C:/private/secret-worktree/path.js\n    at synthetic-stack-frame:123\n"
			if kind == "controlled-json-code" {
				diagnostic = `{"code":"ARTBOARD_RUNTIME_CHANGED"}`
			}
			raw, _ := json.Marshal(diagnostic)
			source := "import fs from 'node:fs';fs.writeFileSync(process.argv[2],JSON.stringify(Object.keys(process.env).filter(k=>/^(NODE_|ORAFO_|DATABASE_URL$)/i.test(k))));process.stderr.write(" + string(raw) + ");process.exit(1);"
			if err := os.WriteFile(filepath.Join(dir, "cli.mjs"), []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			renderer := Renderer{NodePath: node, Directory: dir, Env: env}
			if kind == "spawn-error" {
				renderer.NodePath = filepath.Join(dir, "synthetic-private-missing-runtime.exe")
			}
			_, err := renderer.command(context.Background(), nil, witness)
			var public *domain.Error
			if !errors.As(err, &public) || public.Code != "artboard_render_failed" {
				t.Fatal("public render failure code was lost", err)
			}
			if kind == "controlled-json-code" {
				if public.Message != "ARTBOARD_RUNTIME_CHANGED" {
					t.Fatal("controlled diagnostic code was lost")
				}
			} else if public.Message != "固定画板渲染器执行失败" || strings.Contains(err.Error(), "synthetic-private") || strings.Contains(err.Error(), "synthetic-stack") || strings.Contains(err.Error(), dir) {
				t.Fatal("public error leaked raw stderr or private executable diagnostics")
			}
			if kind != "spawn-error" {
				bytes, err := os.ReadFile(witness)
				if err != nil {
					t.Fatal("actual Node did not execute", err)
				}
				var inherited []string
				if json.Unmarshal(bytes, &inherited) != nil || len(inherited) != 0 {
					t.Fatal("renderer received parent hooks or private credentials")
				}
			}
		})
	}
}
