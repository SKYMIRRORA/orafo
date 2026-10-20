package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func characterAdmitFixture(t *testing.T, proposal bool) (*promptFixture, CharacterMethodInvocationRequestV1) {
	t.Helper()
	f, in := characterMethodPGFixture(t)
	if proposal {
		in.Input.IdentityProposalTokens = 1000
		in.Input.Budget.MaxOutputTokens = 1000
		in.Input.Budget.MaxProviderOperations++
	}
	ctx := context.Background()
	preview, e := f.a.Repo.PreviewCharacterMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	got, e := f.a.Repo.CreateCharacterMethodInvocation(ctx, f.scope, CreateCharacterMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway)
	if e != nil || got.State != "accepted" {
		t.Fatal(got, e)
	}
	return f, in
}
func characterCurrent(t *testing.T, f *promptFixture, id string) data.CharacterMethodRecordV1 {
	t.Helper()
	ctx := context.Background()
	tx, e := f.s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	r, e := data.CharacterMethodRecordTx(ctx, tx, f.p, f.project.ID, f.project.BranchID, id, false)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func characterMediaRequest(t *testing.T, f *promptFixture, id, kind string) CharacterMethodMediaRequestV1 {
	t.Helper()
	r := characterCurrent(t, f, id)
	var item string
	var gen int
	if e := f.s.Pool.QueryRow(context.Background(), `SELECT id,generation FROM character_method_items WHERE invocation_id=$1 AND kind=$2 ORDER BY ordinal LIMIT 1`, id, kind).Scan(&item, &gen); e != nil {
		t.Fatal(e)
	}
	return CharacterMethodMediaRequestV1{Action: domain.CharacterMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: f.project.BranchID, ExpectedRevision: r.Revision, SourceDigest: r.SourceDigest}, SessionID: domain.ID(), ItemID: item, Generation: gen}
}
func characterConfirmFixture(t *testing.T, f *promptFixture, id string) {
	t.Helper()
	ctx := context.Background()
	r := characterCurrent(t, f, id)
	body := domain.DetailBody{SchemaVersion: 1, Name: "合成验收角色", SourceNature: "creative", SourceNote: "明确虚构角色人工填写", Fields: map[string]domain.DetailValue{"distinctiveTraits": {Value: "左眉疤痕", Knowledge: "known"}, "bodyDescription": {Knowledge: "unknown"}, "identityDescription": {Knowledge: "unknown"}}}
	req := domain.CharacterMethodIdentityRequestV1{Action: domain.CharacterMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: f.project.BranchID, ExpectedRevision: r.Revision, SourceDigest: r.SourceDigest}, Kind: "identity.save", DocumentID: domain.ID(), Body: &body, Reason: "人工填写并保存原识别特征"}
	saved, e := f.s.ExecuteCharacterMethodIdentity(ctx, f.p, f.project.ID, req, nil)
	if e != nil || saved.State != "applied" {
		t.Fatal(saved, e)
	}
	req.Action.MessageID = domain.ID()
	req.Action.ExpectedRevision = saved.Revision
	req.Action.SourceDigest = saved.SourceDigest
	req.Kind = "identity.confirm"
	req.Body = nil
	req.VersionID = saved.VersionID
	req.ExpectedDocumentRevision = saved.DocumentRevision
	req.Reason = "逐字段阅读后明确确认身份"
	confirmed, e := f.s.ExecuteCharacterMethodIdentity(ctx, f.p, f.project.ID, req, nil)
	if e != nil || confirmed.State != "applied" {
		t.Fatal(confirmed, e)
	}
}
func TestCharacterMethodMediaOriginalAdmissionBudgetAndParentDispatch(t *testing.T) {
	f, in := characterAdmitFixture(t, false)
	ctx := context.Background()
	characterConfirmFixture(t, f, in.InvocationID)
	req := characterMediaRequest(t, f, in.InvocationID, "direction")
	preview, e := f.svc.PreviewCharacterMethodMedia(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(preview.Prompt, "左眉疤痕") || strings.Contains(preview.Prompt, in.Input.Source.Description) || preview.Budget.MaxImages != 1 {
		t.Fatal("prompt duplicates source or omits confirmed identity", preview.Prompt)
	}
	input := CreateCharacterMethodMediaV1{Request: req, ExpectedPreviewDigest: preview.Digest}
	var wg sync.WaitGroup
	got := make([]CharacterMethodMediaReceiptV1, 2)
	errs := make([]error, 2)
	for i := range got {
		wg.Add(1)
		go func(i int) { defer wg.Done(); got[i], errs[i] = f.svc.CreateCharacterMethodMedia(ctx, f.scope, input) }(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || got[i].State != "applied" {
			t.Fatal(i, e, got[i])
		}
	}
	if !reflect.DeepEqual(got[0], got[1]) {
		t.Fatal("concurrent replay lost original receipt")
	}
	read, e := f.a.Repo.CharacterMethodMediaReceipt(ctx, f.scope, in.InvocationID, req.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, got[0]) {
		t.Fatal("GET original receipt", e)
	}
	stored, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil || stored.ProductionDomain == nil || stored.CharacterMethodMedia == nil || validateCharacterMethodMediaRun(stored) != nil {
		t.Fatal("Run GET lost fixed domain identity", e)
	}
	record := characterCurrent(t, f, in.InvocationID)
	if record.UsedBudget.ProviderOperations != 1 || record.UsedBudget.Images != 1 || record.UsedBudget.ReservedOutputTokens != 0 || record.UsedBudget.LocalOperations != 2 {
		t.Fatal("budget charged more than one original image", record.UsedBudget)
	}
	var runs, outboxes int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM character_method_generations WHERE invocation_id=$1`, in.InvocationID).Scan(&runs); e != nil {
		t.Fatal(e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_outbox WHERE run_id=$1`, preview.RunID).Scan(&outboxes); e != nil {
		t.Fatal(e)
	}
	if runs != 1 || outboxes != 0 || f.calls.Load() != 0 {
		t.Fatal("admission added secondary scheduler/provider", runs, outboxes, f.calls.Load())
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Done || tick.Dispatch[0].Provider || tick.Dispatch[0].ExecutionKind != "creative-run" {
		t.Fatal(tick, e)
	}
	next, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID, ActiveRuns: []string{preview.RunID}})
	if e != nil || len(next.Dispatch) != 0 || next.Done {
		t.Fatal("active child redispatched", next, e)
	}
	ordinary := Run{ID: preview.RunID, SessionID: domain.ID(), Scope: f.scope, Modality: "text", Goal: "borrow reserved identity", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 100, MaxDurationSeconds: 60}}
	if e = f.a.Repo.Create(ctx, ordinary); e == nil {
		t.Fatal("ordinary Run borrowed character media ID")
	}
}
func TestCharacterMethodMediaStaleRejectionReservesDerivedIDAndNoBudget(t *testing.T) {
	f, in := characterAdmitFixture(t, false)
	ctx := context.Background()
	characterConfirmFixture(t, f, in.InvocationID)
	req := characterMediaRequest(t, f, in.InvocationID, "direction")
	preview, e := f.svc.PreviewCharacterMethodMedia(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Execute(ctx, f.p, domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: "entity.update", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{in.Input.Source.EntityID}}, ExpectedRevisions: map[string]int64{in.Input.Source.EntityID: 1}, Payload: marshal(domain.Row{"id": in.Input.Source.EntityID, "content": "方法外改稿"})}); e != nil {
		t.Fatal(e)
	}
	input := CreateCharacterMethodMediaV1{Request: req, ExpectedPreviewDigest: preview.Digest}
	got, e := f.svc.CreateCharacterMethodMedia(ctx, f.scope, input)
	if e != nil || got.State != "rejected" {
		t.Fatal(got, e)
	}
	again, e := f.svc.CreateCharacterMethodMedia(ctx, f.scope, input)
	if e != nil || !reflect.DeepEqual(got, again) {
		t.Fatal(again, e)
	}
	var exists bool
	if e = f.s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs WHERE id=$1)`, preview.RunID).Scan(&exists); e != nil || exists {
		t.Fatal(exists, e)
	}
	r := characterCurrent(t, f, in.InvocationID)
	if r.UsedBudget.ProviderOperations != 0 || f.calls.Load() != 0 {
		t.Fatal(r.UsedBudget, f.calls.Load())
	}
	tx, e := f.s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if e = rejectTextRunIDReuse(ctx, tx, preview.RunID); e == nil {
		t.Fatal("rejected child ID not durably reserved")
	}
}
func TestCharacterMethodIdentityProposalUsesOriginalRunAndDoesNotConfirm(t *testing.T) {
	f, in := characterAdmitFixture(t, true)
	ctx := context.Background()
	req := characterMediaRequest(t, f, in.InvocationID, "identity-proposal")
	preview, e := f.svc.PreviewCharacterMethodMedia(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	got, e := f.svc.CreateCharacterMethodMedia(ctx, f.scope, CreateCharacterMethodMediaV1{Request: req, ExpectedPreviewDigest: preview.Digest})
	if e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if _, e = f.a.Repo.Transition(ctx, preview.RunID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: preview.RunID, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	if _, e = f.a.Repo.Transition(ctx, preview.RunID, Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	before, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	after, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil || !reflect.DeepEqual(before.Result, after.Result) {
		t.Fatal("finish changed original provider receipt", e)
	}
	r := characterCurrent(t, f, in.InvocationID)
	if r.Stage != "identity" || r.Source.Identity != nil || r.UsedBudget.ReservedOutputTokens != 1000 || r.UsedBudget.LocalOperations != 1 || f.calls.Load() != 1 {
		t.Fatal("proposal inferred identity or duplicate provider/budget", r.Stage, r.Source.Identity, r.UsedBudget, f.calls.Load())
	}
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT candidate FROM character_method_generations WHERE run_id=$1`, preview.RunID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var proof CharacterMethodMediaResultV1
	if json.Unmarshal(raw, &proof) != nil || proof.OriginalResult.Text == "" || proof.Image != nil {
		t.Fatal("original text proposal missing", string(raw))
	}
}
