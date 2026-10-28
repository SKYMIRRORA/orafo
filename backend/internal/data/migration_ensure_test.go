package data

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestExpectedMigrationHeadMatchesHighestNumberedFile(t *testing.T) {
	dir := filepath.Join("..", "..", "migrations")
	got, err := ExpectedMigrationHead(dir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	best, bestN := "", -1
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".sql") {
			continue
		}
		number, conv := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if conv != nil {
			continue
		}
		if number > bestN || (number == bestN && name > best) {
			best, bestN = name, number
		}
	}
	if got != best || best == "" {
		t.Fatalf("expected head %s, got %s", best, got)
	}
}

func TestExpectedMigrationHeadMissingDir(t *testing.T) {
	if _, err := ExpectedMigrationHead(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing directory should fail")
	}
}

func TestExpectedMigrationHeadEmptyDir(t *testing.T) {
	if _, err := ExpectedMigrationHead(t.TempDir()); err == nil {
		t.Fatal("empty directory should fail")
	}
}

func TestAutoMigrateEnabled(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
		bad  bool
	}{
		{"", false, false},
		{"true", true, false},
		{"TRUE", true, false},
		{"1", true, false},
		{"false", false, false},
		{"0", false, false},
		{"maybe", false, true},
	}
	for _, tc := range cases {
		got, err := AutoMigrateEnabled(tc.raw)
		if tc.bad {
			if err == nil {
				t.Fatalf("%q should be invalid", tc.raw)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("%q => %v %v, want %v", tc.raw, got, err, tc.want)
		}
	}
}

func TestPrepareSchemaEmptyDirFailsWithoutDB(t *testing.T) {
	store := &Store{}
	if err := store.PrepareSchema(t.Context(), t.TempDir(), false); err == nil {
		t.Fatal("empty migrations dir should fail EnsureMigrated")
	}
}
