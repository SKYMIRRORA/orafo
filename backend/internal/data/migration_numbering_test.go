package data

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Historical duplicate prefixes already on disk. Migrate keys by full filename,
// so these pairs are safe for existing DBs; freeze the exact sets so nobody
// adds a third file or silently renames one without an alias plan.
var frozenDuplicateMigrationPrefixes = map[string][]string{
	"004": {"004_management.sql", "004_runtime_privacy.sql"},
	"005": {"005_clip_replacements.sql", "005_runtime_authoring.sql"},
	"006": {"006_project_import.sql", "006_timeline_edit.sql"},
	"095": {"095_creation_process.sql", "095_sandbox_python.sql"},
}

var migrationFilenamePattern = regexp.MustCompile(`^([0-9]+)_[a-z0-9_]+\.sql$`)

func TestMigrationNumberingConventions(t *testing.T) {
	dir := filepath.Join("..", "..", "migrations")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	byPrefix := map[string][]string{}
	byLower := map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".sql") {
			continue
		}
		lower := strings.ToLower(name)
		if previous, exists := byLower[lower]; exists {
			t.Fatalf("migration filename collides under case folding: %s and %s", previous, name)
		}
		byLower[lower] = name

		match := migrationFilenamePattern.FindStringSubmatch(name)
		if match == nil {
			t.Fatalf("migration filename must be NNN_snake_case.sql: %s", name)
		}
		prefix := match[1]
		byPrefix[prefix] = append(byPrefix[prefix], name)
	}

	for prefix, files := range byPrefix {
		sort.Strings(files)
		frozen, knownDup := frozenDuplicateMigrationPrefixes[prefix]
		if len(files) == 1 {
			if knownDup {
				t.Fatalf("frozen duplicate prefix %s lost a file; expected %v, got %v", prefix, frozen, files)
			}
			continue
		}
		if !knownDup {
			t.Fatalf("numeric prefix %s is reused by multiple migrations (applied key is full filename, but new migrations must not reuse a prefix): %v", prefix, files)
		}
		want := append([]string(nil), frozen...)
		sort.Strings(want)
		if len(files) != len(want) {
			t.Fatalf("frozen duplicate prefix %s set changed; expected %v, got %v", prefix, want, files)
		}
		for i := range want {
			if files[i] != want[i] {
				t.Fatalf("frozen duplicate prefix %s set changed; expected %v, got %v", prefix, want, files)
			}
		}
	}

	for prefix, want := range frozenDuplicateMigrationPrefixes {
		if _, ok := byPrefix[prefix]; !ok {
			t.Fatalf("frozen duplicate prefix %s missing entirely; expected %v", prefix, want)
		}
	}

	// Sanity: highest numeric prefix should parse; helps catch empty dir regressions.
	best := -1
	for prefix := range byPrefix {
		n, err := strconv.Atoi(prefix)
		if err != nil {
			t.Fatal(err)
		}
		if n > best {
			best = n
		}
	}
	if best < 0 {
		t.Fatal("no migration SQL files found")
	}
}