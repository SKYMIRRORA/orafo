package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func researchQueuedModel(t *testing.T, f *promptFixture, in ResearchMethodInvocationRequestV1) ResearchMethodModelPreviewV1 {
	t.Helper()
	researchAdmit(t, f, in)
	request := researchModelInput(t, f, in)
	p, e := f.svc.PreviewResearchMethodModel(context.Background(), f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	v, e := f.svc.CreateResearchMethodModel(context.Background(), f.scope, CreateResearchMethodModelV1{Request: request, ExpectedPreviewDigest: p.Digest})
	if e != nil || v.State != "applied" {
		t.Fatal(e, v)
	}
	return p
}
func researchControlInput(t *testing.T, f *promptFixture, in ResearchMethodInvocationRequestV1, kind string) ResearchMethodControlV1 {
	t.Helper()
	r := researchCurrent(t, f, in.InvocationID)
	return ResearchMethodControlV1{Action: domain.ResearchMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: r.Revision, SourcesDigest: r.CurrentPlan.SourcesDigest}, Kind: kind, Reason: "明确控制当前原制作，已有原文和结果保持不变。"}
}
func TestResearchMethodControlPGPauseResumeOriginalRunAndZeroDispatchOnGET(t *testing.T) {
	f, in := researchAdmissionFixture(t)
	p := researchQueuedModel(t, f, in)
	ctx := context.Background()
	initial := researchCurrent(t, f, in.InvocationID)
	pause := researchControlInput(t, f, in, "pause")
	applied, e := f.svc.ControlResearchMethod(ctx, f.scope, pause)
	if e != nil || applied.State != "applied" || len(applied.RunIDs) != 1 || applied.RunIDs[0] != p.RunID {
		t.Fatal(e, applied)
	}
	before := researchAdmissionTableHashes(t, f)
	read, e := f.a.Repo.ResearchMethodControlReceipt(ctx, f.scope, in.InvocationID, pause.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, applied) || string(marshal(read)) != string(marshal(applied)) || !reflect.DeepEqual(before, researchAdmissionTableHashes(t, f)) {
		t.Fatal("original GET proof/read-only", e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || tick.Done {
		t.Fatal("pause dispatched/finished", e, tick)
	}
	run, e := f.a.Repo.Get(ctx, p.RunID)
	if e != nil || run.State != Paused {
		t.Fatal(e, run.State)
	}
	resume := researchControlInput(t, f, in, "resume")
	continued, e := f.svc.ControlResearchMethod(ctx, f.scope, resume)
	if e != nil || continued.State != "applied" {
		t.Fatal(e, continued)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != p.RunID {
		t.Fatal("resume changed Run or invalidated unchanged source", e, tick)
	}
	current := researchCurrent(t, f, in.InvocationID)
	if current.UsedBudget != initial.UsedBudget || current.WorkingDigest != initial.WorkingDigest || current.CurrentPlan.Digest != initial.CurrentPlan.Digest || f.calls.Load() != 0 {
		t.Fatal("control changed original budget/content/provider")
	}
	replay, e := f.svc.ControlResearchMethod(ctx, f.scope, pause)
	if e != nil || !reflect.DeepEqual(replay, applied) {
		t.Fatal("old control recovery differs", e)
	}
}
func TestResearchMethodControlPGUnknownEndCannotBecomeDoneAfterRevocation(t *testing.T) {
	f, in := researchAdmissionFixture(t)
	p := researchQueuedModel(t, f, in)
	ctx := context.Background()
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: p.RunID, State: Running}); e != nil {
		t.Fatal(e)
	}
	run, e := f.a.Repo.Get(ctx, p.RunID)
	if e != nil {
		t.Fatal(e)
	}
	tools, e := researchMethodToolSchemas("claims")
	if e != nil {
		t.Fatal(e)
	}
	attempt := Attempt{MethodConfigurationID: p.Selection.ConfigurationID, OperationID: p.RunID + "-step-0001", RunID: p.RunID, Step: 1, Status: "dispatching", Render: p.Render, Request: gateway.Request{OperationID: p.RunID + "-step-0001", Modality: "text", Messages: p.Render.Messages, Count: 1, MaxOutputTokens: 2048, Tools: tools}}
	if own, e := f.a.Repo.PrepareAttempt(ctx, run, attempt); e != nil || !own {
		t.Fatal(e, own)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || result.Outcome != "unknown_outcome" || f.calls.Load() != 0 {
		t.Fatal("dispatch intent was retried", e, result)
	}
	end := researchControlInput(t, f, in, "end")
	receipt, e := f.svc.ControlResearchMethod(ctx, f.scope, end)
	if e != nil || receipt.State != "applied" {
		t.Fatal(e, receipt)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal("unknown ended or dispatched after revocation", e, tick)
	}
	var lifecycle, state string
	if e = f.s.Pool.QueryRow(ctx, `SELECT lifecycle FROM research_method_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&lifecycle); e != nil || lifecycle != "ending" {
		t.Fatal(e, lifecycle)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT state FROM research_method_generations WHERE run_id=$1`, run.ID).Scan(&state); e != nil || state != "unknown" {
		t.Fatal(e, state)
	}
	if _, e = f.a.Repo.ResearchMethodControlReceipt(ctx, f.scope, in.InvocationID, end.Action.MessageID); e == nil {
		t.Fatal("internal settlement authority escaped to public GET")
	}
	if f.calls.Load() != 0 {
		t.Fatal("end recovery started provider")
	}
}
func TestResearchMethodControlPGActualLateResponseAfterEndAndRevocationRetainsOnlyOriginalResult(t *testing.T) {
	for _, revocation := range []string{"viewer", "disabled", "archived"} {
		t.Run(revocation, func(t *testing.T) {
			var calls atomic.Int32
			arrived := make(chan struct{})
			release := make(chan struct{})
			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				close(arrived)
				<-release
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "content": "LATE_ORIGINAL_RESPONSE retained without candidate or approval"}, "finish_reason": "stop"}}, "usage": domain.Row{"prompt_tokens": 11, "completion_tokens": 17}})
			}))
			defer server.Close()
			f, in := researchAdmissionFixtureConfigured(t, func(f *promptFixture) {
				f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}
				f.a.Gateway.Client = server.Client()
			})
			p := researchQueuedModel(t, f, in)
			ctx := context.Background()
			tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
			if e != nil || len(tick.Dispatch) != 1 {
				t.Fatal(e, tick)
			}
			d := tick.Dispatch[0]
			if _, e = f.a.SetState(ctx, StateChange{RunID: p.RunID, State: Running}); e != nil {
				t.Fatal(e)
			}
			type response struct {
				result StepResult
				err    error
			}
			done := make(chan response, 1)
			go func() { v, e := f.a.ExecuteStep(ctx, StepInput{RunID: p.RunID, Step: 1}); done <- response{v, e} }()
			select {
			case <-arrived:
			case <-time.After(10 * time.Second):
				t.Fatal("original request not sent")
			}
			end := researchControlInput(t, f, in, "end")
			receipt, e := f.svc.ControlResearchMethod(ctx, f.scope, end)
			if e != nil || receipt.State != "applied" {
				t.Fatal(e, receipt)
			}
			switch revocation {
			case "viewer":
				_, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID)
			case "disabled":
				_, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID)
			case "archived":
				_, e = f.s.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, f.project.ID)
			}
			if e != nil {
				t.Fatal(e)
			}
			close(release)
			var finished response
			select {
			case finished = <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("late original result did not settle")
			}
			if finished.err != nil || finished.result.Outcome != "controlled" {
				t.Fatal(finished.err, finished.result)
			}
			tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
			if e != nil || !tick.Done || len(tick.Dispatch) != 0 {
				t.Fatal("authorized end failed to settle known original result", e, tick)
			}
			attempt, e := f.a.Repo.Attempt(ctx, p.RunID+"-step-0001")
			if e != nil || attempt.Status != "succeeded" || attempt.Result.Outcome != "research_method_stopped_result" || attempt.Result.Text != "LATE_ORIGINAL_RESPONSE retained without candidate or approval" {
				t.Fatal(e, attempt.Status, attempt.Result.Outcome)
			}
			var hasCandidate bool
			var lifecycle string
			if e = f.s.Pool.QueryRow(ctx, `SELECT candidate IS NOT NULL FROM research_method_generations WHERE run_id=$1`, p.RunID).Scan(&hasCandidate); e != nil || hasCandidate {
				t.Fatal("end published a candidate", e)
			}
			if e = f.s.Pool.QueryRow(ctx, `SELECT lifecycle FROM research_method_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&lifecycle); e != nil || lifecycle != "ended" {
				t.Fatal(e, lifecycle)
			}
			if _, e = f.a.ProductionFinish(ctx, d); e != nil {
				t.Fatal("terminal replay", e)
			}
			if calls.Load() != 1 {
				t.Fatal("new provider after end")
			}
		})
	}
}
