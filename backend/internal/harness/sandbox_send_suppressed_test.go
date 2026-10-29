package harness

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"
)

func TestSandboxPythonPGParentBarrierAfterCommitSuppressesUnsentAndClosesCancel(t *testing.T) {
	for _, control := range []string{"pause", "cancel"} {
		t.Run(control, func(t *testing.T) {
			a, scope, plan := collaborationControlFixture(t)
			ctx := context.Background()
			parent := collaborationActivate(t, a, plan)
			fixed, err := a.Repo.CollaborationContext(ctx, parent)
			if err != nil {
				t.Fatal(err)
			}
			childID := uuid.NewString()
			intent := CollaborationToolIntent{Name: "python.execute.approved", ChildRunID: childID, Python: fixed.Prepared.Request.Python}
			if _, err = a.Repo.Pool.Exec(ctx, `INSERT INTO collaboration_tool_admission_outbox(child_run_id,parent_run_id,plan_id,name,request_hash,intent) VALUES($1,$2,$3,$4,$5,$6)`, childID, parent.ID, plan.ID, intent.Name, collaborationHash(intent), marshal(intent)); err != nil {
				t.Fatal(err)
			}
			request := SandboxPythonRequest{ID: childID, SessionID: childID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, AssetIDs: intent.Python.AssetIDs, Code: intent.Python.Code, Outputs: intent.Python.Outputs}
			child, _, err := a.Repo.CreateSandboxPythonExecution(ctx, scope, request, sandboxPythonTestDigest)
			if err != nil {
				t.Fatal(err)
			}
			if child, err = a.Repo.Transition(ctx, child.ID, Running, ""); err != nil {
				t.Fatal(err)
			}
			fixture := &sandboxPythonFixtureClient{}
			a.PythonSandboxClient, a.PythonSandboxProfileDigest = fixture, sandboxPythonTestDigest
			// The trigger runs only after count=1 has been written and commits
			// the parent's stop with that send commitment, before the final gate.
			trigger := fmt.Sprintf(`CREATE FUNCTION test_parent_stop_at_send() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.run_id='%s' AND NEW.event_type='sandbox.send_committed' THEN IF (SELECT dispatch_count FROM sandbox_inspections WHERE run_id=NEW.run_id)<>1 THEN RAISE EXCEPTION 'send commitment missing'; END IF; UPDATE production_plans SET control='%s' WHERE id='%s'; END IF; RETURN NEW; END $$; CREATE TRIGGER test_parent_stop_at_send AFTER INSERT ON runtime_events FOR EACH ROW EXECUTE FUNCTION test_parent_stop_at_send()`, child.ID, control, plan.ID)
			if _, err = a.Repo.Pool.Exec(ctx, trigger); err != nil {
				t.Fatal(err)
			}
			out, err := a.SandboxStep(ctx, child.ID)
			if err != nil || out.Outcome != "requires_input" {
				t.Fatal("stop gate was not observed", out, err)
			}
			if fixture.starts != 0 || fixture.gets != 0 || fixture.cancels != 0 {
				t.Fatal("a blocked pre-Start request reached the daemon", fixture.starts, fixture.gets, fixture.cancels)
			}
			var count, proofs int
			var state, hash, profile string
			if err = a.Repo.Pool.QueryRow(ctx, `SELECT dispatch_count,state,exec_hash,profile_digest FROM sandbox_inspections WHERE run_id=$1`, child.ID).Scan(&count, &state, &hash, &profile); err != nil || count != 0 || state != "prepared" || hash == "" || profile != sandboxPythonTestDigest {
				t.Fatal("explicit no-send fact not durable", count, state, hash, profile, err)
			}
			if err = a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_events WHERE run_id=$1 AND event_type='sandbox.send_suppressed' AND payload->>'beforeStart'='true' AND payload->>'certainty'='not_dispatched' AND payload->>'operationId'=$2 AND payload->>'requestHash'=$3 AND payload->>'profileDigest'=$4`, child.ID, child.SandboxInspection.OperationID, hash, profile).Scan(&proofs); err != nil || proofs != 1 {
				t.Fatal("missing exact suppressed-send evidence", proofs, err)
			}
			// Explicitly cancel the same child and plan; no nonexistent daemon
			// operation or invented termination response is needed for closure.
			if _, err = a.Repo.Pool.Exec(ctx, `UPDATE production_plans SET control='cancel' WHERE id=$1`, plan.ID); err != nil {
				t.Fatal(err)
			}
			bridge := &executionToolBridge{repo: a.Repo, pythonClient: fixture, pythonProfile: sandboxPythonTestDigest}
			stop := CollaborationChildControl{ChildRunID: child.ID, Name: intent.Name, Control: "cancel", MessageID: uuid.NewString()}
			if proven, err := bridge.control(ctx, scope, stop); err != nil || proven {
				t.Fatal("nonterminal child cannot be proven yet", proven, err)
			}
			if _, err = a.Repo.ApplyInputs(ctx, child.ID); err != nil {
				t.Fatal(err)
			}
			if err = a.SandboxStop(ctx, child.ID); err != nil {
				t.Fatal(err)
			}
			if _, err = a.Repo.Transition(ctx, child.ID, CancelRequested, ""); err != nil {
				t.Fatal(err)
			}
			if _, err = a.Repo.Transition(ctx, child.ID, Cancelled, ""); err != nil {
				t.Fatal(err)
			}
			if proven, err := bridge.control(ctx, scope, stop); err != nil || !proven {
				t.Fatal("known-unsent original child cannot close cancellation", proven, err)
			}
			if fixture.starts != 0 || fixture.gets != 0 || fixture.cancels != 0 {
				t.Fatal("known-unsent cancellation contacted daemon", fixture.starts, fixture.gets, fixture.cancels)
			}
			a.CollaborationTools = &CollaborationToolExecutor{ControlChild: bridge.control}
			if err = a.reconcileCollaborationChildStops(ctx, plan.ID); err != nil {
				t.Fatal(err)
			}
			var stopped bool
			if err = a.Repo.Pool.QueryRow(ctx, `SELECT stop_proven FROM collaboration_tool_admission_outbox WHERE child_run_id=$1`, child.ID).Scan(&stopped); err != nil || !stopped {
				t.Fatal("parent did not retain original child stop proof", stopped, err)
			}
			if _, err = a.Repo.Transition(ctx, parent.ID, CancelRequested, ""); err != nil {
				t.Fatal(err)
			}
			if _, err = a.Repo.Transition(ctx, parent.ID, Cancelled, ""); err != nil {
				t.Fatal(err)
			}
			if _, err = a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID}); err != nil {
				t.Fatal(err)
			}
			finished, err := a.Repo.Production(ctx, plan.ID)
			if err != nil || finished.State != Cancelled {
				t.Fatal("original parent cancellation did not close", finished.State, err)
			}
		})
	}
}
