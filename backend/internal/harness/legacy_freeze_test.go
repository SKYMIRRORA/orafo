package harness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestHarnessLegacySurfaceFrozen locks HA-02 legacy filenames so new product
// call sites are not silently added without updating the freeze doc.
func TestHarnessLegacySurfaceFrozen(t *testing.T) {
	allowed := map[string]bool{
		"method_install_legacy.go":           true,
		"method_install_legacy_list.go":      true,
		"method_install_legacy_list_test.go": true,
		"node_conversation_legacy.go":        true,
		"legacy_freeze_test.go":              true,
	}
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.Contains(name, "legacy") {
			continue
		}
		found++
		if !allowed[name] {
			t.Fatalf("unexpected legacy surface file %s; update docs/ops/harness-legacy-freeze.md and this allowlist deliberately", name)
		}
	}
	if found < 4 {
		t.Fatalf("expected frozen legacy files present, found %d", found)
	}
	root := filepath.Join("..", "..")
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.Contains(path, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		if strings.Contains(string(b), "orafo/internal/harness/legacy") {
			t.Errorf("forbidden import of harness/legacy in %s before split lands", path)
		}
		return nil
	})
}
