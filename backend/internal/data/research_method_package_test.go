package data

import (
	"bytes"
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func researchPackagePGFixture(t *testing.T) (*Store, Principal, domain.Project, string, ResearchMethodPackagePlanV1) {
	t.Helper()
	s, p, pr, id, _, _, _ := researchSavedTextFixture(t)
	ctx := context.Background()
	r := researchReadRecord(t, s, p, pr, id)
	edit := researchReviewRequest(t, r, pr)
	pv, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, edit)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, pv); e != nil {
		t.Fatal(e)
	}
	r = researchReadRecord(t, s, p, pr, id)
	request := domain.ResearchMethodPackageRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: pr.BranchID, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}, Name: "资料观察原稿", Version: "1.0.0", Confirmed: true, Reason: "已通读原文与证据边界，保存私有固定版本"}
	before := researchBusiness(t, s)
	plan, e := s.PreviewResearchMethodPackage(ctx, p, pr.ID, request)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("package preview wrote")
	}
	return s, p, pr, id, plan
}
func researchPackageActualBytesContext(t *testing.T, s *Store, p Principal, pr domain.Project, plan ResearchMethodPackagePlanV1) (context.Context, []byte) {
	t.Helper()
	ctx := context.Background()
	if _, e := s.ReserveResearchMethodPackage(ctx, p, pr.ID, plan); e != nil {
		t.Fatal(e)
	}
	m, files, e := s.ResearchMethodPackageMaterial(ctx, p, pr.ID, plan)
	if e != nil {
		t.Fatal(e)
	}
	var archive bytes.Buffer
	if e = domain.WriteResearchMethodPackageV1(ctx, &archive, m, files, domain.ResearchMethodPackageMaxBytesV1); e != nil {
		t.Fatal(e)
	}
	actual := append([]byte{}, archive.Bytes()...)
	verifier := func(ctx context.Context, p Principal, asset domain.Row, m domain.ResearchMethodPackageManifestV1, files map[string][]byte) error {
		sum, n, e := domain.ResearchMethodPackageBytesV1(ctx, m, files)
		if e != nil {
			return e
		}
		if sum != domain.ScriptHash(string(actual)) || n != int64(len(actual)) || sum != domain.String(asset, "sha256") || n != int64(domain.Number(asset, "size")) {
			return domain.E("research_package_changed", "实际 ZIP 与原确认清单不同")
		}
		return nil
	}
	return WithResearchMethodArchiveVerifier(ctx, verifier), actual
}
func TestResearchMethodPackagePGActualOriginalAssetCommandAndConcurrentReceipt(t *testing.T) {
	s, p, pr, id, plan := researchPackagePGFixture(t)
	ctx, raw := researchPackageActualBytesContext(t, s, p, pr, plan)
	if len(raw) == 0 || len(plan.Changes) != 3 {
		t.Fatal("actual package or full changes missing", len(plan.Changes))
	}
	if _, e := s.Execute(ctx, p, plan.Command); errorCode(e) != "research_action_conflict" {
		t.Fatal("public reserved command", e)
	}
	before := researchBusiness(t, s)
	got, e := s.ResearchMethodPackageReceipt(ctx, p, pr.ID, pr.BranchID, id, plan.Request.Action.MessageID)
	if e != nil || got.State != "received" || !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("received GET wrote", e)
	}
	var wg sync.WaitGroup
	results := make([]ResearchMethodPackageReceiptV1, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = s.ExecuteResearchMethodPackage(ctx, p, pr.ID, plan, nil)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || results[i].State != "applied" {
			t.Fatal(i, e, results[i].Code)
		}
	}
	if !reflect.DeepEqual(results[0], results[1]) {
		t.Fatal("concurrent receipt mismatch")
	}
	after := researchBusiness(t, s)
	again, e := s.ResearchMethodPackageReceipt(ctx, p, pr.ID, pr.BranchID, id, plan.Request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(again, results[0]) || !reflect.DeepEqual(after, researchBusiness(t, s)) {
		t.Fatal("lost response GET mismatch", e)
	}
	r := researchReadRecord(t, s, p, pr, id)
	if r.Lifecycle != "complete" || r.Stage != "complete" || r.WorkingDigest != plan.Manifest.WorkingDigest {
		t.Fatal("incomplete or rewritten body")
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM research_method_packages WHERE invocation_id=$1`, id).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	var selected int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE entity_id=$1 AND branch_id=$2 AND selected`, plan.Command.Scope.EntityIDs[0], pr.BranchID).Scan(&selected); e != nil || selected != 0 {
		t.Fatal("package silently selected", e)
	}
	changed := plan
	changed.Request.Reason = "different original intent"
	changed.Digest = ""
	changed.Digest = Hash(string(marshalJSON(changed)))
	if _, e = s.ReserveResearchMethodPackage(ctx, p, pr.ID, changed); errorCode(e) != "idempotency_conflict" {
		t.Fatal("same original id changed", e)
	}
}
func TestResearchMethodPackagePGNoVerifierAndTamperCannotPublish(t *testing.T) {
	s, p, pr, id, plan := researchPackagePGFixture(t)
	ctx := context.Background()
	received, e := s.ReserveResearchMethodPackage(ctx, p, pr.ID, plan)
	if e != nil {
		t.Fatal(e)
	}
	before := researchBusiness(t, s)
	if _, e = s.ExecuteResearchMethodPackage(ctx, p, pr.ID, plan, nil); errorCode(e) != "research_package_unavailable" {
		t.Fatal("missing actual bytes verifier", e)
	}
	if !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("unavailable wrote business")
	}
	got, e := s.ResearchMethodPackageReceipt(ctx, p, pr.ID, pr.BranchID, id, plan.Request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, received) {
		t.Fatal("unavailable pretended failure", e)
	}
	ctx = WithResearchMethodArchiveVerifier(ctx, func(context.Context, Principal, domain.Row, domain.ResearchMethodPackageManifestV1, map[string][]byte) error {
		return domain.E("research_package_changed", "实际ZIP字节被修改")
	})
	rejected, e := s.ExecuteResearchMethodPackage(ctx, p, pr.ID, plan, nil)
	if e != nil || rejected.State != "rejected" {
		t.Fatal(e, rejected.Code)
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE id=$1`, plan.AssetID).Scan(&count); e != nil || count != 0 {
		t.Fatal("orphan asset", count, e)
	}
	r := researchReadRecord(t, s, p, pr, id)
	if r.Revision != plan.Request.Action.ExpectedRevision || r.Lifecycle != "active" {
		t.Fatal("refusal completed method")
	}
	before = researchBusiness(t, s)
	again, e := s.ResearchMethodPackageReceipt(ctx, p, pr.ID, pr.BranchID, id, plan.Request.Action.MessageID)
	a, _ := json.Marshal(again)
	b, _ := json.Marshal(rejected)
	if e != nil || !bytes.Equal(a, b) || !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("rejected GET changed", e)
	}
}

func TestResearchMethodPackagePGOutsideEditInvalidatesOriginalPreparedBytes(t *testing.T) {
	s, p, pr, id, plan := researchPackagePGFixture(t)
	ctx, _ := researchPackageActualBytesContext(t, s, p, pr, plan)
	r := researchReadRecord(t, s, p, pr, id)
	pin := r.Working.Draft.Text
	blocks := append([]domain.ScriptBlock{}, pin.Document.Blocks...)
	blocks[0].Text += " 原编辑器后来明确补写。"
	var entityRevision int64
	if e := s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, plan.Command.Scope.EntityIDs[0]).Scan(&entityRevision); e != nil {
		t.Fatal(e)
	}
	c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: "script.save", Scope: plan.Command.Scope, ExpectedRevisions: map[string]int64{pin.ScriptID: pin.Revision, plan.Command.Scope.EntityIDs[0]: entityRevision}, Payload: marshalJSON(domain.Row{"id": pin.ScriptID, "blocks": blocks, "scenes": pin.Document.Scenes})}
	if _, e := s.Execute(ctx, p, c); e != nil {
		t.Fatal(e)
	}
	out, e := s.ExecuteResearchMethodPackage(ctx, p, pr.ID, plan, nil)
	if e != nil || out.State != "rejected" || out.Code != "research_draft_stale" {
		t.Fatal("stale full review ignored", e, out.Code)
	}
	after := researchReadRecord(t, s, p, pr, id)
	if after.UsedBudget != r.UsedBudget || after.WorkingDigest != r.WorkingDigest || after.Lifecycle != "active" {
		t.Fatal("rejection spent budget or repinned source")
	}
	var count int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE id=$1`, plan.AssetID).Scan(&count); e != nil || count != 0 {
		t.Fatal("old prepared bytes published", e)
	}
	// A late staging failure cannot rewrite an already decided original request.
	replay, e := s.ResearchMethodPackagePreparationFailure(ctx, p, pr.ID, plan, domain.E("research_package_changed", "late staging result"))
	if e != nil || !reflect.DeepEqual(replay, out) {
		t.Fatal("terminal receipt changed", e)
	}
}
