package data

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestStoryStatePGOriginalCommandCASHistoryAndLegacySavePreserve(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, pr := f.store, f.actor, f.project
	ctx := context.Background()
	entity, id := domain.ID(), domain.ID()
	run := func(kind string, payload domain.Row, revs map[string]int64) domain.Result {
		t.Helper()
		v, e := s.Execute(ctx, p, envelope(p, pr, kind, payload, []string{entity}, revs))
		if e != nil {
			t.Fatal(kind, e)
		}
		return v
	}
	run("entity.create", domain.Row{"id": entity, "type": "script", "title": "三集知情与伏笔", "content": "", "properties": domain.Row{}}, nil)
	d := domain.ParseScript("第一集：看见歪针补丁。\n\n第二集：她得知母亲来过。\n\n第三集：她说出了秘密。", false)
	run("script.initialize", domain.Row{"id": id, "entityId": entity, "blocks": d.Blocks, "scenes": d.Scenes}, map[string]int64{entity: 1})
	c, e := s.StoryState(ctx, p, pr.ID, pr.BranchID, id)
	if e != nil {
		t.Fatal(e)
	}
	a := func(i int) domain.ScriptAnchor {
		b := c.Document.Blocks[i]
		return domain.ScriptAnchor{SourceScriptID: id, SourceBranchID: pr.BranchID, BlockSHA256: domain.ScriptHash(b.Text), BlockID: b.ID, BlockContentRevision: b.ContentRevision, ScriptRevision: c.Revision, Start: 0, End: len([]rune(b.Text)), OffsetUnit: "unicode_scalar", Quote: b.Text, SHA256: domain.ScriptHash(b.Text)}
	}
	fact, learned := domain.ID(), 2
	state := domain.StoryState{SchemaVersion: 1, Facts: []domain.StoryFact{{ID: fact, Claim: "母亲曾经来过", Evidence: []domain.ScriptAnchor{a(1)}}}, Knowledge: []domain.StoryKnowledge{{ID: domain.ID(), FactID: fact, SubjectKind: "audience", State: "known", AcquiredAt: a(1), Uses: []domain.ScriptAnchor{a(2)}, AcquiredOrder: &learned, UseOrders: []int{3}}}, Obligations: []domain.StoryObligation{{ID: domain.ID(), Promise: "解释补丁", Setup: []domain.ScriptAnchor{a(0)}, PayoffPlan: "第二集揭示", Payoff: []domain.ScriptAnchor{a(1)}, Disposition: "completed", Reason: "已核当前正文"}}}
	command := envelope(p, pr, "script.story-state.save", domain.Row{"id": id, "state": state}, []string{entity}, map[string]int64{id: 1})
	result, e := s.Execute(ctx, p, command)
	if e != nil {
		t.Fatal(e)
	}
	if result.Revisions[id] != 2 {
		t.Fatalf("wrong revision %+v", result)
	}
	if v, e := s.Execute(ctx, p, command); e != nil || !v.Replayed {
		t.Fatal("same original command did not replay", e)
	}
	if v, e := s.ScriptCommandReceipt(ctx, p, pr.ID, pr.BranchID, command.CommandID); e != nil || v["commandId"] != command.CommandID {
		t.Fatal("lost ACK GET unavailable", e)
	}
	command.CommandID = domain.ID()
	if _, e := s.Execute(ctx, p, command); errorCode(e) != "revision_conflict" {
		t.Fatal("stale save accepted", e)
	}
	c, e = s.StoryState(ctx, p, pr.ID, pr.BranchID, id)
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Projection.Issues) != 0 || c.Projection.Obligations[0].State != "completed" {
		t.Fatal(c.Projection)
	}
	before := c.Document.StoryState
	// This is exactly the old client's payload: it has no storyState key.
	c.Document.Blocks[1].Text = "第二集：她没有看到照片，仍不知道秘密。"
	run("script.save", domain.Row{"id": id, "blocks": c.Document.Blocks, "scenes": c.Document.Scenes}, map[string]int64{id: 2, entity: 2})
	c, e = s.StoryState(ctx, p, pr.ID, pr.BranchID, id)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, c.Document.StoryState) {
		t.Fatal("old client lost or rebound story metadata")
	}
	if c.Projection.Facts[0].State != "needs_review" || c.Projection.Knowledge[0].State != "needs_review" || c.Projection.Obligations[0].State != "needs_review" {
		t.Fatal("changed reveal retained green", c.Projection)
	}
	history, e := s.ScriptRevision(ctx, p, pr.ID, pr.BranchID, id, 2)
	if e != nil {
		t.Fatal(e)
	}
	oldDoc, e := decodeScript(fromAPI(history))
	if e != nil || !reflect.DeepEqual(before, oldDoc.StoryState) {
		t.Fatal("immutable history lost", e)
	}
	reader := p
	reader.Role = "reviewer"
	command.CommandID = domain.ID()
	command.ExpectedRevisions = map[string]int64{id: c.Revision}
	if _, e := s.Execute(ctx, reader, command); errorCode(e) != "forbidden" {
		t.Fatal("reviewer wrote metadata", e)
	}
	if _, e := s.StoryState(ctx, p, domain.ID(), pr.BranchID, id); e == nil {
		t.Fatal("cross project state exposed")
	}
	command.CommandID = domain.ID()
	state.Facts[0].Evidence[0].ScriptRevision = 999
	command.Payload = marshalJSON(domain.Row{"id": id, "state": state})
	if _, e := s.Execute(ctx, p, command); errorCode(e) != "story_anchor_stale" {
		t.Fatal("future script revision accepted", e)
	}
	command.CommandID = domain.ID()
	state.Facts[0].Evidence[0].SourceBranchID = domain.ID()
	command.Payload = marshalJSON(domain.Row{"id": id, "state": state})
	if _, e := s.Execute(ctx, p, command); errorCode(e) != "story_anchor_stale" {
		t.Fatal("foreign anchor accepted", e)
	}
}
