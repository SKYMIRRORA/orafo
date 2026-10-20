package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func researchTextFixture(t *testing.T, options ...func(*domain.ResearchMethodInputV1)) (*Store, Principal, domain.Project, string, domain.ResearchMethodSectionRequestV1) {
	t.Helper()
	s, p, pr, id, initial := researchEditFixture(t, options...)
	ctx := context.Background()
	in := researchClaimsRequest(id, pr.BranchID, initial)
	claimPlan, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, claimPlan); e != nil {
		t.Fatal(e)
	}
	r := researchReadRecord(t, s, p, pr, id)
	check, e := domain.CheckResearchMethodClaimsV1(r.Working.Claims, r.Working.ClaimReviews, r.CurrentPlan.Sources, true)
	if e != nil {
		t.Fatal(e)
	}
	section := domain.ID()
	outline := domain.ResearchMethodOutlineV1{SchemaVersion: 1, SourcesDigest: check.SourcesDigest, ClaimsCheckDigest: check.Digest, Title: "有证据边界的实际稿件", Sections: []domain.ResearchMethodOutlineSectionV1{{ID: section, Title: "观察与未知", Purpose: "保留资料不足的事实", ClaimIDs: []string{in.Claims.Claims[0].ID}}}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{}}
	edit := domain.ResearchMethodEditRequestV1{Action: in.Action, Kind: "outline.commit", Outline: &domain.ResearchMethodOutlineCommitV1{Outline: outline, Confirmed: true, Reason: "明确核对已登记论断与章节"}}
	edit.Action.MessageID = domain.ID()
	edit.Action.ExpectedRevision = r.Revision
	pv, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, edit)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, pv); e != nil {
		t.Fatal(e)
	}
	r = researchReadRecord(t, s, p, pr, id)
	request := domain.ResearchMethodSectionRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: pr.BranchID, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}, SectionID: section, BeforeDraftDigest: "", Paragraphs: []domain.ResearchMethodParagraphV1{{ID: domain.ID(), Text: "作者写下😀无资料的观察，不能当作已验证的因果关系。"}}, Confirmed: true, Reason: "保存当前章节，全文尚未终审"}
	return s, p, pr, id, request
}

func researchTextLeases(t *testing.T, s *Store, p Principal, pr domain.Project, plan ResearchMethodTextPlanV1) []domain.EditLeaseProof {
	t.Helper()
	proofs := []domain.EditLeaseProof{}
	if len(plan.RequiredEditLeases) > 0 {
		c := newCollabClient(t, s, p, pr)
		for _, resource := range plan.RequiredEditLeases {
			proofs = append(proofs, c.acquire(t, s, resource.ResourceKind, resource.ResourceID))
		}
	}
	return proofs
}

func TestResearchMethodTextPGOriginalCommandAndMethodPinAtomicReplay(t *testing.T) {
	s, p, pr, id, in := researchTextFixture(t)
	ctx := context.Background()
	plan, e := s.PreviewResearchMethodText(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	leases := researchTextLeases(t, s, p, pr, plan)
	received, e := s.ReserveResearchMethodText(ctx, p, pr.ID, plan)
	if e != nil || received.State != "received" {
		t.Fatal(e, received)
	}
	before := researchBusiness(t, s)
	got, e := s.ResearchMethodTextReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, received) || !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("received GET changed", e)
	}
	if _, e = s.Execute(ctx, p, plan.Command); errorCode(e) != "research_action_conflict" {
		t.Fatal("public reserved command", e)
	}
	var wg sync.WaitGroup
	results := make([]ResearchMethodTextReceiptV1, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = s.ExecuteResearchMethodText(ctx, p, pr.ID, plan, leases)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || results[i].State != "applied" {
			t.Fatal(i, e, results[i])
		}
	}
	if !reflect.DeepEqual(results[0], results[1]) {
		t.Fatal("concurrent receipt changed")
	}
	r := researchReadRecord(t, s, p, pr, id)
	if r.Revision != 4 || r.Working.Draft == nil || r.Working.DraftReview != nil || r.Stage != "draft" || r.UsedBudget.LocalOperations != 4 || !reflect.DeepEqual(*r.Working.Draft, plan.Section.After) {
		t.Fatal("script pin not actual or premature review", r)
	}
	if len(results[0].Result.Changes) != 3 {
		t.Fatal("original receipt incomplete", results[0].Result)
	}
	var command, revisions int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, plan.Command.CommandID).Scan(&command); e != nil {
		t.Fatal(e)
	}
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM script_revisions WHERE script_id=$1`, plan.Section.ScriptID).Scan(&revisions); e != nil {
		t.Fatal(e)
	}
	if command != 1 || revisions != 1 {
		t.Fatal(command, revisions)
	}
	after := researchBusiness(t, s)
	got, e = s.ResearchMethodTextReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, results[0]) || string(marshalJSON(got)) != string(marshalJSON(results[0])) || !reflect.DeepEqual(after, researchBusiness(t, s)) {
		t.Fatal("applied GET not exact/readonly", e)
	}
	var decoded ResearchMethodTextPlanV1
	raw := marshalJSON(plan)
	if e = json.Unmarshal(raw, &decoded); e != nil || !reflect.DeepEqual(plan, decoded) {
		t.Fatal("strict wire", e)
	}
	var altered map[string]any
	_ = json.Unmarshal(raw, &altered)
	altered["section"].(map[string]any)["skipReview"] = true
	if e = json.Unmarshal(marshalJSON(altered), &decoded); e == nil {
		t.Fatal("unknown field accepted")
	}
}

func TestResearchMethodTextPGSecondPrimitiveFailureLeavesNoOrphan(t *testing.T) {
	s, p, pr, id, in := researchTextFixture(t)
	ctx := context.Background()
	plan, e := s.PreviewResearchMethodText(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	leases := researchTextLeases(t, s, p, pr, plan)
	received, e := s.ReserveResearchMethodText(ctx, p, pr.ID, plan)
	if e != nil {
		t.Fatal(e)
	}
	before := researchBusiness(t, s)
	_, e = s.Pool.Exec(ctx, `CREATE FUNCTION reject_research_script() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic second primitive failure'; END $$; CREATE TRIGGER reject_research_script BEFORE INSERT ON script_documents FOR EACH ROW EXECUTE FUNCTION reject_research_script()`)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ExecuteResearchMethodText(ctx, p, pr.ID, plan, leases); e == nil {
		t.Fatal("injected failure succeeded")
	}
	if !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("second primitive left business changes")
	}
	r := researchReadRecord(t, s, p, pr, id)
	if r.Working.Draft != nil || r.UsedBudget.LocalOperations != 3 {
		t.Fatal("failed step left method pin/allocation")
	}
	got, e := s.ResearchMethodTextReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(received, got) {
		t.Fatal("infrastructure failure changed received", e)
	}
	_, e = s.Pool.Exec(ctx, `DROP TRIGGER reject_research_script ON script_documents; DROP FUNCTION reject_research_script()`)
	if e != nil {
		t.Fatal(e)
	}
	got, e = s.ExecuteResearchMethodText(ctx, p, pr.ID, plan, leases)
	if e != nil || got.State != "applied" {
		t.Fatal("explicit same request continue", e, got)
	}
}

func TestResearchMethodTextPGReceivedKnownStopSettlesWithoutWriting(t *testing.T) {
	s, p, pr, id, in := researchTextFixture(t)
	ctx := context.Background()
	plan, e := s.PreviewResearchMethodText(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	received, e := s.ReserveResearchMethodText(ctx, p, pr.ID, plan)
	if e != nil || received.State != "received" {
		t.Fatal(e)
	}
	// Synthetic original-parent pause, no G05 control endpoint is claimed here.
	if _, e = s.Pool.Exec(ctx, `UPDATE production_plans SET control='pause' WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	before := researchReadRecord(t, s, p, pr, id)
	rejected, e := s.ExecuteResearchMethodText(ctx, p, pr.ID, plan, nil)
	if e != nil || rejected.State != "rejected" || rejected.Code != "research_action_stopped" {
		t.Fatal("received never settled", e, rejected)
	}
	after := researchReadRecord(t, s, p, pr, id)
	if after.Revision != before.Revision || after.WorkingDigest != before.WorkingDigest || after.Working.Draft != nil || after.UsedBudget != before.UsedBudget {
		t.Fatal("stopped action wrote")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE production_plans SET control='' WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	again, e := s.ExecuteResearchMethodText(ctx, p, pr.ID, plan, nil)
	if e != nil || !reflect.DeepEqual(again, rejected) {
		t.Fatal("resume rewrote rejected original request", e)
	}
}

func TestResearchMethodTextPGWrongLeaseRemainsReceived(t *testing.T) {
	s, p, pr, id, in := researchTextFixture(t)
	ctx := context.Background()
	plan, e := s.PreviewResearchMethodText(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	received, e := s.ReserveResearchMethodText(ctx, p, pr.ID, plan)
	if e != nil {
		t.Fatal(e)
	}
	before := researchBusiness(t, s)
	proof := domain.EditLeaseProof{ResourceKind: "mask", ResourceID: domain.ID(), ClientID: domain.ID(), Generation: 1, Token: Hash("synthetic unrelated credential")}
	if _, e = s.ExecuteResearchMethodText(ctx, p, pr.ID, plan, []domain.EditLeaseProof{proof}); errorCode(e) != "scope_mismatch" {
		t.Fatal("credential scope not refused", e)
	}
	if !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("credential failure claimed result")
	}
	got, e := s.ResearchMethodTextReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, received) {
		t.Fatal("credential failure not continuable", e)
	}
	got, e = s.ExecuteResearchMethodText(ctx, p, pr.ID, plan, nil)
	if e != nil || got.State != "applied" {
		t.Fatal("explicit original request with corrected proof", e, got)
	}
}
func TestResearchMethodTextPGPreviewOriginalCreateAndInitializeRollsBack(t *testing.T) {
	s, p, pr, id, in := researchTextFixture(t)
	before := researchBusiness(t, s)
	pv, e := s.PreviewResearchMethodText(context.Background(), p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	if !pv.Section.Create || pv.Command.Type != "script.initialize" || len(pv.Changes) != 3 || pv.Command.ExpectedRevisions[pv.Section.EntityID] != 0 || pv.Command.ExpectedRevisions[pv.Section.ScriptID] != 0 {
		t.Fatal(pv)
	}
	kinds := map[string]bool{}
	for _, c := range pv.Changes {
		if c.Before != nil {
			t.Fatal("creation not new", c)
		}
		kinds[c.ResourceType] = true
	}
	if !kinds["entity"] || !kinds["boardItem"] || !kinds["scriptDocument"] || !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("incomplete changes or preview wrote")
	}
	if _, e = s.Execute(context.Background(), p, pv.Command); e == nil {
		t.Fatal("ordinary command borrowed capability")
	}
	if r := researchReadRecord(t, s, p, pr, id); r.Working.Draft != nil {
		t.Fatal("preview adopted draft")
	}
}
