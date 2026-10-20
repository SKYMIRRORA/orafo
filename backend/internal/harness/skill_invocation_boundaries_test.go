package harness

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"testing"
)

func invocationDelivered(t *testing.T) (*promptFixture, SkillInvocationRequestV1, ProductionTask) {
	t.Helper()
	f, _, in := invocationPGFixture(t)
	ctx := context.Background()
	preview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	receipt, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{in, preview.PlanDigest}, f.a.Gateway)
	if e != nil || receipt.State != "accepted" {
		t.Fatal(receipt, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if result := invocationExecute(t, f, tick.Dispatch[0]); result.Outcome != "completed" {
		t.Fatal(result)
	}
	task, e := f.a.Repo.ProductionTask(ctx, tick.Dispatch[0].TaskID)
	if e != nil {
		t.Fatal(e)
	}
	return f, in, task
}

func TestSkillInvocationQueuedInputsCannotChangeAcceptedStage(t *testing.T) {
	for _, kind := range []string{"redo", "pause", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			f, in, task := invocationDelivered(t)
			ctx := context.Background()
			accept := invocationAccept(t, f, in.InvocationID, "outline")
			competing := SkillInvocationInputV1{SchemaVersion: 1, MessageID: uuid.NewString(), InvocationID: in.InvocationID, Kind: kind, StageID: "outline", TaskID: task.ID, RunID: task.RunID, Generation: task.Generation, ExpectedPlanRevision: accept.ExpectedPlanRevision, ExpectedTaskRevision: task.Revision}
			if kind == "redo" {
				competing.Text = "不得替换刚确认的上游"
				competing.ExpectedObjectRevision = 1
			}
			if _, e := f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, competing); e != nil {
				t.Fatal(e)
			}
			if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID}); e != nil {
				t.Fatal(e)
			}
			after, e := f.a.Repo.ProductionTask(ctx, task.ID)
			if e != nil || after.State != "accepted" || after.RunID != task.RunID || after.Generation != 1 || after.Control != "" {
				t.Fatal(after, e)
			}
			original, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, in.InvocationID, accept.MessageID)
			if e != nil || original.State != "applied" {
				t.Fatal(original, e)
			}
			rejected, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, in.InvocationID, competing.MessageID)
			if e != nil || rejected.State != "rejected" {
				t.Fatal(rejected, e)
			}
			writeInvocationWire(t, "input-rejected", rejected)
			var n int
			if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_task_runs WHERE task_id=$1`, task.ID).Scan(&n); e != nil || n != 1 {
				t.Fatal(n, e)
			}
			if f.calls.Load() != 1 {
				t.Fatal("extra provider call", f.calls.Load())
			}
		})
	}
}

func TestSkillInvocationUnknownAndGenericBypassAreBlocked(t *testing.T) {
	f, in, task := invocationDelivered(t)
	ctx := context.Background()
	if _, e := f.a.Repo.AcceptProductionInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: in.InvocationID, ActorID: f.p.UserID, Kind: "accept", TaskIDs: []string{task.ID}, ExpectedPlanRevision: 1, ExpectedTaskRevisions: map[string]int64{task.ID: task.Revision}}); e == nil {
		t.Fatal("generic production bypass")
	}
	if _, e := f.a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: task.RunID, Kind: "resume", ExpectedPlanRevision: 1}); e == nil {
		t.Fatal("generic run bypass")
	}
	for _, state := range []string{"dispatching", "accepted_pending", "unknown_outcome"} {
		if _, e := f.s.Pool.Exec(ctx, `UPDATE runtime_attempts SET status=$2 WHERE run_id=$1`, task.RunID, state); e != nil {
			t.Fatal(e)
		}
		redo := SkillInvocationInputV1{SchemaVersion: 1, MessageID: uuid.NewString(), InvocationID: in.InvocationID, Kind: "redo", StageID: "outline", TaskID: task.ID, RunID: task.RunID, Generation: 1, ExpectedPlanRevision: 1, ExpectedTaskRevision: task.Revision, Text: "unknown不得重做", ExpectedObjectRevision: 1}
		if _, e := f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, redo); e == nil {
			t.Fatal("unknown redo admitted", state)
		}
		for i := 0; i < 3; i++ {
			if _, e := f.a.Repo.SkillInvocation(ctx, f.scope, in.InvocationID); e != nil {
				t.Fatal(e)
			}
		}
	}
	if f.calls.Load() != 1 {
		t.Fatal("recovery called provider")
	}
}

func TestSkillInvocationActualHandoffBytesCannotBeSubstituted(t *testing.T) {
	f, in, _ := invocationDelivered(t)
	ctx := context.Background()
	invocationAccept(t, f, in.InvocationID, "outline")
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	f.a.LoadAsset = func(context.Context, Scope, string) ([]byte, error) {
		return []byte("different bytes under the original asset ID"), nil
	}
	if _, e = f.a.Repo.Transition(ctx, tick.Dispatch[0].RunID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: tick.Dispatch[0].RunID, Step: 1})
	if e != nil {
		t.Fatal(e)
	}
	if result.Outcome == "completed" || result.Outcome == "continue" {
		t.Fatal(result)
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, tick.Dispatch[0].RunID).Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	if f.calls.Load() != 1 {
		t.Fatal("substituted bytes dispatched", f.calls.Load())
	}
}

func TestSkillInvocationInputCanonicalMutationAndReadProjection(t *testing.T) {
	f, in, _ := invocationDelivered(t)
	ctx := context.Background()
	accept := invocationAccept(t, f, in.InvocationID, "outline")
	changed := accept
	changed.Text = "changed"
	if _, e := f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, changed); e == nil {
		t.Fatal("same ID changed content")
	}
	// A second authorized project viewer may read the collaboration projection,
	// but receives no admission proof and cannot recover another actor's input.
	var actor string
	if e := f.s.Pool.QueryRow(ctx, `INSERT INTO users(id,name,password_hash) SELECT $2,'invocation-viewer',password_hash FROM users WHERE id=$1 RETURNING id`, f.p.UserID, uuid.NewString()).Scan(&actor); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($3,$1,$2,'viewer')`, f.p.WorkspaceID, actor, uuid.NewString()); e != nil {
		t.Fatal(e)
	}
	scope := f.scope
	scope.ActorID = actor
	view, e := f.a.Repo.SkillInvocation(ctx, scope, in.InvocationID)
	if e != nil || view.Admission != nil || view.ID != in.InvocationID {
		t.Fatal(view, e)
	}
	writeInvocationWire(t, "projection-viewer", view)
	f.svc.SetAuthorize(func(*http.Request) (string, string, error) { return scope.WorkspaceID, scope.ActorID, nil })
	f.svc.SetStoryOutlineReauthenticate(func(req *http.Request, edit bool) (string, string, error) {
		e := productionAuthority(req.Context(), f.s.Pool, scope, scope.ActorID, edit)
		return scope.WorkspaceID, scope.ActorID, e
	})
	response := f.http("GET", "/projects/"+scope.ProjectID+"/branches/"+scope.BranchID+"/skill-invocations/"+in.InvocationID, nil)
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	var actual SkillInvocationV1
	if json.Unmarshal(response.Body.Bytes(), &actual) != nil || actual.Admission != nil {
		t.Fatal("viewer HTTP projection exposed proof")
	}
	writeInvocationWire(t, "projection-viewer-http", actual)
	if _, e = f.a.Repo.SkillInvocationAdmission(ctx, scope, in.InvocationID); e == nil {
		t.Fatal("foreign admission exposed")
	}
	if _, e = f.a.Repo.SkillInvocationInput(ctx, scope, in.InvocationID, accept.MessageID); e == nil {
		t.Fatal("foreign input exposed")
	}
	raw, _ := json.Marshal(view)
	if len(raw) == 0 {
		t.Fatal("empty projection")
	}
}

func TestSkillInvocationFinishReplayCannotUndoHumanAcceptance(t *testing.T) {
	f, in, first := invocationDelivered(t)
	ctx := context.Background()
	invocationAccept(t, f, in.InvocationID, "outline")
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	before, e := f.a.Repo.SkillInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	raw := string(marshal(before))
	for i := 0; i < 2; i++ {
		if _, e = f.a.ProductionFinish(ctx, ProductionDispatch{TaskID: first.ID, RunID: first.RunID, Generation: first.Generation, Provider: true}); e != nil {
			t.Fatal(e)
		}
		if e = f.a.ProductionChildFailed(ctx, ProductionDispatch{TaskID: first.ID, RunID: first.RunID, Generation: first.Generation, Provider: true}); e != nil {
			t.Fatal(e)
		}
	}
	after, e := f.a.Repo.SkillInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || string(marshal(after)) != raw {
		t.Fatal("late Finish changed accepted generation", e)
	}
	run, e := f.a.Repo.Get(ctx, tick.Dispatch[0].RunID)
	if e != nil {
		t.Fatal(e)
	}
	render := PromptRender{}
	if _, e = f.a.appendInvocationContext(ctx, run, &render); e != nil || len(render.Messages) != 1 {
		t.Fatal("accepted upstream no longer consumable", e)
	}
	if f.calls.Load() != 1 {
		t.Fatal("finish replay dispatched provider")
	}
	writeInvocationWire(t, "accepted-package-after-finish-replay", after)
}
