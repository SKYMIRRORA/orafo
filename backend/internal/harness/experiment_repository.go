package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"time"
)

func (r *Repository) ExperimentReceipt(ctx context.Context, scope Scope, id string) (ExperimentReceipt, error) {
	var out ExperimentReceipt
	var raw []byte
	e := r.Pool.QueryRow(ctx, `SELECT result FROM runtime_prompt_experiment_commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, id, scope.WorkspaceID, scope.ProjectID).Scan(&raw)
	if e == nil {
		e = json.Unmarshal(raw, &out)
	}
	return out, e
}
func experimentCommandLock(ctx context.Context, tx pgx.Tx, scope Scope, id, hash string) (ExperimentReceipt, bool, error) {
	var out ExperimentReceipt
	var raw []byte
	var actor, previous string
	if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "experiment-command:"+id); e != nil {
		return out, false, e
	}
	e := tx.QueryRow(ctx, `SELECT result,payload_hash,actor_id FROM runtime_prompt_experiment_commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, id, scope.WorkspaceID, scope.ProjectID).Scan(&raw, &previous, &actor)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, false, nil
	}
	if e != nil {
		return out, false, e
	}
	if hash != previous || actor != scope.ActorID {
		return out, false, &RuntimeError{"IDEMPOTENCY_CONFLICT", "原实验命令身份不能用于另一份操作"}
	}
	e = json.Unmarshal(raw, &out)
	return out, true, e
}
func saveExperimentReceipt(ctx context.Context, tx pgx.Tx, scope Scope, out ExperimentReceipt) error {
	_, e := tx.Exec(ctx, `INSERT INTO runtime_prompt_experiment_commands(id,workspace_id,project_id,actor_id,experiment_id,kind,payload_hash,result) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, out.ID, scope.WorkspaceID, scope.ProjectID, scope.ActorID, out.ExperimentID, out.Kind, out.PayloadHash, marshal(out))
	return e
}
func experimentAudit(ctx context.Context, tx pgx.Tx, id, actor, kind string, payload any) error {
	_, e := tx.Exec(ctx, `INSERT INTO runtime_prompt_experiment_audit(experiment_id,actor_id,kind,payload) VALUES($1,$2,$3,$4)`, id, actor, kind, marshal(payload))
	return e
}

// This transaction owns the whole matrix: it either records every fixed child
// Run and its existing outbox entry, or records none. No model call happens here.
func (s *Service) AcceptExperiment(ctx context.Context, scope Scope, in ExperimentAccept) (ExperimentReceipt, error) {
	var out ExperimentReceipt
	if !promptIdentityValid(in.ID) || !promptIdentityValid(in.ExperimentID) || !promptIdentityValid(in.PlanID) {
		return out, &RuntimeError{"EXPERIMENT_ID_INVALID", "接纳需保留命令、实验与检查的原UUID"}
	}
	hash := imageHash(marshal(in))
	tx, e := s.Repo.Pool.Begin(ctx)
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
	if e = checkProjectProduction(ctx, tx, scope); e != nil {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT payload FROM runtime_prompt_experiment_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR UPDATE`, in.PlanID, scope.WorkspaceID, scope.ProjectID).Scan(&raw)
	if e != nil {
		return out, e
	}
	var plan ExperimentPlan
	if e = json.Unmarshal(raw, &plan); e != nil {
		return out, e
	}
	scope.BranchID = plan.Scope.BranchID
	scope.ObjectIDs = []string{}
	scope.AllowedTools = []string{}
	scope.AllowGeneration = true
	if !plan.Ready || plan.Scope.ActorID != scope.ActorID || plan.InputHash != in.ExpectedInputHash {
		return out, &RuntimeError{"EXPERIMENT_PLAN_CONFLICT", "当前输入或作者与已核对方案不符，请重新检查"}
	}
	if !in.UnknownCostAcknowledged || in.RequestLimit != plan.RequestLimit || in.OutputTokenLimit != plan.OutputTokenLimit {
		return out, &RuntimeError{"EXPERIMENT_AUTHORIZATION_REQUIRED", "明确确认本轮次数、输出预算和金额暂不可估"}
	}
	var alreadyAccepted bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_prompt_experiments WHERE plan_id=$1 OR id=$2)`, plan.ID, in.ExperimentID).Scan(&alreadyAccepted); e != nil {
		return out, e
	}
	if alreadyAccepted {
		return out, &RuntimeError{"EXPERIMENT_ACCEPT_CONFLICT", "本方案已接纳，读取原实验回执；不能换身份重复制作"}
	}
	if s.Temporal == nil {
		return out, &RuntimeError{"TEMPORAL_UNAVAILABLE", "持久制作服务暂不可用，未接纳实验"}
	}
	exp := PromptExperiment{ID: in.ExperimentID, PlanID: plan.ID, Scope: scope, Revision: 1, Question: plan.Request.Question, Rubric: plan.Request.Rubric, DefinitionID: plan.Request.DefinitionID, BaselineRevision: plan.Request.BaselineRevision, CandidateRevision: plan.Request.CandidateRevision, RequestLimit: plan.RequestLimit, OutputTokenLimit: plan.OutputTokenLimit, CostStatus: "unreported", CreatedAt: time.Now().UTC(), Samples: []ExperimentSample{}}
	runs := []Run{}
	for _, c := range plan.Cases {
		for sideIndex, p := range []PromptPreview{c.Baseline, c.Candidate} {
			if !p.Ready || p.PayloadDeleted || imageHash(marshal(experimentCommonInput(p))) != c.CommonInputHash {
				return out, &RuntimeError{"EXPERIMENT_INPUT_CONFLICT", "共同输入与冻结预览不一致"}
			}
			if e = s.checkPromptCapability(p); e != nil {
				return out, e
			}
			for repetition := 1; repetition <= plan.Request.Repetitions; repetition++ {
				side := []string{"baseline", "candidate"}[sideIndex]
				sampleID := experimentID(exp.ID, fmt.Sprintf("sample:%s:%s:%d", c.Input.ID, side, repetition))
				runID := experimentID(sampleID, "run")
				selection := PromptSelection{DefinitionID: plan.Request.DefinitionID, Policy: "fixed", Revision: p.Prompt.Version}
				run := Run{ID: runID, SessionID: experimentID(sampleID, "session"), Scope: scope, Goal: p.Goal, Modality: "text", Mode: "delegate", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: plan.Request.MaxOutputTokens, MaxDurationSeconds: plan.Request.MaxDurationSeconds}, Prompt: p.Prompt, Brief: p.Brief, Experiment: &ExperimentSampleRef{ExperimentID: exp.ID, SampleID: sampleID}, FrozenPrompt: &FrozenPrompt{Selection: selection, PreviewID: p.ID, ResolvedRevision: p.Prompt.Version, DefinitionHash: promptDefinitionHash(p.Prompt), CapabilityDigest: p.CapabilityDigest, Render: p.Render, Sources: p.Sources, Parameters: p.Prompt.Parameters}}
				run.FrozenPrompt.Render.BasePreviewID = p.ID
				if e = s.Repo.lockFrozenPrompt(ctx, tx, run, true); e != nil {
					return out, e
				}
				runs = append(runs, run)
				exp.Samples = append(exp.Samples, ExperimentSample{ID: sampleID, CaseID: c.Input.ID, Side: side, Repetition: repetition, RunID: runID, PreviewID: p.ID, State: Queued})
			}
		}
	}
	if len(runs) != plan.RequestLimit {
		return out, &RuntimeError{"EXPERIMENT_MATRIX_CONFLICT", "样本矩阵与已授权次数不一致"}
	}
	_, e = tx.Exec(ctx, `INSERT INTO runtime_prompt_experiments(id,plan_id,workspace_id,project_id,branch_id,actor_id,request_limit,output_token_limit,payload) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, exp.ID, exp.PlanID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, exp.RequestLimit, exp.OutputTokenLimit, marshal(exp))
	if e != nil {
		return out, e
	}
	for index, run := range runs {
		if e = rejectTextRunIDReuse(ctx, tx, run.ID); e != nil {
			return out, e
		}
		_, e = tx.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,'queued',$6)`, run.ID, scope.WorkspaceID, scope.ProjectID, scope.ActorID, run.SessionID, marshal(run))
		if e != nil {
			return out, e
		}
		sample := exp.Samples[index]
		_, e = tx.Exec(ctx, `INSERT INTO runtime_prompt_experiment_samples(id,experiment_id,case_id,side,repetition,run_id,preview_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, sample.ID, exp.ID, sample.CaseID, sample.Side, sample.Repetition, sample.RunID, sample.PreviewID)
		if e != nil {
			return out, e
		}
		if e = appendEvent(ctx, tx, run.ID, "run.accepted", map[string]any{"scope": scope, "budget": run.Budget, "experimentId": exp.ID, "sampleId": sample.ID, "outputPlacement": "experiment"}); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind) VALUES($1,'start')`, run.ID); e != nil {
			return out, e
		}
	}
	out = ExperimentReceipt{ID: in.ID, ExperimentID: exp.ID, ActorID: scope.ActorID, Kind: "experiment.accept", PayloadHash: hash, Revision: 1, Status: "accepted"}
	if e = saveExperimentReceipt(ctx, tx, scope, out); e != nil {
		return out, e
	}
	if e = experimentAudit(ctx, tx, exp.ID, scope.ActorID, out.Kind, map[string]any{"commandId": in.ID, "planId": in.PlanID, "requestLimit": in.RequestLimit, "outputTokenLimit": in.OutputTokenLimit, "unknownCostAcknowledged": true}); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

// experimentCostStatusFromCounts mirrors the settlement projection used for
// professional traces: held operations stay pending, settled operations are
// reported, released ones are released, and the absence of any billing row
// stays unreported (never invent a zero cost).
func experimentCostStatusFromCounts(held, settled, released int) string {
	if held > 0 {
		return "pending"
	}
	if settled > 0 {
		return "reported"
	}
	if released > 0 {
		return "released"
	}
	return "unreported"
}

// experimentCostStatus reads the billing holds joined through original attempt
// operations for this experiment's sample runs. The stored payload keeps its
// original status; this is a fresh read-only projection.
func (r *Repository) experimentCostStatus(ctx context.Context, experimentID, workspace string) (string, error) {
	var held, settled, released int
	e := r.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE h.status='held'), count(*) FILTER (WHERE h.status='settled'), count(*) FILTER (WHERE h.status='released') FROM billing_holds h JOIN runtime_attempts a ON a.operation_id=h.operation_id JOIN runtime_prompt_experiment_samples s ON s.run_id=a.run_id WHERE s.experiment_id=$1 AND h.workspace_id::text=$2`, experimentID, workspace).Scan(&held, &settled, &released)
	if e != nil {
		return "", e
	}
	return experimentCostStatusFromCounts(held, settled, released), nil
}

func scanExperiment(row rowScanner) (PromptExperiment, error) {
	var out PromptExperiment
	var raw []byte
	var revision int64
	var stopped bool
	var created time.Time
	e := row.Scan(&raw, &revision, &stopped, &created)
	if e == nil {
		e = json.Unmarshal(raw, &out)
		out.Revision = revision
		out.Stopped = stopped
		out.CreatedAt = created
	}
	return out, e
}
func (r *Repository) Experiment(ctx context.Context, scope Scope, id string) (PromptExperiment, error) {
	out, e := scanExperiment(r.Pool.QueryRow(ctx, `SELECT payload,revision,stopped,created_at FROM runtime_prompt_experiments WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, id, scope.WorkspaceID, scope.ProjectID))
	if e != nil {
		return out, e
	}
	rows, e := r.Pool.Query(ctx, `SELECT s.id,s.case_id,s.side,s.repetition,s.run_id,s.preview_id,r.state FROM runtime_prompt_experiment_samples s JOIN runtime_runs r ON r.id=s.run_id WHERE s.experiment_id=$1 ORDER BY s.case_id,s.repetition,s.side`, id)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	out.Samples = []ExperimentSample{}
	for rows.Next() {
		var sample ExperimentSample
		if e = rows.Scan(&sample.ID, &sample.CaseID, &sample.Side, &sample.Repetition, &sample.RunID, &sample.PreviewID, &sample.State); e != nil {
			return out, e
		}
		out.Samples = append(out.Samples, sample)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	if out.CostStatus, e = r.experimentCostStatus(ctx, id, scope.WorkspaceID); e != nil {
		return out, e
	}
	return out, nil
}
func (r *Repository) Experiments(ctx context.Context, scope Scope) ([]PromptExperiment, error) {
	rows, e := r.Pool.Query(ctx, `SELECT payload,revision,stopped,created_at FROM runtime_prompt_experiments WHERE workspace_id=$1 AND project_id=$2 ORDER BY created_at DESC,id LIMIT 100`, scope.WorkspaceID, scope.ProjectID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []PromptExperiment{}
	for rows.Next() {
		p, e := scanExperiment(rows)
		if e != nil {
			return nil, e
		}
		p.Samples = nil
		out = append(out, p)
	}
	if e = rows.Err(); e != nil {
		return nil, e
	}
	statuses, e := r.experimentCostStatuses(ctx, scope.WorkspaceID, scope.ProjectID)
	if e != nil {
		return nil, e
	}
	for i := range out {
		if status, ok := statuses[out[i].ID]; ok {
			out[i].CostStatus = status
		}
	}
	return out, nil
}

// experimentCostStatuses returns one projection row per experiment of this
// workspace/project that has at least one billing row. Experiments without any
// billing activity keep their stored "unreported" status.
func (r *Repository) experimentCostStatuses(ctx context.Context, workspace, project string) (map[string]string, error) {
	rows, e := r.Pool.Query(ctx, `SELECT s.experiment_id, count(*) FILTER (WHERE h.status='held'), count(*) FILTER (WHERE h.status='settled'), count(*) FILTER (WHERE h.status='released') FROM billing_holds h JOIN runtime_attempts a ON a.operation_id=h.operation_id JOIN runtime_prompt_experiment_samples s ON s.run_id=a.run_id WHERE h.workspace_id::text=$1 AND EXISTS(SELECT 1 FROM runtime_prompt_experiments x WHERE x.id=s.experiment_id AND x.workspace_id=$1 AND x.project_id=$2) GROUP BY s.experiment_id`, workspace, project)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id string
		var held, settled, released int
		if e = rows.Scan(&id, &held, &settled, &released); e != nil {
			return nil, e
		}
		out[id] = experimentCostStatusFromCounts(held, settled, released)
	}
	return out, rows.Err()
}
