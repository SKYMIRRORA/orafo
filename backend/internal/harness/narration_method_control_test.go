package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"go.temporal.io/sdk/temporal"
	"orafo/internal/domain"
	"orafo/internal/transcription"
)

func narrationControlRequest(v NarrationMethodInvocationV1, kind string) NarrationControlV1 {
	return NarrationControlV1{1, v.InvocationID, domain.ID(), v.Plan.Source.Scope.BranchID, v.Revision, v.Plan.SourceDigest, kind, "作者明确" + kind}
}
func narrationControlApply(t *testing.T, f *promptFixture, v NarrationMethodInvocationV1, kind string) (NarrationMethodInvocationV1, NarrationControlReceiptV1) {
	t.Helper()
	f.svc.Repo, f.svc.Gateway = f.a.Repo, f.a.Gateway
	in := narrationControlRequest(v, kind)
	r, e := f.svc.ControlNarrationMethod(context.Background(), f.scope, in)
	if e != nil || r.State != "applied" {
		t.Fatal("control", kind, r, e)
	}
	got, e := f.a.Repo.NarrationControlReceipt(context.Background(), f.scope, v.InvocationID, in.MessageID)
	if e != nil || !reflect.DeepEqual(r, got) {
		t.Fatal("GET changed control", e)
	}
	replay, e := f.svc.ControlNarrationMethod(context.Background(), f.scope, in)
	if e != nil || !reflect.DeepEqual(r, replay) {
		t.Fatal("same control changed", e)
	}
	next, e := f.a.Repo.NarrationMethodInvocation(context.Background(), f.scope, v.InvocationID)
	if e != nil || next.Revision != v.Revision+1 {
		t.Fatal("control double revision", e)
	}
	return next, r
}

func TestNarrationControlPGQueuedASRPauseResumeSameJob(t *testing.T) {
	f, v, files, step, ctx := narrationMediaASRFixture(t)
	provider := &narrationASRProvider{t: t}
	a := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	v, paused := narrationControlApply(t, f, v, "pause")
	if len(paused.TranscriptionJobIDs) != 1 || paused.TranscriptionJobIDs[0] != step.Result.CommandID {
		t.Fatal("wrong original job")
	}
	for i := 0; i < 2; i++ {
		err := a.Execute(ctx, step.Result.CommandID)
		var app *temporal.ApplicationError
		if !errors.As(err, &app) || app.Type() != "NarrationMethodPaused" {
			t.Fatal("pause destroyed job", err)
		}
	}
	if provider.calls != 0 {
		t.Fatal("paused ASR posted")
	}
	if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || v.RunState != Paused {
		t.Fatal(v.RunState, e)
	}
	v, resumed := narrationControlApply(t, f, v, "resume")
	if !reflect.DeepEqual(resumed.TranscriptionJobIDs, paused.TranscriptionJobIDs) {
		t.Fatal("resume replaced job")
	}
	if e = a.Execute(ctx, step.Result.CommandID); e != nil {
		t.Fatal(e)
	}
	if e = a.Execute(ctx, step.Result.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID}); e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || provider.calls != 1 || len(v.Generations) != 1 || v.Generations[0].TranscriptionJobID != step.Result.CommandID || v.Generations[0].Transcript == nil || v.Usage.ASROperations != 1 {
		t.Fatal("original result/usage lost", v.Generations, v.Usage, e)
	}
	got, e := f.s.NarrationMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, v.InvocationID, step.MessageID)
	if e != nil || !reflect.DeepEqual(got, step) {
		t.Fatal("control rewrote original receipt", e)
	}
}

func TestNarrationControlPGEndKeepsASRUnknownAndOriginalIdentity(t *testing.T) {
	f, v, files, step, ctx := narrationMediaASRFixture(t)
	provider := &narrationASRProvider{t: t, unknown: true}
	a := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	if e := a.Execute(ctx, step.Result.CommandID); e != nil {
		t.Fatal(e)
	}
	v, _ = narrationControlApply(t, f, v, "end")
	for i := 0; i < 2; i++ {
		tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
		if e != nil || tick.Done || len(tick.Dispatch) != 0 {
			t.Fatal("unknown falsely ended", tick, e)
		}
	}
	v, e := f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || v.RunState != WaitingExternal || v.Control != "cancel" || len(v.Generations) != 1 || !v.Generations[0].HasUnresolvedExternal {
		t.Fatal("unknown vanished", v, e)
	}
	if e = a.Execute(ctx, step.Result.CommandID); e != nil || provider.calls != 1 {
		t.Fatal("unknown repost", e, provider.calls)
	}
	if _, e = f.s.PreviewNarrationMethodStep(ctx, f.p, f.project.ID, narrationStepRequest(v, domain.NarrationStepOperationV1{Kind: "source-transcribe"})); e == nil {
		t.Fatal("ended parent allowed another job")
	}
}

func TestNarrationControlPGEndUnsentJobRetainsCompleteReceipts(t *testing.T) {
	f, v, files, step, ctx := narrationMediaASRFixture(t)
	v, control := narrationControlApply(t, f, v, "end")
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || !tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal(tick, e)
	}
	v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || v.RunState != Cancelled || len(v.Generations) != 1 || v.Generations[0].State != "cancelled" {
		t.Fatal(v, e)
	}
	provider := &narrationASRProvider{t: t}
	a := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
	if e = a.Execute(ctx, step.Result.CommandID); e != nil || provider.calls != 0 {
		t.Fatal(e, provider.calls)
	}
	got, e := f.a.Repo.NarrationControlReceipt(ctx, f.scope, v.InvocationID, control.MessageID)
	if e != nil || !reflect.DeepEqual(got, control) {
		t.Fatal("ended receipt changed", e)
	}
}

func TestNarrationControlPGQueuedSoundResumesOriginalRun(t *testing.T) {
	f, v := narrationConfiguredSpeech(t)
	calls := narrationSyntheticSpeech(t, f, false)
	ctx := context.Background()
	request := narrationSoundRequest(t, f, v, 0)
	preview, e := f.svc.PreviewNarrationSound(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	original, e := f.svc.CreateNarrationSound(ctx, f.scope, CreateNarrationSoundV1{request, preview.Digest})
	if e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	v, paused := narrationControlApply(t, f, v, "pause")
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || calls.Load() != 0 {
		t.Fatal(tick, e)
	}
	run, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil || run.State != Queued || run.Control != "pause" {
		t.Fatal("same run not paused", run.State, e)
	}
	v, resumed := narrationControlApply(t, f, v, "resume")
	if !reflect.DeepEqual(paused.RunIDs, resumed.RunIDs) || len(resumed.RunIDs) != 1 || resumed.RunIDs[0] != preview.RunID {
		t.Fatal("resumed another run")
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != preview.RunID {
		t.Fatal("same run not resumed", tick, e)
	}
	if e = f.a.Repo.TransitionForTest(ctx, preview.RunID); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{preview.RunID, 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: preview.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || len(v.Generations) != 1 || v.Generations[0].Result == nil || v.Generations[0].Result.Candidate == nil || calls.Load() != 1 {
		t.Fatal(v.Generations, calls.Load(), e)
	}
	got, e := f.a.Repo.NarrationSoundReceipt(ctx, f.scope, v.InvocationID, request.MessageID)
	if e != nil || !reflect.DeepEqual(got, original) {
		t.Fatal("resume changed original admission", e)
	}
}

func TestNarrationControlPGEndingSettlesWithoutGrantingAuthoringAfterAuthorityChange(t *testing.T) {
	for _, change := range []struct{ name, sql string }{
		{"viewer", `UPDATE memberships SET role='viewer' WHERE user_id=$1`},
		{"revoked", `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`},
		{"archived", `UPDATE projects SET status='archived' WHERE id=$1`},
	} {
		for _, unknown := range []bool{false, true} {
			name := change.name + "/settled"
			if unknown {
				name = change.name + "/unknown"
			}
			t.Run(name, func(t *testing.T) {
				f, v, files, step, ctx := narrationMediaASRFixture(t)
				provider := &narrationASRProvider{t: t, unknown: true}
				a := &transcription.Activities{Store: f.s, Assets: files, Gateway: provider, SpoolRoot: t.TempDir()}
				if unknown {
					if e := a.Execute(ctx, step.Result.CommandID); e != nil {
						t.Fatal(e)
					}
				}
				v, receipt := narrationControlApply(t, f, v, "end")
				arg := f.p.UserID
				if change.name == "archived" {
					arg = f.project.ID
				}
				if _, e := f.s.Pool.Exec(ctx, change.sql, arg); e != nil {
					t.Fatal(e)
				}
				for i := 0; i < 2; i++ {
					tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
					if e != nil || tick.Done == unknown || len(tick.Dispatch) != 0 {
						t.Fatal("ending cleanup or unknown changed", tick, e)
					}
				}
				parent, e := f.a.Repo.Get(ctx, v.RunID)
				want := Cancelled
				if unknown {
					want = WaitingExternal
				}
				if e != nil || parent.State != want {
					t.Fatal(parent.State, e)
				}
				stored, e := scanNarrationControl(f.s.Pool.QueryRow(ctx, `SELECT `+narrationTextColumns+` FROM narration_method_actions WHERE invocation_id=$1 AND message_id=$2`, v.InvocationID, receipt.MessageID))
				if e != nil || !reflect.DeepEqual(stored, receipt) {
					t.Fatal("settlement rewrote end proof", e)
				}
				if _, e = f.svc.ControlNarrationMethod(ctx, f.scope, narrationControlRequest(v, "resume")); e == nil {
					t.Fatal("cleanup granted authoring")
				}
				if change.name == "revoked" {
					if _, e = f.a.Repo.NarrationMethodAdmission(ctx, f.scope, v.InvocationID); e == nil {
						t.Fatal("cleanup granted revoked proof read")
					}
				}
				wantCalls := 0
				if unknown {
					wantCalls = 1
				}
				if provider.calls != wantCalls {
					t.Fatal("cleanup reissued ASR", provider.calls)
				}
			})
		}
	}
}

func TestNarrationControlPGLateSuccessfulSoundAfterEndAndRevocationRetainsActualResult(t *testing.T) {
	f, v := narrationConfiguredSpeech(t)
	calls := narrationSyntheticSpeech(t, f, false)
	ctx := context.Background()
	request := narrationSoundRequest(t, f, v, 0)
	preview, e := f.svc.PreviewNarrationSound(ctx, f.scope, request)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.svc.CreateNarrationSound(ctx, f.scope, CreateNarrationSoundV1{request, preview.Digest}); e != nil {
		t.Fatal(e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if e = f.a.Repo.TransitionForTest(ctx, preview.RunID); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{preview.RunID, 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: preview.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	original, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil {
		t.Fatal(e)
	}
	v, e = f.a.Repo.NarrationMethodInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	v, _ = narrationControlApply(t, f, v, "end")
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
			t.Fatal(e)
		}
	}
	if e = f.a.ProductionChildFailed(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	end, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.InvocationID})
	if e != nil || !end.Done || len(end.Dispatch) != 0 {
		t.Fatal(end, e)
	}
	actual, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil || !reflect.DeepEqual(actual.Result, original.Result) || calls.Load() != 1 {
		t.Fatal("late cleanup changed provider fact", e)
	}
	var raw []byte
	var state string
	if e = f.s.Pool.QueryRow(ctx, `SELECT state,result FROM narration_method_generations WHERE run_id=$1`, preview.RunID).Scan(&state, &raw); e != nil {
		t.Fatal(e)
	}
	var saved NarrationSoundResultV1
	if json.Unmarshal(raw, &saved) != nil || state != "delivered" || !reflect.DeepEqual(saved.OriginalResult, original.Result) || saved.Candidate != nil {
		t.Fatal("late original fact or adoption boundary changed", state)
	}
}
