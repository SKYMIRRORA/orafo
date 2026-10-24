package productdev

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func fixture(t *testing.T) (*Engine, Source) {
	t.Helper()
	root := t.TempDir()
	gitCommand := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture git %v: %v %s", args, err, out)
		}
	}
	gitCommand("init", "-q")
	for path, content := range map[string]string{"web/app.ts": "export const value = 1;\n", "backend/main.go": "package main\n", "backend/go.mod": "module productdev-fixture\n\ngo 1.26.4\n", "docs/password.txt": "not-for-the-team\n"} {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	gitCommand("add", "web", "backend", "docs")
	gitCommand("-c", "user.name=Product Dev Test", "-c", "user.email=productdev@example.invalid", "-c", "core.hooksPath=", "commit", "-qm", "fixture")
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	e := &Engine{Root: root, WorkspaceID: "workspace", StateRoot: t.TempDir(), Checks: map[string]Check{
		"verify": {Program: program, Args: []string{"-test.run=^TestFixedCheckProcess$", "--", "productdev-check", "pass"}, Timeout: 10 * time.Second},
		"fail":   {Program: program, Args: []string{"-test.run=^TestFixedCheckProcess$", "--", "productdev-check", "fail"}, Timeout: 10 * time.Second},
	}}
	source, err := e.Read(context.Background(), "workspace", "web/app.ts")
	if err != nil {
		t.Fatal(err)
	}
	return e, source
}

func TestFixedCheckProcess(t *testing.T) {
	if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "productdev-check" {
		return
	}
	data, err := os.ReadFile("web/app.ts")
	if err != nil {
		fmt.Println("source unavailable")
		os.Exit(7)
	}
	if os.Getenv("ORAFO_TEST_SECRET") != "" {
		fmt.Println("secret environment leaked")
		os.Exit(8)
	}
	if err := os.WriteFile("check-ran", []byte("once"), 0600); err != nil {
		os.Exit(9)
	}
	fmt.Print(string(data))
	if os.Args[len(os.Args)-1] == "fail" {
		fmt.Println("intentional failure")
		os.Exit(3)
	}
	if os.Args[len(os.Args)-1] == "tamper" {
		if err := os.WriteFile("backend/main.go", []byte("package tampered\n"), 0600); err != nil {
			os.Exit(4)
		}
	}
	os.Exit(0)
}

func planFor(s Source) Plan {
	return Plan{ID: "action-1", WorkspaceID: "workspace", Changes: []Change{{Path: s.Path, BeforeSHA256: s.SHA256, Content: "export const value = 2;\n"}}, Checks: []string{"verify"}}
}

func TestExecuteActuallyChangesAndChecksOnlyTheIsolatedWorktree(t *testing.T) {
	e, source := fixture(t)
	t.Setenv("ORAFO_TEST_SECRET", "must-not-reach-check")
	plan := planFor(source)
	r, err := e.Execute(context.Background(), plan)
	if err != nil || r.State != "succeeded" || len(r.Checks) != 1 || r.Checks[0].ExitCode != 0 {
		t.Fatalf("execute: %+v %v", r, err)
	}
	if !strings.Contains(r.Checks[0].Output, "value = 2") || !strings.Contains(r.Diff, "+export const value = 2") {
		t.Fatalf("missing real check/diff evidence: %+v", r)
	}
	original, _ := os.ReadFile(filepath.Join(e.Root, "web", "app.ts"))
	isolated, _ := os.ReadFile(filepath.Join(r.WorktreePath, "web", "app.ts"))
	if string(original) != source.Content || string(isolated) != plan.Changes[0].Content {
		t.Fatal("root was changed or isolated edit did not happen")
	}
	if err := os.Remove(filepath.Join(r.WorktreePath, "check-ran")); err != nil {
		t.Fatal(err)
	}
	replay, err := e.Execute(context.Background(), plan)
	if err != nil || replay.UpdatedAt != r.UpdatedAt {
		t.Fatalf("same-plan replay changed receipt: %+v %v", replay, err)
	}
	if _, err := os.Stat(filepath.Join(r.WorktreePath, "check-ran")); !os.IsNotExist(err) {
		t.Fatal("idempotent replay ran the check again")
	}
	plan.Changes[0].Content = "different"
	if _, err := e.Execute(context.Background(), plan); err == nil {
		t.Fatal("same ID accepted different content")
	}
}

func TestPreservesDirtySourceAndPreflightsAllChanges(t *testing.T) {
	e, source := fixture(t)
	other, err := e.Read(context.Background(), "workspace", "backend/main.go")
	if err != nil {
		t.Fatal(err)
	}
	plan := planFor(source)
	plan.Changes = append(plan.Changes, Change{Path: other.Path, BeforeSHA256: strings.Repeat("0", 64), Content: "package changed\n"})
	r, err := e.Execute(context.Background(), plan)
	if err != nil || r.State != "blocked" || len(r.ChangedFiles) != 0 || r.WorktreePath != "" {
		t.Fatalf("CAS must block before any writes: %+v %v", r, err)
	}
	path := filepath.Join(e.Root, "web", "app.ts")
	if err := os.WriteFile(path, []byte("another author's work\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Read(context.Background(), "workspace", "web/app.ts"); err == nil {
		t.Fatal("dirty target was offered for overwrite")
	}
	plan = planFor(source)
	plan.ID = "dirty-target"
	r, err = e.Execute(context.Background(), plan)
	if err != nil || r.State != "blocked" {
		t.Fatalf("dirty target not blocked: %+v %v", r, err)
	}
	actual, _ := os.ReadFile(path)
	if string(actual) != "another author's work\n" {
		t.Fatal("another author work was overwritten")
	}
}

func TestReadRejectsScopeTraversalSecretsAndUntrackedFiles(t *testing.T) {
	e, _ := fixture(t)
	paths, err := e.List(context.Background(), "workspace", "docs")
	if err != nil || len(paths) != 0 {
		t.Fatalf("sensitive filename appeared in source listing: %v %v", paths, err)
	}
	paths, err = e.List(context.Background(), "workspace", "web")
	if err != nil || len(paths) != 1 || paths[0] != "web/app.ts" {
		t.Fatalf("tracked source listing unavailable: %v %v", paths, err)
	}
	paths, err = e.Files(context.Background(), "workspace")
	if err != nil || len(paths) != 3 {
		t.Fatalf("full source catalog: %v %v", paths, err)
	}
	for _, path := range []string{"../web/app.ts", "web/../app.ts", "web\\app.ts", "web/app.ts\x00", "web//app.ts", ".git/config", "docs/password.txt", "web/.env.json", "web/new.ts", "backend/private-key.json", "docs/picture.png"} {
		if _, err := e.Read(context.Background(), "workspace", path); err == nil {
			t.Errorf("accepted protected path %q", path)
		}
	}
	if _, err := e.Read(context.Background(), "other", "web/app.ts"); err == nil {
		t.Fatal("cross-workspace read accepted")
	}
	nested := filepath.Join(e.Root, "docs", "nested")
	if err := os.MkdirAll(filepath.Join(nested, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "code.ts"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Read(context.Background(), "workspace", "docs/nested/code.ts"); err == nil {
		t.Fatal("nested repository accepted")
	}
}

func TestFailedCheckRetainsRealChangesAndFailureReceipt(t *testing.T) {
	e, source := fixture(t)
	plan := planFor(source)
	plan.Checks = []string{"fail", "verify"}
	r, err := e.Execute(context.Background(), plan)
	if err != nil || r.State != "failed" || len(r.Checks) != 1 || r.Checks[0].ExitCode != 3 || !strings.Contains(r.Checks[0].Output, "intentional failure") {
		t.Fatalf("failed check evidence missing: %+v %v", r, err)
	}
	if r.Diff == "" || r.WorktreePath == "" || len(r.ChangedFiles) != 1 {
		t.Fatal("failed check discarded changes or evidence")
	}
	inspected, err := e.Inspect(context.Background(), "workspace", plan.ID)
	if err != nil || inspected.State != "failed" || inspected.PlanHash != r.PlanHash {
		t.Fatalf("durable receipt unavailable: %+v %v", inspected, err)
	}
}

func TestUnrecognizedChecksAndEscapingCheckDirectoryNeverRun(t *testing.T) {
	for _, check := range []string{"not-configured", "bad-directory"} {
		t.Run(check, func(t *testing.T) {
			e, source := fixture(t)
			e.Checks["bad-directory"] = Check{Program: "git", Args: []string{"status"}, Dir: "../"}
			plan := planFor(source)
			plan.Checks = []string{check}
			r, err := e.Execute(context.Background(), plan)
			if err != nil || r.State != "blocked" || len(r.Checks) != 0 || r.WorktreePath != "" {
				t.Fatalf("untrusted check accepted: %+v %v", r, err)
			}
		})
	}
}

func TestCheckCannotSilentlyChangeOtherTrackedFiles(t *testing.T) {
	e, source := fixture(t)
	check := e.Checks["verify"]
	check.Args = append([]string{}, check.Args...)
	check.Args[len(check.Args)-1] = "tamper"
	e.Checks["tamper"] = check
	plan := planFor(source)
	plan.Checks = []string{"tamper"}
	r, err := e.Execute(context.Background(), plan)
	if err != nil || r.State != "blocked" || !strings.Contains(r.Error, "outside the admitted plan") || len(r.Checks) != 1 || r.Checks[0].ExitCode != 0 {
		t.Fatalf("unexpected check mutation went unreported: %+v %v", r, err)
	}
}

func TestWriterLockAndInterruptedOriginalAreNotRedispatched(t *testing.T) {
	e, source := fixture(t)
	plan := planFor(source)
	dir, err := e.stateDir(e.Root, "workspace", plan.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(filepath.Dir(dir), "writer.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := lockExecutionFile(f); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Execute(context.Background(), plan); err == nil {
		t.Fatal("concurrent writer entered")
	}
	unlockExecutionFile(f)
	_ = f.Close()
	raw, _ := json.Marshal(plan)
	r := Receipt{ID: plan.ID, State: "running", PlanHash: digest(raw), ChangedFiles: []string{}, Checks: []CheckResult{}}
	if err := saveReceipt(dir, &r); err != nil {
		t.Fatal(err)
	}
	recovered, err := e.Execute(context.Background(), plan)
	if err != nil || recovered.State != "unknown" || len(recovered.Checks) != 0 || recovered.WorktreePath != "" {
		t.Fatalf("interrupted work was redispatched: %+v %v", recovered, err)
	}
}

func TestBoundedCombinedOutput(t *testing.T) {
	w := &boundedWriter{limit: 10}
	if n, err := w.Write([]byte(strings.Repeat("x", 100))); err != nil || n != 100 {
		t.Fatal("writer should consume all bytes without blocking the process")
	}
	if value := w.String(); !strings.HasPrefix(value, strings.Repeat("x", 10)) || !strings.Contains(value, "truncated") || len(value) > 50 {
		t.Fatalf("unbounded output %q", value)
	}
}

func TestFixedGoCheckUsesTrustedCacheWithEmptyHome(t *testing.T) {
	e, _ := fixture(t)
	name := "go"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	program := filepath.Join(runtime.GOROOT(), "bin", name)
	cmd := exec.Command(program, "env", "GOCACHE")
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	cache := strings.TrimSpace(string(raw))
	e.Checks["go-test"] = Check{Program: program, Args: []string{"test", "-mod=readonly", "./..."}, Dir: "backend", Env: []string{"GOCACHE=" + cache}, Timeout: 30 * time.Second}
	source, err := e.Read(context.Background(), "workspace", "backend/main.go")
	if err != nil {
		t.Fatal(err)
	}
	plan := Plan{ID: "compile-the-real-change", WorkspaceID: "workspace", Changes: []Change{{Path: source.Path, BeforeSHA256: source.SHA256, Content: "package main\n\nfunc productTeamValue() int { return 2 }\n"}}, Checks: []string{"go-test"}}
	r, err := e.Execute(context.Background(), plan)
	if err != nil || r.State != "succeeded" || len(r.Checks) != 1 || !strings.Contains(r.Checks[0].Output, "productdev-fixture") {
		t.Fatalf("real fixed Go check failed: %+v %v", r, err)
	}
}

func TestCoverageRejectsInvalidTypeScriptWithOnlyAnUnrelatedGoCheck(t *testing.T) {
	e, source := fixture(t)
	e.RequireCoverage = true
	check := e.Checks["verify"]
	check.Covers, check.Extensions = []string{"backend/internal/domain/"}, []string{"go"}
	e.Checks["go-domain"] = check
	plan := planFor(source)
	plan.Changes[0].Content = "export const = ;\n"
	plan.Checks = []string{"go-domain"}
	r, err := e.Execute(context.Background(), plan)
	if err != nil || r.State != "blocked" || len(r.Checks) != 0 || r.WorktreePath != "" || !strings.Contains(r.Error, "do not cover") {
		t.Fatalf("an unrelated Go check accepted invalid TypeScript: %+v %v", r, err)
	}
	for _, example := range []struct {
		check Check
		path  string
		want  bool
	}{
		{Check{Covers: []string{"web/"}, Extensions: []string{".TS"}}, "web/app.ts", true},
		{Check{Covers: []string{"web/"}, Extensions: []string{"ts"}}, "web/app.css", false},
		{Check{Covers: []string{"web"}, Extensions: []string{"ts"}}, "web-other/app.ts", false},
		{Check{Covers: []string{"../web"}, Extensions: []string{"ts"}}, "web/app.ts", false},
	} {
		if got := checkCovers(example.check, example.path); got != example.want {
			t.Errorf("coverage %q: got %v want %v", example.path, got, example.want)
		}
	}
}

func TestGuardPreventsWritesAndStopsBeforeTheNextCheck(t *testing.T) {
	t.Run("before source writes", func(t *testing.T) {
		e, source := fixture(t)
		r, err := e.ExecuteGuarded(context.Background(), planFor(source), func(context.Context) error { return errors.New("original action paused") })
		if err != nil || r.State != "blocked" || len(r.ChangedFiles) != 0 || len(r.Checks) != 0 {
			t.Fatalf("guard failed to prevent source writes: %+v %v", r, err)
		}
		raw, err := os.ReadFile(filepath.Join(r.WorktreePath, filepath.FromSlash(source.Path)))
		if err != nil || string(raw) != source.Content {
			t.Fatalf("guard changed isolated source: %s %v", raw, err)
		}
	})
	t.Run("between checks and idempotent replay", func(t *testing.T) {
		e, source := fixture(t)
		plan := planFor(source)
		plan.Checks = []string{"verify", "verify"}
		calls := 0
		guard := func(context.Context) error {
			calls++
			if calls == 3 {
				return errors.New("original action deferred after the first check")
			}
			return nil
		}
		r, err := e.ExecuteGuarded(context.Background(), plan, guard)
		if err != nil || r.State != "blocked" || len(r.Checks) != 1 || r.Checks[0].ExitCode != 0 || !strings.Contains(r.Diff, "value = 2") || calls != 3 {
			t.Fatalf("pause did not stop subsequent checks: %+v calls=%d %v", r, calls, err)
		}
		_, err = e.ExecuteGuarded(context.Background(), plan, func(context.Context) error { t.Error("receipt replay called guard"); return nil })
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestRealSourceSyntaxCheckRejectsInvalidTypeScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is required for the trusted source syntax checker")
	}
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("source syntax operator script path unavailable")
	}
	script := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", "scripts", "check-product-sources.mjs"))
	for _, example := range []struct{ name, content, state string }{
		{"valid", "export const value = 2;\n", "succeeded"},
		{"invalid", "export const = ;\n", "failed"},
	} {
		t.Run(example.name, func(t *testing.T) {
			e, source := fixture(t)
			e.RequireCoverage = true
			e.Checks["source-syntax"] = Check{Program: node, Args: []string{script}, Covers: []string{"web/", "packages/", "scripts/", "docs/"}, Extensions: []string{"ts", "tsx", "js", "jsx", "mjs", "cjs", "css", "json", "md"}, Timeout: 20 * time.Second}
			plan := planFor(source)
			plan.Checks = []string{"source-syntax"}
			plan.Changes[0].Content = example.content
			r, err := e.Execute(context.Background(), plan)
			if err != nil || r.State != example.state || len(r.Checks) != 1 || !strings.Contains(r.Checks[0].Output, "source-syntax web/app.ts") {
				t.Fatalf("actual source syntax result: %+v %v", r, err)
			}
		})
	}
}
