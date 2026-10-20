package harness

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// ProjectRunDisplay is a read projection only. In particular it must never feed
// generation, save a Run, rewrite a goal, or resolve the current method head.
func (r *Repository) ProjectRunDisplay(ctx context.Context, scope Scope, runs []Run) ([]Run, error) {
	out := append([]Run{}, runs...)
	hasTask := false
	for i := range out {
		out[i].DisplayTitle, out[i].DisplayGoal = "", ""
		hasTask = hasTask || out[i].ProductionTaskID != ""
	}
	if !hasTask {
		return out, nil
	}
	bad := func() error {
		return invocationError("RUN_DISPLAY_SOURCE_CONFLICT", "原任务的固定显示来源不能核验，请重新读取运行记录")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = authorSkillReadAuthority(ctx, tx, scope); e != nil {
		return nil, e
	}
	for i := range out {
		run := &out[i]
		if run.ProductionTaskID == "" {
			continue
		}
		if run.Scope.WorkspaceID != scope.WorkspaceID || run.Scope.ProjectID != scope.ProjectID || run.ProductionGeneration < 1 {
			return nil, bad()
		}
		var planID, localID string
		var original Scope
		var raw []byte
		e = tx.QueryRow(ctx, `SELECT p.id,p.workspace_id,p.project_id,p.branch_id,p.actor_id,t.local_id,g.spec FROM production_task_runs g JOIN production_tasks t ON t.id=g.task_id JOIN production_plans p ON p.id=t.plan_id WHERE g.run_id=$1 AND g.task_id=$2 AND g.generation=$3`, run.ID, run.ProductionTaskID, run.ProductionGeneration).Scan(&planID, &original.WorkspaceID, &original.ProjectID, &original.BranchID, &original.ActorID, &localID, &raw)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, bad()
		}
		if e != nil {
			return nil, e
		}
		if invocationIdentity(original) != invocationIdentity(run.Scope) {
			return nil, bad()
		}
		var task ProductionTaskSpec
		if json.Unmarshal(raw, &task) != nil || task.LocalID != localID || len(run.Scope.ObjectIDs) != 1 || task.TargetObjectID != run.Scope.ObjectIDs[0] {
			return nil, bad()
		}
		a, err := scanInvocationAdmission(tx.QueryRow(ctx, `SELECT `+invocationAdmissionColumns+` FROM skill_invocation_admissions WHERE invocation_id=$1`, planID))
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		} // Ordinary Production retains its actual goal.
		if err != nil {
			return nil, err
		}
		if a.State != "accepted" || a.Scope != invocationIdentity(original) || a.Preview == nil || a.Request == nil {
			return nil, bad()
		}
		lock := a.Preview.DependencyLock
		skill := lock.Skill
		if skill.Execution == nil || skill.DomainExecution != nil || lock.SkillRef != a.Request.Request.SkillRef || methodRef(skill) != lock.SkillRef || methodSkillHash(skill) != lock.SkillHash || a.Preview.Compilation.SkillHash != lock.SkillHash {
			return nil, bad()
		}
		var frozenTask *ProductionTaskSpec
		for j := range a.Preview.Compilation.Spec.Tasks {
			if a.Preview.Compilation.Spec.Tasks[j].LocalID == localID {
				frozenTask = &a.Preview.Compilation.Spec.Tasks[j]
			}
		}
		if frozenTask == nil || frozenTask.TargetObjectID != task.TargetObjectID || frozenTask.RoleID != task.RoleID || frozenTask.RoleRevision != task.RoleRevision || frozenTask.Recipe != task.Recipe {
			return nil, bad()
		}
		for _, stage := range skill.Execution.Stages {
			if stage.ID == localID {
				if stage.Title == "" || stage.RoleID != task.RoleID || stage.Recipe != task.Recipe {
					return nil, bad()
				}
				run.DisplayTitle = stage.Title
				run.DisplayGoal = a.Request.Request.Goal
				break
			}
		}
		if run.DisplayTitle == "" {
			return nil, bad()
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	if e = authorSkillReadAuthority(ctx, r.Pool, scope); e != nil {
		return nil, e
	}
	return out, nil
}
