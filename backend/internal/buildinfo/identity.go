package buildinfo

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const Release = "0.4.0"
const CommandSchema = 1
const APIPrefix = "/api/v1"

// Commit, Dirty and Tagged can be set with -X at build time.
// Empty means the process looks once, from its working directory or executable, for a repo whose VERSION matches Release.
var (
	Commit string
	Dirty  string
	Tagged string
)

type Identity struct {
	Release       string `json:"release"`
	Commit        string `json:"commit"`
	Dirty         *bool  `json:"dirty"`
	MigrationHead string `json:"migrationHead"`
	Migration     string `json:"migration"`
	CommandSchema int    `json:"commandSchema"`
	APIPrefix     string `json:"apiPrefix"`
	PriceCatalog  string `json:"priceCatalog"`
	Display       string `json:"display"`
}

func Display(release, commit string, dirty *bool, tagged bool) string {
	short := ""
	if len(commit) == 12 && isHex(commit) {
		short = commit
	}
	if dirty != nil && *dirty {
		if short != "" {
			return release + "-dev+" + short + ".dirty"
		}
		return release + "-dev.dirty"
	}
	if dirty != nil && !*dirty && tagged && short != "" {
		return release
	}
	if dirty != nil && !*dirty && short != "" {
		return release + "-dev+" + short
	}
	return release + "-dev"
}

func isHex(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

var (
	once     sync.Once
	snapshot Identity
)

func Snapshot() Identity {
	once.Do(func() { snapshot = observe() })
	return snapshot
}

func observe() Identity {
	release := Release
	commit := Commit
	var dirty *bool
	tagged := Tagged == "true"
	if Commit == "" || Dirty == "" {
		if root, ok := findRepo(); ok {
			if Commit == "" {
				commit = gitCommit(root)
			}
			if Dirty == "" {
				dirty = gitDirty(root)
			}
			if Tagged == "" && dirty != nil && !*dirty && commit != "" {
				tagged = gitTagged(root, release)
			}
		}
	}
	if Commit != "" {
		commit = Commit
		if len(commit) > 12 && isHex(commit[:12]) {
			commit = commit[:12]
		}
	}
	if Dirty == "true" || Dirty == "false" {
		value := Dirty == "true"
		dirty = &value
	}
	return Identity{
		Release:       release,
		Commit:        commit,
		Dirty:         dirty,
		Migration:     "unavailable",
		CommandSchema: CommandSchema,
		APIPrefix:     APIPrefix,
		Display:       Display(release, commit, dirty, tagged),
	}
}

func findRepo() (string, bool) {
	starts := []string{}
	if cwd, err := os.Getwd(); err == nil {
		starts = append(starts, cwd)
	}
	if exe, err := os.Executable(); err == nil {
		starts = append(starts, filepath.Dir(exe))
	}
	seen := map[string]bool{}
	for _, start := range starts {
		dir := start
		for hop := 0; hop < 8; hop++ {
			if seen[dir] {
				break
			}
			seen[dir] = true
			body, err := os.ReadFile(filepath.Join(dir, "VERSION"))
			if err == nil && strings.TrimSpace(string(body)) == Release {
				if _, err = os.Stat(filepath.Join(dir, ".git")); err == nil {
					return dir, true
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return "", false
}

func git(root string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", root}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GCM_INTERACTIVE=Never")
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func gitCommit(root string) string {
	full, err := git(root, "rev-parse", "HEAD")
	if err != nil || len(full) != 40 || !isHex(full) {
		return ""
	}
	return full[:12]
}

func gitDirty(root string) *bool {
	out, err := git(root, "status", "--porcelain")
	if err != nil {
		return nil
	}
	value := out != ""
	return &value
}

func gitTagged(root, release string) bool {
	out, err := git(root, "tag", "--points-at", "HEAD")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == "v"+release {
			return true
		}
	}
	return false
}
