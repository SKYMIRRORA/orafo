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
	"orafo/internal/gateway"
)

// The browser and worker are separate actors. This test pauses an actual HTTP
// request after its memory is on the wire, forgets it through the ordinary scoped
// command, and only then allows the original response to return.
func TestDramaMemoryPGInflightForgottenResultSettlesMetadataOnly(t *testing.T) {
	for _, finishReason := range []string{"stop", "length"} {
		t.Run(finishReason, func(t *testing.T) {
			const canary = "FORGOTTEN_INFLIGHT_PRODUCTION_MEMORY"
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
					http.Error(w, "invalid original request", 400)
					return
				}
				started <- strings.Contains(string(marshal(request.Messages)), canary)
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"id": "original-forgotten-response", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": canary + " must not return to a candidate"}, "finish_reason": finishReason}}, "usage": map[string]any{"prompt_tokens": 7, "completion_tokens": 3}})
			}))
			defer provider.Close()
			defer unblock()
			a, scope, note, admitted, dispatch := dramaMemoryInflightAdmit(t, provider, canary)
			ctx := context.Background()
			type response struct {
				step StepResult
				err  error
			}
			done := make(chan response, 1)
			go func() {
				step, err := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1})
				done <- response{step, err}
			}()
			select {
			case memorySent := <-started:
				if !memorySent {
					t.Fatal("provider did not receive the actual selected memory")
				}
			case <-time.After(15 * time.Second):
				t.Fatal("original request did not reach the loopback provider")
			}
			if _, err := a.Repo.ExecuteDramaMemoryCommand(ctx, scope, DramaMemoryCommandRequest{CommandID: uuid.NewString(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: scope.ObjectIDs[0], Action: "forget", MemoryID: note.MemoryID, ExpectedRevision: note.Revision}); err != nil {
				t.Fatal(err)
			}
			unblock()
			var received response
			select {
			case received = <-done:
			case <-time.After(15 * time.Second):
				t.Fatal("original response did not finish its metadata settlement")
			}
			if received.err != nil || calls.Load() != 1 {
				t.Fatal("original response lost or resubmitted", received.step, received.err, calls.Load())
			}
			op := admitted.RunID + "-step-0001"
			attempt, err := a.Repo.Attempt(ctx, op)
			if err != nil || attempt.OperationID != op || attempt.RunID != admitted.RunID || attempt.Status != "succeeded" && attempt.Status != "failed" || attempt.Result.UsageCertainty != "reported" || attempt.Result.InputTokens != 7 || attempt.Result.OutputTokens != 3 {
				t.Fatal("known original outcome/usage was stranded or changed", attempt, err)
			}
			var budget string
			var input, output int64
			if err = a.Repo.Pool.QueryRow(ctx, `SELECT status,actual_input_tokens,actual_output_tokens FROM runtime_budget WHERE operation_id=$1`, op).Scan(&budget, &input, &output); err != nil || budget != "settled" || input != 7 || output != 3 {
				t.Fatal("known usage left a pending reservation", budget, input, output, err)
			}
			assertDramaMemoryInflightBodyAbsent(t, a, admitted.RunID, canary)
			if _, err = os.Stat(a.spoolPath(op)); !os.IsNotExist(err) {
				t.Fatal("forgotten provider spool was retained", err)
			}
			if _, err = a.Repo.Transition(ctx, admitted.RunID, Failed, "MEMORY_FORGOTTEN: original result metadata retained"); err != nil {
				t.Fatal(err)
			}
			if _, err = a.ProductionFinish(ctx, dispatch); err != nil {
				t.Fatal("known original receipt could not reach its metadata tombstone", err)
			}
			if _, err = a.ProductionFinish(ctx, dispatch); err != nil {
				t.Fatal("tombstone response recovery changed identity", err)
			}
			var artifactCount int
			var report string
			var contractPassed bool
			var disposition string
			if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*),min(report::text),bool_or(contract_passed),min(disposition) FROM production_artifacts WHERE task_id=$1 AND generation=$2 AND run_id=$3`, admitted.TaskID, admitted.Generation, admitted.RunID).Scan(&artifactCount, &report, &contractPassed, &disposition); err != nil || artifactCount != 1 || contractPassed || disposition != "retained_previous_direction" || !strings.Contains(report, `"memoryPayloadDeleted": true`) || strings.Contains(report, canary) {
				t.Fatal("late finish restored a deliverable instead of one original tombstone", artifactCount, contractPassed, disposition, err)
			}
			if _, err = a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: 1}); err != nil || calls.Load() != 1 {
				t.Fatal("original deleted step recovery sent again", err, calls.Load())
			}
			assertDramaMemoryInflightBodyAbsent(t, a, admitted.RunID, canary)
		})
	}
}

// A durable dispatch intent does not prove whether the old process sent it.
// Forgetting its body must not bypass the original conservative unknown state.
func TestDramaMemoryPGForgottenDispatchIntentRecoversOriginalUnknown(t *testing.T) {
	const canary = "FORGOTTEN_DISPATCH_INTENT_MEMORY"
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		http.Error(w, "never resend this operation", 500)
	}))
	defer provider.Close()
	a, scope, note, admitted, _ := dramaMemoryInflightAdmit(t, provider, canary)
	ctx := context.Background()
	run, err := a.Repo.Get(ctx, admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	render, err := a.compileDramaAgent(ctx, run, 1)
	if err != nil {
		t.Fatal(err)
	}
	tools, err := a.dramaSchemasForRun(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := a.Repo.DramaContext(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	op := run.ID + "-step-0001"
	attempt := Attempt{OperationID: op, RunID: run.ID, Step: 1, Status: "dispatching", Render: render, MethodConfigurationID: binding.ConfigurationID, Request: gateway.Request{OperationID: op, Modality: "text", Count: 1, MaxOutputTokens: run.Budget.MaxOutputTokens, Messages: render.Messages, Tools: tools}}
	if owned, err := a.Repo.PrepareAttempt(ctx, run, attempt); err != nil || !owned {
		t.Fatal("original dispatch admission failed", owned, err)
	}
	if _, err = a.Repo.ExecuteDramaMemoryCommand(ctx, scope, DramaMemoryCommandRequest{CommandID: uuid.NewString(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: scope.ObjectIDs[0], Action: "forget", MemoryID: note.MemoryID, ExpectedRevision: note.Revision}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		result, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || result.Outcome != "unknown_outcome" || calls.Load() != 0 {
			t.Fatal("forgotten original intent was hidden or resent", result, err, calls.Load())
		}
	}
	original, err := a.Repo.Attempt(ctx, op)
	if err != nil || original.OperationID != op || original.Status != "unknown_outcome" || original.Error == nil || original.Error.Certainty != "unknown_outcome" {
		t.Fatal("original uncertainty was not durable", original, err)
	}
	var count int
	var budget string
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),status FROM runtime_budget WHERE operation_id=$2`, run.ID, op).Scan(&count, &budget); err != nil || count != 1 || budget != "pending_reconciliation" {
		t.Fatal("unknown identity or reservation changed", count, budget, err)
	}
	assertDramaMemoryInflightBodyAbsent(t, a, run.ID, canary)
}

func dramaMemoryInflightAdmit(t *testing.T, provider *httptest.Server, canary string) (*Activities, Scope, DramaMemoryCommandReceipt, DramaAdmissionReceipt, ProductionDispatch) {
	t.Helper()
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("她把信封放回桌上，手停在桌边。")
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "MiniMax-M3", APIKey: "synthetic-local-only", AllowHTTP: true}, Client: provider.Client()}
	_, route, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	d := creativeTeamTestDefinition("episode_writer", "只按固定输入与软偏好创作，遗忘后不得恢复其正文。")
	d.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_project", MaxEntries: 20, MaxCharacters: 8000}
	creativeTeamTestPublish(t, store, p, d, 0, 0)
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	note, err := a.Repo.ExecuteDramaMemoryCommand(ctx, scope, DramaMemoryCommandRequest{CommandID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Action: "create", MemoryID: uuid.NewString(), Entry: &DramaMemoryCreateEntry{Kind: "lesson", Predicate: "tone", Value: canary, Source: "explicit isolated author", Status: "confirmed"}})
	if err != nil {
		t.Fatal(err)
	}
	preview, err := a.Repo.DramaMemoryPreview(ctx, scope, DramaMemoryPreviewRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: "episode.draft", Goal: "tone"})
	if err != nil || !preview.Usable || preview.Selection == nil || len(preview.Selection.Entries) != 1 {
		t.Fatal("original full retrieval was not usable", preview, err)
	}
	in := dramaE2EPrepare(target, "episode.draft")
	in.Goal, in.MemoryRetrieval = "tone", &preview.Selection.Pin
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, route)
	if err != nil {
		t.Fatal(err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, route)
	tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
	if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != admitted.RunID {
		t.Fatal("original production task not dispatched", tick, err)
	}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	return a, scope, note, admitted, tick.Dispatch[0]
}

func assertDramaMemoryInflightBodyAbsent(t *testing.T, a *Activities, run, canary string) {
	t.Helper()
	var raw string
	err := a.Repo.Pool.QueryRow(context.Background(), `SELECT jsonb_build_array(r.data,r.result,COALESCE((SELECT jsonb_agg(jsonb_build_array(a.request,a.render,a.result,a.error)) FROM runtime_attempts a WHERE a.run_id=r.id),'[]'::jsonb),COALESCE((SELECT jsonb_agg(c.snapshot) FROM runtime_checkpoints c WHERE c.run_id=r.id),'[]'::jsonb),COALESCE((SELECT jsonb_agg(e.payload) FROM runtime_events e WHERE e.run_id=r.id),'[]'::jsonb))::text FROM runtime_runs r WHERE r.id=$1`, run).Scan(&raw)
	if err != nil || strings.Contains(raw, canary) {
		t.Fatal("late response revived forgotten Runtime bodies", err)
	}
}
