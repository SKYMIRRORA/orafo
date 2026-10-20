package domain

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"
)

func storyID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
func storyFixture() (StoryOutlineScope, StoryOutlineInput, StoryOutlineProposal, StoryOutlineDraft, string) {
	scope := StoryOutlineScope{WorkspaceID: storyID(1), ProjectID: storyID(2), BranchID: storyID(3), ActorID: storyID(4), BoardID: storyID(5), BriefID: storyID(6), ProjectRevision: 10, BranchRevision: 7, BoardRevision: 2, BriefRevision: 3, BriefDigest: strings.Repeat("a", 64)}
	input := StoryOutlineInput{SchemaVersion: 1, RunID: storyID(7), SessionID: storyID(8), BranchID: scope.BranchID, Idea: "快递员每送出一个包裹，就失去一段记忆。", BriefID: scope.BriefID, BriefRevision: scope.BriefRevision, BriefDigest: scope.BriefDigest, ReadReferences: []string{}}
	input.Budget = StoryOutlineBudget{MaxSteps: 6, MaxOutputTokens: 4096, MaxDurationSeconds: 600}
	suggestion := StoryOutlineSuggestion{SchemaVersion: 1, Title: "最后一件包裹", Synopsis: "快递员寻找被遗忘的人。", Scenes: []StoryOutlineScene{{"station", "清晨 · 驿站", "station_action", "她拿起最后一件包裹。\n标签写着：‘给明天的我’📦。"}, {"street", "午后 · 街角", "street_action", "她见到熟悉的陌生人。"}}, Shots: []StoryOutlineShot{{"label", "station", "station_action", "标签上的字", "包裹标签特写。", 2.5}, {"hand", "station", "station_action", "迟疑的手", "她放下又拿起包裹。", 6}, {"meeting", "street", "street_action", "街角相遇", "两人停下脚步。", 7.25}}, Assumptions: []string{"假设故事发生在一座虚构城市。"}}
	digest, _ := StoryOutlineInputDigest(input)
	proposal := StoryOutlineProposal{1, storyID(9), input.RunID, digest, suggestion}
	draft := StoryOutlineDraft{Revision: 1, Suggestion: storyClone(suggestion), SelectedSceneKeys: []string{"station", "street"}, SelectedShotKeys: []string{"label", "hand", "meeting"}}
	return scope, input, proposal, draft, storyID(10)
}
func storyClone[T any](v T) T {
	raw, _ := json.Marshal(v)
	var out T
	if e := json.Unmarshal(raw, &out); e != nil {
		panic(e)
	}
	return out
}
func storyCompile(t *testing.T, scope StoryOutlineScope, input StoryOutlineInput, proposal StoryOutlineProposal, draft StoryOutlineDraft, command string) StoryOutlinePlan {
	t.Helper()
	p, e := CompileStoryOutline(scope, input, proposal, draft, command)
	if e != nil {
		t.Fatal(e)
	}
	return p
}

func TestStoryOutlineDeterministicRealObjectsAndUnicodeAnchors(t *testing.T) {
	s, i, p, d, c := storyFixture()
	before := storyClone(p)
	plan := storyCompile(t, s, i, p, d, c)
	again := storyCompile(t, s, i, p, d, c)
	if !reflect.DeepEqual(plan, again) || !reflect.DeepEqual(p, before) {
		t.Fatal("non deterministic or input mutated")
	}
	if len(plan.Document.Scenes) != 2 || len(plan.Document.Proposals) != 3 || len(plan.Entities) != 4 || len(plan.BoardItems) != 4 {
		t.Fatal("unexpected object counts")
	}
	if plan.Entities[0].Content != ScriptText(plan.Document) {
		t.Fatal("projection drift")
	}
	if len(plan.Document.Confirmations) != 0 {
		t.Fatal("invented coverage confirmation")
	}
	for _, r := range plan.Document.Requirements {
		if !ScriptAnchorCurrent(plan.Document, r.Anchor) || r.Anchor.SourceScriptID != plan.ScriptDocumentID || r.Anchor.SourceBranchID != s.BranchID {
			t.Fatal("invalid Unicode anchor")
		}
	}
	for _, v := range plan.Entities {
		if v.Type != "script" && v.Type != "shot" {
			t.Fatal("invented media/reference entity")
		}
	}
	if e := ValidateScript(plan.Document); e != nil {
		t.Fatal(e)
	}
	if plan.Document.Proposals[0].DurationSeconds != 2.5 || plan.Document.Proposals[2].DurationSeconds != 7.25 {
		t.Fatal("fixed duration shell")
	}
	if plan.ExpectedRevisions[plan.ScriptDocumentID] != 0 || plan.ExpectedRevisions[s.BoardID] != s.BoardRevision {
		t.Fatal("missing identity/revision fences")
	}
	raw, _ := json.Marshal(plan)
	decoded, e := DecodeStoryOutlinePlan(raw)
	if e != nil {
		t.Fatal(e)
	}
	if e = ValidateStoryOutlinePlan(decoded, s, i, p, d, c); e != nil {
		t.Fatal(e)
	}
}

func TestStoryOutlineEditingSelectionAndOrderPreserveIdentity(t *testing.T) {
	s, i, p, d, c := storyFixture()
	original := storyCompile(t, s, i, p, d, c)
	d.Revision++
	d.Suggestion.Synopsis = "她决定保留这段记忆。"
	d.Suggestion.Scenes[0].Action = "包裹写着：回家。📦"
	d.Suggestion.Shots[1].DurationSeconds = 9
	d.SelectedSceneKeys = []string{"station"}
	d.SelectedShotKeys = []string{"hand"}
	plan := storyCompile(t, s, i, p, d, c)
	if len(plan.Document.Scenes) != 1 || len(plan.Document.Proposals) != 1 || plan.Document.Proposals[0].DurationSeconds != 9 || plan.Document.Proposals[0].TargetEntityID != original.Document.Proposals[1].TargetEntityID {
		t.Fatal("selected edit did not land exactly")
	}
	if plan.Digest == original.Digest || plan.DraftDigest == original.DraftDigest || plan.ProposalDigest != original.ProposalDigest {
		t.Fatal("provenance digest wrong")
	}
	d.Suggestion.Scenes[0], d.Suggestion.Scenes[1] = d.Suggestion.Scenes[1], d.Suggestion.Scenes[0]
	d.SelectedSceneKeys = []string{"street", "station"}
	d.SelectedShotKeys = []string{"meeting", "hand"}
	d.Suggestion.Shots[0], d.Suggestion.Shots[2] = d.Suggestion.Shots[2], d.Suggestion.Shots[0]
	ordered := storyCompile(t, s, i, p, d, c)
	if ordered.Document.Scenes[0].ID != original.Document.Scenes[1].ID || ordered.Document.Scenes[0].Number != "1" || ordered.Document.Proposals[0].TargetEntityID != original.Document.Proposals[2].TargetEntityID {
		t.Fatal("reordering changed identity")
	}
	other := storyCompile(t, s, i, p, d, storyID(11))
	if other.ScriptEntityID == plan.ScriptEntityID {
		t.Fatal("new command reused business identity")
	}
}

func TestStoryOutlineRejectsStructuralAndDurationErrors(t *testing.T) {
	cases := map[string]func(*StoryOutlineSuggestion){"no-scenes": func(v *StoryOutlineSuggestion) { v.Scenes = nil }, "no-shots": func(v *StoryOutlineSuggestion) { v.Shots = nil }, "duplicate-key": func(v *StoryOutlineSuggestion) { v.Shots[0].LocalKey = v.Scenes[0].ActionKey }, "dangling-scene": func(v *StoryOutlineSuggestion) { v.Shots[0].SceneKey = "missing" }, "wrong-source": func(v *StoryOutlineSuggestion) { v.Shots[0].SourceKey = v.Scenes[1].ActionKey }, "uuid-model-key": func(v *StoryOutlineSuggestion) { v.Shots[0].LocalKey = storyID(1) }, "NaN": func(v *StoryOutlineSuggestion) { v.Shots[0].DurationSeconds = math.NaN() }, "infinity": func(v *StoryOutlineSuggestion) { v.Shots[0].DurationSeconds = math.Inf(1) }, "zero": func(v *StoryOutlineSuggestion) { v.Shots[0].DurationSeconds = 0 }, "too-long": func(v *StoryOutlineSuggestion) { v.Shots[0].DurationSeconds = 3601 }, "NUL": func(v *StoryOutlineSuggestion) { v.Synopsis = "x\x00y" }, "invalid-utf8": func(v *StoryOutlineSuggestion) { v.Scenes[0].Action = string([]byte{0xff}) }, "null-assumptions": func(v *StoryOutlineSuggestion) { v.Assumptions = nil }, "too-many-scenes": func(v *StoryOutlineSuggestion) {
		for len(v.Scenes) < 13 {
			v.Scenes = append(v.Scenes, v.Scenes[0])
		}
	}, "too-many-shots": func(v *StoryOutlineSuggestion) {
		for len(v.Shots) < 37 {
			v.Shots = append(v.Shots, v.Shots[0])
		}
	}}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, p, _, _ := storyFixture()
			v := storyClone(p.Suggestion)
			mutate(&v)
			if e := ValidateStoryOutlineSuggestion(v); e == nil {
				t.Fatal("invalid suggestion accepted")
			} else if de, ok := e.(*Error); !ok || de.Details == nil {
				t.Fatal("missing field diagnostic")
			}
		})
	}
}

func TestStoryOutlineRejectsStaleInputAndUnsafeSelections(t *testing.T) {
	cases := map[string]func(*StoryOutlineScope, *StoryOutlineInput, *StoryOutlineProposal, *StoryOutlineDraft){"brief-changed": func(s *StoryOutlineScope, _ *StoryOutlineInput, _ *StoryOutlineProposal, _ *StoryOutlineDraft) {
		s.BriefRevision++
	}, "wrong-branch": func(_ *StoryOutlineScope, i *StoryOutlineInput, _ *StoryOutlineProposal, _ *StoryOutlineDraft) {
		i.BranchID = storyID(22)
	}, "wrong-run": func(_ *StoryOutlineScope, _ *StoryOutlineInput, p *StoryOutlineProposal, _ *StoryOutlineDraft) {
		p.RunID = storyID(22)
	}, "wrong-input": func(_ *StoryOutlineScope, _ *StoryOutlineInput, p *StoryOutlineProposal, _ *StoryOutlineDraft) {
		p.InputDigest = strings.Repeat("f", 64)
	}, "foreign-reference": func(_ *StoryOutlineScope, i *StoryOutlineInput, _ *StoryOutlineProposal, _ *StoryOutlineDraft) {
		i.ReadReferences = []string{storyID(22)}
	}, "empty-selection": func(_ *StoryOutlineScope, _ *StoryOutlineInput, _ *StoryOutlineProposal, d *StoryOutlineDraft) {
		d.SelectedShotKeys = []string{}
	}, "duplicate-selection": func(_ *StoryOutlineScope, _ *StoryOutlineInput, _ *StoryOutlineProposal, d *StoryOutlineDraft) {
		d.SelectedShotKeys = []string{"label", "label"}
	}, "unknown-selection": func(_ *StoryOutlineScope, _ *StoryOutlineInput, _ *StoryOutlineProposal, d *StoryOutlineDraft) {
		d.SelectedSceneKeys = []string{"not-there"}
	}, "excluded-source": func(_ *StoryOutlineScope, _ *StoryOutlineInput, _ *StoryOutlineProposal, d *StoryOutlineDraft) {
		d.SelectedSceneKeys = []string{"street"}
	}, "changed-local-id": func(_ *StoryOutlineScope, _ *StoryOutlineInput, _ *StoryOutlineProposal, d *StoryOutlineDraft) {
		d.Suggestion.Shots[0].LocalKey = "new-key"
	}, "changed-source-id": func(_ *StoryOutlineScope, _ *StoryOutlineInput, _ *StoryOutlineProposal, d *StoryOutlineDraft) {
		d.Suggestion.Shots[0].SceneKey = "street"
		d.Suggestion.Shots[0].SourceKey = "street_action"
	}, "zero-revision": func(_ *StoryOutlineScope, _ *StoryOutlineInput, _ *StoryOutlineProposal, d *StoryOutlineDraft) {
		d.Revision = 0
	}}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			s, i, p, d, c := storyFixture()
			mutate(&s, &i, &p, &d)
			if plan, e := CompileStoryOutline(s, i, p, d, c); e == nil || plan.Digest != "" {
				t.Fatal("bad input produced a usable plan")
			}
		})
	}
}

func TestStoryOutlineStrictWireRejectsFakeAssetsAndDuplicateFields(t *testing.T) {
	_, _, p, _, _ := storyFixture()
	raw, _ := json.Marshal(p.Suggestion)
	if _, e := DecodeStoryOutlineSuggestion(raw); e != nil {
		t.Fatal(e)
	}
	for _, bad := range []string{strings.Replace(string(raw), `"title":`, `"assetId":"`+storyID(99)+`","title":`, 1), strings.Replace(string(raw), `"heading":`, `"locationEntityId":"`+storyID(99)+`","heading":`, 1), strings.Replace(string(raw), `"durationSeconds":2.5`, `"durationSeconds":2.5,"durationSeconds":4`, 1), strings.Replace(string(raw), `"title":"最后一件包裹"`, `"title":"\ud800"`, 1), strings.Replace(string(raw), `"assumptions":["假设故事发生在一座虚构城市。"]`, `"assumptions":null`, 1), string(raw) + `{}`} {
		if _, e := DecodeStoryOutlineSuggestion([]byte(bad)); e == nil {
			t.Fatal("invalid wire accepted")
		}
	}
}

func TestStoryOutlineUTF8BudgetAndTotalSuggestionLimit(t *testing.T) {
	_, input, p, _, _ := storyFixture()
	input.Idea = strings.Repeat("界", 2666) + "ab"
	if len(input.Idea) != 8000 {
		t.Fatal("bad test")
	}
	if _, e := StoryOutlineInputDigest(input); e != nil {
		t.Fatal(e)
	}
	input.Idea += "界"
	if _, e := StoryOutlineInputDigest(input); e == nil {
		t.Fatal("byte bound ignored")
	}
	v := p.Suggestion
	v.Shots = []StoryOutlineShot{}
	for n := 0; n < 36; n++ {
		v.Shots = append(v.Shots, StoryOutlineShot{fmt.Sprintf("shot%d", n), "station", "station_action", "长镜头", strings.Repeat("a", 10000), 4})
	}
	if e := ValidateStoryOutlineSuggestion(v); e == nil {
		t.Fatal("overall 128KiB bound ignored")
	}
}

func TestStoryOutlineRejectsPlanTamperingAndRevisionDrift(t *testing.T) {
	s, i, p, d, c := storyFixture()
	plan := storyCompile(t, s, i, p, d, c)
	for _, mutate := range []func(*StoryOutlinePlan){func(p *StoryOutlinePlan) { p.Entities[1].Content = "tampered" }, func(p *StoryOutlinePlan) { p.Document.Requirements[0].Anchor.End-- }, func(p *StoryOutlinePlan) { p.ExpectedRevisions[s.ProjectID] = 0 }, func(p *StoryOutlinePlan) { p.BoardItems[0].X++ }, func(p *StoryOutlinePlan) { p.Digest = strings.Repeat("f", 64) }} {
		bad := storyClone(plan)
		mutate(&bad)
		if e := ValidateStoryOutlinePlan(bad, s, i, p, d, c); e == nil {
			t.Fatal("tampered plan accepted")
		}
	}
	s.ProjectRevision++
	if e := ValidateStoryOutlinePlan(plan, s, i, p, d, c); e == nil {
		t.Fatal("stale project accepted")
	}
	raw, _ := json.Marshal(plan)
	bad := strings.Replace(string(raw), `"kind":"raw"`, `"kind":"raw","assetId":"invented"`, 1)
	if _, e := DecodeStoryOutlinePlan([]byte(bad)); e == nil {
		t.Fatal("unknown nested field accepted")
	}
}

func TestStoryOutlineRepeatedAnchorsRespectTransportBudget(t *testing.T) {
	s, i, p, d, c := storyFixture()
	p.Suggestion.Scenes = p.Suggestion.Scenes[:1]
	// JSON escaping expands this legitimate action sixfold. A small suggestion
	// can exceed the apply envelope when each shot carries two complete anchors.
	p.Suggestion.Scenes[0].Action = strings.Repeat("<", 16000)
	p.Suggestion.Shots = []StoryOutlineShot{}
	d.SelectedShotKeys = []string{}
	for n := 0; n < 36; n++ {
		key := fmt.Sprintf("shot%d", n)
		p.Suggestion.Shots = append(p.Suggestion.Shots, StoryOutlineShot{key, "station", "station_action", "镜头", "描述", 3.5})
		d.SelectedShotKeys = append(d.SelectedShotKeys, key)
	}
	if e := ValidateStoryOutlineSuggestion(p.Suggestion); e != nil {
		t.Fatal("fixture must be a valid bounded suggestion:", e)
	}
	d.Suggestion = storyClone(p.Suggestion)
	d.SelectedSceneKeys = []string{"station"}
	if plan, e := CompileStoryOutline(s, i, p, d, c); e == nil || plan.Digest != "" {
		t.Fatal("oversized repeated source plan accepted")
	}
	d.SelectedShotKeys = d.SelectedShotKeys[:1]
	plan := storyCompile(t, s, i, p, d, c)
	raw, _ := json.Marshal(plan)
	if len(raw) > StoryOutlineMaxPlanBytes {
		t.Fatal("compiler emitted oversized complete plan")
	}
	if _, e := DecodeStoryOutlinePlan(raw); e != nil {
		t.Fatal(e)
	}
}

func TestStoryOutlineGeneratedIdentityCannotOverwriteScope(t *testing.T) {
	s, i, p, d, c := storyFixture()
	valid := storyCompile(t, s, i, p, d, c)
	for _, collision := range []string{valid.ScriptEntityID, valid.ScriptDocumentID, valid.BoardItems[1].ID, valid.Document.Blocks[1].ID, valid.Document.Links[0].ID} {
		s.BoardID = collision
		if plan, e := CompileStoryOutline(s, i, p, d, c); e == nil || plan.Digest != "" {
			t.Fatal("new identity overwrote an existing scope revision")
		}
	}
}

func TestStoryOutlineBindsFrozenTextBudget(t *testing.T) {
	s, i, p, d, c := storyFixture()
	i.Budget.MaxOutputTokens++
	if plan, e := CompileStoryOutline(s, i, p, d, c); e == nil || plan.Digest != "" {
		t.Fatal("proposal accepted under a different original budget")
	}
	for _, invalid := range []StoryOutlineBudget{{}, {MaxSteps: 6, MaxOutputTokens: 4096, MaxDurationSeconds: 600, MaxAudio: 1}, {MaxSteps: 6, MaxOutputTokens: 4096, MaxDurationSeconds: 600, MaxImages: 1}, {MaxSteps: 6, MaxOutputTokens: 4096, MaxDurationSeconds: 600, MaxVideos: 1}, {MaxSteps: 6, MaxOutputTokens: 16385, MaxDurationSeconds: 600}} {
		i.Budget = invalid
		if _, e := StoryOutlineInputDigest(i); e == nil {
			t.Fatal("invalid or non-text budget accepted")
		}
	}
	_, i, _, _, _ = storyFixture()
	raw, _ := json.Marshal(i)
	for _, bad := range []string{strings.Replace(string(raw), `"maxAudio":0,`, "", 1), strings.Replace(string(raw), `"maxAudio":0`, `"maxAudio":0,"maxAudio":1`, 1)} {
		var decoded StoryOutlineInput
		if e := json.Unmarshal([]byte(bad), &decoded); e == nil {
			t.Fatal("incomplete or duplicate budget accepted")
		}
	}
}
