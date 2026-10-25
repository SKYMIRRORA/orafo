package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/sandbox"
)

func collaborationControlFixture(t *testing.T) (*Activities, Scope, ProductionPlan) {
	t.Helper()
	a, _, media, scope := sandboxDBFixture(t)
	ctx := context.Background()
	target := uuid.NewString()
	if _, e := a.Repo.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,content) VALUES($1,$2,$3,$4,'note','control fixture','original control source')`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID); e != nil {
		t.Fatal(e)
	}
	in := collaborationTestRequest()
	in.ProjectID, in.BranchID, in.TargetObjectID = scope.ProjectID, scope.BranchID, target
	in.Python.AssetIDs = media.AssetIDs
	prepared, e := a.Repo.PrepareCollaboration(ctx, scope, in, "MiniMax-M3", "explicit-local-fixture", nil)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := a.Repo.AdmitCollaboration(ctx, scope, CollaborationAdmission{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ExpectedQuoteDigest: prepared.Quote.Digest, ApproveMaxCredits: prepared.Quote.MaxCredits}, "MiniMax-M3", "explicit-local-fixture")
	if e != nil {
		t.Fatal(e)
	}
	return a, scope, plan
}

func TestCollaborationPGReworkRejectsLocalChildLabelsWithoutOriginalTermination(t *testing.T) {
	setup := func(t *testing.T) (*Activities, Scope, ProductionPlan, Run, string, string) {
		t.Helper()
		a, scope, plan := collaborationControlFixture(t)
		ctx := context.Background()
		parent := collaborationActivate(t, a, plan)
		c, e := a.Repo.CollaborationContext(ctx, parent)
		if e != nil {
			t.Fatal(e)
		}
		childID := uuid.NewString()
		py := c.Prepared.Request.Python
		child, _, e := a.Repo.CreateSandboxPythonExecution(ctx, scope, SandboxPythonRequest{ID: childID, SessionID: childID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, AssetIDs: py.AssetIDs, Code: py.Code, Outputs: py.Outputs}, sandboxPythonTestDigest)
		if e != nil {
			t.Fatal(e)
		}
		// Deliberately construct persisted local labels, as in a lost stop receipt.
		// No remote process or model is invoked by this metadata classification test.
		if _, e = a.Repo.Pool.Exec(ctx, `INSERT INTO collaboration_tool_admission_outbox(child_run_id,parent_run_id,plan_id,name,request_hash,intent,state) VALUES($1,$2,$3,'python.execute.approved',$4,$5,'registered')`, child.ID, parent.ID, plan.ID, strings.Repeat("b", 64), marshal(CollaborationToolIntent{Name: "python.execute.approved", ChildRunID: child.ID, Python: py})); e != nil {
			t.Fatal(e)
		}
		if _, e = a.Repo.Pool.Exec(ctx, `INSERT INTO collaboration_tool_receipts(run_id,step,call_id,name,request_hash,child_run_id,state,result) VALUES($1,1,'known-local-denial','python.execute.approved',$2,$3,'denied','{"status":"denied"}')`, parent.ID, strings.Repeat("b", 64), child.ID); e != nil {
			t.Fatal(e)
		}
		if _, e = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET state='cancelled' WHERE id=$1`, child.ID); e != nil {
			t.Fatal(e)
		}
		if _, e = a.Repo.Pool.Exec(ctx, `UPDATE sandbox_inspections SET state='cancelled',dispatch_count=1,exec_hash=$2,profile_digest=$3 WHERE run_id=$1`, child.ID, strings.Repeat("c", 64), sandboxPythonTestDigest); e != nil {
			t.Fatal(e)
		}
		if _, e = a.Repo.Transition(ctx, parent.ID, Failed, "known model failure, original tool outcome still needs proof"); e != nil {
			t.Fatal(e)
		}
		if _, e = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID}); e != nil {
			t.Fatal(e)
		}
		plan, e = a.Repo.Production(ctx, plan.ID)
		if e != nil {
			t.Fatal(e)
		}
		return a, scope, plan, child, strings.Repeat("c", 64), sandboxPythonTestDigest
	}
	rework := func(a *Activities, scope Scope, p ProductionPlan) (ProductionPlan, error) {
		revs := map[string]int64{}
		var id string
		for _, task := range p.Tasks {
			revs[task.ID] = task.Revision
			if task.Spec.RoleID == "researcher" {
				id = task.ID
			}
		}
		return a.Repo.AcceptCollaborationInput(context.Background(), ProductionInput{MessageID: uuid.NewString(), PlanID: p.ID, ActorID: scope.ActorID, Kind: "rework", TaskIDs: []string{id}, ExpectedPlanRevision: p.Revision, ExpectedTaskRevisions: revs})
	}
	verification := func(a *Activities, child Run, v map[string]any) {
		t.Helper()
		_, e := a.Repo.Pool.Exec(context.Background(), `INSERT INTO sandbox_artifacts(run_id,output_slot,sha256,media_type,size,data,verification) VALUES($1,'report',$2,'application/json',2,$3,$4) ON CONFLICT(run_id,output_slot) DO UPDATE SET verification=excluded.verification`, child.ID, sandbox.Sum([]byte("{}")), []byte("{}"), marshal(v))
		if e != nil {
			t.Fatal(e)
		}
	}
	t.Run("denied-or-local-terminal-is-not-proof", func(t *testing.T) {
		a, scope, p, child, hash, profile := setup(t)
		for _, state := range []string{"failed", "cancelled", "succeeded"} {
			if _, e := a.Repo.Pool.Exec(context.Background(), `UPDATE runtime_runs SET state=$2 WHERE id=$1`, child.ID, state); e != nil {
				t.Fatal(e)
			}
			if _, e := rework(a, scope, p); e == nil || !strings.Contains(e.Error(), "COLLABORATION_OUTCOME_UNRESOLVED") {
				t.Fatal("local label permitted replacement", state, e)
			}
		}
		for _, field := range []string{"operationId", "requestHash", "profileDigest", "sealed", "terminationProven"} {
			v := map[string]any{"operationId": child.SandboxInspection.OperationID, "requestHash": hash, "profileDigest": profile, "sealed": true, "terminationProven": true}
			if field == "sealed" || field == "terminationProven" {
				v[field] = false
			} else {
				v[field] = "wrong-original-identity"
			}
			verification(a, child, v)
			if _, e := rework(a, scope, p); e == nil || !strings.Contains(e.Error(), "COLLABORATION_OUTCOME_UNRESOLVED") {
				t.Fatal("foreign/incomplete verification permitted replacement", field, e)
			}
		}
	})
	t.Run("matching-original-proof-permits-rework", func(t *testing.T) {
		a, scope, p, child, hash, profile := setup(t)
		verification(a, child, map[string]any{"operationId": child.SandboxInspection.OperationID, "requestHash": hash, "profileDigest": profile, "sealed": true, "terminationProven": true})
		if _, e := rework(a, scope, p); e != nil {
			t.Fatal(e)
		}
	})
	t.Run("proved-never-dispatched-permits-rework", func(t *testing.T) {
		a, scope, p, child, _, _ := setup(t)
		if _, e := a.Repo.Pool.Exec(context.Background(), `UPDATE sandbox_inspections SET dispatch_count=0 WHERE run_id=$1`, child.ID); e != nil {
			t.Fatal(e)
		}
		if _, e := rework(a, scope, p); e != nil {
			t.Fatal(e)
		}
	})
}

func TestCollaborationToolFailureOnlyRevealsWhitelistedCapacity(t *testing.T) {
	code, message := collaborationToolFailure(domain.E("membership_capacity", "请等原检查结束"))
	if code != "membership_capacity" || message != "请等原检查结束" {
		t.Fatal(code, message)
	}
	for _, err := range []error{fmt.Errorf("SQLSTATE private database detail"), domain.E("internal_detail", "secret storage path")} {
		code, message = collaborationToolFailure(err)
		if code != "COLLABORATION_TOOL_FAILED" || strings.Contains(message, "secret") || strings.Contains(message, "SQLSTATE") {
			t.Fatal("unsafe internal error disclosed", code, message)
		}
	}
}
func TestCollaborationPGReworkCancelsOnlyNeverDispatchedQueuedGenerations(t *testing.T) {
	a, scope, plan := collaborationControlFixture(t)
	ctx := context.Background()
	run := collaborationActivate(t, a, plan)
	if _, e := a.Repo.Transition(ctx, run.ID, Failed, "explicit bounded fixture failure"); e != nil {
		t.Fatal(e)
	}
	if _, e := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID}); e != nil {
		t.Fatal(e)
	}
	plan, e := a.Repo.Production(ctx, plan.ID)
	if e != nil {
		t.Fatal(e)
	}
	old := map[string]ProductionTask{}
	revs := map[string]int64{}
	var researchID string
	for _, task := range plan.Tasks {
		old[task.Spec.RoleID] = task
		revs[task.ID] = task.Revision
		if task.Spec.RoleID == "researcher" {
			researchID = task.ID
		}
	}
	plan, e = a.Repo.AcceptCollaborationInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: scope.ActorID, Kind: "rework", TaskIDs: []string{researchID}, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevisions: revs})
	if e != nil {
		t.Fatal(e)
	}
	for _, task := range plan.Tasks {
		prior := old[task.Spec.RoleID]
		if task.Generation != 2 || task.RunID == prior.RunID {
			t.Fatal("explicit dependency rework failed", task)
		}
		original, e := a.Repo.Get(ctx, prior.RunID)
		if e != nil {
			t.Fatal(e)
		}
		want := Cancelled
		if task.Spec.RoleID == "researcher" {
			want = Failed
		}
		if original.State != want {
			t.Fatal("superseded unstarted Run orphaned or failed history overwritten", task.Spec.RoleID, original.State, want)
		}
	}
	run = collaborationActivate(t, a, plan)
	c, e := a.Repo.CollaborationContext(ctx, run)
	if e != nil {
		t.Fatal(e)
	}
	render, e := compileCollaborationPrompt(run, c, nil)
	if e != nil {
		t.Fatal(e)
	}
	op := run.ID + "-step-0001"
	attempt := Attempt{RunID: run.ID, OperationID: op, Step: 1, MethodConfigurationID: c.Prepared.ConfigurationID, Render: render, Request: gateway.Request{OperationID: op, Modality: "text", Count: 1, MaxOutputTokens: run.Budget.MaxOutputTokens, Messages: render.Messages, Tools: collaborationSchemas(run.Scope)}}
	if _, e = a.Repo.PrepareAttempt(ctx, run, attempt); e != nil {
		t.Fatal(e)
	}
	request := func() ProductionInput {
		current, e := a.Repo.Production(ctx, plan.ID)
		if e != nil {
			t.Fatal(e)
		}
		revs := map[string]int64{}
		for _, task := range current.Tasks {
			revs[task.ID] = task.Revision
		}
		return ProductionInput{MessageID: uuid.NewString(), PlanID: current.ID, ActorID: scope.ActorID, Kind: "rework", TaskIDs: []string{researchID}, ExpectedPlanRevision: current.Revision, ExpectedTaskRevisions: revs}
	}
	if _, e = a.Repo.AcceptCollaborationInput(ctx, request()); e == nil || !strings.Contains(e.Error(), "COLLABORATION_OUTCOME_UNRESOLVED") {
		t.Fatal("unknown original attempt was replaced", e)
	}
	attempt.Status = "failed"
	attempt.Result.Outcome = "confirmed_failed"
	if e = a.Repo.Settle(ctx, attempt); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Queued, "original resume fixture"); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.AcceptCollaborationInput(ctx, request()); e == nil || !strings.Contains(e.Error(), "COLLABORATION_ACTIVE_RUN_CONFLICT") {
		t.Fatal("queued previously executed Run was erased as unstarted", e)
	}
	original, e := a.Repo.Get(ctx, run.ID)
	if e != nil || original.State != Queued {
		t.Fatal("rejected correction changed original Run", original.State, e)
	}
}
func collaborationActivate(t *testing.T, a *Activities, plan ProductionPlan) Run {
	t.Helper()
	ctx := context.Background()
	tick, e := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	run, e := a.Repo.Transition(ctx, tick.Dispatch[0].RunID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	return run
}
func collaborationCall(id, name, args string) gateway.ToolCall {
	var call gateway.ToolCall
	call.ID = id
	call.Type = "function"
	call.Function.Name = name
	call.Function.Arguments = args
	return call
}
func TestCollaborationPGClaimAdmissionCrashAndDifferentCallIDKeepOriginalChild(t *testing.T) {
	a, scope, plan := collaborationControlFixture(t)
	ctx := context.Background()
	run := collaborationActivate(t, a, plan)
	calls, creates := 0, 0
	childID := ""
	a.CollaborationTools = &CollaborationToolExecutor{Execute: func(ctx context.Context, actual Scope, intent CollaborationToolIntent) (json.RawMessage, error) {
		calls++
		if !collaborationSameScope(scope, actual) {
			t.Fatal("scope changed")
		}
		if childID == "" {
			childID = intent.ChildRunID
		} else if childID != intent.ChildRunID {
			t.Fatal("new call ID changed original child")
		}
		if calls == 1 {
			if !intent.LocalAdmissionRetry {
				t.Fatal("first durable outbox missing local admit grant")
			}
			return nil, fmt.Errorf("fixture transient failure after claim before local admission")
		}
		if calls == 2 {
			if !intent.ResumeOnly || !intent.LocalAdmissionRetry {
				t.Fatal("claim crash did not permit exact local DB admission")
			}
			if _, _, e := a.Repo.CreateWebReadRun(ctx, actual, WebReadRequestV1{ID: intent.ChildRunID, SessionID: intent.ChildRunID, ProjectID: actual.ProjectID, BranchID: actual.BranchID, URLs: []string{intent.URL}}, strings.Repeat("a", 64)); e != nil {
				t.Fatal(e)
			}
			creates++
			return nil, fmt.Errorf("fixture local admission commit reply lost; original child exists")
		}
		if !intent.ResumeOnly || intent.LocalAdmissionRetry {
			t.Fatal("registered original child was readmitted")
		}
		return marshal(map[string]any{"actual": "explicit local crash-recovery fixture", "originalChildRunId": childID}), nil
	}}
	first := collaborationCall("first-call", "web_read", `{"index":0}`)
	if _, e := a.executeCollaborationTool(ctx, run, 1, first); e == nil {
		t.Fatal("crash was hidden")
	}
	// Re-create Activities/Repository to discard all process-local state.
	restarted := *a
	restarted.Repo = NewRepository(a.Repo.Pool)
	a = &restarted
	if _, e := a.executeCollaborationTool(ctx, run, 1, first); e == nil {
		t.Fatal("lost local admission response was hidden")
	}
	if _, e := a.executeCollaborationTool(ctx, run, 2, collaborationCall("new-model-call-id", "web_read", `{"index":0}`)); e != nil {
		t.Fatal(e)
	}
	if _, e := a.executeCollaborationTool(ctx, run, 1, first); e != nil {
		t.Fatal(e)
	}
	if creates != 1 || calls != 4 {
		t.Fatal("local/external operation repeated", creates, calls)
	}
	var childCount int
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, childID).Scan(&childCount); e != nil || childCount != 1 {
		t.Fatal(childCount, e)
	}
	var state string
	if e := a.Repo.Pool.QueryRow(ctx, `SELECT state FROM collaboration_tool_admission_outbox WHERE child_run_id=$1`, childID).Scan(&state); e != nil || state != "registered" {
		t.Fatal(state, e)
	}
}
func TestCollaborationPGCancelBarrierLateReceiptAndNoDelayedChildAdmission(t *testing.T) {
	a, scope, plan := collaborationControlFixture(t)
	ctx := context.Background()
	run := collaborationActivate(t, a, plan)
	childID := ""
	a.CollaborationTools = &CollaborationToolExecutor{Execute: func(ctx context.Context, _ Scope, intent CollaborationToolIntent) (json.RawMessage, error) {
		childID = intent.ChildRunID
		current, e := a.Repo.Production(ctx, plan.ID)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = a.Repo.AcceptCollaborationInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: scope.ActorID, Kind: "cancel", ExpectedPlanRevision: current.Revision}); e != nil {
			t.Fatal(e)
		}
		return marshal(map[string]any{"status": "succeeded", "note": "late fixture reply after cancel"}), nil
	}}
	if _, e := a.executeCollaborationTool(ctx, run, 1, collaborationCall("late-web", "web_read", `{"index":0}`)); e != nil {
		t.Fatal(e)
	}
	receipts, e := collaborationReceiptsTx(ctx, a.Repo.Pool, run.ID)
	if e != nil || len(receipts) != 1 || receipts[0].State != "succeeded" {
		t.Fatal("late original evidence not retained", receipts, e)
	}
	if _, _, e = a.Repo.CreateWebReadRun(ctx, scope, WebReadRequestV1{ID: childID, SessionID: childID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, URLs: []string{"https://example.com/"}}, strings.Repeat("a", 64)); e == nil {
		t.Fatal("cancelled parent's child admitted after barrier")
	}
	if _, e = a.executeCollaborationTool(ctx, run, 2, collaborationCall("after-stop", "collaboration_context_read", `{}`)); e == nil {
		t.Fatal("tool crossed cancel admission barrier")
	}
	if _, e = a.Repo.Transition(ctx, run.ID, CancelRequested, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Cancelled, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID}); e != nil {
		t.Fatal(e)
	}
	current, e := a.Repo.Production(ctx, plan.ID)
	if e != nil || current.State != Cancelled || len(current.Artifacts) != 0 {
		t.Fatal("cancel fabricated a published candidate or failed to close unadmitted children", current.State, e)
	}
}
func TestCollaborationPGConcurrentAdmissionPauseResumeSourceAndBudgetBarriers(t *testing.T) {
	a, scope, plan := collaborationControlFixture(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	dispatches := make(chan ProductionTick, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tick, e := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
			dispatches <- tick
			errs <- e
		}()
	}
	wg.Wait()
	close(dispatches)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	count := 0
	var runID string
	for tick := range dispatches {
		count += len(tick.Dispatch)
		if len(tick.Dispatch) > 0 {
			runID = tick.Dispatch[0].RunID
		}
	}
	if count != 1 {
		t.Fatal("concurrent coordinator double dispatched", count)
	}
	run, e := a.Repo.Transition(ctx, runID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	plan, e = a.Repo.AcceptCollaborationInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: scope.ActorID, Kind: "pause", ExpectedPlanRevision: plan.Revision})
	if e != nil {
		t.Fatal(e)
	}
	if e = a.Repo.checkCollaborationRun(ctx, run); e == nil {
		t.Fatal("pause admission barrier missed")
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Pausing, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Paused, ""); e != nil {
		t.Fatal(e)
	}
	plan, e = a.Repo.AcceptCollaborationInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: scope.ActorID, Kind: "resume", ExpectedPlanRevision: plan.Revision})
	if e != nil {
		t.Fatal(e)
	}
	resumed, e := a.Repo.Get(ctx, run.ID)
	if e != nil || resumed.State != Queued || resumed.ID != run.ID || resumed.ProductionGeneration != run.ProductionGeneration {
		t.Fatal("resume did not recover original run", resumed, e)
	}
	run, e = a.Repo.Transition(ctx, run.ID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	c, e := a.Repo.CollaborationContext(ctx, run)
	if e != nil {
		t.Fatal(e)
	}
	// Independent hard aggregate budget reservations are transactional and never
	// reset on role generation changes; unknown intents keep their reservations.
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE collaboration_plans SET used_calls=$2 WHERE plan_id=$1`, plan.ID, c.Prepared.Request.Limits.MaxModelCalls-1); e != nil {
		t.Fatal(e)
	}
	render, e := compileCollaborationPrompt(run, c, nil)
	if e != nil {
		t.Fatal(e)
	}
	op := fmt.Sprintf("%s-step-%04d", run.ID, 1)
	attempt := Attempt{RunID: run.ID, OperationID: op, Step: 1, MethodConfigurationID: c.Prepared.ConfigurationID, Render: render, Request: gateway.Request{OperationID: op, Modality: "text", Count: 1, MaxOutputTokens: run.Budget.MaxOutputTokens, Messages: render.Messages, Tools: collaborationSchemas(run.Scope)}}
	if started, e := a.Repo.PrepareAttempt(ctx, run, attempt); e != nil || !started {
		t.Fatal("last approved reservation denied", started, e)
	}
	if started, e := a.Repo.PrepareAttempt(ctx, run, attempt); e != nil || started {
		t.Fatal("original reservation replay charged again", started, e)
	}
	attempt.Step = 2
	attempt.OperationID = fmt.Sprintf("%s-step-%04d", run.ID, 2)
	attempt.Request.OperationID = attempt.OperationID
	if _, e = a.Repo.PrepareAttempt(ctx, run, attempt); e == nil || !strings.Contains(e.Error(), "COLLABORATION_BUDGET_BLOCKED") {
		t.Fatal("aggregate call budget did not reject", e)
	}
	var reservations int
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM collaboration_call_reservations WHERE plan_id=$1`, plan.ID).Scan(&reservations); e != nil || reservations != 1 {
		t.Fatal("rejected/replayed intent reserved budget", reservations, e)
	}
	if _, e = a.Repo.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1,content='new source' WHERE id=$1`, c.Prepared.Source.ObjectID); e != nil {
		t.Fatal(e)
	}
	if e = a.Repo.checkCollaborationRun(ctx, run); e == nil || !strings.Contains(e.Error(), "COLLABORATION_SOURCE_CONFLICT") {
		t.Fatal("stale source admitted", e)
	}
	foreign := scope
	foreign.ProjectID = uuid.NewString()
	if _, e = a.Repo.CollaborationDetail(ctx, plan.ID, foreign); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal("cross-project read accepted", e)
	}
}

func TestCollaborationPGPendingToolResumeUsesDatabaseReplyWithoutSpoolOrNewModel(t *testing.T) {
	a, scope, plan := collaborationControlFixture(t)
	ctx := context.Background()
	run := collaborationActivate(t, a, plan)
	c, e := a.Repo.CollaborationContext(ctx, run)
	if e != nil {
		t.Fatal(e)
	}
	render, e := compileCollaborationPrompt(run, c, nil)
	if e != nil {
		t.Fatal(e)
	}
	op := fmt.Sprintf("%s-step-%04d", run.ID, 1)
	attempt := Attempt{RunID: run.ID, OperationID: op, Step: 1, MethodConfigurationID: c.Prepared.ConfigurationID, Render: render, Request: gateway.Request{OperationID: op, Modality: "text", Count: 1, MaxOutputTokens: run.Budget.MaxOutputTokens, Messages: render.Messages, Tools: collaborationSchemas(run.Scope)}}
	if started, e := a.Repo.PrepareAttempt(ctx, run, attempt); e != nil || !started {
		t.Fatal(started, e)
	}
	attempt.Result = gateway.Result{Outcome: "confirmed_succeeded", ToolCalls: []gateway.ToolCall{collaborationCall("read-source", "collaboration_context_read", `{}`), collaborationCall("read-web", "web_read", `{"index":0}`)}, ProviderRequestID: "explicit-component-fixture-original-reply", InputTokens: 10, OutputTokens: 5, UsageCertainty: "reported"}
	toolCalls := 0
	a.CollaborationTools = &CollaborationToolExecutor{Execute: func(_ context.Context, _ Scope, intent CollaborationToolIntent) (json.RawMessage, error) {
		toolCalls++
		if toolCalls == 1 {
			return nil, fmt.Errorf("explicit component fixture original GET transport interrupted")
		}
		if !intent.ResumeOnly || !intent.LocalAdmissionRetry {
			t.Fatal("original tool claim was replaced")
		}
		return marshal(map[string]any{"status": "succeeded", "actual": "original fixture reply"}), nil
	}}
	step, e := a.finalizeCollaboration(ctx, run, attempt)
	if e != nil || step.Outcome != "requires_input" {
		t.Fatal(step, e)
	}
	saved, e := a.Repo.Attempt(ctx, op)
	if e != nil || saved.Status != "response_received" || saved.Result.ProviderRequestID != attempt.Result.ProviderRequestID {
		t.Fatal("original provider reply was not durable", saved.Status, e)
	}
	if unresolved, e := invocationUnresolved(ctx, a.Repo.Pool, run.ID); e != nil || unresolved {
		t.Fatal("known model reply mistaken for unknown provider", unresolved, e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, WaitingInput, "pending original tool"); e != nil {
		t.Fatal(e)
	}
	plan, e = a.Repo.AcceptCollaborationInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: scope.ActorID, Kind: "resume", ExpectedPlanRevision: plan.Revision})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	restarted := *a
	restarted.Repo = NewRepository(a.Repo.Pool)
	restarted.SpoolRoot = t.TempDir()
	restarted.Gateway = nil // Any accidental new model dispatch fails this test.
	step, e = restarted.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || step.Outcome != "continue" || toolCalls != 2 {
		t.Fatal("pending reply not recovered from DB", step, e, toolCalls)
	}
	saved, e = a.Repo.Attempt(ctx, op)
	if e != nil || saved.Status != "succeeded" || saved.Result.ProviderRequestID != attempt.Result.ProviderRequestID {
		t.Fatal("recovery changed provider identity", saved, e)
	}
	var calls int
	if e = a.Repo.Pool.QueryRow(ctx, `SELECT used_calls FROM collaboration_plans WHERE plan_id=$1`, plan.ID).Scan(&calls); e != nil || calls != 1 {
		t.Fatal("resume consumed a new model reservation", calls, e)
	}
}
