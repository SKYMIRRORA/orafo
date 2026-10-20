package uploads

import (
	"strings"
	"testing"
)

func TestImportRelativePathRejectsEscapesAndKeepsDirectory(t *testing.T) {
	for _, value := range []string{"", "/etc/passwd", `C:\Users\private\原件.png`, `\\host\share\a`, "a/../b", "./a", "a//b", "a/", "a\x00b", "a\nb", "a\rb", "a:b", strings.Repeat("层/", 32) + "a", strings.Repeat("名", 256), strings.Repeat(strings.Repeat("名", 80)+"/", 26) + "a"} {
		if got, err := NormalizeRelativePath(value); err == nil || got != "" {
			t.Errorf("unsafe path accepted: %q", value)
		}
	}
	for original, want := range map[string]string{`项目\外景\林间.png`: "项目/外景/林间.png", "林间.png": "林间.png", "片段/v1.2/..safe.png": "片段/v1.2/..safe.png"} {
		if got, err := NormalizeRelativePath(original); err != nil || got != want {
			t.Errorf("relative path changed: %q => %q %v", original, got, err)
		}
	}
}
