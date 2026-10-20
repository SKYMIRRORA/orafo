package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"go.temporal.io/sdk/mocks"
	"net/http"
	"net/http/httptest"
	"orafo/internal/assets"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func experimentFixture(t *testing.T) (*promptFixture, ExperimentPlan, ExperimentAccept) {
	t.Helper()
	f := newPromptFixture(t)
	f.svc.Temporal = &mocks.Client{}
	assetStore := &assets.Service{Store: f.s, Root: t.TempDir()}
	f.svc.SetExperimentSink(func(ctx context.Context, run Run, operation string, file gateway.Artifact) (string, error) {
		_, take, e := assetStore.RegisterOperationInBranchWithProvenance(ctx, f.p, run.Scope.ProjectID, run.Scope.BranchID, "", operation, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	})
	p := f.publish(t, authorPromptFixture(), 0)
	var next PromptDefinition
	_ = json.Unmarshal(marshal(p), &next)
	next.Sections[0].Content = "请重新表达：{{task.value}}"
	next = f.publish(t, next, p.Version)
	request := ExperimentPrepare{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, DefinitionID: p.ID, BaselineRevision: p.Version, CandidateRevision: next.Version, Question: "表达差异是否清楚？", Rubric: "意思完整且语言自然", Cases: []ExperimentCase{{ID: uuid.NewString(), Name: "同一段文字", Goal: "保持共同输入", Bindings: map[string]Binding{"task.value": {Value: "共同输入🌊"}}}}, Repetitions: 1, MaxOutputTokens: 128, MaxDurationSeconds: 300}
	plan, e := f.svc.PrepareExperiment(context.Background(), f.scope, request)
	if e != nil || !plan.Ready {
		t.Fatal("prepare", e, plan.Diagnostics)
	}
	return f, plan, ExperimentAccept{ID: uuid.NewString(), ExperimentID: uuid.NewString(), PlanID: plan.ID, ProjectID: f.project.ID, ExpectedInputHash: plan.InputHash, RequestLimit: plan.RequestLimit, OutputTokenLimit: plan.OutputTokenLimit, UnknownCostAcknowledged: true}
}

func TestPromptExperimentPGStopKeepsUnknownReservationAndNeverRetries(t *testing.T) {
	f, _, in := experimentFixture(t)
	ctx := context.Background()
	exp := acceptedExperiment(t, f, in)
	// The same capability/model was frozen. Change only this local mock server's
	// reply to simulate a dispatched request whose external result is unknown.
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		conn, _, e := w.(http.Hijacker).Hijack()
		if e == nil {
			_ = conn.Close()
		}
	}))
	defer server.Close()
	f.a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "mock-only", AllowHTTP: true}, Client: server.Client()}
	// Capability digest includes endpoint identity, so this transport replacement
	// is deliberate test wiring after admission; production admission checks still
	// run against the frozen gateway configured on Activities.
	first := exp.Samples[0]
	run, e := f.a.Repo.Get(ctx, first.RunID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.executeStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 1 {
		t.Fatal("expected dispatched request", calls.Load(), result)
	}
	attempt, e := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
	if e != nil || attempt.Status != "unknown_outcome" {
		t.Fatal(attempt.Status, e, result)
	}
	stop := ExperimentStop{ID: uuid.NewString(), ProjectID: f.project.ID, ExperimentID: exp.ID, ExpectedRevision: 1}
	if _, e = f.a.Repo.StopExperiment(ctx, f.scope, stop); e != nil {
		t.Fatal(e)
	}
	var budgetState string
	if e = f.s.Pool.QueryRow(ctx, `SELECT status FROM runtime_budget WHERE operation_id=$1`, attempt.OperationID).Scan(&budgetState); e != nil || budgetState == "released" {
		t.Fatal("unknown budget released", budgetState, e)
	}
	current, e := f.a.Repo.Get(ctx, run.ID)
	if e != nil || current.Control != "" {
		t.Fatal("stop cancelled already-dispatched unknown", current.Control, e)
	}
	second, e := f.a.Repo.Get(ctx, exp.Samples[1].RunID)
	if e != nil || second.Control != "cancel" {
		t.Fatal("pending sample not stopped", second.Control, e)
	}
	for _, id := range []string{run.ID, second.ID} {
		if _, e = f.a.executeStep(ctx, StepInput{RunID: id, Step: 1}); e != nil {
			t.Fatal(e)
		}
	}
	if calls.Load() != 1 {
		t.Fatal("unknown automatically retried", calls.Load())
	}
}

func TestPromptExperimentPGChangedSourceRollsBackWholeMatrix(t *testing.T) {
	f := newPromptFixture(t)
	f.svc.Temporal = &mocks.Client{}
	ctx := context.Background()
	p := authorPromptFixture()
	p.Variables[0].Type = "object-ref"
	p.Bindings["task.value"] = Binding{Value: map[string]any{"id": f.scope.ObjectIDs[0], "revision": float64(1), "field": "content"}}
	base := f.publish(t, p, 0)
	var next PromptDefinition
	_ = json.Unmarshal(marshal(base), &next)
	next.Sections[0].Content = "同一原稿另一种表达：{{task.value}}"
	next = f.publish(t, next, base.Version)
	request := ExperimentPrepare{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, DefinitionID: base.ID, BaselineRevision: base.Version, CandidateRevision: next.Version, Question: "保持原稿是否完整", Rubric: "保留全部信息", Cases: []ExperimentCase{{ID: uuid.NewString(), Name: "固定原稿", Goal: "保持原稿", Bindings: base.Bindings}}, Repetitions: 2, MaxOutputTokens: 64, MaxDurationSeconds: 60}
	plan, e := f.svc.PrepareExperiment(ctx, f.scope, request)
	if e != nil || !plan.Ready {
		t.Fatal(e, plan.Diagnostics)
	}
	_, e = f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "entity.update", SchemaVersion: 1, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: f.scope.ObjectIDs}, ExpectedRevisions: map[string]int64{f.scope.ObjectIDs[0]: 1}, Payload: marshal(domain.Row{"id": f.scope.ObjectIDs[0], "content": "修改后的来源"})})
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.svc.AcceptExperiment(ctx, f.scope, ExperimentAccept{ID: uuid.NewString(), ExperimentID: uuid.NewString(), PlanID: plan.ID, ProjectID: f.project.ID, ExpectedInputHash: plan.InputHash, RequestLimit: 4, OutputTokenLimit: 256, UnknownCostAcknowledged: true})
	referenceErrorCode(t, e, "PROMPT_SOURCE_CONFLICT")
	for _, table := range []string{"runtime_runs", "runtime_outbox", "runtime_budget", "runtime_prompt_experiments"} {
		var n int
		if e = f.s.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&n); e != nil || n != 0 {
			t.Fatal("partial admission", table, n, e)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("source conflict invoked model")
	}
}
func acceptedExperiment(t *testing.T, f *promptFixture, in ExperimentAccept) PromptExperiment {
	t.Helper()
	ctx := context.Background()
	if _, e := f.svc.AcceptExperiment(ctx, f.scope, in); e != nil {
		t.Fatal("accept", e)
	}
	exp, e := f.a.Repo.Experiment(ctx, f.scope, in.ExperimentID)
	if e != nil {
		t.Fatal(e)
	}
	return exp
}
func executeExperiment(t *testing.T, f *promptFixture, exp PromptExperiment) {
	t.Helper()
	ctx := context.Background()
	for _, sample := range exp.Samples {
		if _, e := f.a.Repo.Transition(ctx, sample.RunID, Running, ""); e != nil {
			t.Fatal(e)
		}
		result, e := f.a.executeStep(ctx, StepInput{RunID: sample.RunID, Step: 1})
		if e != nil || result.Outcome != "completed" {
			t.Fatal("execute", result, e)
		}
	}
}
func TestPromptExperimentPGAtomicBudgetIdempotencyAndIsolation(t *testing.T) {
	f, plan, in := experimentFixture(t)
	ctx := context.Background()
	if f.calls.Load() != 0 || plan.ProviderCalls != 0 || plan.RequestLimit != 2 || plan.OutputTokenLimit != 256 {
		t.Fatal("compile made a call or matrix wrong")
	}
	bad := in
	bad.UnknownCostAcknowledged = false
	_, e := f.svc.AcceptExperiment(ctx, f.scope, bad)
	referenceErrorCode(t, e, "EXPERIMENT_AUTHORIZATION_REQUIRED")
	var beforeAssets, beforeTakes int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM assets`).Scan(&beforeAssets)
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes`).Scan(&beforeTakes)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := f.svc.AcceptExperiment(ctx, f.scope, in); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var runs, outbox int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs)
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_outbox WHERE kind='start'`).Scan(&outbox)
	if runs != 2 || outbox != 2 || f.calls.Load() != 0 {
		t.Fatal(runs, outbox, f.calls.Load())
	}
	exp, e := f.a.Repo.Experiment(ctx, f.scope, in.ExperimentID)
	if e != nil {
		t.Fatal(e)
	}
	executeExperiment(t, f, exp)
	if f.calls.Load() != 2 {
		t.Fatal("actual loopback requests", f.calls.Load())
	}
	var assets, takes, results int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM assets`).Scan(&assets)
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes`).Scan(&takes)
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_prompt_experiment_results`).Scan(&results)
	if assets != beforeAssets || takes != beforeTakes || results != 2 {
		t.Fatal("experiment escaped isolation", assets, takes, results)
	}
	list, e := f.a.Repo.ListBranch(ctx, f.p.WorkspaceID, f.project.ID, f.project.BranchID)
	if e != nil || len(list) != 0 {
		t.Fatal("ordinary runtime leaked experiment", list, e)
	}
	records, e := f.a.Repo.PromptRecords(ctx, f.p.WorkspaceID, f.project.ID)
	if e != nil || records[0].DefaultRevision != nil {
		t.Fatal("experiment changed default", e)
	}
	for _, sample := range exp.Samples {
		res := f.http("GET", "/runs/"+sample.RunID, nil)
		if !strings.Contains(res.Body.String(), "EXPERIMENT_RESULT_ROUTE_REQUIRED") {
			t.Fatal("ordinary endpoint leak", res.Code, res.Body.String())
		}
	}
	if res := f.http("GET", "/experiments/commands/"+uuid.NewString()+"?projectId="+f.project.ID, nil); res.Code != 404 {
		t.Fatal("missing receipt", res.Code)
	}
}
func TestPromptExperimentPGBlindProjectionRevealTransferAndRevocation(t *testing.T) {
	f, plan, in := experimentFixture(t)
	ctx := context.Background()
	exp := acceptedExperiment(t, f, in)
	executeExperiment(t, f, exp)
	begin := ExperimentReviewCommand{ID: uuid.NewString(), ProjectID: f.project.ID, ExperimentID: exp.ID, ReviewID: uuid.NewString(), Kind: "review.begin", CaseID: plan.Request.Cases[0].ID, Repetition: 1, Blind: true}
	if _, e := f.a.Repo.ExecuteExperimentReview(ctx, f.scope, begin); e != nil {
		t.Fatal(e)
	}
	view, e := f.a.Repo.ExperimentReview(ctx, f.scope, exp.ID, begin.ReviewID)
	if e != nil || !view.Blind || len(view.Outputs) != 2 {
		t.Fatal(view, e)
	}
	raw := string(marshal(view))
	for _, sample := range exp.Samples {
		for _, private := range []string{sample.RunID, sample.ID, sample.PreviewID, `"resolvedRevision"`, `"sourceMap"`, `"sha256"`, `"mimeType"`, `"fileName"`, `"baseline"`, `"candidate"`, `"providerRequestId"`} {
			if strings.Contains(raw, private) {
				t.Fatal("blind response leaks", private)
			}
		}
	}
	for _, out := range view.Outputs {
		if out.Text == "" || out.Result != nil || out.Run != nil || out.Attempt != nil {
			t.Fatal("bad anonymous projection", out)
		}
	}
	judge := begin
	judge.ID = uuid.NewString()
	judge.Kind = "review.judge"
	judge.ExpectedRevision = 1
	judge.Judgment = "tie"
	if _, e = f.a.Repo.ExecuteExperimentReview(ctx, f.scope, judge); e != nil {
		t.Fatal(e)
	}
	reveal := begin
	reveal.ID = uuid.NewString()
	reveal.Kind = "review.reveal"
	reveal.ExpectedRevision = 2
	if _, e = f.a.Repo.ExecuteExperimentReview(ctx, f.scope, reveal); e != nil {
		t.Fatal(e)
	}
	view, e = f.a.Repo.ExperimentReview(ctx, f.scope, exp.ID, begin.ReviewID)
	if e != nil || view.Blind || view.RevealedAt == nil || view.Outputs[0].Result == nil || view.Outputs[0].Run == nil {
		t.Fatal("revealed provenance unavailable", e)
	}
	reset := begin
	reset.ID = uuid.NewString()
	reset.ReviewID = uuid.NewString()
	_, e = f.a.Repo.ExecuteExperimentReview(ctx, f.scope, reset)
	referenceErrorCode(t, e, "EXPERIMENT_REVIEW_CONFLICT")
	chosen := view.Outputs[0]
	transfer := ExperimentTransfer{ID: uuid.NewString(), ProjectID: f.project.ID, ExperimentID: exp.ID, ReviewID: view.ID, Label: "A", ResultID: chosen.Result.ID, ExpectedSHA256: chosen.Result.SHA256, TargetProjectID: f.project.ID, TargetBranchID: f.project.BranchID}
	receipt, e := f.svc.AcceptExperimentTransfer(ctx, f.scope, transfer)
	if e != nil || receipt.Status != "pending" {
		t.Fatal(receipt, e)
	}
	// Simulate loss after the ordinary asset command committed, before experiment
	// receipt commit. Reconciliation must use the identical registration operation.
	originalSink := f.svc.experimentSink
	first := true
	f.svc.experimentSink = func(c context.Context, r Run, op string, file gateway.Artifact) (string, error) {
		ref, e := originalSink(c, r, op, file)
		if e == nil && first {
			first = false
			return "", errors.New("simulated response loss after commit")
		}
		return ref, e
	}
	if e = f.svc.DispatchExperimentTransferOnce(ctx); e == nil {
		t.Fatal("expected simulated loss")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	f.s.Pool.Exec(ctx, `UPDATE runtime_prompt_experiment_transfers SET next_attempt_at=now() WHERE id=$1`, transfer.ID)
	if e = f.svc.DispatchExperimentTransferOnce(ctx); e != nil {
		t.Fatal(e)
	}
	receipt, e = f.a.Repo.ExperimentReceipt(ctx, f.scope, transfer.ID)
	if e != nil || receipt.Status != "applied" || receipt.OutputRef == "" {
		t.Fatal(receipt, e)
	}
	var takes, selected int
	f.s.Pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE selected) FROM takes`).Scan(&takes, &selected)
	if takes != 1 || selected != 0 {
		t.Fatal("transfer duplicate or adopted", takes, selected)
	}
	if f.calls.Load() != 2 {
		t.Fatal("transfer invoked provider", f.calls.Load())
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"/experiments/commands/" + transfer.ID, "/experiments/" + exp.ID + "/reviews/" + view.ID} {
		res := f.http("GET", path+"?projectId="+f.project.ID, nil)
		if res.Code != 200 {
			t.Fatal("old receipt unavailable", res.Code, res.Body.String())
		}
	}
	transfer.ID = uuid.NewString()
	res := f.http("POST", "/experiments/transfers", transfer)
	if res.Code != 403 {
		t.Fatal("revoked side effect", res.Code, res.Body.String())
	}
}
