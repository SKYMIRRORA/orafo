package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
)

func invocationReceiptFixture(t *testing.T, finish string) (*promptFixture, SkillInvocationRequestV1, ProductionDispatch, *atomic.Int32) {
	t.Helper()
	f, _, in := invocationPGFixture(t)
	ctx := context.Background()
	calls := &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		if finish == "length" && body["max_tokens"] != float64(1000) && body["max_completion_tokens"] != float64(1000) {
			t.Error("declared stage budget changed", body["max_tokens"], body["max_completion_tokens"])
		}
		if finish == "disconnect" {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
			return
		}
		// Structural reproduction of the observed MiniMax receipt. No original
		// user material, model prose, credentials or reasoning is copied.
		json.NewEncoder(w).Encode(map[string]any{"id": "synthetic-length-receipt", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "synthetic final text"}, "finish_reason": finish}}, "usage": map[string]any{"prompt_tokens": 638, "completion_tokens": 1000}})
	}))
	t.Cleanup(server.Close)
	methodApply(t, f, methodPreviewCommand(t, f, "install.disable", in.MethodSelection.InstallID, ""))
	f.a.Gateway.Text.Endpoint = server.URL
	f.a.Gateway.Text.Model = "MiniMax-M3"
	enabled := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", in.MethodSelection.InstallID, in.SkillRef))
	in.MethodSelection.ExpectedRevision = enabled.Revision
	in.MethodSelection.DependencyLockID = enabled.DependencyLockID
	preview, err := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway); err != nil {
		t.Fatal(err)
	}
	tick, err := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if err != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, err)
	}
	if _, err = f.a.Repo.Transition(ctx, tick.Dispatch[0].RunID, Running, ""); err != nil {
		t.Fatal(err)
	}
	return f, in, tick.Dispatch[0], calls
}

func TestProductionProviderReceiptPGLengthPrimaryAndSuccessPreserved(t *testing.T) {
	for _, finish := range []string{"length", "stop"} {
		t.Run(finish, func(t *testing.T) {
			f, in, d, calls := invocationReceiptFixture(t, finish)
			ctx := context.Background()
			step, err := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
			if err != nil {
				t.Fatal(err)
			}
			state := Succeeded
			expectedTask := "delivered"
			if finish == "length" {
				state = Failed
				expectedTask = "failed"
				if step.Outcome != "failed" || !strings.HasPrefix(step.Reason, "OUTPUT_INCOMPLETE:") {
					t.Fatal(step)
				}
			}
			if _, err = f.a.Repo.Transition(ctx, d.RunID, state, step.Reason); err != nil {
				t.Fatal(err)
			}
			before, err := f.a.Repo.Get(ctx, d.RunID)
			if err != nil {
				t.Fatal(err)
			}
			beforeResult := string(marshal(before.Result))
			writeSettingImageWire(t, "receipt-"+finish+"-run-before-finish", before)
			for replay := 0; replay < 2; replay++ {
				if _, err = f.a.ProductionFinish(ctx, d); err != nil {
					t.Fatal(err)
				}
			}
			after, err := f.a.Repo.Get(ctx, d.RunID)
			if err != nil {
				t.Fatal(err)
			}
			projection, err := f.a.Repo.SkillInvocation(ctx, f.scope, in.InvocationID)
			if err != nil {
				t.Fatal(err)
			}
			writeSettingImageWire(t, "receipt-"+finish+"-run-after-finish", after)
			writeSettingImageWire(t, "receipt-"+finish+"-projection", projection)
			var task ProductionTask
			for _, v := range projection.Plan.Tasks {
				if v.ID == d.TaskID {
					task = v
				} else if v.State != "queued" {
					t.Fatal("downstream advanced without human acceptance", v.State)
				}
			}
			if task.State != expectedTask {
				t.Fatal(task.State, expectedTask)
			}
			if finish == "length" && task.Reason != before.Reason {
				t.Errorf("provider failure hidden: want %s got %s", before.Reason, task.Reason)
			}
			if string(marshal(after.Result)) != beforeResult {
				t.Errorf("provider receipt replaced: before=%s after=%s", beforeResult, marshal(after.Result))
			}
			if finish == "length" && (len(projection.Plan.Artifacts) != 1 || projection.Plan.Artifacts[0].Report["secondaryFailure"] != "ARTIFACT_REFS_REQUIRED") {
				t.Error("missing secondary contract diagnostic", projection.Plan.Artifacts)
			}
			attempt, err := f.a.Repo.Attempt(ctx, d.RunID+"-step-0001")
			if err != nil {
				t.Fatal(err)
			}
			if attempt.Result.InputTokens != 638 || attempt.Result.OutputTokens != 1000 || attempt.Result.UsageCertainty != "reported" {
				t.Fatal("original usage receipt lost")
			}
			if calls.Load() != 1 {
				t.Fatal("replay repeated external call", calls.Load())
			}
			if finish == "length" {
				var n int
				if err = f.s.Pool.QueryRow(ctx, "SELECT count(*) FROM takes WHERE entity_id=$1", task.Spec.TargetObjectID).Scan(&n); err != nil || n != 0 {
					t.Fatal("incomplete response created a candidate", n, err)
				}
			}
		})
	}
}

func TestProductionProviderReceiptPGUnknownNeverSettledOrResent(t *testing.T) {
	f, in, d, calls := invocationReceiptFixture(t, "disconnect")
	ctx := context.Background()
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if err != nil || step.Outcome != "unknown_outcome" {
		t.Fatal(step, err)
	}
	if _, err = f.a.Repo.Transition(ctx, d.RunID, WaitingExternal, step.Reason); err != nil {
		t.Fatal(err)
	}
	before, _ := f.a.Repo.Get(ctx, d.RunID)
	for replay := 0; replay < 2; replay++ {
		if _, err = f.a.ProductionFinish(ctx, d); err == nil || !strings.Contains(err.Error(), "PRODUCTION_OUTCOME_UNRESOLVED") {
			t.Fatal("unknown settled as a terminal result", err)
		}
		recovered, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
		if e != nil || recovered.Outcome != "unknown_outcome" {
			t.Fatal(recovered, e)
		}
	}
	after, _ := f.a.Repo.Get(ctx, d.RunID)
	if string(marshal(before)) != string(marshal(after)) || calls.Load() != 1 {
		t.Fatal("unknown receipt changed or POST repeated", calls.Load())
	}
	var n int
	if err = f.s.Pool.QueryRow(ctx, "SELECT count(*) FROM production_artifacts WHERE run_id=$1", d.RunID).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if _, err = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID, ActiveRuns: []string{d.RunID}}); err != nil {
		t.Fatal(err)
	}
	writeSettingImageWire(t, "receipt-unknown-run", after)
}

func TestProductionProviderReceiptPGContractFailureAndLocalResultRemainDistinct(t *testing.T) {
	t.Run("claimed success without refs still fails", func(t *testing.T) {
		f, _, d, calls := invocationReceiptFixture(t, "stop")
		ctx := context.Background()
		// A corrupted/buggy producer claiming success is still rejected by the
		// existing artifact contract, rather than trusting a success state alone.
		if _, err := f.a.Repo.Transition(ctx, d.RunID, Succeeded, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := f.a.ProductionFinish(ctx, d); err != nil {
			t.Fatal(err)
		}
		task, err := f.a.Repo.ProductionTask(ctx, d.TaskID)
		if err != nil || task.State != "failed" || task.Reason != "ARTIFACT_REFS_REQUIRED" || calls.Load() != 0 {
			t.Fatal(task, err)
		}
	})
	t.Run("failed run with an earlier candidate stays failed", func(t *testing.T) {
		f, _, d, _ := invocationReceiptFixture(t, "stop")
		ctx := context.Background()
		if _, err := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := f.a.Repo.Transition(ctx, d.RunID, Failed, "BUDGET_EXHAUSTED: prior candidate is not a completed task"); err != nil {
			t.Fatal(err)
		}
		before, _ := f.a.Repo.Get(ctx, d.RunID)
		if _, err := f.a.ProductionFinish(ctx, d); err != nil {
			t.Fatal(err)
		}
		task, _ := f.a.Repo.ProductionTask(ctx, d.TaskID)
		after, _ := f.a.Repo.Get(ctx, d.RunID)
		if task.State != "failed" || task.Reason != before.Reason || string(marshal(after.Result)) != string(marshal(before.Result)) {
			t.Fatal("earlier candidate hid failed completion")
		}
	})
	t.Run("local text has no provider receipt", func(t *testing.T) {
		a, _, p, project, create := productionFixture(t)
		ctx := context.Background()
		id := create("已保存的完整原文")
		scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{id}}
		plan, err := a.Repo.CreateProduction(ctx, uuid.NewString(), scope, productionSpec(id))
		if err != nil {
			t.Fatal(err)
		}
		tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
		if err != nil || len(tick.Dispatch) != 1 {
			t.Fatal(tick, err)
		}
		if _, err = a.ProductionExecuteLocal(ctx, tick.Dispatch[0]); err != nil {
			t.Fatal(err)
		}
		run, err := a.Repo.Get(ctx, tick.Dispatch[0].RunID)
		if err != nil || run.Result.Outcome != "completed" || run.Result.UsageCertainty != "not_applicable" || len(run.Result.ArtifactRefs) != 1 {
			t.Fatal(run.Result, err)
		}
		var n int
		if err = a.Repo.Pool.QueryRow(ctx, "SELECT count(*) FROM runtime_attempts WHERE run_id=$1", run.ID).Scan(&n); err != nil || n != 0 {
			t.Fatal("local recipe pretended to use provider", n, err)
		}
	})
}
