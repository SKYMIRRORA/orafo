package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"reflect"
	"sync/atomic"
	"testing"
)

func researchRuntimeHTTPFixture(t *testing.T) (assetSearchHTTPFixture, harness.ResearchMethodInvocationRequestV1, *atomic.Int32) {
	t.Helper()
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	calls := &atomic.Int32{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "No provider allowed in manual HTTP test", 500)
	}))
	t.Cleanup(provider.Close)
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}}
	svc := harness.NewService(f.store.Pool, nil, g)
	svc.Repo.ResearchTextLoader = f.api.Assets.LoadResearchMethodText
	f.api.DomainMethods = svc
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	definition := &domain.ResearchMethodExecutionV1{SchemaVersion: 1, Kind: "research-writing", Adapter: domain.ResearchMethodProfileV1, PackageSHA256: domain.ScriptHash("synthetic research HTTP contract"), MaxSources: 16, MaxSections: 24, Stages: domain.ResearchMethodStagesV1()}
	skill := harness.Skill{ID: "test.research-http", Version: "2.0.0", Title: "合成资料方法接口验收", Description: "原件和作者审核", Instructions: "未知保持未知，模型提议不是核真", WhenNotToUse: []string{"自动事实核真"}, Capabilities: []string{"text.generate"}, Outputs: []string{"fixed-selected-sources", "reviewed-claims", "reviewed-outline", "saved-reviewed-article", "reviewed-script-translations", "fixed-evidence-package"}, Tools: []string{}, Status: "published", DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "research-writing", Research: definition}}
	saved, e := svc.Repo.SaveSkill(ctx, f.actor.WorkspaceID, f.project.ID, f.actor.UserID, skill, g)
	if e != nil {
		t.Fatal(e)
	}
	ref := saved.ID + "@" + saved.Version
	install := domain.ID()
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, e := svc.Repo.MethodInstallPreview(ctx, scope, kind, install, ref, g)
		if e != nil {
			t.Fatal(e)
		}
		enabled, e = svc.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	input := domain.ResearchMethodInputV1{SchemaVersion: 1, Topic: "合成原资料及未知边界", Audience: "学生", Goal: "写清原记录与尚待核验的区别", Language: "中文", Constraints: "不虚构核真或新资料", ProtectedText: "1.50", TargetCharacters: 500, MaxSections: 1, Sources: []domain.ResearchMethodSourceRefV1{}, NoSources: true, Budget: domain.ResearchMethodBudgetV1{MaxProviderOperations: 0, MaxOutputTokens: 0, MaxLocalOperations: 30, MaxDurationSeconds: 3600, MaxConcurrent: 1}}
	return f, harness.ResearchMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.project.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: input}, calls
}
func researchHTTPDecode(t *testing.T, f assetSearchHTTPFixture, method, path string, in, out any, wire string) []byte {
	t.Helper()
	response := request(f.api, method, path, in, f.cookie, f.csrf)
	asRow(t, response, 200)
	if response.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("private result cacheable")
	}
	if out != nil {
		// Each HTTP response is a fresh JSON object. Reusing a Go union receiver
		// would retain an omitted pointer from the preceding response.
		value := reflect.ValueOf(out).Elem()
		value.Set(reflect.Zero(value.Type()))
		if e := json.Unmarshal(response.Body.Bytes(), out); e != nil {
			t.Fatal(e)
		}
	}
	if wire != "" {
		researchSourceWire(t, wire, json.RawMessage(response.Body.Bytes()))
		if method == "POST" {
			researchSourceWire(t, wire+"-request", in)
		}
	}
	return response.Body.Bytes()
}
func researchHTTPHashes(t *testing.T, f assetSearchHTTPFixture) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range []string{"commands", "domain_events", "production_plans", "production_outbox", "runtime_runs", "runtime_attempts", "research_method_admissions", "research_method_invocations", "research_method_actions", "research_method_generations", "research_method_budget_allocations", "script_documents", "creative_entities", "assets"} {
		var raw string
		if e := f.store.Pool.QueryRow(context.Background(), `SELECT COALESCE(jsonb_agg(to_jsonb(t) ORDER BY to_jsonb(t)::text),'[]'::jsonb)::text FROM `+table+` t`).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		out[table] = data.Hash(raw)
	}
	return out
}
func TestResearchMethodRuntimeHTTPManualOriginalTextUndoAndStableServerRestore(t *testing.T) {
	f, in, calls := researchRuntimeHTTPFixture(t)
	ctx := context.Background()
	base := "/api/v1/projects/" + f.project.ID + "/research-methods"
	run := base + "/invocations/" + in.InvocationID
	q := "?branchId=" + in.BranchID
	before := researchHTTPHashes(t, f)
	var preview harness.ResearchMethodPreviewV1
	researchHTTPDecode(t, f, "POST", base+"/preview", in, &preview, "http-admission-preview")
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) {
		t.Fatal("preview wrote")
	}
	var admitted harness.ResearchMethodAdmissionV1
	original := researchHTTPDecode(t, f, "POST", base+"/invocations", harness.CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, &admitted, "http-admission-applied")
	recovered := researchHTTPDecode(t, f, "GET", run+"/admission"+q, nil, nil, "http-admission-get")
	if !bytes.Equal(original, recovered) {
		t.Fatal("original admission GET differs")
	}
	var projection harness.ResearchMethodProjectionV1
	read := func() { t.Helper(); researchHTTPDecode(t, f, "GET", run+q, nil, &projection, "") }
	read()
	action := func() domain.ResearchMethodActionV1 {
		return domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: in.BranchID, ExpectedRevision: projection.Record.Revision, SourcesDigest: projection.Record.CurrentPlan.SourcesDigest}
	}
	claim := domain.ResearchMethodClaimV1{ID: domain.ID(), Kind: "opinion", Text: "作者愿意保留1.50这个原字面值。", Qualification: "这是观点，不是独立核真结论。", Evidence: []domain.ResearchMethodClaimEvidenceV1{}}
	edit := domain.ResearchMethodEditRequestV1{Action: action(), Kind: "claims.commit", Claims: &domain.ResearchMethodClaimsCommitV1{Claims: []domain.ResearchMethodClaimV1{claim}, Decisions: []domain.ResearchMethodClaimDecisionV1{{ClaimID: claim.ID, Verdict: "opinion-reviewed", Reason: "原作者逐项核对观点边界。"}}, Confirmed: true}}
	var editPlan domain.ResearchMethodEditPlanV1
	researchHTTPDecode(t, f, "POST", run+"/edit-preview", edit, &editPlan, "http-claims-preview")
	var editReceipt data.ResearchMethodEditReceiptV1
	original = researchHTTPDecode(t, f, "POST", run+"/edit", editPlan, &editReceipt, "http-claims-applied")
	if editReceipt.State != "applied" {
		t.Fatal(editReceipt)
	}
	if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/edit/"+edit.Action.MessageID+q, nil, nil, "http-claims-get")) {
		t.Fatal("edit original GET differs")
	}
	read()
	check, e := domain.CheckResearchMethodClaimsV1(projection.Record.Working.Claims, projection.Record.Working.ClaimReviews, projection.Record.CurrentPlan.Sources, true)
	if e != nil {
		t.Fatal(e)
	}
	section := domain.ID()
	outline := domain.ResearchMethodOutlineV1{SchemaVersion: 1, SourcesDigest: check.SourcesDigest, ClaimsCheckDigest: check.Digest, Title: "保留原文边界", Sections: []domain.ResearchMethodOutlineSectionV1{{ID: section, Title: "原记录与未知", Purpose: "明确没有独立核真", ClaimIDs: []string{claim.ID}}}, OmittedClaims: []domain.ResearchMethodClaimOmissionV1{}}
	edit = domain.ResearchMethodEditRequestV1{Action: action(), Kind: "outline.commit", Outline: &domain.ResearchMethodOutlineCommitV1{Outline: outline, Confirmed: true, Reason: "逐章核对论断覆盖"}}
	researchHTTPDecode(t, f, "POST", run+"/edit-preview", edit, &editPlan, "http-outline-preview")
	researchHTTPDecode(t, f, "POST", run+"/edit", editPlan, &editReceipt, "http-outline-applied")
	if editReceipt.State != "applied" {
		t.Fatal(editReceipt)
	}
	read()
	body := domain.ResearchMethodSectionRequestV1{Action: action(), SectionID: section, Paragraphs: []domain.ResearchMethodParagraphV1{{ID: domain.ID(), Text: "作者保留原字面值1.50😀，但没有将它宣布为核实结论。"}}, Confirmed: true, Reason: "保存原稿，尚未全文审核"}
	var textPlan data.ResearchMethodTextPlanV1
	researchHTTPDecode(t, f, "POST", run+"/text-preview", body, &textPlan, "http-text-preview")
	// Simulate an interruption after durable receipt but before the original Command.
	received, e := f.store.ReserveResearchMethodText(ctx, f.actor, f.project.ID, textPlan)
	if e != nil || received.State != "received" {
		t.Fatal(e, received)
	}
	var textReceipt data.ResearchMethodTextReceiptV1
	before = researchHTTPHashes(t, f)
	researchHTTPDecode(t, f, "GET", run+"/receipts/text/"+body.Action.MessageID+q, nil, &textReceipt, "http-text-received")
	if !reflect.DeepEqual(before, researchHTTPHashes(t, f)) || textReceipt.State != "received" {
		t.Fatal("received GET mutated")
	}
	original = researchHTTPDecode(t, f, "POST", run+"/text", ResearchMethodTextHTTPV1{Plan: textPlan}, &textReceipt, "http-text-applied")
	if textReceipt.State != "applied" || textReceipt.Result == nil || len(textReceipt.Result.Changes) != 3 {
		t.Fatal(textReceipt)
	}
	if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/text/"+body.Action.MessageID+q, nil, nil, "http-text-get")) {
		t.Fatal("text GET differs")
	}
	read()
	if projection.Record.Working.DraftReview != nil {
		t.Fatal("saving auto-approved whole text")
	}
	undo := domain.ResearchMethodTextUndoRequestV1{Action: action(), OriginalMessageID: body.Action.MessageID, BeforeWorkingDigest: projection.Record.WorkingDigest, Confirmed: true, Reason: "明确撤销本次首次新稿，原大纲与论断仍保留"}
	var undoPlan data.ResearchMethodTextUndoPlanV1
	researchHTTPDecode(t, f, "POST", run+"/text-undo-preview", undo, &undoPlan, "http-undo-preview")
	client, secret := domain.ID(), data.Hash(domain.ID())
	if _, e = f.store.HeartbeatPresence(ctx, f.actor, f.project.ID, client, domain.PresenceHeartbeat{ClientToken: secret, BranchID: in.BranchID, Sequence: 1, State: domain.PresenceState{Surface: "canvas", Activity: "viewing", Selection: []string{}}}); e != nil {
		t.Fatal(e)
	}
	leases := []domain.EditLeaseProof{}
	for _, res := range undoPlan.RequiredEditLeases {
		lease, e := f.store.EditLease(ctx, f.actor, f.project.ID, res.ResourceKind, res.ResourceID)
		if e != nil {
			t.Fatal(e)
		}
		got, e := f.store.ApplyLeaseAction(ctx, f.actor, f.project.ID, res.ResourceKind, res.ResourceID, domain.LeaseAction{OperationID: domain.ID(), Action: "acquire", ClientID: client, ClientToken: secret, Token: data.Hash(domain.ID()), ExpectedGeneration: lease.Generation})
		if e != nil || got.Proof == nil {
			t.Fatal(e, got)
		}
		leases = append(leases, *got.Proof)
	}
	var undoReceipt data.ResearchMethodUndoReceiptV1
	original = researchHTTPDecode(t, f, "POST", run+"/text-undo", ResearchMethodUndoHTTPV1{Plan: undoPlan, EditLeases: leases}, &undoReceipt, "http-undo-applied")
	if undoReceipt.State != "applied" {
		t.Fatal(undoReceipt)
	}
	if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/text-undo/"+undo.Action.MessageID+q, nil, nil, "http-undo-get")) {
		t.Fatal("undo original GET differs")
	}
	read()
	if projection.Record.Working.Draft != nil || projection.Record.Working.Outline == nil || len(projection.Record.Working.Claims) != 1 {
		t.Fatal("undo lost reviewed upstream")
	}
	before = researchHTTPHashes(t, f)
	var history harness.ResearchMethodHistoryPageV1
	researchHTTPDecode(t, f, "GET", base+"/history"+q, nil, &history, "http-history")
	var index harness.ResearchMethodRecordIndexV1
	researchHTTPDecode(t, f, "GET", run+"/records"+q+"&limit=2", nil, &index, "http-records")
	researchHTTPDecode(t, f, "GET", run+q, nil, &projection, "http-projection")
	if len(history.Items) != 1 || len(index.Items) != 2 || index.NextCursor == "" || !reflect.DeepEqual(before, researchHTTPHashes(t, f)) || calls.Load() != 0 {
		t.Fatal("history incomplete or wrote/dispatched")
	}
	researchHTTPDecode(t, f, "GET", run+"/receipts/text/"+domain.ID()+q, nil, &textReceipt, "http-text-not-found")
	if textReceipt.State != "not_found" {
		t.Fatal(textReceipt)
	}
	for _, kind := range []string{"pause", "resume", "end"} {
		read()
		control := harness.ResearchMethodControlV1{Action: action(), Kind: kind, Reason: "作者明确控制原制作，不修改预算或原稿"}
		var result harness.ResearchMethodControlReceiptV1
		original = researchHTTPDecode(t, f, "POST", run+"/control", control, &result, "http-control-"+kind)
		if result.State != "applied" {
			t.Fatal(result)
		}
		if !bytes.Equal(original, researchHTTPDecode(t, f, "GET", run+"/receipts/control/"+control.Action.MessageID+q, nil, nil, "http-control-"+kind+"-get")) {
			t.Fatal("original control GET differs")
		}
	}
	var absent harness.ResearchMethodControlReceiptV1
	researchHTTPDecode(t, f, "GET", run+"/receipts/control/"+domain.ID()+q, nil, &absent, "http-control-not-found")
	if absent.State != "not_found" {
		t.Fatal(absent)
	}
	if request(f.api, "GET", run+q, nil, nil, "").Code == 200 {
		t.Fatal("unauthorized read")
	}
	bad := domain.DecodeRow(edit)
	bad["skipHumanReview"] = true
	if request(f.api, "POST", run+"/edit-preview", bad, f.cookie, f.csrf).Code != 400 {
		t.Fatal("unknown field accepted")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if request(f.api, "GET", run+"/receipts/text/"+body.Action.MessageID+q, nil, f.cookie, f.csrf).Code == 200 {
		t.Fatal("revoked cached prose returned")
	}
}
