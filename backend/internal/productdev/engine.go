// Package productdev executes bounded product-team edits in retained, isolated
// Git worktrees. It never merges, commits, deploys, or chooses shell commands.
// DEV-ONLY / operator tool: not part of production API billing surface; see docs/ops/productdev-dev-only.md.
package productdev

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const maxSourceBytes = 256 * 1024
const maxOutputBytes = 16 * 1024

type Engine struct {
	Root            string
	WorkspaceID     string
	StateRoot       string
	Checks          map[string]Check
	RequireCoverage bool
	mu              sync.Mutex
}

// Check is trusted operator configuration, never supplied by the model.
type Check struct {
	Program    string
	Args       []string
	Dir        string
	Env        []string
	Covers     []string
	Extensions []string
	Timeout    time.Duration
}

type Change struct {
	Path         string `json:"path"`
	BeforeSHA256 string `json:"beforeSha256"`
	Content      string `json:"content"`
}

type Plan struct {
	ID          string   `json:"id"`
	WorkspaceID string   `json:"workspaceId"`
	Changes     []Change `json:"changes"`
	Checks      []string `json:"checks"`
}

type Source struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Content string `json:"content"`
}

type CheckResult struct {
	Name     string `json:"name"`
	ExitCode int    `json:"exitCode"`
	Output   string `json:"output"`
}

type Receipt struct {
	ID           string        `json:"id"`
	State        string        `json:"state"`
	PlanHash     string        `json:"planHash"`
	BaseCommit   string        `json:"baseCommit,omitempty"`
	WorktreePath string        `json:"worktreePath,omitempty"`
	ChangedFiles []string      `json:"changedFiles"`
	Checks       []CheckResult `json:"checks"`
	Diff         string        `json:"diff,omitempty"`
	Error        string        `json:"error,omitempty"`
	UpdatedAt    string        `json:"updatedAt"`
}

func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func (e *Engine) root(ctx context.Context, workspace string) (string, error) {
	if e.WorkspaceID == "" || workspace != e.WorkspaceID || !filepath.IsAbs(e.Root) {
		return "", errors.New("product development workspace binding unavailable")
	}
	root, err := filepath.EvalSymlinks(e.Root)
	if err != nil {
		return "", errors.New("product development repository unavailable")
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return "", err
	}
	out, err := git(ctx, root, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", errors.New("product development requires a Git repository")
	}
	actual, err := filepath.EvalSymlinks(strings.TrimSpace(out))
	if err != nil || !samePath(actual, root) {
		return "", errors.New("product development binding must name the repository root")
	}
	return root, nil
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func sourcePath(path string) error {
	if path == "" || len(path) > 300 || strings.ContainsAny(path, "\\:\x00\r\n") || filepath.IsAbs(path) || filepath.ToSlash(filepath.Clean(path)) != path {
		return errors.New("invalid repository-relative source path")
	}
	parts := strings.Split(path, "/")
	if len(parts) < 2 || !oneOf(parts[0], "backend", "web", "packages", "scripts", "docs") {
		return errors.New("source path is outside the development allowlist")
	}
	for _, part := range parts {
		lower := strings.ToLower(part)
		if part == "" || part == "." || part == ".." || strings.HasPrefix(part, ".") || oneOf(lower, "node_modules", "evidence", "vendor", "dist", "build", "coverage", "fixtures-private") || strings.Contains(lower, "secret") || strings.Contains(lower, "credential") || strings.Contains(lower, "private-key") {
			return errors.New("protected source path")
		}
	}
	ext := strings.ToLower(filepath.Ext(path))
	if !oneOf(ext, ".go", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".css", ".md", ".json", ".yaml", ".yml", ".html", ".mod", ".sum", ".sql", ".txt") {
		return errors.New("source file type is not allowed")
	}
	base := strings.ToLower(filepath.Base(path))
	if oneOf(base, "session.json", "sessions.json", "token.json", "tokens.json", "service-account.json") || strings.HasSuffix(base, ".env") || strings.Contains(base, "password") {
		return errors.New("sensitive source filename")
	}
	return nil
}

func safeFile(root, path string) (string, error) {
	if err := sourcePath(path); err != nil {
		return "", err
	}
	full := filepath.Join(root, filepath.FromSlash(path))
	cur := root
	parts := strings.Split(path, "/")
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil {
			return "", errors.New("tracked source file unavailable")
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("symbolic source paths are not allowed")
		}
		if i < len(parts)-1 {
			if !info.IsDir() {
				return "", errors.New("source parent is not a directory")
			}
			if _, err := os.Lstat(filepath.Join(cur, ".git")); err == nil {
				return "", errors.New("nested repositories are not allowed")
			}
		} else if !info.Mode().IsRegular() || info.Size() > maxSourceBytes {
			return "", errors.New("source must be a bounded regular file")
		}
	}
	resolved, err := filepath.EvalSymlinks(full)
	if err != nil || !samePath(resolved, full) {
		return "", errors.New("source path resolution changed")
	}
	return full, nil
}

func readSource(ctx context.Context, root, path string, clean bool) (Source, error) {
	full, err := safeFile(root, path)
	if err != nil {
		return Source{}, err
	}
	stage, err := git(ctx, root, "ls-files", "--stage", "--error-unmatch", "--", path)
	if err != nil || !strings.HasPrefix(stage, "100") {
		return Source{}, errors.New("only tracked regular source files are allowed")
	}
	if clean {
		status, err := git(ctx, root, "status", "--porcelain=v1", "--untracked-files=no", "--", path)
		if err != nil || status != "" {
			return Source{}, errors.New("target has local changes; preserve the existing author work")
		}
	}
	raw, err := os.ReadFile(full)
	if err != nil || len(raw) > maxSourceBytes || !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
		return Source{}, errors.New("source is not bounded UTF-8 text")
	}
	return Source{Path: path, SHA256: digest(raw), Content: string(raw)}, nil
}

func (e *Engine) Read(ctx context.Context, workspace, path string) (Source, error) {
	root, err := e.root(ctx, workspace)
	if err != nil {
		return Source{}, err
	}
	return readSource(ctx, root, path, true)
}

// List returns bounded source-path metadata, never arbitrary repository files.
func (e *Engine) List(ctx context.Context, workspace, prefix string) ([]string, error) {
	root, err := e.root(ctx, workspace)
	if err != nil {
		return nil, err
	}
	if prefix == "" {
		prefix = "web"
	}
	if !oneOf(prefix, "backend", "web", "packages", "scripts", "docs") {
		return nil, errors.New("source listing requires an allowed top-level directory")
	}
	raw, err := git(ctx, root, append([]string{"ls-files", "-z", "--"}, sourceSpecs(prefix)...)...)
	if err != nil {
		return nil, errors.New("tracked source listing unavailable")
	}
	out := []string{}
	for _, path := range strings.Split(raw, "\x00") {
		if sourcePath(path) == nil {
			out = append(out, path)
		}
		if len(out) >= 300 {
			break
		}
	}
	return out, nil
}

// Files supplies a bounded planner catalog. A partial catalog is returned with
// an explicit error when it exceeds 1000 paths; callers must expose that gap.
func (e *Engine) Files(ctx context.Context, workspace string) ([]string, error) {
	root, err := e.root(ctx, workspace)
	if err != nil {
		return nil, err
	}
	raw, err := git(ctx, root, append([]string{"ls-files", "-z", "--"}, sourceSpecs("backend", "web", "packages", "scripts", "docs")...)...)
	if err != nil {
		return nil, errors.New("tracked source catalog unavailable")
	}
	out := []string{}
	total := 0
	for _, path := range strings.Split(raw, "\x00") {
		if sourcePath(path) != nil {
			continue
		}
		total++
		if len(out) < 1000 {
			out = append(out, path)
		}
	}
	if total > len(out) {
		return out, fmt.Errorf("source catalog coverage limited to %d of %d paths; use the per-directory listing to narrow the scope", len(out), total)
	}
	return out, nil
}

func sourceSpecs(dirs ...string) []string {
	out := []string{}
	for _, dir := range dirs {
		for _, ext := range []string{"go", "ts", "tsx", "js", "jsx", "mjs", "cjs", "css", "md", "json", "yaml", "yml", "html", "mod", "sum", "sql", "txt"} {
			out = append(out, ":(glob)"+dir+"/**/*."+ext)
		}
	}
	return out
}

func (e *Engine) stateDir(root, workspace, id string) (string, error) {
	state := e.StateRoot
	if state == "" {
		state = filepath.Join(root, ".local", "product-team-executions")
	}
	if !filepath.IsAbs(state) {
		return "", errors.New("execution state directory must be absolute")
	}
	return filepath.Join(state, digest([]byte(workspace))[:24], digest([]byte(id))), nil
}

func (e *Engine) Execute(ctx context.Context, plan Plan) (Receipt, error) {
	return e.execute(ctx, plan, nil)
}

// ExecuteGuarded preserves ordinary idempotence, and rechecks current authority
// before writing isolated source and before starting each fixed check.
func (e *Engine) ExecuteGuarded(ctx context.Context, plan Plan, guard func(context.Context) error) (Receipt, error) {
	return e.execute(ctx, plan, guard)
}

func (e *Engine) execute(ctx context.Context, plan Plan, guard func(context.Context) error) (Receipt, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	root, err := e.root(ctx, plan.WorkspaceID)
	if err != nil {
		return Receipt{}, err
	}
	if plan.ID == "" || len(plan.ID) > 200 || len(plan.Changes) == 0 || len(plan.Changes) > 8 || len(plan.Checks) == 0 || len(plan.Checks) > 6 {
		return Receipt{}, errors.New("execution requires an identity, bounded changes and fixed checks")
	}
	raw, _ := json.Marshal(plan)
	planHash := digest(raw)
	dir, err := e.stateDir(root, plan.WorkspaceID, plan.ID)
	if err != nil {
		return Receipt{}, err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return Receipt{}, err
	}
	lockPath := filepath.Join(filepath.Dir(dir), "writer.lock")
	lock, err := os.OpenFile(lockPath, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return Receipt{}, errors.New("execution writer lock unavailable")
	}
	if err := lockExecutionFile(lock); err != nil {
		_ = lock.Close()
		return Receipt{}, errors.New("another execution owns the repository writer lock; inspect its original receipt")
	}
	defer func() { unlockExecutionFile(lock); _ = lock.Close() }()
	if old, err := loadReceipt(dir); err == nil {
		if old.PlanHash != planHash {
			return old, errors.New("original execution identity has a different plan")
		}
		if old.State == "running" {
			old.State, old.Error = "unknown", "execution was interrupted; inspect the retained worktree and checks, do not redispatch"
			if err := saveReceipt(dir, &old); err != nil {
				return old, err
			}
		}
		return old, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return Receipt{}, errors.New("original execution receipt is unreadable; no work dispatched")
	}
	r := Receipt{ID: plan.ID, State: "running", PlanHash: planHash, ChangedFiles: []string{}, Checks: []CheckResult{}}
	if err := saveReceipt(dir, &r); err != nil {
		return r, err
	}
	fail := func(state string, err error) (Receipt, error) {
		r.State, r.Error = state, err.Error()
		if saveErr := saveReceipt(dir, &r); saveErr != nil {
			return r, saveErr
		}
		return r, nil
	}
	seen := map[string]bool{}
	for _, c := range plan.Changes {
		key := strings.ToLower(c.Path)
		if seen[key] || len(c.Content) > maxSourceBytes || !utf8.ValidString(c.Content) || strings.IndexByte(c.Content, 0) >= 0 {
			return fail("blocked", errors.New("duplicate source path or invalid replacement text"))
		}
		seen[key] = true
		source, err := readSource(ctx, root, c.Path, true)
		if err != nil {
			return fail("blocked", err)
		}
		if c.BeforeSHA256 != source.SHA256 {
			return fail("blocked", errors.New("source SHA-256 changed; regenerate against the current source"))
		}
		if c.Content == source.Content {
			return fail("blocked", errors.New("replacement makes no source change"))
		}
	}
	for _, name := range plan.Checks {
		check, ok := e.Checks[name]
		if !ok || check.Program == "" || strings.ContainsAny(check.Program, "\r\n\x00") {
			return fail("blocked", errors.New("check is not in the operator command allowlist"))
		}
		if err := checkDir(check.Dir); err != nil {
			return fail("blocked", err)
		}
		for _, value := range check.Env {
			parts := strings.SplitN(value, "=", 2)
			if len(parts) != 2 || !oneOf(parts[0], "GOPATH", "GOCACHE", "GOMODCACHE", "GOROOT", "NODE_PATH") || !filepath.IsAbs(parts[1]) {
				return fail("blocked", errors.New("only absolute trusted dependency-cache environment paths are allowed"))
			}
		}
	}
	if e.RequireCoverage {
		for _, change := range plan.Changes {
			covered := false
			for _, name := range plan.Checks {
				if checkCovers(e.Checks[name], change.Path) {
					covered = true
					break
				}
			}
			if !covered {
				return fail("blocked", errors.New("selected checks do not cover every changed source path and file type"))
			}
		}
	}
	base, err := git(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return fail("blocked", errors.New("repository HEAD unavailable"))
	}
	r.BaseCommit = strings.TrimSpace(base)
	r.WorktreePath = filepath.Join(dir, "worktree")
	if err := saveReceipt(dir, &r); err != nil {
		return r, err
	}
	if _, err = git(ctx, root, "-c", "core.hooksPath=", "worktree", "add", "--detach", r.WorktreePath, r.BaseCommit); err != nil {
		return fail("blocked", errors.New("isolated Git worktree could not be created"))
	}
	// Recheck every source in both trees before writing any replacement. Root
	// edits that race the worktree creation never get overwritten or imported.
	for _, c := range plan.Changes {
		original, er := readSource(ctx, root, c.Path, true)
		isolated, ie := readSource(ctx, r.WorktreePath, c.Path, true)
		if er != nil || ie != nil || original.SHA256 != c.BeforeSHA256 || isolated.SHA256 != c.BeforeSHA256 {
			return fail("blocked", errors.New("source changed while isolating the plan"))
		}
	}
	if guard != nil {
		if err := guard(ctx); err != nil {
			return fail("blocked", err)
		}
	}
	for _, c := range plan.Changes {
		full, err := safeFile(r.WorktreePath, c.Path)
		if err != nil {
			return fail("blocked", err)
		}
		info, err := os.Stat(full)
		if err != nil {
			return fail("failed", errors.New("isolated source unavailable before write"))
		}
		if err := os.WriteFile(full, []byte(c.Content), info.Mode().Perm()); err != nil {
			return fail("failed", errors.New("isolated source write failed"))
		}
		r.ChangedFiles = append(r.ChangedFiles, c.Path)
	}
	if err := saveReceipt(dir, &r); err != nil {
		return r, err
	}
	for _, name := range plan.Checks {
		if guard != nil {
			if err := guard(ctx); err != nil {
				captureDiff(ctx, &r)
				return fail("blocked", err)
			}
		}
		result := runCheck(ctx, r.WorktreePath, name, e.Checks[name])
		r.Checks = append(r.Checks, result)
		if err := saveReceipt(dir, &r); err != nil {
			return r, err
		}
		if result.ExitCode != 0 {
			captureDiff(ctx, &r)
			return fail("failed", fmt.Errorf("check %s failed; retained changes require follow-up", name))
		}
	}
	changed, err := git(ctx, r.WorktreePath, "diff", "--name-only", "-z", "--no-ext-diff", "--no-textconv", "--")
	if err != nil {
		return fail("unknown", errors.New("final changed-file audit unavailable; inspect the original worktree"))
	}
	for _, path := range strings.Split(changed, "\x00") {
		if path != "" && !seen[strings.ToLower(path)] {
			captureDiff(ctx, &r)
			return fail("blocked", errors.New("check changed a tracked file outside the admitted plan"))
		}
	}
	captureDiff(ctx, &r)
	r.State = "succeeded"
	if err := saveReceipt(dir, &r); err != nil {
		return r, err
	}
	return r, nil
}

// Inspect only reads the original durable receipt; it never reruns a check.
func (e *Engine) Inspect(ctx context.Context, workspace, id string) (Receipt, error) {
	root, err := e.root(ctx, workspace)
	if err != nil {
		return Receipt{}, err
	}
	dir, err := e.stateDir(root, workspace, id)
	if err != nil {
		return Receipt{}, err
	}
	return loadReceipt(dir)
}

func checkCovers(check Check, path string) bool {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	typeCovered := false
	for _, allowed := range check.Extensions {
		if ext == strings.ToLower(strings.TrimPrefix(allowed, ".")) {
			typeCovered = true
			break
		}
	}
	if !typeCovered {
		return false
	}
	for _, prefix := range check.Covers {
		prefix = strings.TrimSuffix(prefix, "/")
		if prefix == "" || checkDir(prefix) != nil || !oneOf(strings.Split(prefix, "/")[0], "backend", "web", "packages", "scripts", "docs") {
			continue
		}
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return true
		}
	}
	return false
}

func checkDir(dir string) error {
	if dir == "" || dir == "." {
		return nil
	}
	if filepath.IsAbs(dir) || strings.ContainsAny(dir, "\\:\x00\r\n") || filepath.ToSlash(filepath.Clean(dir)) != dir || strings.HasPrefix(dir, "../") || dir == ".." {
		return errors.New("operator check directory must stay inside the worktree")
	}
	return nil
}

func runCheck(ctx context.Context, root, name string, check Check) CheckResult {
	duration := check.Timeout
	if duration <= 0 || duration > 5*time.Minute {
		duration = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, duration)
	defer cancel()
	cmd := exec.CommandContext(ctx, check.Program, check.Args...)
	cmd.Dir = filepath.Join(root, filepath.FromSlash(check.Dir))
	cmd.Env = safeEnvironment()
	// Checks have an empty local home rather than inheriting the developer's
	// dotfiles, package-registry credentials or cloud command configuration.
	home := filepath.Join(root, ".product-team-check-home")
	if err := os.MkdirAll(home, 0700); err != nil {
		return CheckResult{Name: name, ExitCode: -1, Output: "check home unavailable"}
	}
	for i, value := range cmd.Env {
		key := strings.SplitN(value, "=", 2)[0]
		if oneOf(strings.ToUpper(key), "HOME", "USERPROFILE", "LOCALAPPDATA") {
			cmd.Env[i] = key + "=" + home
		}
	}
	cmd.Env = append(cmd.Env, "HOME="+home, "USERPROFILE="+home, "LOCALAPPDATA="+home, "GIT_CONFIG_GLOBAL="+os.DevNull)
	cmd.Env = append(cmd.Env, check.Env...)
	cmd.WaitDelay = 2 * time.Second
	output := &boundedWriter{limit: maxOutputBytes}
	cmd.Stdout, cmd.Stderr = output, output
	err := cmd.Run()
	code := 0
	if err != nil {
		code = -1
		if exit := new(exec.ExitError); errors.As(err, &exit) {
			code = exit.ExitCode()
		}
	}
	if ctx.Err() != nil {
		_, _ = io.WriteString(output, "\ncheck timed out or was cancelled")
	}
	return CheckResult{Name: name, ExitCode: code, Output: output.String()}
}

func safeEnvironment() []string {
	out := []string{}
	for _, name := range []string{"PATH", "SystemRoot", "WINDIR", "TEMP", "TMP", "TMPDIR", "PATHEXT", "HOME", "USERPROFILE", "LOCALAPPDATA", "GOCACHE", "GOMODCACHE", "GOPATH", "GOROOT"} {
		if value, ok := os.LookupEnv(name); ok {
			out = append(out, name+"="+value)
		}
	}
	return append(out, "CI=1", "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GOPROXY=off", "GOSUMDB=off", "npm_config_offline=true", "npm_config_ignore_scripts=true")
}

func captureDiff(ctx context.Context, r *Receipt) {
	diff, err := git(ctx, r.WorktreePath, "diff", "--no-ext-diff", "--no-textconv", "--")
	if err == nil {
		r.Diff = diff
	}
}

func git(ctx context.Context, root string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root, "-c", "core.quotePath=false"}, args...)...)
	cmd.Env = safeEnvironment()
	cmd.WaitDelay = 2 * time.Second
	output := &boundedWriter{limit: 256 * 1024}
	cmd.Stdout, cmd.Stderr = output, output
	err := cmd.Run()
	return output.String(), err
}

func loadReceipt(dir string) (Receipt, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "receipt.json"))
	if err != nil {
		return Receipt{}, err
	}
	if len(raw) > 1024*1024 {
		return Receipt{}, errors.New("execution receipt exceeds limit")
	}
	var r Receipt
	err = json.Unmarshal(raw, &r)
	return r, err
}

func saveReceipt(dir string, r *Receipt) error {
	r.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".receipt-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(raw)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp, filepath.Join(dir, "receipt.json"))
}

type boundedWriter struct {
	mu        sync.Mutex
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := len(p)
	remaining := w.limit - w.buf.Len()
	if len(p) > remaining {
		p, w.truncated = p[:remaining], true
	}
	_, _ = w.buf.Write(p)
	return n, nil
}

func (w *boundedWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := strings.ToValidUTF8(w.buf.String(), "�")
	if w.truncated {
		out += "\n[output truncated]"
	}
	return out
}

func oneOf(value string, choices ...string) bool {
	for _, choice := range choices {
		if value == choice {
			return true
		}
	}
	return false
}

// CheckNames lets the planner select only the fixed local check identifiers.
func (e *Engine) CheckNames() []string {
	names := make([]string, 0, len(e.Checks))
	for name := range e.Checks {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
