package harness

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/domain"
)

const dramaGuardConfiguration = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

// This fixture uses actual prepare/admission and Production rows, but never a
// provider. Explicitly seeded artifacts below are control-path preconditions,
// not evidence of generated content, model quality, usage or user adoption.
func dramaGuardAdmit(t *testing.T, a *Activities, scope Scope, request DramaPrepareRequest) DramaAdmissionReceipt {
	t.Helper()
	prepared, err := a.Repo.PrepareDrama(context.Background(), scope, request, dramaGuardConfiguration)
	if err != nil {
		t.Fatal(err)
	}
	return dramaE2EAdmit(t, a, scope, prepared, dramaGuardConfiguration)
}

func dramaGuardSeedDelivered(t *testing.T, a *Activities, admitted DramaAdmissionReceipt) ProductionArtifact {
	t.Helper()
	ctx := context.Background()
	task, err := a.Repo.ProductionTask(ctx, admitted.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	artifact := ProductionArtifact{ID: uuid.NewString(), Kind: "drama.role.result", Report: map[string]any{"fixtureOnly": true, "payload": map[string]any{"mode": "create"}}, Checks: []string{"synthetic_control_precondition_only"}, ContractPassed: true, SourceRevision: task.Frozen.ObjectRevision, Disposition: "delivered"}
	tx, err := a.Repo.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err = insertProductionArtifact(ctx, tx, task, artifact); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE production_tasks SET state='delivered',revision=revision+1 WHERE id=$1`, task.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `UPDATE runtime_runs SET state='succeeded' WHERE id=$1`, task.RunID); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return artifact
}

func dramaGuardScope(a *Activities, workspace, project, branch, actor, target string) Scope {
	return Scope{WorkspaceID: workspace, ProjectID: project, BranchID: branch, ActorID: actor, ObjectIDs: []string{target}}
}

func dramaGuardEnqueueControl(t *testing.T, a *Activities, planID, taskID, kind string) ProductionInput {
	t.Helper()
	ctx := context.Background()
	p, err := a.Repo.Production(ctx, planID)
	if err != nil {
		t.Fatal(err)
	}
	task, err := a.Repo.ProductionTask(ctx, taskID)
	if err != nil {
		t.Fatal(err)
	}
	in := ProductionInput{MessageID: uuid.NewString(), PlanID: planID, ActorID: p.Scope.ActorID, Kind: kind, TaskIDs: []string{taskID}, ExpectedPlanRevision: p.Revision, ExpectedTaskRevisions: map[string]int64{taskID: task.Revision}}
	tx, err := a.Repo.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = a.Repo.acceptProductionInputTx(ctx, tx, in, true); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return in
}

func dramaGuardApplyControls(t *testing.T, a *Activities, planID string) {
	t.Helper()
	ctx := context.Background()
	tx, err := a.Repo.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	p, err := lockProduction(ctx, tx, planID)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.Repo.applyProductionInputs(ctx, tx, &p); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestDramaGuardPGRejectsOwnPriorCandidateBeforeNewPreparation(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("甲将钥匙放在桌上。")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	admitted := dramaGuardAdmit(t, a, scope, dramaE2EPrepare(target, "episode.draft"))
	artifact := dramaGuardSeedDelivered(t, a, admitted)
	plan, err := a.Repo.Production(ctx, admitted.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	task, err := a.Repo.ProductionTask(ctx, admitted.TaskID)
	if err != nil {
		t.Fatal(err)
	}
	request := dramaE2EPrepare(target, "episode.revise")
	request.PlanID = plan.ID
	request.ExpectedPlanRevision = plan.Revision
	request.ReplaceTaskID = task.ID
	request.ExpectedTaskRevision = task.Revision
	request.CandidateArtifactID = artifact.ID
	request.ReworkReceiptID = uuid.NewString()
	if _, err = a.Repo.PrepareDrama(ctx, scope, request, dramaGuardConfiguration); err == nil || !strings.Contains(err.Error(), "DRAMA_PRIOR_CANDIDATE_UNSUPPORTED") {
		t.Fatal("self-dependent rework preparation accepted", err)
	}
	var preparations, generations, attempts int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_agent_prepares),(SELECT count(*) FROM production_task_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&preparations, &generations, &attempts); err != nil {
		t.Fatal(err)
	}
	if preparations != 1 || generations != 1 || attempts != 0 {
		t.Fatalf("rejected rework changed execution state prepares=%d generations=%d attempts=%d", preparations, generations, attempts)
	}
	after, err := a.Repo.ProductionTask(ctx, task.ID)
	if err != nil || !dramaJSONEqual(marshal(task), marshal(after)) {
		t.Fatal("rejected self candidate changed original task", err)
	}
}

func TestDramaGuardPGAdditionalApprovalExtendsParentHorizonWithinBound(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("乙把信封放回抽屉。")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	first := dramaGuardAdmit(t, a, scope, dramaE2EPrepare(target, "episode.draft"))
	dramaGuardSeedDelivered(t, a, first)
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE production_plans SET created_at=now()-interval '1 hour' WHERE id=$1`, first.PlanID); err != nil {
		t.Fatal(err)
	}
	plan, err := a.Repo.Production(ctx, first.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	request := dramaE2EPrepare(target, "script.audit")
	request.PlanID = plan.ID
	request.ExpectedPlanRevision = plan.Revision
	second := dramaGuardAdmit(t, a, scope, request)
	plan, err = a.Repo.Production(ctx, first.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Spec.Budget.MaxDurationSeconds <= 3600 || plan.Spec.Budget.MaxDurationSeconds > 86400 || time.Now().After(plan.CreatedAt.Add(time.Duration(plan.Spec.Budget.MaxDurationSeconds)*time.Second)) {
		t.Fatalf("new approved item inherited expired parent horizon: %+v", plan.Spec.Budget)
	}
	tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: plan.ID})
	if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != second.RunID {
		t.Fatalf("newly approved task not dispatchable: %+v %v", tick, err)
	}
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE production_plans SET created_at=now()-interval '25 hours' WHERE id=$1`, first.PlanID); err != nil {
		t.Fatal(err)
	}
	plan, err = a.Repo.Production(ctx, first.PlanID)
	if err != nil {
		t.Fatal(err)
	}
	request = dramaE2EPrepare(target, "script.audit")
	request.PlanID = plan.ID
	request.ExpectedPlanRevision = plan.Revision
	prepared, err := a.Repo.PrepareDrama(ctx, scope, request, dramaGuardConfiguration)
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ApproveTextCalls: request.Budget.MaxSteps, ApproveOutputTokensPerCall: request.Budget.MaxOutputTokens}, dramaGuardConfiguration)
	if err == nil || !strings.Contains(err.Error(), "DRAMA_PLAN_LIMIT") {
		t.Fatal("parent horizon above 86400 admitted", err)
	}
	var generations, attempts int
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_task_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&generations, &attempts); err != nil {
		t.Fatal(err)
	}
	if generations != 2 || attempts != 0 {
		t.Fatalf("horizon guard dispatched or added work %d/%d", generations, attempts)
	}
}

func TestDramaGuardPGControlsKeepDomainBriefFrozen(t *testing.T) {
	for _, action := range []string{"accept", "resume"} {
		t.Run(action, func(t *testing.T) {
			a, _, principal, project, create := productionFixture(t)
			ctx := context.Background()
			target := create("丙看见封口破损，手停了一下。")
			var loads atomic.Int32
			a.Repo.LoadBrief = func(context.Context, Scope) (domain.BriefInputSnapshot, error) {
				loads.Add(1)
				return domain.BriefInputSnapshot{BriefID: "actual-ready-project-brief", Revision: 1, Ready: true, Text: "此全局需求不属于岗位已批准输入", Revisions: map[string]int64{"brief": 1}}, nil
			}
			scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
			admitted := dramaGuardAdmit(t, a, scope, dramaE2EPrepare(target, "episode.draft"))
			dramaGuardSeedDelivered(t, a, admitted)
			run, err := a.Repo.Get(ctx, admitted.RunID)
			if err != nil {
				t.Fatal(err)
			}
			before, err := a.Repo.DramaContext(ctx, run)
			if err != nil {
				t.Fatal(err)
			}
			if action == "resume" {
				dramaGuardEnqueueControl(t, a, admitted.PlanID, admitted.TaskID, "pause")
				dramaGuardApplyControls(t, a, admitted.PlanID)
			}
			dramaGuardEnqueueControl(t, a, admitted.PlanID, admitted.TaskID, action)
			dramaGuardApplyControls(t, a, admitted.PlanID)
			task, err := a.Repo.ProductionTask(ctx, admitted.TaskID)
			if err != nil {
				t.Fatal(err)
			}
			want := "accepted"
			if action == "resume" {
				want = "delivered"
			}
			if task.State != want || task.Frozen.Brief != nil || loads.Load() != 0 {
				t.Fatalf("domain controls imported live Brief: state=%s brief=%+v loads=%d", task.State, task.Frozen.Brief, loads.Load())
			}
			after, err := a.Repo.DramaContext(ctx, run)
			if err != nil {
				t.Fatal(err)
			}
			if !dramaJSONEqual(before.Manifest, after.Manifest) {
				t.Fatal("control rewrote immutable manifest")
			}
		})
	}
}

func dramaGuardInsertScript(t *testing.T, a *Activities, scope Scope, target string) string {
	t.Helper()
	id, scene, block := uuid.NewString(), uuid.NewString(), uuid.NewString()
	doc := domain.ScriptDocument{SchemaVersion: 1, Blocks: []domain.ScriptBlock{{ID: block, Kind: "action", SceneID: scene, ContentRevision: 1, Text: "丁拿起信封，查看破损的封口。"}}, Scenes: []domain.ScriptScene{{ID: scene, Number: "1"}}, Requirements: []domain.ScriptRequirement{}, Links: []domain.ScriptLink{}, Confirmations: []domain.ScriptConfirmation{}, Proposals: []domain.ScriptProposal{}}
	if _, err := a.Repo.Pool.Exec(context.Background(), `INSERT INTO script_documents(id,workspace_id,project_id,branch_id,entity_id,document,original_document) VALUES($1,$2,$3,$4,$5,$6,$6)`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID, target, marshal(doc)); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDramaGuardPGStructuredRevisionStopsOriginalAdmissionAndApply(t *testing.T) {
	a, _, principal, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("实体外壳版本保持不变")
	scope := dramaGuardScope(a, principal.WorkspaceID, project.ID, project.BranchID, principal.UserID, target)
	scriptID := dramaGuardInsertScript(t, a, scope, target)
	admitted := dramaGuardAdmit(t, a, scope, dramaE2EPrepare(target, "episode.draft"))
	dramaGuardSeedDelivered(t, a, admitted)
	run, err := a.Repo.Get(ctx, admitted.RunID)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.Repo.CheckProductionAdmission(ctx, run); err != nil {
		t.Fatal("initial source gate", err)
	}
	input := dramaGuardEnqueueControl(t, a, admitted.PlanID, admitted.TaskID, "accept")
	if _, err = a.Repo.Pool.Exec(ctx, `UPDATE script_documents SET revision=revision+1 WHERE id=$1`, scriptID); err != nil {
		t.Fatal(err)
	}
	var entityRevision int64
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, target).Scan(&entityRevision); err != nil || entityRevision != 1 {
		t.Fatal("fixture changed entity revision", entityRevision, err)
	}
	if err = a.Repo.CheckProductionAdmission(ctx, run); err == nil || !strings.Contains(err.Error(), "DRAMA_SOURCE_CONFLICT") {
		t.Fatal("ScriptDocument-only change bypassed source gate", err)
	}
	dramaGuardApplyControls(t, a, admitted.PlanID)
	var receipt string
	var result []byte
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT receipt,result FROM production_inputs WHERE message_id=$1`, input.MessageID).Scan(&receipt, &result); err != nil {
		t.Fatal(err)
	}
	if receipt != "rejected" || !strings.Contains(string(result), "DRAMA_SOURCE_CONFLICT") {
		t.Fatalf("queued accept ignored later structured source change: %s %s", receipt, result)
	}
	task, err := a.Repo.ProductionTask(ctx, admitted.TaskID)
	if err != nil || task.State == "accepted" {
		t.Fatal("stale artifact accepted", task.State, err)
	}
	var disposition string
	if err = a.Repo.Pool.QueryRow(ctx, `SELECT disposition FROM production_artifacts WHERE task_id=$1`, task.ID).Scan(&disposition); err != nil || disposition != "delivered" {
		t.Fatal("rejected control changed original artifact", disposition, err)
	}
}
