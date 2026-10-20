package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
)

type ExperimentStop struct {
	ID               string `json:"commandId"`
	ProjectID        string `json:"projectId"`
	ExperimentID     string `json:"experimentId"`
	ExpectedRevision int64  `json:"expectedRevision"`
}

// Only samples which have no admitted Attempt are cancelled. In-flight and
// unknown external requests keep their original reconciliation and reservations.
func (r *Repository) StopExperiment(ctx context.Context, scope Scope, in ExperimentStop) (ExperimentReceipt, error) {
	var out ExperimentReceipt
	if !promptIdentityValid(in.ID) || !promptIdentityValid(in.ExperimentID) {
		return out, &RuntimeError{"EXPERIMENT_ID_INVALID", "停止需保留原命令和实验身份"}
	}
	hash := imageHash(marshal(in))
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if old, found, e := experimentCommandLock(ctx, tx, scope, in.ID, hash); e != nil || found {
		return old, e
	}
	if e = promptWriteAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT s.run_id FROM runtime_prompt_experiment_samples s JOIN runtime_prompt_experiments e ON e.id=s.experiment_id WHERE e.id=$1 AND e.workspace_id=$2 AND e.project_id=$3 ORDER BY s.run_id`, in.ExperimentID, scope.WorkspaceID, scope.ProjectID)
	if e != nil {
		return out, e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return out, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if len(ids) == 0 {
		return out, pgx.ErrNoRows
	}
	runs := []Run{}
	// Attempt admission locks Run before experiment. Use the same order here.
	for _, id := range ids {
		run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, id))
		if e != nil {
			return out, e
		}
		runs = append(runs, run)
	}
	exp, e := scanExperiment(tx.QueryRow(ctx, `SELECT payload,revision,stopped,created_at FROM runtime_prompt_experiments WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR UPDATE`, in.ExperimentID, scope.WorkspaceID, scope.ProjectID))
	if e != nil {
		return out, e
	}
	if exp.Revision != in.ExpectedRevision {
		return out, &RuntimeError{"EXPERIMENT_REVISION_CONFLICT", "实验状态已变化，请核对后再次明确停止"}
	}
	_, e = tx.Exec(ctx, `UPDATE runtime_prompt_experiments SET stopped=true,revision=revision+1 WHERE id=$1`, exp.ID)
	if e != nil {
		return out, e
	}
	cancelled := 0
	for _, run := range runs {
		if run.State.Terminal() {
			continue
		}
		var admitted bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1)`, run.ID).Scan(&admitted)
		if e != nil {
			return out, e
		}
		if admitted {
			continue
		}
		input := Input{MessageID: experimentID(in.ID, run.ID), RunID: run.ID, Kind: "cancel", ExpectedPlanRevision: run.PlanRevision}
		_, e = tx.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision) VALUES($1,$2,'cancel','',$3)`, input.MessageID, run.ID, run.PlanRevision)
		if e != nil {
			return out, e
		}
		_, e = tx.Exec(ctx, `UPDATE runtime_runs SET control='cancel',revision=revision+1,updated_at=now() WHERE id=$1`, run.ID)
		if e != nil {
			return out, e
		}
		if e = appendEvent(ctx, tx, run.ID, "input.received", input); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal',$2)`, run.ID, input.MessageID); e != nil {
			return out, e
		}
		cancelled++
	}
	out = ExperimentReceipt{ID: in.ID, ExperimentID: exp.ID, ActorID: scope.ActorID, Kind: "experiment.stop_pending", PayloadHash: hash, Revision: exp.Revision + 1, Status: "accepted"}
	if e = saveExperimentReceipt(ctx, tx, scope, out); e != nil {
		return out, e
	}
	if e = experimentAudit(ctx, tx, exp.ID, scope.ActorID, out.Kind, map[string]any{"commandId": in.ID, "pendingSampleCount": cancelled}); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
