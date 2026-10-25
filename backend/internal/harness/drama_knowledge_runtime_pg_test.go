package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

const dramaKnowledgeRuntimeCanary = "KNOWLEDGE-CANARY-ONLY-ORIGINAL-STORE-AND-RENDER"

type dramaKnowledgeRuntimeFixture struct {
	a         *Activities
	store     *data.Store
	principal data.Principal
	scope     Scope
	meme      data.KnowledgeMeme
	admitted  DramaAdmissionReceipt
	dispatch  ProductionDispatch
}

func dramaKnowledgeRuntimeAdmit(t *testing.T, provider *httptest.Server) dramaKnowledgeRuntimeFixture {
	t.Helper()
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("她把信封放回桌上，手停在桌边。")
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "MiniMax-M3", APIKey: "synthetic-loopback-only", AllowHTTP: true}, Client: provider.Client()}
	_, route, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	d := creativeTeamTestDefinition("episode_writer", "原知识只作明确许可的创作参考，撤回后不得恢复派生正文。")
	d.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 3, MaxCharacters: 12000}
	creativeTeamTestPublish(t, store, p, d, 0, 0)
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	m := dramaKnowledgeGrant(t, store, p)
	ref, err := data.KnowledgeReferenceForMeme(m, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	preview, err := a.Repo.DramaKnowledgePreview(ctx, scope, DramaKnowledgePreviewRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: "episode.draft", Goal: "tone", Entries: []data.KnowledgeReference{ref}})
	if err != nil || !preview.Usable {
		t.Fatal(preview, err)
	}
	in := dramaE2EPrepare(target, "episode.draft")
	in.Goal, in.KnowledgePreview = "tone", &preview.Selection.Pin
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, route)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, route)
	tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
	if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != admitted.RunID {
		t.Fatal(tick, err)
	}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	return dramaKnowledgeRuntimeFixture{a, store, p, scope, m, admitted, tick.Dispatch[0]}
}

func (f dramaKnowledgeRuntimeFixture) withdraw(t *testing.T) {
	t.Helper()
	_, err := f.store.KnowledgeModelInputCommand(context.Background(), f.principal, f.meme.ID, data.KnowledgeModelInputCommand{CommandID: uuid.NewString(), Action: "withdraw", ExpectedRevision: f.meme.Revision, ExpectedPermissionRevision: f.meme.ModelInputPermission.Revision})
	if err != nil {
		t.Fatal(err)
	}
}

func TestDramaKnowledgePGWithdrawDuringMeterNeverDispatches(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "must not dispatch withdrawn knowledge", 500)
	}))
	defer provider.Close()
	f := dramaKnowledgeRuntimeAdmit(t, provider)
	meter := &councilRevokingMeter{revoke: func() { f.withdraw(t) }}
	f.a.Meter = meter
	result, err := f.a.ExecuteStep(context.Background(), StepInput{RunID: f.admitted.RunID, Step: 1})
	if err != nil || result.Outcome != "failed" || calls.Load() != 0 || meter.released != 1 || meter.ended != 1 {
		t.Fatal("meter wait bypassed withdrawn source", result, err, calls.Load(), meter)
	}
	op := f.admitted.RunID + "-step-0001"
	attempt, err := f.a.Repo.Attempt(context.Background(), op)
	if err != nil || attempt.OperationID != op || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" {
		t.Fatal("original not-dispatched attempt not settled", attempt, err)
	}
	var budget string
	var in, out int64
	// Runtime's original budget row uses settled for all known outcomes;
	// the separate Meter release is asserted above, with exact zero usage here.
	if err = f.store.Pool.QueryRow(context.Background(), `SELECT status,actual_input_tokens,actual_output_tokens FROM runtime_budget WHERE operation_id=$1`, op).Scan(&budget, &in, &out); err != nil || budget != "settled" || in != 0 || out != 0 {
		t.Fatal("undispatched attempt retained a charge", budget, in, out, err)
	}
	assertDramaMemoryInflightBodyAbsent(t, f.a, f.admitted.RunID, dramaKnowledgeRuntimeCanary)
}

func TestDramaKnowledgePGWithdrawnUnknownRetainsOriginalAttempt(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	}))
	defer provider.Close()
	f := dramaKnowledgeRuntimeAdmit(t, provider)
	ctx := context.Background()
	first, err := f.a.ExecuteStep(ctx, StepInput{RunID: f.admitted.RunID, Step: 1})
	if err != nil || first.Outcome != "unknown_outcome" || calls.Load() != 1 {
		t.Fatal(first, err, calls.Load())
	}
	op := f.admitted.RunID + "-step-0001"
	f.withdraw(t)
	for i := 0; i < 2; i++ {
		result, err := f.a.ExecuteStep(ctx, StepInput{RunID: f.admitted.RunID, Step: 1})
		if err != nil || result.Outcome != "unknown_outcome" || calls.Load() != 1 {
			t.Fatal("withdrawn original unknown replaced or resent", result, err, calls.Load())
		}
	}
	attempt, err := f.a.Repo.Attempt(ctx, op)
	if err != nil || attempt.Status != "unknown_outcome" || attempt.OperationID != op {
		t.Fatal(attempt, err)
	}
	var count int
	var budget string
	if err = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),status FROM runtime_budget WHERE operation_id=$2`, f.admitted.RunID, op).Scan(&count, &budget); err != nil || count != 1 || budget != "pending_reconciliation" {
		t.Fatal("unknown identity/reservation changed", count, budget, err)
	}
	assertDramaMemoryInflightBodyAbsent(t, f.a, f.admitted.RunID, dramaKnowledgeRuntimeCanary)
}

func TestDramaKnowledgePGInflightWithdrawnKnownResultSettlesMetadataOnly(t *testing.T) {
	for _, finishReason := range []string{"stop", "length"} {
		t.Run(finishReason, func(t *testing.T) {
			started, release := make(chan bool, 1), make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			var calls atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var request struct {
					Messages []gateway.Message `json:"messages"`
				}
				if json.NewDecoder(r.Body).Decode(&request) != nil {
					http.Error(w, "bad request", 400)
					return
				}
				started <- strings.Contains(string(marshal(request.Messages)), dramaKnowledgeRuntimeCanary)
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "original-withdrawn-result", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": dramaKnowledgeRuntimeCanary + " must remain removed from derivatives"}, "finish_reason": finishReason}}, "usage": map[string]any{"prompt_tokens": 7, "completion_tokens": 3}})
			}))
			defer provider.Close()
			defer unblock()
			f := dramaKnowledgeRuntimeAdmit(t, provider)
			ctx := context.Background()
			type response struct {
				step StepResult
				err  error
			}
			done := make(chan response, 1)
			go func() {
				result, err := f.a.ExecuteStep(ctx, StepInput{RunID: f.admitted.RunID, Step: 1})
				done <- response{result, err}
			}()
			select {
			case seen := <-started:
				if !seen {
					t.Fatal("actual selected knowledge not on original wire")
				}
			case <-time.After(15 * time.Second):
				t.Fatal("original provider not reached")
			}
			f.withdraw(t)
			unblock()
			var result response
			select {
			case result = <-done:
			case <-time.After(15 * time.Second):
				t.Fatal("original known response stranded")
			}
			if result.err != nil || calls.Load() != 1 {
				t.Fatal(result.step, result.err, calls.Load())
			}
			op := f.admitted.RunID + "-step-0001"
			attempt, err := f.a.Repo.Attempt(ctx, op)
			if err != nil || attempt.OperationID != op || attempt.RunID != f.admitted.RunID || attempt.Status != "succeeded" && attempt.Status != "failed" || attempt.Result.UsageCertainty != "reported" || attempt.Result.InputTokens != 7 || attempt.Result.OutputTokens != 3 {
				t.Fatal("known original usage stranded/changed", attempt, err)
			}
			var budget string
			var in, out int64
			if err = f.store.Pool.QueryRow(ctx, `SELECT status,actual_input_tokens,actual_output_tokens FROM runtime_budget WHERE operation_id=$1`, op).Scan(&budget, &in, &out); err != nil || budget != "settled" || in != 7 || out != 3 {
				t.Fatal("known usage left reserved", budget, in, out, err)
			}
			assertDramaMemoryInflightBodyAbsent(t, f.a, f.admitted.RunID, dramaKnowledgeRuntimeCanary)
			if _, err = os.Stat(f.a.spoolPath(op)); !os.IsNotExist(err) {
				t.Fatal("withdrawn spool retained", err)
			}
			if _, err = f.a.Repo.Transition(ctx, f.admitted.RunID, Failed, "KNOWLEDGE_WITHDRAWN: original usage retained"); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				if _, err = f.a.ProductionFinish(ctx, f.dispatch); err != nil {
					t.Fatal("original tombstone finish failed", err)
				}
			}
			var count int
			var report string
			var passed bool
			if err = f.store.Pool.QueryRow(ctx, `SELECT count(*),min(report::text),bool_or(contract_passed) FROM production_artifacts WHERE task_id=$1 AND generation=$2 AND run_id=$3`, f.admitted.TaskID, f.admitted.Generation, f.admitted.RunID).Scan(&count, &report, &passed); err != nil || count != 1 || passed || !strings.Contains(report, `"knowledgePayloadDeleted": true`) || strings.Contains(report, dramaKnowledgeRuntimeCanary) {
				t.Fatal("late receipt restored deliverable body", count, passed, report, err)
			}
			if _, err = f.a.ExecuteStep(ctx, StepInput{RunID: f.admitted.RunID, Step: 1}); err != nil || calls.Load() != 1 {
				t.Fatal("deleted settled receipt sent again", err, calls.Load())
			}
			usage, err := f.a.Repo.DramaKnowledgeUsage(ctx, f.scope, f.admitted.PlanID, f.admitted.TaskID, f.admitted.Generation)
			if err != nil || len(usage.Usages) != 1 || usage.Usages[0].UsageCertainty != "reported" || !usage.KnowledgePayloadDeleted || strings.Contains(string(marshal(usage)), dramaKnowledgeRuntimeCanary) {
				t.Fatal("actual usage metadata lost or body restored", usage, err)
			}
		})
	}
}

func TestDramaKnowledgePGRealProducerInheritedDisabledDoesNotReinject(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []gateway.Message `json:"messages"`
		}
		if json.NewDecoder(r.Body).Decode(&request) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		digest := ""
		for _, m := range request.Messages {
			var v map[string]any
			if m.Role == "user" && json.Unmarshal([]byte(m.Content), &v) == nil && v["taskType"] == "episode.draft" {
				digest, _ = v["inputDigest"].(string)
			}
		}
		if !strings.Contains(string(marshal(request.Messages)), dramaKnowledgeRuntimeCanary) || digest == "" {
			http.Error(w, "actual source missing", 400)
			return
		}
		switch n := calls.Add(1); n {
		case 1:
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("knowledge-source", "drama_script_revision_read", map[string]any{"inputRefId": "script-source"})}, "")
		case 2:
			canvasMockReply(w, n, nil, dramaE2ERoleResult("episode.draft", digest, dramaE2EDraftPayload()))
		default:
			http.Error(w, "no downstream dispatch", 500)
		}
	}))
	defer provider.Close()
	f := dramaKnowledgeRuntimeAdmit(t, provider)
	ctx := context.Background()
	for step := 1; step <= 2; step++ {
		result, err := f.a.ExecuteStep(ctx, StepInput{RunID: f.admitted.RunID, Step: step})
		want := "continue"
		if step == 2 {
			want = "completed"
		}
		if err != nil || result.Outcome != want {
			t.Fatal(step, result, err)
		}
	}
	if _, err := f.a.Repo.Transition(ctx, f.admitted.RunID, Succeeded, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := f.a.ProductionFinish(ctx, f.dispatch); err != nil {
		t.Fatal(err)
	}
	plan, err := f.a.Repo.Production(ctx, f.admitted.PlanID)
	if err != nil || len(plan.Artifacts) != 1 || !plan.Artifacts[0].ContractPassed {
		t.Fatal(plan, err)
	}
	review := dramaE2EPrepare(f.scope.ObjectIDs[0], "script.audit")
	review.PlanID, review.ExpectedPlanRevision, review.CandidateArtifactID = plan.ID, plan.Revision, plan.Artifacts[0].ID
	_, route, err := f.a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := f.a.Repo.PrepareDrama(ctx, f.scope, review, route)
	if err != nil || len(prepared.KnowledgeSelections) != 1 || !prepared.KnowledgeSelections[0].Inherited {
		t.Fatal("real producer lineage not preserved", prepared, err)
	}
	tx, err := f.store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	docs, err := loadDramaKnowledgeTextsTx(ctx, tx, f.scope, f.scope.ObjectIDs[0], review.TaskType, review.Goal, prepared.KnowledgeSelections, prepared.CreativeTeam)
	if err != nil || len(docs) != 0 {
		t.Fatal("disabled reviewer reinjected source", docs, err)
	}
	if calls.Load() != 2 {
		t.Fatal("preparation dispatched downstream", calls.Load())
	}
}
