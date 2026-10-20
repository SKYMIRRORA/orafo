package council

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/harness"
)

func TestDevelopmentSourceRequiresWorkspaceBindingAndDisclosesStaleProjection(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "docs", "design", "feature-progress"), 0700); err != nil {
		t.Fatal(err)
	}
	raw := `{"generatedAt":"2020-01-01T00:00:00Z","version":"0.4.0","sources":[{"path":"../../secrets.env","sha256":"dont-read"}],"modules":[{"name":"一项模块","progress":"有边界","boundary":"没有验收"}],"requirements":[{"id":"R-1020-31"}]}`
	if err := os.WriteFile(filepath.Join(root, "docs", "design", "feature-progress", "snapshot.json"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	loader := DevelopmentSource(root, "authorized-workspace")
	evidence, gaps := loader(context.Background(), data.Principal{WorkspaceID: "different"})
	if len(evidence) != 0 || len(gaps) == 0 {
		t.Fatal("development evidence crossed workspace")
	}
	evidence, gaps = loader(context.Background(), data.Principal{WorkspaceID: "authorized-workspace"})
	if len(evidence) != 2 {
		t.Fatalf("evidence=%d", len(evidence))
	}
	var freshness struct {
		Stale      bool     `json:"stale"`
		AgeExpired bool     `json:"ageExpired"`
		Missing    []string `json:"missingSourcePaths"`
	}
	if json.Unmarshal([]byte(evidence[1].Detail), &freshness) != nil || !freshness.Stale || !freshness.AgeExpired || len(freshness.Missing) != 7 || !strings.Contains(evidence[0].Detail, "有边界") {
		t.Fatal("historical doc status was promoted to current completion")
	}
	if !strings.Contains(strings.Join(gaps, " "), "过期") {
		t.Fatal("stale snapshot not disclosed")
	}
}

func TestDevelopmentFreshnessSeparatesSourceDriftFromAge(t *testing.T) {
	root := t.TempDir()
	paths := []string{"README.md", "CLAUDE.md", "AGENTS.md", "docs/design/2026-10-需求台账.md", "docs/design/2026-10-20-module-progress.md", "docs/design/2026-10-19-features-and-progress.md", "docs/design/需求与进度规范.md"}
	sources := []map[string]string{}
	for _, path := range paths {
		absolute := filepath.Join(root, filepath.FromSlash(path))
		if e := os.MkdirAll(filepath.Dir(absolute), 0700); e != nil {
			t.Fatal(e)
		}
		content := []byte("known source")
		if e := os.WriteFile(absolute, content, 0600); e != nil {
			t.Fatal(e)
		}
		sum := sha256.Sum256(content)
		sources = append(sources, map[string]string{"path": path, "sha256": hex.EncodeToString(sum[:])})
	}
	dir := filepath.Join(root, "docs", "design", "feature-progress")
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	body, _ := json.Marshal(map[string]any{"generatedAt": time.Now().UTC().Format(time.RFC3339Nano), "sources": sources})
	if e := os.WriteFile(filepath.Join(dir, "snapshot.json"), body, 0600); e != nil {
		t.Fatal(e)
	}
	loader := DevelopmentSource(root, "w")
	check := func(stale bool, mismatch, missing int) {
		t.Helper()
		evidence, _ := loader(context.Background(), data.Principal{WorkspaceID: "w"})
		var value struct {
			Stale      bool     `json:"stale"`
			AgeExpired bool     `json:"ageExpired"`
			Mismatch   []string `json:"sourceMismatchPaths"`
			Missing    []string `json:"missingSourcePaths"`
		}
		if len(evidence) < 2 || json.Unmarshal([]byte(evidence[1].Detail), &value) != nil || value.Stale != stale || value.AgeExpired || len(value.Mismatch) != mismatch || len(value.Missing) != missing {
			t.Fatalf("freshness=%+v", value)
		}
	}
	check(false, 0, 0)
	if e := os.WriteFile(filepath.Join(root, "README.md"), []byte("updated"), 0600); e != nil {
		t.Fatal(e)
	}
	check(true, 1, 0)
	if e := os.Remove(filepath.Join(root, "AGENTS.md")); e != nil {
		t.Fatal(e)
	}
	check(true, 1, 1)
}

func TestDevelopmentGitDoesNotInventProjectTestOutcome(t *testing.T) {
	root := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"add", "--", "tracked.txt"}} {
		if args[0] == "add" {
			if e := os.WriteFile(filepath.Join(root, "tracked.txt"), []byte("change"), 0600); e != nil {
				t.Fatal(e)
			}
		}
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		if output, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("git fixture: %v %s", e, output)
		}
	}
	evidence, _ := DevelopmentSource(root, "w")(context.Background(), data.Principal{WorkspaceID: "w"})
	if len(evidence) != 1 || evidence[0].ID != "development.git" {
		t.Fatalf("evidence=%+v", evidence)
	}
	var value struct {
		Changed      int    `json:"trackedChanged"`
		Build        bool   `json:"observerPerformedBuild"`
		Tests        bool   `json:"observerPerformedTests"`
		ProjectBuild string `json:"projectBuildEvidence"`
		ProjectTest  string `json:"projectTestEvidence"`
	}
	if json.Unmarshal([]byte(evidence[0].Detail), &value) != nil || value.Changed != 1 || value.Build || value.Tests || value.ProjectBuild != "not_collected" || value.ProjectTest != "not_collected" {
		t.Fatalf("observer outcome became project outcome: %+v", value)
	}
}

func TestLargestDeclaredDiscussionCompilesWithinRuntimeLimit(t *testing.T) {
	r := fixtureReport()
	for _, turn := range turns()[:13] {
		r.Discussion = append(r.Discussion, data.CouncilDiscussion{AgentID: turn.AgentID, Phase: turn.Phase, State: "succeeded", RunID: turnID(r.ID, turn), Text: strings.Repeat("说", 6000)})
	}
	for i := 0; i < 3; i++ {
		r.Signals = append(r.Signals, data.CouncilSignal{CouncilSignalInput: data.CouncilSignalInput{ID: "another", Body: strings.Repeat("问", 5900)}})
	}
	r.Development = []data.CouncilEvidence{{ID: "development.progress", Detail: strings.Repeat("进", 5000), ObservedAt: time.Now().Format(time.RFC3339)}}
	instructions, material, _, err := prompt(r, turns()[13])
	if err != nil {
		t.Fatal(err)
	}
	render, err := harness.Compile(harness.PromptDefinition{ID: "test", Sections: []harness.Section{{ID: "policy", Role: "system", Trusted: true, Content: instructions}}}, material, nil, 24000)
	if err != nil {
		t.Fatal(err)
	}
	if render.EstimatedTokens >= 24000 {
		t.Fatalf("tokens=%d", render.EstimatedTokens)
	}
	var parsed struct {
		Opinions []data.CouncilDiscussion `json:"opinions"`
	}
	if json.Unmarshal([]byte(material), &parsed) != nil || len(parsed.Opinions) != 13 {
		t.Fatal("synthesis omitted a participant")
	}
}
