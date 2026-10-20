package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func researchSavedTextFixture(t *testing.T) (*Store, Principal, domain.Project, string, ResearchMethodRecordV1, ResearchMethodTextPlanV1, ResearchMethodTextReceiptV1) {
	t.Helper()
	s, p, pr, id, in := researchTextFixture(t)
	before := researchReadRecord(t, s, p, pr, id)
	plan, e := s.PreviewResearchMethodText(context.Background(), p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	var wire ResearchMethodTextPlanV1
	if e = json.Unmarshal(marshalJSON(plan), &wire); e != nil {
		t.Fatal(e)
	}
	receipt, e := s.ExecuteResearchMethodText(context.Background(), p, pr.ID, wire, researchTextLeases(t, s, p, pr, wire))
	if e != nil || receipt.State != "applied" {
		t.Fatal(e, receipt)
	}
	return s, p, pr, id, before, wire, receipt
}
func researchUndoPreview(t *testing.T, s *Store, p Principal, pr domain.Project, id string, original ResearchMethodTextPlanV1) ResearchMethodTextUndoPlanV1 {
	t.Helper()
	r := researchReadRecord(t, s, p, pr, id)
	in := domain.ResearchMethodTextUndoRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: pr.BranchID, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}, OriginalMessageID: original.Section.Request.Action.MessageID, BeforeWorkingDigest: r.WorkingDigest, Confirmed: true, Reason: "撤销本次新稿，资料和大纲原样保留"}
	pv, e := s.PreviewResearchMethodTextUndo(context.Background(), p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	return pv
}
func TestResearchMethodUndoPGAtomicOriginalObjectsHistoryAndNewExplicitIdentity(t *testing.T) {
	s, p, pr, id, before, original, applied := researchSavedTextFixture(t)
	ctx := context.Background()
	saved := researchBusiness(t, s)
	plan := researchUndoPreview(t, s, p, pr, id, original)
	if !reflect.DeepEqual(saved, researchBusiness(t, s)) || len(plan.Changes) != 3 || !reflect.DeepEqual(plan.After, before.Working) {
		t.Fatal("undo preview wrote or changed upstream")
	}
	var wire ResearchMethodTextUndoPlanV1
	if e := json.Unmarshal(marshalJSON(plan), &wire); e != nil || !reflect.DeepEqual(wire, plan) {
		t.Fatal("strict undo wire", e)
	}
	if _, e := s.Execute(ctx, p, plan.Command); errorCode(e) != "not_undoable" {
		t.Fatal("ordinary Script undo widened", e)
	}
	var wg sync.WaitGroup
	results := make([]ResearchMethodUndoReceiptV1, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = s.ExecuteResearchMethodTextUndo(ctx, p, pr.ID, wire, nil)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || results[i].State != "applied" {
			t.Fatal(i, e, results[i])
		}
	}
	if !reflect.DeepEqual(results[0], results[1]) {
		t.Fatal("undo replay differs")
	}
	r := researchReadRecord(t, s, p, pr, id)
	if !reflect.DeepEqual(r.Working, before.Working) || !reflect.DeepEqual(r.CurrentPlan, before.CurrentPlan) || !reflect.DeepEqual(r.Sources, before.Sources) || r.UsedBudget.LocalOperations != 5 || r.Revision != 5 {
		t.Fatal("undo altered upstream/refunded budget", r)
	}
	var objects int
	if e := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM script_documents WHERE id=$1)+(SELECT count(*) FROM creative_entities WHERE id=$2)+(SELECT count(*) FROM board_items WHERE entity_id=$2)`, original.Section.ScriptID, original.Section.EntityID).Scan(&objects); e != nil || objects != 0 {
		t.Fatal("objects remain", e, objects)
	}
	if _, e := s.ScriptRevision(ctx, p, pr.ID, pr.BranchID, original.Section.ScriptID, 1); e != nil {
		t.Fatal("old Script history unavailable", e)
	}
	old, e := s.ResearchMethodTextReceipt(ctx, p, pr.ID, pr.BranchID, id, original.Section.Request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(applied, old) {
		t.Fatal("original applied history changed", e)
	}
	after := researchBusiness(t, s)
	got, e := s.ResearchMethodUndoReceipt(ctx, p, pr.ID, pr.BranchID, id, wire.Request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, results[0]) || string(marshalJSON(got)) != string(marshalJSON(results[0])) || !reflect.DeepEqual(after, researchBusiness(t, s)) {
		t.Fatal("undo GET not exact/zero-write", e)
	}
	// A stale tab replays its old command, it cannot initialize another copy.
	old, e = s.ExecuteResearchMethodText(ctx, p, pr.ID, original, nil)
	if e != nil || !reflect.DeepEqual(old, applied) || !reflect.DeepEqual(after, researchBusiness(t, s)) {
		t.Fatal("old identity recreated draft", e)
	}
	in := original.Section.Request
	in.Action.MessageID = domain.ID()
	in.Action.ExpectedRevision = r.Revision
	newPlan, e := s.PreviewResearchMethodText(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	if newPlan.Section.ScriptID == original.Section.ScriptID || newPlan.Section.EntityID == original.Section.EntityID {
		t.Fatal("new explicit draft stole history identity")
	}
	newReceipt, e := s.ExecuteResearchMethodText(ctx, p, pr.ID, newPlan, nil)
	if e != nil || newReceipt.State != "applied" {
		t.Fatal("explicit new draft failed", e, newReceipt)
	}
	if _, e = s.ScriptRevision(ctx, p, pr.ID, pr.BranchID, original.Section.ScriptID, 1); e != nil {
		t.Fatal("new save replaced old history", e)
	}
}
func TestResearchMethodUndoPGFailureRestoresWholeOriginalAndPin(t *testing.T) {
	s, p, pr, id, _, original, _ := researchSavedTextFixture(t)
	ctx := context.Background()
	plan := researchUndoPreview(t, s, p, pr, id, original)
	received, e := s.ReserveResearchMethodTextUndo(ctx, p, pr.ID, plan)
	if e != nil {
		t.Fatal(e)
	}
	before := researchBusiness(t, s)
	_, e = s.Pool.Exec(ctx, `CREATE FUNCTION reject_research_delete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic final delete failure'; END $$; CREATE TRIGGER reject_research_delete BEFORE DELETE ON creative_entities FOR EACH ROW EXECUTE FUNCTION reject_research_delete()`)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ExecuteResearchMethodTextUndo(ctx, p, pr.ID, plan, nil); e == nil {
		t.Fatal("injected deletion failure succeeded")
	}
	if !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("partial deletion/pin/allocation persisted")
	}
	got, e := s.ResearchMethodUndoReceipt(ctx, p, pr.ID, pr.BranchID, id, plan.Request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(received, got) {
		t.Fatal("unknown failure lost original receipt", e)
	}
	_, e = s.Pool.Exec(ctx, `DROP TRIGGER reject_research_delete ON creative_entities;DROP FUNCTION reject_research_delete()`)
	if e != nil {
		t.Fatal(e)
	}
	got, e = s.ExecuteResearchMethodTextUndo(ctx, p, pr.ID, plan, nil)
	if e != nil || got.State != "applied" {
		t.Fatal("same request explicit continuation", e, got)
	}
}
func TestResearchMethodUndoPGCurrentChangesAndScopeRejectWithoutDeleting(t *testing.T) {
	s, p, pr, id, _, original, _ := researchSavedTextFixture(t)
	ctx := context.Background()
	plan := researchUndoPreview(t, s, p, pr, id, original)
	other := collabMember(t, s, p, "editor")
	if _, e := s.PreviewResearchMethodTextUndo(ctx, other, pr.ID, plan.Request); e == nil {
		t.Fatal("other actor borrowed private bridge")
	}
	r := researchReadRecord(t, s, p, pr, id)
	cmd := envelope(p, pr, "entity.update", domain.Row{"id": original.Section.EntityID, "title": "原编辑器明确新名字"}, []string{original.Section.EntityID}, map[string]int64{original.Section.EntityID: 2})
	if _, e := executeWithEditLeases(t, s, ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	rejected, e := s.ExecuteResearchMethodTextUndo(ctx, p, pr.ID, plan, nil)
	if e != nil || rejected.State != "rejected" || rejected.Code != "research_undo_conflict" {
		t.Fatal("stale object not durable rejected", e, rejected)
	}
	current := researchReadRecord(t, s, p, pr, id)
	if current.WorkingDigest != r.WorkingDigest || current.UsedBudget != r.UsedBudget || current.Revision != r.Revision {
		t.Fatal("rejection changed method pin/budget")
	}
	got, e := s.ResearchMethodUndoReceipt(ctx, p, pr.ID, pr.BranchID, id, plan.Request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, rejected) {
		t.Fatal("rejected GET", e)
	}
}
