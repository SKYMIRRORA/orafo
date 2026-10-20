package harness

import (
	"encoding/json"
	"strings"
	"testing"
)

func authorPromptFixture() PromptDefinition {
	return PromptDefinition{ID: "prompt", Version: 3, Title: "文字模板", Status: "draft", Modality: "text", CapabilityID: "text.generate", Variables: []Variable{{Name: "task.value", Type: "text", Required: true}}, Bindings: map[string]Binding{"task.value": {Value: "你好🌅"}}, Sections: []Section{{ID: "expression", Role: "user", Content: "前🌊{{task.value}}后", Required: true}}}
}
func TestPromptAuthorRequiredAndUnicodeSourceMap(t *testing.T) {
	p := authorPromptFixture()
	r, issues := CompilePromptAuthor(p, "目标", nil, nil)
	if len(issues) != 0 {
		t.Fatal(issues)
	}
	if r.Messages[0].Content != "前🌊你好🌅后" {
		t.Fatal(r.Messages)
	}
	found := false
	for _, s := range r.DetailedSources {
		if s.Variable == "task.value" {
			found = true
			if s.Start != 2 || s.End != 5 {
				t.Fatalf("not Unicode half-open span: %+v", s)
			}
		}
	}
	if !found {
		t.Fatal("missing map")
	}
	p.Bindings["task.value"] = Binding{Value: "  "}
	_, issues = CompilePromptAuthor(p, "目标", nil, nil)
	if len(issues) == 0 || issues[0].FieldPath != "/bindings/task.value" {
		t.Fatal(issues)
	}
	delete(p.Bindings, "task.value")
	checks := PromptCompilerChecks(p, "目标", nil, nil)
	if checks[0].Passed || !checks[1].Passed {
		t.Fatal(checks)
	}
}
func TestPromptAuthorTypedFalseZeroNestedAndDefaults(t *testing.T) {
	p := authorPromptFixture()
	p.Variables = []Variable{{Name: "task.zero", Type: "number-with-unit", Unit: "seconds", Required: true}, {Name: "task.no", Type: "boolean", Required: true}, {Name: "task.list", Type: "list", Required: true, Schema: &PromptValueSchema{Items: &PromptValueSchema{Type: "text", Required: true}}}, {Name: "task.meta", Type: "structured-data", Schema: &PromptValueSchema{Properties: map[string]PromptValueSchema{"name": {Type: "text", Required: true}}}}}
	p.Sections[0].Content = "{{task.zero}} / {{task.no}} / {{task.list}} / {{task.meta}}"
	p.Bindings = map[string]Binding{"task.zero": {Value: float64(0), Unit: "seconds"}, "task.no": {Value: false}, "task.list": {Value: []any{"完整句"}}, "task.meta": {Value: map[string]any{"name": "原文"}}}
	_, issues := CompilePromptAuthor(p, "目标", nil, nil)
	if len(issues) > 0 {
		t.Fatal(issues)
	}
	p.Bindings["task.list"] = Binding{Value: []any{"好", false}}
	_, issues = CompilePromptAuthor(p, "目标", nil, nil)
	found := false
	for _, d := range issues {
		if d.FieldPath == "/bindings/task.list/1" {
			found = true
		}
	}
	if !found {
		t.Fatal(issues)
	}
	p = authorPromptFixture()
	p.Variables[0].Default = &Binding{Value: "默认"}
	delete(p.Bindings, "task.value")
	r, issues := CompilePromptAuthor(p, "目标", nil, nil)
	if len(issues) > 0 {
		t.Fatal(issues)
	}
	if r.DetailedSources[1].Source != "definition.default:task.value" {
		t.Fatal(r.DetailedSources)
	}
	if _, exists := p.Bindings["task.value"]; exists {
		t.Fatal("compiler changed authored binding")
	}
}
func TestPromptAuthorRejectsUnsupportedSourcesAndAuthority(t *testing.T) {
	for _, kind := range []string{"region-ref", "asset-ref", "object-ref", "time-range"} {
		p := authorPromptFixture()
		p.Variables[0].Type = kind
		p.Bindings["task.value"] = Binding{Value: map[string]any{"id": "source", "revision": float64(1)}}
		_, issues := CompilePromptAuthor(p, "目标", nil, nil)
		if len(issues) == 0 {
			t.Fatal("unresolved source accepted", kind)
		}
	}
	p := authorPromptFixture()
	p.Sections[0].Role = "system"
	p.Sections[0].Trusted = true
	_, issues := CompilePromptAuthor(p, "目标", nil, nil)
	if len(issues) == 0 {
		t.Fatal("trusted flag upgraded authority")
	}
	p = authorPromptFixture()
	p.Sections[0].Content = "{{task.value}} {{ process.exit() }}"
	_, issues = CompilePromptAuthor(p, "目标", nil, nil)
	if len(issues) == 0 {
		t.Fatal("expression accepted")
	}
	p = authorPromptFixture()
	p.Bindings["task.value"] = Binding{Value: "原文 {{不是代码}}"}
	_, issues = CompilePromptAuthor(p, "目标", nil, nil)
	if len(issues) > 0 {
		t.Fatal("user material interpreted as template", issues)
	}
}
func TestPromptAuthorImmutableRenderAndInputHash(t *testing.T) {
	p := authorPromptFixture()
	r, _ := CompilePromptAuthor(p, "目标", nil, nil)
	before := string(marshal(r))
	p.Bindings["task.value"] = Binding{Value: "改动"}
	after, _ := CompilePromptAuthor(p, "目标", nil, nil)
	if r.Hash == after.Hash || string(marshal(r)) != before {
		t.Fatal("old render changed")
	}
	p = authorPromptFixture()
	sanitized := sanitizeAuthoredPrompt(p)
	raw, _ := json.Marshal(sanitized)
	if strings.Contains(string(raw), "domain:") {
		t.Fatal("spoofed source retained")
	}
}

func TestPromptAuthorCandidateNameUsesFrozenVersion(t *testing.T) {
	run := Run{Prompt: PromptDefinition{Title: "雾岛／开场🌅", Version: 99}, FrozenPrompt: &FrozenPrompt{ResolvedRevision: 4}}
	if got := promptCandidateFilename(run); got != "雾岛／开场🌅 · 发布 v4 · 候选.md" {
		t.Fatal(got)
	}
	run.Prompt.Title = "目录/模板\\短片:" + strings.Repeat("🌅", 200)
	got := promptCandidateFilename(run)
	if strings.ContainsAny(got, "/\\") || len([]byte(got)) >= 300 || !strings.HasSuffix(got, " · 发布 v4 · 候选.md") {
		t.Fatal(got)
	}
}
