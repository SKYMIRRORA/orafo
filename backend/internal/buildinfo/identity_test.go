package buildinfo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReleaseMatchesVersionFile(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("找不到测试文件路径")
	}
	body, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(body)) != Release {
		t.Fatalf("VERSION %q，Release %q", strings.TrimSpace(string(body)), Release)
	}
}

func TestDisplayMatchesSharedCases(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("找不到测试文件路径")
	}
	body, err := os.ReadFile(filepath.Join(filepath.Dir(file), "..", "..", "..", "scripts", "lib", "release-display-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Release string `json:"release"`
		Commit  string `json:"commit"`
		Dirty   *bool  `json:"dirty"`
		Tagged  bool   `json:"tagged"`
		Display string `json:"display"`
	}
	if err = json.Unmarshal(body, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 5 {
		t.Fatal("显示串样例少了")
	}
	for _, item := range cases {
		if got := Display(item.Release, item.Commit, item.Dirty, item.Tagged); got != item.Display {
			t.Fatalf("%+v 得到 %s", item, got)
		}
	}
}
