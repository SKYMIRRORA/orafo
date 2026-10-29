package domain

import "testing"

func storyStateFixture() (ScriptDocument, string, string) {
	id, branch := ID(), ID()
	d := ParseScript("第一集：她误认来客。\n\n第二集：母亲当年到过这里。\n\n第三集：她说出了当年的秘密。", false)
	anchor := func(i int) ScriptAnchor {
		b := d.Blocks[i]
		return ScriptAnchor{SourceScriptID: id, SourceBranchID: branch, BlockSHA256: ScriptHash(b.Text), BlockID: b.ID, BlockContentRevision: b.ContentRevision, ScriptRevision: 1, Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", Quote: b.Text, SHA256: ScriptHash(b.Text)}
	}
	fact := ID()
	learned := 2
	d.StoryState = &StoryState{SchemaVersion: 1, Facts: []StoryFact{{ID: fact, Claim: "母亲来过", Evidence: []ScriptAnchor{anchor(1)}}}, Knowledge: []StoryKnowledge{{ID: ID(), FactID: fact, SubjectKind: "audience", State: "known", AcquiredAt: anchor(1), Uses: []ScriptAnchor{anchor(2)}}}, Obligations: []StoryObligation{{ID: ID(), Promise: "解释来客身份", Setup: []ScriptAnchor{anchor(0)}, PayoffPlan: "第二集揭晓", Payoff: []ScriptAnchor{anchor(1)}, Disposition: "completed", Reason: "正文已回收"}}}
	d.StoryState.Knowledge[0].AcquiredOrder = &learned
	d.StoryState.Knowledge[0].UseOrders = []int{3}
	return d, id, branch
}
func TestStoryStateKnowledgeAndDebtStaleDoNotRewriteEvidence(t *testing.T) {
	d, id, branch := storyStateFixture()
	if e := ValidateScript(d); e != nil {
		t.Fatal(e)
	}
	if p := ProjectStoryState(d, id, branch); len(p.Issues) != 0 || p.Obligations[0].State != "completed" {
		t.Fatalf("initial: %+v", p)
	}
	before := d.StoryState.Facts[0].Evidence[0]
	d.Blocks[1].Text = "第二集：她始终没有看到信。"
	d.Blocks[1].ContentRevision++
	p := ProjectStoryState(d, id, branch)
	if p.Facts[0].State != "needs_review" || p.Knowledge[0].State != "needs_review" || p.Obligations[0].State != "needs_review" {
		t.Fatalf("deleted reveal must invalidate dependents: %+v", p)
	}
	if d.StoryState.Facts[0].Evidence[0] != before {
		t.Fatal("projection rewrote original evidence")
	}
	if e := ValidateStoryStateChange(d.StoryState, d.StoryState, d, id, branch, 1); e != nil {
		t.Fatal("unchanged stale evidence must remain editable", e)
	}
}
func TestStoryStatePrematureKnowledgeRequiresStoryTimeAndAllowsFlashbacks(t *testing.T) {
	d, id, branch := storyStateFixture()
	k := &d.StoryState.Knowledge[0]
	k.Uses = []ScriptAnchor{d.StoryState.Obligations[0].Setup[0]}
	k.UseOrders = []int{1}
	p := ProjectStoryState(d, id, branch)
	if len(p.Issues) != 1 || p.Issues[0].Code != "knowledge_before_learning" {
		t.Fatalf("expected counterexample: %+v", p)
	}
	k.State = "believed"
	if p := ProjectStoryState(d, id, branch); len(p.Issues) != 0 {
		t.Fatal("belief must not become world knowledge")
	}
	k.State = "known"
	d.Blocks[0], d.Blocks[1] = d.Blocks[1], d.Blocks[0]
	k.UseOrders = []int{3}
	if p := ProjectStoryState(d, id, branch); len(p.Issues) != 0 {
		t.Fatal("narrative order cannot invalidate a flashback with consistent story time")
	}
	k.AcquiredOrder = nil
	if p := ProjectStoryState(d, id, branch); len(p.Issues) != 1 || p.Issues[0].Code != "knowledge_order_unknown" {
		t.Fatal("missing story time must remain unknown", p)
	}
}
func TestStoryStateCannotInventCompletionOrRebindForeignSource(t *testing.T) {
	d, id, branch := storyStateFixture()
	d.StoryState.Obligations[0].Payoff = nil
	if e := ValidateStoryState(d.StoryState); e == nil {
		t.Fatal("plan counted as actual payoff")
	}
	d, id, branch = storyStateFixture()
	d.StoryState.Facts[0].Evidence[0].SourceBranchID = ID()
	if e := ValidateStoryStateChange(d.StoryState, nil, d, id, branch, 1); e == nil {
		t.Fatal("foreign branch became current evidence")
	}
	d, id, branch = storyStateFixture()
	d.StoryState.Knowledge[0].FactID = ID()
	if e := ValidateStoryState(d.StoryState); e == nil {
		t.Fatal("dangling fact accepted")
	}
	d, id, branch = storyStateFixture()
	d.StoryState.Facts[0].Evidence[0].ScriptRevision = 999
	if e := ValidateStoryStateChange(d.StoryState, nil, d, id, branch, 1); e == nil {
		t.Fatal("future script revision accepted")
	}
}

func TestStoryStateRequiredArraysCannotRoundTripAsNull(t *testing.T) {
	for _, s := range []*StoryState{{SchemaVersion: 1}, {SchemaVersion: 1, Facts: []StoryFact{}, Knowledge: []StoryKnowledge{}}, {SchemaVersion: 1, Facts: []StoryFact{}, Obligations: []StoryObligation{}}} {
		if ValidateStoryState(s) == nil {
			t.Fatal("missing required array accepted")
		}
	}
	d, _, _ := storyStateFixture()
	d.StoryState.Knowledge[0].Uses = nil
	if ValidateStoryState(d.StoryState) == nil {
		t.Fatal("null uses accepted")
	}
	d, _, _ = storyStateFixture()
	d.StoryState.Obligations[0].Payoff = nil
	d.StoryState.Obligations[0].Disposition = "tracking"
	if ValidateStoryState(d.StoryState) == nil {
		t.Fatal("null payoff accepted")
	}
	if e := ValidateStoryState(&StoryState{SchemaVersion: 1, Facts: []StoryFact{}, Knowledge: []StoryKnowledge{}, Obligations: []StoryObligation{}}); e != nil {
		t.Fatal(e)
	}
}

func TestStoryStateCharacterIdentityIsNotProvedByTextAnchor(t *testing.T) {
	d, id, branch := storyStateFixture()
	subject := ID()
	d.StoryState.Knowledge[0].SubjectKind = "character"
	d.StoryState.Knowledge[0].SubjectID = subject
	if p := ProjectStoryState(d, id, branch); len(p.Issues) != 1 || p.Issues[0].Code != "story_subject_unverified" || p.Knowledge[0].State != "needs_review" {
		t.Fatal("unverified character retained green", p)
	}
	if p := ProjectStoryState(d, id, branch, map[string]bool{}); len(p.Issues) != 1 || p.Issues[0].Code != "story_subject_unavailable" {
		t.Fatal("removed character retained green", p)
	}
	if p := ProjectStoryState(d, id, branch, map[string]bool{subject: true}); len(p.Issues) != 0 {
		t.Fatal("current character rejected", p)
	}
}
