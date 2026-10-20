package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestStoryOutlineLargeLegalPlanAndRequestRoundTrip(t *testing.T) {
	s, input, proposal, draft, command := storyFixture()
	var payload StoryOutlineApplyPayload
	var raw []byte
	found := false
	for descriptionBytes := 1800; descriptionBytes <= 2800; descriptionBytes += 100 {
		suggestion := StoryOutlineSuggestion{SchemaVersion: 1, Title: "长正文边界", Synopsis: "保留完整正文。", Scenes: []StoryOutlineScene{{LocalKey: "s1", Heading: "内景 店铺 黄昏", ActionKey: "a1", Action: strings.Repeat("a", 16000)}}, Shots: []StoryOutlineShot{}, Assumptions: []string{}}
		selected := []string{}
		for n := 0; n < 36; n++ {
			key := fmt.Sprintf("shot%d", n)
			suggestion.Shots = append(suggestion.Shots, StoryOutlineShot{LocalKey: key, SceneKey: "s1", SourceKey: "a1", Title: key, Description: strings.Repeat("b", descriptionBytes), DurationSeconds: 2})
			selected = append(selected, key)
		}
		proposal.Suggestion = suggestion
		draft = StoryOutlineDraft{Revision: 1, Suggestion: suggestion, SelectedSceneKeys: []string{"s1"}, SelectedShotKeys: selected}
		plan, e := CompileStoryOutline(s, input, proposal, draft, command)
		if e != nil {
			continue
		}
		request := StoryOutlineRequest{SchemaVersion: 1, CommandID: command, BranchID: s.BranchID, Proposal: StoryOutlineProposalRef{RunID: input.RunID, ProposalID: proposal.ID}, Draft: draft}
		payload = StoryOutlineApplyPayload{Request: request, Plan: plan}
		raw, e = json.Marshal(payload)
		if e != nil {
			t.Fatal(e)
		}
		if len(raw) > StoryOutlineMaxPlanBytes {
			found = true
			break
		}
	}
	if !found || len(raw) > StoryOutlineMaxPayloadBytes {
		t.Fatal("did not exercise legal plan whose request envelope exceeds inner limit", len(raw))
	}
	if e := ValidateStoryOutlineApplySize(payload.Request, payload.Plan); e != nil {
		t.Fatal(e)
	}
	got, e := DecodeStoryOutlineApplyPayload(raw)
	if e != nil {
		t.Fatal("valid preview fails at submit", len(raw), e)
	}
	roundTrip, _ := json.Marshal(got)
	if !bytes.Equal(roundTrip, raw) {
		t.Fatal("round-trip silently changed large plan")
	}
	if _, e = DecodeStoryOutlineApplyPayload(append(raw, bytes.Repeat([]byte(" "), StoryOutlineMaxPayloadBytes-len(raw)+1)...)); e == nil {
		t.Fatal("outer byte cap ignored")
	}
	for _, bad := range [][]byte{[]byte(`{"request":null,"plan":{}}`), []byte(`{"request":{},"request":{},"plan":{}}`), []byte(`{"request":{},"plan":{},"extra":1}`)} {
		if _, e = DecodeStoryOutlineApplyPayload(bad); e == nil {
			t.Fatal("lost strict boundary", string(bad))
		}
	}
}

func TestStoryOutlineUndoOuterLimitAndStrictness(t *testing.T) {
	s, _, _, _, command := storyFixture()
	plan := StoryOutlineUndoPlan{Kind: "story-outline-undo", SchemaVersion: 1, CompilerVersion: StoryOutlineCompiler, Scope: s, Request: StoryOutlineUndoRequest{SchemaVersion: 1, CommandID: command, BranchID: s.BranchID, OriginalCommandID: storyID(20)}, OriginalPlanDigest: strings.Repeat("a", 64), OriginalRequestHash: strings.Repeat("b", 64), Changes: []Change{{ResourceType: "scriptDocument", ResourceID: storyID(21), Before: Row{"document": strings.Repeat("x", StoryOutlineMaxPlanBytes+1024)}, Fields: []string{"*"}}}, CommandScope: Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}, Digest: strings.Repeat("c", 64)}
	if e := ValidateStoryOutlineUndoSize(plan); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(struct {
		Plan StoryOutlineUndoPlan `json:"plan"`
	}{plan})
	got, e := DecodeStoryOutlineUndoPayload(raw)
	if e != nil || got.Changes[0].Before["document"] != plan.Changes[0].Before["document"] {
		t.Fatal("undo outer/inner mismatch", e)
	}
	for _, bad := range [][]byte{[]byte(`{"plan":null}`), []byte(`{"plan":{},"plan":{}}`), []byte(`{"plan":{},"extra":1}`)} {
		if _, e = DecodeStoryOutlineUndoPayload(bad); e == nil {
			t.Fatal("lost strict undo boundary")
		}
	}
	plan.Changes[0].Before["document"] = strings.Repeat("x", StoryOutlineMaxPayloadBytes)
	if e = ValidateStoryOutlineUndoSize(plan); e == nil {
		t.Fatal("oversize preview accepted")
	}
}
