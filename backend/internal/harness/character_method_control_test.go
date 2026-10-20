package harness

import (
	"context"
	"testing"
)

func TestCharacterMethodControlSameRunPauseResumeCancelOriginalInputs(t *testing.T) {
	f, in := characterAdmitFixture(t, false)
	ctx := context.Background()
	characterConfirmFixture(t, f, in.InvocationID)
	req := characterMediaRequest(t, f, in.InvocationID, "direction")
	pv, e := f.svc.PreviewCharacterMethodMedia(ctx, f.scope, req)
	if e != nil {
		t.Fatal(e)
	}
	created, e := f.svc.CreateCharacterMethodMedia(ctx, f.scope, CreateCharacterMethodMediaV1{Request: req, ExpectedPreviewDigest: pv.Digest})
	if e != nil || created.State != "applied" {
		t.Fatal(created, e)
	}
	before := characterCurrent(t, f, in.InvocationID).UsedBudget
	command := func(kind string) CharacterMethodControlV1 {
		return CharacterMethodControlV1{Action: characterStageAction(t, f, in.InvocationID), Kind: kind, Reason: "explicit synthetic " + kind}
	}
	pause := command("pause")
	got, e := f.svc.ControlCharacterMethod(ctx, f.scope, pause)
	if e != nil || got.State != "applied" || len(got.RunIDs) != 1 {
		t.Fatal(got, e)
	}
	replay, e := f.svc.ControlCharacterMethod(ctx, f.scope, pause)
	if e != nil || replay.RequestHash != got.RequestHash {
		t.Fatal("control replay", e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || tick.Done {
		t.Fatal("paused parent dispatched", tick, e)
	}
	run, e := f.a.Repo.Get(ctx, pv.RunID)
	if e != nil || run.State != Paused || run.Control != "pause" {
		t.Fatal("original unstarted Run not paused", run.State, e)
	}
	resume := command("resume")
	got, e = f.svc.ControlCharacterMethod(ctx, f.scope, resume)
	if e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != pv.RunID {
		t.Fatal("resume did not retain original run", tick, e)
	}
	cancel := command("cancel")
	got, e = f.svc.ControlCharacterMethod(ctx, f.scope, cancel)
	if e != nil || got.State != "applied" {
		t.Fatal(got, e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || !tick.Done {
		t.Fatal("never sent original cancel not settled", tick, e)
	}
	run, e = f.a.Repo.Get(ctx, pv.RunID)
	if e != nil || run.State != Cancelled {
		t.Fatal(run.State, e)
	}
	after := characterCurrent(t, f, in.InvocationID)
	if after.UsedBudget != before || after.State != "cancelled" {
		t.Fatal("control altered budget", after)
	}
	var inputs, runs, attempts int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_inputs WHERE run_id=$1),(SELECT count(*) FROM character_method_generations WHERE invocation_id=$2),(SELECT count(*) FROM runtime_attempts WHERE run_id=$1)`, pv.RunID, in.InvocationID).Scan(&inputs, &runs, &attempts); e != nil || inputs != 3 || runs != 1 || attempts != 0 {
		t.Fatal(inputs, runs, attempts, e)
	}
	no := command("resume")
	got, e = f.svc.ControlCharacterMethod(ctx, f.scope, no)
	if e != nil || got.State != "rejected" {
		t.Fatal("cancelled resumed", got, e)
	}
	fetched, e := f.a.Repo.CharacterMethodControlReceipt(ctx, f.scope, in.InvocationID, no.Action.MessageID)
	if e != nil || fetched.State != "rejected" {
		t.Fatal("rejection not durable", e)
	}
	altered := pause
	altered.Reason = "changed"
	if _, e = f.svc.ControlCharacterMethod(ctx, f.scope, altered); e == nil {
		t.Fatal("same control identity replaced")
	}
}
func TestCharacterMethodControlUnknownCancelKeepsUnknownAndBlocksResume(t *testing.T) {
	v := characterImagesFixture(t, false, true)
	f := v.f
	ctx := context.Background()
	req := characterMediaRequest(t, f, v.in.InvocationID, "direction")
	preview, _, _ := v.execute(t, req)
	original, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil {
		t.Fatal(e)
	}
	pause := CharacterMethodControlV1{Action: characterStageAction(t, f, v.in.InvocationID), Kind: "pause", Reason: "preserve original unknown request"}
	if r, e := f.svc.ControlCharacterMethod(ctx, f.scope, pause); e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
	resume := CharacterMethodControlV1{Action: characterStageAction(t, f, v.in.InvocationID), Kind: "resume", Reason: "explicit attempt to resume unknown"}
	r, e := f.svc.ControlCharacterMethod(ctx, f.scope, resume)
	if e != nil || r.State != "rejected" || r.Code != "CHARACTER_METHOD_RUN_UNKNOWN" {
		t.Fatal(r, e)
	}
	cancel := CharacterMethodControlV1{Action: characterStageAction(t, f, v.in.InvocationID), Kind: "cancel", Reason: "stop future work, retain uncertainty"}
	if r, e = f.svc.ControlCharacterMethod(ctx, f.scope, cancel); e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: v.in.InvocationID})
	if e != nil || tick.Done || len(tick.Dispatch) > 0 {
		t.Fatal("unknown marked cancelled/redispatched", tick, e)
	}
	var state string
	if e = f.s.Pool.QueryRow(ctx, `SELECT state FROM character_method_generations WHERE run_id=$1`, preview.RunID).Scan(&state); e != nil || state != "unknown" {
		t.Fatal(state, e)
	}
	now, e := f.a.Repo.Get(ctx, preview.RunID)
	if e != nil || string(marshal(now.Result)) != string(marshal(original.Result)) || v.calls.Load() != 1 {
		t.Fatal("original unknown receipt/provider count changed", e)
	}
}
