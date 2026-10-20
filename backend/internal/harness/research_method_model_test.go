package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func researchCurrent(t *testing.T, f *promptFixture, id string) data.ResearchMethodRecordV1 {
	t.Helper()
	ctx := context.Background()
	tx, e := f.s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	r, e := data.ResearchMethodRecordTx(ctx, tx, f.p, f.project.ID, f.scope.BranchID, id, false)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func researchModelInput(t *testing.T, f *promptFixture, in ResearchMethodInvocationRequestV1) domain.ResearchMethodModelRequestV1 {
	t.Helper()
	r := researchCurrent(t, f, in.InvocationID)
	return domain.ResearchMethodModelRequestV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}, SessionID: domain.ID(), Stage: "claims", Instruction: "保持原文的 Unicode、数值与限制。", WorkingDigest: r.WorkingDigest}
}
func researchAdmit(t *testing.T, f *promptFixture, in ResearchMethodInvocationRequestV1) {
	t.Helper()
	p, e := f.a.Repo.PreviewResearchMethodInvocation(context.Background(), f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.CreateResearchMethodInvocation(context.Background(), f.scope, CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway)
	if e != nil || v.State != "accepted" {
		t.Fatal(e, v)
	}
}
func TestResearchMethodModelPGOriginalRunTypedWireConcurrentLostReceiptAndHumanBoundary(t *testing.T) {
	var calls atomic.Int32
	var expected PromptRender
	var proposal domain.ResearchMethodProposalV1
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body struct {
			Messages  []gateway.Message `json:"messages"`
			Tools     []any             `json:"tools"`
			MaxTokens int               `json:"max_completion_tokens"`
		}
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if !reflect.DeepEqual(body.Messages, expected.Messages) || len(body.Tools) != 1 || body.MaxTokens != 2048 {
			t.Error("actual request differs from full reviewed model preview")
		}
		for _, absent := range []string{"UNSELECTED_PREFIX", "UNSELECTED_SUFFIX", "SESSION_HISTORY_POISON"} {
			if strings.Contains(string(marshal(body.Messages)), absent) {
				t.Error("unselected/history material leaked", absent)
			}
		}
		if out := os.Getenv("ORAFO_RESEARCH_WIRE"); out != "" {
			if e := os.MkdirAll(out, 0700); e != nil {
				t.Error(e)
			}
			if e := os.WriteFile(filepath.Join(out, "original-run-provider-request.json"), marshal(body), 0600); e != nil {
				t.Error(e)
			}
		}
		call := gateway.ToolCall{ID: "research-test-call", Type: "function"}
		call.Function.Name = researchMethodTool
		call.Function.Arguments = string(marshal(proposal))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}, "finish_reason": "tool_calls"}}, "usage": domain.Row{"prompt_tokens": 22, "completion_tokens": 31}})
	}))
	defer server.Close()
	f, in := researchAdmissionFixtureConfigured(t, func(f *promptFixture) {
		f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}
		f.a.Gateway.Client = server.Client()
	})
	ctx := context.Background()
	researchAdmit(t, f, in)
	r := researchCurrent(t, f, in.InvocationID)
	source := r.CurrentPlan.Sources[0]
	proposal = domain.ResearchMethodProposalV1{SchemaVersion: 1, Stage: "claims", Claims: &domain.ResearchMethodClaimsProposalV1{Claims: []domain.ResearchMethodProposedClaimV1{{ID: domain.ID(), Kind: "fact", Text: "原记录包含1.50。", Qualification: "仅原资料的文字记录，未独立核真。", Evidence: []domain.ResearchMethodProposedEvidenceV1{{Relation: "supports", SourceID: source.Source.SourceID, Start: source.Start, End: source.End, Quote: source.Text, OffsetUnit: "unicode_scalar"}}}}, Notes: []string{"没有独立核实事实。"}}}
	request := researchModelInput(t, f, in)
	preview, e := f.svc.PreviewResearchMethodModel(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	expected = preview.Render
	create := CreateResearchMethodModelV1{Request: request, ExpectedPreviewDigest: preview.Digest}
	before := researchAdmissionTableHashes(t, f)
	if _, e = f.svc.PreviewResearchMethodModel(ctx, f.scope, request); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, researchAdmissionTableHashes(t, f)) {
		t.Fatal("preview changed business")
	}
	var wg sync.WaitGroup
	results := make([]ResearchMethodModelReceiptV1, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = f.svc.CreateResearchMethodModel(ctx, f.scope, create)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || results[i].State != "applied" {
			t.Fatal(i, e, results[i])
		}
	}
	read, e := f.a.Repo.ResearchMethodModelReceipt(ctx, f.scope, in.InvocationID, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, results[0]) || !reflect.DeepEqual(read, results[1]) || string(marshal(read)) != string(marshal(results[0])) {
		t.Fatal("POST/GET original proof differs", e)
	}
	before = researchAdmissionTableHashes(t, f)
	missing, e := f.a.Repo.ResearchMethodModelReceipt(ctx, f.scope, in.InvocationID, domain.ID())
	if e != nil || missing.State != "not_found" || !reflect.DeepEqual(before, researchAdmissionTableHashes(t, f)) {
		t.Fatal("GET wrote", e)
	}
	if calls.Load() != 0 {
		t.Fatal("admission dispatched model before original workflow")
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	d := tick.Dispatch[0]
	if d.RunID != preview.RunID || d.ExecutionKind != "creative-run" || d.Provider {
		t.Fatal("new scheduler or wrong child", d)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Running}); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || result.Outcome != "completed" || result.Result.Outcome != "research_method_candidate" {
		t.Fatal(e, result)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Succeeded, Reason: "typed candidate only"}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	after := researchCurrent(t, f, in.InvocationID)
	if len(after.Working.Claims) != 0 || len(after.Working.ClaimReviews) != 0 || after.Working.Draft != nil || after.UsedBudget.ProviderOperations != 1 || after.UsedBudget.ReservedOutputTokens != 2048 || after.UsedBudget.LocalOperations != 2 {
		t.Fatal("candidate changed human state or charged twice", after)
	}
	if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1}); e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 1 {
		t.Fatal("replay sent model twice")
	}
	if n, e := f.a.Repo.methodHistoricalRuns(ctx, f.scope, "test.research-writing"); e != nil || n != 1 {
		t.Fatal("child double counted", n, e)
	}
	var candidateRaw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT candidate FROM research_method_generations WHERE run_id=$1`, d.RunID).Scan(&candidateRaw); e != nil {
		t.Fatal(e)
	}
	var candidate ResearchMethodCandidateV1
	if e = json.Unmarshal(candidateRaw, &candidate); e != nil || !reflect.DeepEqual(candidate.Proposal, proposal) {
		t.Fatal("actual candidate", e)
	}
	copyReq := researchModelInput(t, f, in)
	copyReq.ReplacesRunID = d.RunID
	if _, e = f.svc.PreviewResearchMethodModel(ctx, f.scope, copyReq); e == nil {
		t.Fatal("new ID exceeded original zero redo allowance")
	}
	if out := os.Getenv("ORAFO_RESEARCH_WIRE"); out != "" {
		for name, v := range map[string]any{"model-applied.json": read, "model-preview-original-run.json": preview, "model-candidate-original-run.json": candidate} {
			if e := os.WriteFile(filepath.Join(out, name), marshal(v), 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
}

func TestResearchMethodModelPGStalePreviewDurableRejectAndGenericRunReservation(t *testing.T) {
	f, in := researchAdmissionFixture(t)
	ctx := context.Background()
	researchAdmit(t, f, in)
	request := researchModelInput(t, f, in)
	preview, e := f.svc.PreviewResearchMethodModel(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	request.Instruction += "changed"
	create := CreateResearchMethodModelV1{Request: request, ExpectedPreviewDigest: preview.Digest}
	before := researchCurrent(t, f, in.InvocationID)
	receipt, e := f.svc.CreateResearchMethodModel(ctx, f.scope, create)
	if e != nil || receipt.State != "rejected" || receipt.Code != "RESEARCH_MODEL_CHANGED" {
		t.Fatal(e, receipt)
	}
	read, e := f.a.Repo.ResearchMethodModelReceipt(ctx, f.scope, in.InvocationID, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, receipt) {
		t.Fatal(e, "original rejected receipt")
	}
	after := researchCurrent(t, f, in.InvocationID)
	if before.UsedBudget != after.UsedBudget || before.WorkingDigest != after.WorkingDigest || before.Revision != after.Revision {
		t.Fatal("reject consumed budget or changed body")
	}
	ordinary := Run{ID: preview.RunID, SessionID: domain.ID(), Scope: f.scope, Goal: "cross-entry", Modality: "text", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 60}}
	if e = f.a.Repo.Create(ctx, ordinary); e == nil {
		t.Fatal("generic Run consumed rejected ID")
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, preview.RunID).Scan(&n); e != nil || n != 0 || f.calls.Load() != 0 {
		t.Fatal("rejected request created provider work", e, n)
	}
}

func TestResearchMethodModelPGSpoolFinalizationOriginalAttemptAndNoSecondPOST(t *testing.T) {
	var calls atomic.Int32
	proposal := domain.ResearchMethodProposalV1{SchemaVersion: 1, Stage: "claims", Claims: &domain.ResearchMethodClaimsProposalV1{Claims: []domain.ResearchMethodProposedClaimV1{{ID: domain.ID(), Kind: "opinion", Text: "这是作者可保留的讨论观点。", Qualification: "观点并非已核真事实。", Evidence: []domain.ResearchMethodProposedEvidenceV1{}}}, Notes: []string{"没有引用资料来支持此观点。"}}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		call := gateway.ToolCall{ID: "spool-call", Type: "function"}
		call.Function.Name = researchMethodTool
		call.Function.Arguments = string(marshal(proposal))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}, "finish_reason": "tool_calls"}}, "usage": domain.Row{"prompt_tokens": 12, "completion_tokens": 30}})
	}))
	defer server.Close()
	f, in := researchAdmissionFixtureConfigured(t, func(f *promptFixture) {
		f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}
		f.a.Gateway.Client = server.Client()
	})
	ctx := context.Background()
	researchAdmit(t, f, in)
	request := researchModelInput(t, f, in)
	p, e := f.svc.PreviewResearchMethodModel(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.svc.CreateResearchMethodModel(ctx, f.scope, CreateResearchMethodModelV1{Request: request, ExpectedPreviewDigest: p.Digest}); e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	d := tick.Dispatch[0]
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Running}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, `CREATE FUNCTION research_test_candidate_failure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.candidate IS NOT NULL AND OLD.candidate IS NULL THEN RAISE EXCEPTION 'synthetic candidate database interruption'; END IF; RETURN NEW; END $$; CREATE TRIGGER research_test_candidate_failure BEFORE UPDATE ON research_method_generations FOR EACH ROW EXECUTE FUNCTION research_test_candidate_failure()`); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1}); e == nil {
		t.Fatal("injected failure did not interrupt finalization")
	}
	old, e := f.a.Repo.Attempt(ctx, d.RunID+"-step-0001")
	if e != nil || old.Status != "dispatching" {
		t.Fatal(e, old.Status)
	}
	if _, e = f.a.loadSpool(old.OperationID); e != nil {
		t.Fatal("actual provider result missing spool", e)
	}
	if _, e = f.s.Pool.Exec(ctx, `DROP TRIGGER research_test_candidate_failure ON research_method_generations`); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || result.Outcome != "completed" || result.Result.Outcome != "research_method_candidate" {
		t.Fatal("original JSONB Attempt/spool cannot finalize", e, result)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 1 {
		t.Fatal("spool recovery repeated provider request", calls.Load())
	}
	r := researchCurrent(t, f, in.InvocationID)
	if r.UsedBudget.ProviderOperations != 1 || r.UsedBudget.LocalOperations != 2 || len(r.Working.ClaimReviews) != 0 || len(r.Working.Claims) != 0 {
		t.Fatal("recovery changed human work or charged twice", r)
	}
}
