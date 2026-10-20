package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

// Focused transaction fixture: real migrated PostgreSQL and original project,
// synthetic parent/admission layer. It does not claim HTTP admission or a live
// Production workflow. Those require the later concrete runtime adapter.
func researchEditFixture(t *testing.T, options ...func(*domain.ResearchMethodInputV1)) (*Store, Principal, domain.Project, string, domain.ResearchMethodInitialPlanV1) {
	t.Helper()
	s, p, pr := fixture(t)
	ctx := context.Background()
	source, e := s.PreviewResearchMethodSources(ctx, p, pr.ID, domain.ResearchMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: pr.BranchID, Sources: []domain.ResearchMethodSourceRefV1{}, NoSources: true})
	if e != nil {
		t.Fatal(e)
	}
	in := domain.ResearchMethodInputV1{SchemaVersion: 1, Topic: "明确合成的课堂讨论", Audience: "学生", Goal: "资料不足必须保留待核验", Language: "中文", Constraints: "不虚构引文", ProtectedText: "", TargetCharacters: 500, MaxSections: 1, Sources: []domain.ResearchMethodSourceRefV1{}, NoSources: true, Budget: domain.ResearchMethodBudgetV1{MaxLocalOperations: 12, MaxDurationSeconds: 3600, MaxConcurrent: 1}}
	for _, option := range options {
		option(&in)
	}
	plan, e := domain.CompileResearchMethodInitialPlanV1(in, source.Sources)
	if e != nil {
		t.Fatal(e)
	}
	id, run, install, lock := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	queries := []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,plan_revision,data) VALUES($1,$2,$3,$4,$5,'queued',1,'{}')`, []any{run, p.WorkspaceID, pr.ID, p.UserID, domain.ID()}},
		{`INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, []any{id, run, p.WorkspaceID, pr.ID, pr.BranchID, p.UserID, marshalJSON(domain.Row{"domainProfile": domain.Row{"schemaVersion": 1, "kind": domain.ResearchMethodProfileV1, "invocationId": id}})}},
		{`INSERT INTO research_method_admissions(invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt) VALUES($1,$2,$3,$4,$5,'synthetic fixture',$6,'accepted','{}')`, []any{id, p.WorkspaceID, pr.ID, pr.BranchID, p.UserID, domain.ScriptHash("synthetic fixture")}},
		{`INSERT INTO runtime_skill_installs(id,workspace_id,project_id,source_namespace,skill_id,selected_version,status,dependency_lock_id,created_by,updated_by) VALUES($1,$2,$3,'project','synthetic-research','2.0.0','enabled',$4,$5,$5)`, []any{install, p.WorkspaceID, pr.ID, lock, p.UserID}},
	}
	for _, q := range queries {
		if _, e = tx.Exec(ctx, q.sql, q.args...); e != nil {
			t.Fatal(e)
		}
	}
	def := domain.ResearchMethodExecutionV1{SchemaVersion: 1, Kind: "research-writing", Adapter: domain.ResearchMethodProfileV1, PackageSHA256: domain.ScriptHash("synthetic fixture"), MaxSources: 16, MaxSections: 24, Stages: domain.ResearchMethodStagesV1()}
	if e = CreateResearchMethodStateTx(ctx, tx, p, pr.ID, pr.BranchID, id, plan, source, def, json.RawMessage(marshalJSON(domain.Row{"id": lock, "installId": install}))); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(ctx); e != nil {
		t.Fatal(e)
	}
	return s, p, pr, id, plan
}
func researchClaimsRequest(id, branch string, p domain.ResearchMethodInitialPlanV1) domain.ResearchMethodEditRequestV1 {
	claim := domain.ResearchMethodClaimV1{ID: domain.ID(), Kind: "fact", Text: "本地课堂观察尚无可读取原记录。", Qualification: "没有资料，待核验。", Evidence: []domain.ResearchMethodClaimEvidenceV1{}}
	return domain.ResearchMethodEditRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: id, MessageID: domain.ID(), BranchID: branch, ExpectedRevision: 1, SourcesDigest: p.SourcesDigest}, Kind: "claims.commit", Claims: &domain.ResearchMethodClaimsCommitV1{Claims: []domain.ResearchMethodClaimV1{claim}, Decisions: []domain.ResearchMethodClaimDecisionV1{{ClaimID: claim.ID, Verdict: "unverified", Reason: "没有提供原件，不能当作已验证事实"}}, Confirmed: true}}
}
func researchReadRecord(t *testing.T, s *Store, p Principal, pr domain.Project, id string) ResearchMethodRecordV1 {
	t.Helper()
	tx, e := s.Pool.Begin(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(context.Background())
	r, e := ResearchMethodRecordTx(context.Background(), tx, p, pr.ID, pr.BranchID, id, false)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func researchBusiness(t *testing.T, s *Store) map[string]string {
	t.Helper()
	out := storySourceBusiness(t, s)
	for _, table := range []string{"research_method_invocations", "research_method_actions", "research_method_revisions", "research_method_budget_allocations"} {
		var h string
		if e := s.Pool.QueryRow(context.Background(), `SELECT md5(COALESCE(string_agg(to_jsonb(t)::text,'|' ORDER BY to_jsonb(t)::text),'')) FROM `+table+` t`).Scan(&h); e != nil {
			t.Fatal(e)
		}
		out[table] = h
	}
	return out
}
func TestResearchMethodEditPGOriginalReceiptConcurrentReplayAndReadOnly(t *testing.T) {
	s, p, pr, id, initial := researchEditFixture(t)
	ctx := context.Background()
	in := researchClaimsRequest(id, pr.BranchID, initial)
	before := researchBusiness(t, s)
	preview, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, researchBusiness(t, s)) {
		t.Fatal("preview wrote business")
	}
	var wg sync.WaitGroup
	results := make([]ResearchMethodEditReceiptV1, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) { defer wg.Done(); results[i], errs[i] = s.CommitResearchMethodEdit(ctx, p, pr.ID, preview) }(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || results[i].State != "applied" {
			t.Fatal(i, e, results[i])
		}
	}
	if !reflect.DeepEqual(results[0], results[1]) {
		t.Fatal("concurrent replay differs")
	}
	a := results[0]
	saved := researchBusiness(t, s)
	got, e := s.ResearchMethodEditReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(a, got) || string(marshalJSON(a)) != string(marshalJSON(got)) {
		t.Fatal("POST/GET not exact", e)
	}
	missing, e := s.ResearchMethodEditReceipt(ctx, p, pr.ID, pr.BranchID, id, domain.ID())
	if e != nil || missing.State != "not_found" {
		t.Fatal(e, missing)
	}
	if !reflect.DeepEqual(saved, researchBusiness(t, s)) {
		t.Fatal("GET wrote business")
	}
	r := researchReadRecord(t, s, p, pr, id)
	if r.Stage != "outline" || r.UsedBudget.LocalOperations != 2 || r.Revision != 2 || r.RecordsRevision != 2 || len(r.Working.ClaimReviews) != 1 || r.Working.ClaimReviews[0].ActorID != p.UserID {
		t.Fatal(r)
	}
	changed := preview
	changed.Request.Claims = &domain.ResearchMethodClaimsCommitV1{Claims: in.Claims.Claims, Decisions: []domain.ResearchMethodClaimDecisionV1{{ClaimID: in.Claims.Claims[0].ID, Verdict: "unverified", Reason: "另一个请求"}}, Confirmed: true}
	changed.After.ClaimReviews = append([]domain.ResearchMethodClaimReviewV1{}, preview.After.ClaimReviews...)
	changed.After.ClaimReviews[0].Reason = "另一个请求"
	changed.AfterDigest = domain.ResearchMethodWorkingStateDigestV1(changed.After)
	changed.Digest = ""
	changed.Digest = Hash(string(marshalJSON(changed)))
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, changed); errorCode(e) != "idempotency_conflict" {
		t.Fatal("same identity payload changed", e)
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ResearchMethodEditReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID); e == nil {
		t.Fatal("revoked GET")
	}
}
func TestResearchMethodEditPGRejectedStalePlanKeepsOriginalBudgetAndBytes(t *testing.T) {
	s, p, pr, id, initial := researchEditFixture(t)
	ctx := context.Background()
	one := researchClaimsRequest(id, pr.BranchID, initial)
	two := researchClaimsRequest(id, pr.BranchID, initial)
	a, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, one)
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, two)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, a); e != nil {
		t.Fatal(e)
	}
	before := researchReadRecord(t, s, p, pr, id)
	out, e := s.CommitResearchMethodEdit(ctx, p, pr.ID, b)
	if e != nil || out.State != "rejected" || out.Code != "research_action_changed" {
		t.Fatal(out, e)
	}
	after := researchReadRecord(t, s, p, pr, id)
	if before.Revision != after.Revision || before.WorkingDigest != after.WorkingDigest || before.UsedBudget != after.UsedBudget || after.RecordsRevision != before.RecordsRevision+1 {
		t.Fatal("reject changed content/budget", after)
	}
	got, e := s.ResearchMethodEditReceipt(ctx, p, pr.ID, pr.BranchID, id, two.Action.MessageID)
	if e != nil || !reflect.DeepEqual(got, out) {
		t.Fatal("rejected lost response", e)
	}
	again, e := s.CommitResearchMethodEdit(ctx, p, pr.ID, b)
	if e != nil || !reflect.DeepEqual(again, out) {
		t.Fatal("rejected replay", e)
	}
}
func TestResearchMethodEditPGOutlineGateAndPriorVersionsRemain(t *testing.T) {
	s, p, pr, id, initial := researchEditFixture(t)
	ctx := context.Background()
	in := researchClaimsRequest(id, pr.BranchID, initial)
	preview, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, preview); e != nil {
		t.Fatal(e)
	}
	r := researchReadRecord(t, s, p, pr, id)
	check, e := domain.CheckResearchMethodClaimsV1(r.Working.Claims, r.Working.ClaimReviews, r.CurrentPlan.Sources, true)
	if e != nil {
		t.Fatal(e)
	}
	o := domain.ResearchMethodOutlineV1{SchemaVersion: 1, SourcesDigest: check.SourcesDigest, ClaimsCheckDigest: check.Digest, Title: "保留证据边界的课堂稿", Sections: []domain.ResearchMethodOutlineSectionV1{{ID: domain.ID(), Title: "观察与未知", Purpose: "明确指出没有原记录", ClaimIDs: []string{in.Claims.Claims[0].ID}}}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{}}
	request := domain.ResearchMethodEditRequestV1{Action: in.Action, Kind: "outline.commit", Outline: &domain.ResearchMethodOutlineCommitV1{Outline: o, Confirmed: true, Reason: "逐条核对了论断、顺序与资料不足说明"}}
	request.Action.MessageID = domain.ID()
	request.Action.ExpectedRevision = r.Revision
	op, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, request)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, op); e != nil {
		t.Fatal(e)
	}
	r = researchReadRecord(t, s, p, pr, id)
	if r.Stage != "draft" || r.Working.OutlineReview == nil {
		t.Fatal(r)
	}
	change := in
	change.Action.MessageID = domain.ID()
	change.Action.ExpectedRevision = r.Revision
	change.Claims.Decisions[0].Reason = "补充说明：原记录没有提供，保留核验任务"
	cp, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, change)
	if e != nil {
		t.Fatal(e)
	}
	if len(cp.Effects) != 1 || cp.After.OutlineReview != nil {
		t.Fatal(cp)
	}
	if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, cp); e != nil {
		t.Fatal(e)
	}
	var raw []byte
	if e = s.Pool.QueryRow(ctx, `SELECT working_state FROM research_method_revisions WHERE invocation_id=$1 AND revision=3`, id).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var old domain.ResearchMethodWorkingStateV1
	if json.Unmarshal(raw, &old) != nil || old.OutlineReview == nil || old.OutlineReview.Reason != request.Outline.Reason {
		t.Fatal("old human version overwritten")
	}
}
func TestResearchMethodEditPGZeroBalanceRejectAndTransientNotAbsence(t *testing.T) {
	s, p, pr, id, initial := researchEditFixture(t)
	ctx := context.Background()
	in := researchClaimsRequest(id, pr.BranchID, initial)
	for i := 1; i < initial.Input.Budget.MaxLocalOperations; i++ {
		in.Action.MessageID = domain.ID()
		in.Action.ExpectedRevision = int64(i)
		pv, e := s.PreviewResearchMethodEdit(ctx, p, pr.ID, in)
		if e != nil {
			t.Fatal(i, e)
		}
		if _, e = s.CommitResearchMethodEdit(ctx, p, pr.ID, pv); e != nil {
			t.Fatal(i, e)
		}
	}
	r := researchReadRecord(t, s, p, pr, id)
	in.Action.MessageID = domain.ID()
	in.Action.ExpectedRevision = r.Revision
	syntheticPlan, e := domain.CompileResearchMethodEditV1(p.UserID, r.CurrentPlan, r.Working, in)
	if e != nil {
		t.Fatal(e)
	}
	out, e := s.CommitResearchMethodEdit(ctx, p, pr.ID, syntheticPlan)
	if e != nil || out.State != "rejected" || out.Code != "research_budget_exhausted" {
		t.Fatal(out, e)
	}
	after := researchReadRecord(t, s, p, pr, id)
	if r.Revision != after.Revision || r.UsedBudget != after.UsedBudget || r.WorkingDigest != after.WorkingDigest {
		t.Fatal("zero balance mutated originals")
	}
	s.Pool.Close()
	if _, e = s.ResearchMethodEditReceipt(ctx, p, pr.ID, pr.BranchID, id, in.Action.MessageID); e == nil || errorCode(e) == "not_found" {
		t.Fatal("outage reported absent", e)
	}
}
