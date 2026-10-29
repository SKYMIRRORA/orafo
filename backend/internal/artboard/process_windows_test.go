package artboard

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func windowsTestRenderer(t *testing.T) Renderer {
	t.Helper()
	if directory := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR"); directory != "" {
		r, err := FixedNodeRenderer(directory)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	// This fixture exercises the native process/constructor boundary. Actual
	// profile and Canvas tests separately require the sealed complete bundle.
	installed, err := exec.LookPath("node")
	if err != nil {
		t.Fatal("real native Node required", err)
	}
	directory := t.TempDir()
	if err = os.Mkdir(filepath.Join(directory, "runtime"), 0700); err != nil {
		t.Fatal(err)
	}
	bytes, err := os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(directory, "runtime", "node.exe"), bytes, 0700); err != nil {
		t.Fatal(err)
	}
	r, err := FixedNodeRenderer(directory)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestWindowsFixedRendererRequiresBundleNode(t *testing.T) {
	for _, directory := range []string{"relative", t.TempDir()} {
		if _, err := FixedNodeRenderer(directory); err == nil {
			t.Fatal("unconfigured native runtime accepted", directory)
		}
	}
	r := windowsTestRenderer(t)
	if r.NodePath != filepath.Join(r.Directory, "runtime", "node.exe") {
		t.Fatal("native Node was selected outside the fixed bundle")
	}
}

func TestWindowsRendererChildEnvironmentRejectsParentHooks(t *testing.T) {
	r := windowsTestRenderer(t)
	t.Setenv("NODE_OPTIONS", "--invalid-parent-hook-must-not-run")
	t.Setenv("ORAFO_TEXT_API_KEY", "synthetic-secret-not-a-real-key")
	t.Setenv("DATABASE_URL", "synthetic-db-not-a-real-credential")
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	t.Setenv("ELECTRON_RUN_AS_NODE", "1")
	r.Directory = t.TempDir()
	if err := os.WriteFile(filepath.Join(r.Directory, "cli.mjs"), []byte("process.stdout.write(JSON.stringify(process.env));"), 0600); err != nil {
		t.Fatal(err)
	}
	output, err := r.command(context.Background(), nil)
	if err != nil {
		t.Fatal("native sanitized Node failed", err)
	}
	var raw map[string]string
	if err = json.Unmarshal(output, &raw); err != nil {
		t.Fatal(err)
	}
	actual, expected := map[string]string{}, map[string]string{}
	for key, value := range raw {
		actual[strings.ToUpper(key)] = value
	}
	for _, pair := range r.Env {
		key, value, _ := strings.Cut(pair, "=")
		expected[strings.ToUpper(key)] = value
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatal("native renderer inherited environment outside its fixed allowlist")
	}
}

type windowsChildProof struct {
	Parent uint32 `json:"parent"`
	Child  uint32 `json:"child"`
}

func awaitWindowsChildProof(t *testing.T, file string) []windows.Handle {
	t.Helper()
	var proof windowsChildProof
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		body, err := os.ReadFile(file)
		if err == nil && json.Unmarshal(body, &proof) == nil && proof.Parent != 0 && proof.Child != 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if proof.Parent == 0 || proof.Child == 0 {
		t.Fatal("owned Node descendant was not observed")
	}
	var handles []windows.Handle
	for _, pid := range []uint32{proof.Parent, proof.Child} {
		handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE, false, pid)
		if err != nil {
			t.Fatal("observed owned process did not remain alive", err)
		}
		handles = append(handles, handle)
		t.Cleanup(func() {
			// This open process handle identifies the exact observed test child,
			// even if its PID number is subsequently reused.
			if result, _ := windows.WaitForSingleObject(handle, 0); result == uint32(windows.WAIT_TIMEOUT) {
				_ = windows.TerminateProcess(handle, 1)
			}
			windows.CloseHandle(handle)
		})
	}
	return handles
}

func assertWindowsChildrenStopped(t *testing.T, handles []windows.Handle) {
	t.Helper()
	for _, handle := range handles {
		if result, err := windows.WaitForSingleObject(handle, 8000); err != nil || result != uint32(windows.WAIT_OBJECT_0) {
			t.Fatal("renderer left its owned descendant alive", result, err)
		}
	}
}

func windowsTreeCLI(t *testing.T, directory string) {
	t.Helper()
	source := `import fs from 'node:fs';import{spawn}from'node:child_process';const child=spawn(process.execPath,['-e','setInterval(()=>{},1000)'],{stdio:'ignore',detached:true,windowsHide:true});fs.writeFileSync(process.argv[2],JSON.stringify({parent:process.pid,child:child.pid}));setInterval(()=>{},1000);`
	if err := os.WriteFile(filepath.Join(directory, "cli.mjs"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestWindowsRendererCancellationStopsDetachedDescendants(t *testing.T) {
	r := windowsTestRenderer(t)
	r.Directory = t.TempDir()
	windowsTreeCLI(t, r.Directory)
	record := filepath.Join(r.Directory, "children.json")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan error, 1)
	go func() { _, err := r.command(ctx, nil, record); finished <- err }()
	handles := awaitWindowsChildProof(t, record)
	cancel()
	select {
	case err := <-finished:
		if err == nil {
			t.Fatal("cancelled renderer returned success")
		}
	case <-time.After(8 * time.Second):
		t.Fatal("native cancellation did not return within bounded grace")
	}
	assertWindowsChildrenStopped(t, handles)
}

func TestWindowsRendererJobParentHelper(t *testing.T) {
	if os.Getenv("ORAFO_RENDERER_JOB_HELPER") != "1" {
		return
	}
	r, err := FixedNodeRenderer(os.Getenv("ORAFO_TEST_JOB_BUNDLE"))
	if err != nil {
		t.Fatal(err)
	}
	r.Directory = os.Getenv("ORAFO_TEST_JOB_DIRECTORY")
	_, _ = r.command(context.Background(), nil, os.Getenv("ORAFO_TEST_JOB_RECORD"))
}

func TestWindowsRendererAbruptParentDeathStopsDescendants(t *testing.T) {
	r := windowsTestRenderer(t)
	directory := t.TempDir()
	windowsTreeCLI(t, directory)
	record := filepath.Join(directory, "children.json")
	child := exec.Command(os.Args[0], "-test.run=^TestWindowsRendererJobParentHelper$")
	child.Env = append(windowsNodeEnv(r.NodePath), "ORAFO_RENDERER_JOB_HELPER=1", "ORAFO_TEST_JOB_BUNDLE="+r.Directory, "ORAFO_TEST_JOB_DIRECTORY="+directory, "ORAFO_TEST_JOB_RECORD="+record)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill() })
	handles := awaitWindowsChildProof(t, record)
	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()
	assertWindowsChildrenStopped(t, handles)
}
