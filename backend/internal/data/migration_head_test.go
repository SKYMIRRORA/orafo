package data

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestMigrationHeadIsHighestAppliedFile(t *testing.T) {
	store := testStore(t)
	head, err := store.MigrationHead(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	best, bestN := "", -1
	entries, err := os.ReadDir(filepath.Join("..", "..", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".sql") {
			continue
		}
		number, conv := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if conv != nil || number < bestN {
			continue
		}
		best, bestN = name, number
	}
	if head != best || best == "" {
		t.Fatalf("库里的迁移头 %s，目录最大号 %s", head, best)
	}
}
