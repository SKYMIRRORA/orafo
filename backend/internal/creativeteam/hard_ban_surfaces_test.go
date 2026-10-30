package creativeteam

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHardBanProductSurfacesDocumented(t *testing.T) {
	doc := filepath.Join("..", "..", "..", "docs", "ops", "hard-ban-product-surfaces.md")
	raw, err := os.ReadFile(doc)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	for _, needle := range []string{"user_confirmed_media", "Experiment", "跨作者", "媒体"} {
		if !strings.Contains(body, needle) {
			t.Fatalf("hard-ban doc missing %q", needle)
		}
	}
}
