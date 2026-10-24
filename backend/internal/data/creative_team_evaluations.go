package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

const creativeTeamEvaluationKind = "evaluation.create"

// Used by the shared command-receipt reader. A saved annotation is not an
// enduring scope grant after the original project/branch becomes unavailable.
// This deliberately uses no row locks and is safe in a read-only transaction.
func CheckCreativeTeamEvaluationReceiptTx(ctx context.Context, q PropOriginQuerier, p Principal, raw json.RawMessage) error {
	var receipt creativeteam.EvaluationReceipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		return err
	}
	if receipt.Kind != creativeTeamEvaluationKind {
		return nil
	}
	v := receipt.Evaluation
	if !domain.ValidID(v.ProjectID) || !domain.ValidID(v.BranchID) || !domain.ValidID(v.TaskID) || v.Generation < 1 {
		return domain.E("not_found", "原评价范围暂不可核验；保留原命令ID")
	}
	var allowed bool
	err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_task_runs g JOIN production_tasks t ON t.id=g.task_id JOIN production_plans p ON p.id=t.plan_id JOIN projects pr ON pr.id::text=p.project_id AND pr.workspace_id::text=p.workspace_id JOIN branches b ON b.id::text=p.branch_id AND b.project_id=pr.id WHERE g.task_id=$1 AND g.generation=$2 AND g.run_id=$3 AND p.id=$4 AND p.workspace_id=$5 AND p.actor_id=$6 AND p.project_id=$7 AND p.branch_id=$8 AND pr.status<>'archived')`, v.TaskID, v.Generation, v.RunID, v.PlanID, p.WorkspaceID, p.UserID, v.ProjectID, v.BranchID).Scan(&allowed)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !allowed {
		return domain.E("not_found", "原作者的评价范围不存在、已归档或不可访问")
	}
	return err
}

func creativeTeamEvaluationValidate(in creativeteam.EvaluationRequest) error {
	if err := in.Validate(); err != nil {
		return domain.E("invalid_argument", err.Error())
	}
	for _, id := range []string{in.CommandID, in.ProjectID, in.BranchID, in.TaskID} {
		if !domain.ValidID(id) {
			return domain.E("invalid_argument", "评价身份必须为明确的原UUID")
		}
	}
	if in.ArtifactID != "" && !domain.ValidID(in.ArtifactID) {
		return domain.E("invalid_argument", "产物身份无效")
	}
	return nil
}

func creativeTeamEvaluationBind(in creativeteam.EvaluationRequest, trace creativeteam.TraceSummary) error {
	if trace.TaskID != in.TaskID || trace.Generation != in.Generation || trace.DefinitionRef == nil || !reflect.DeepEqual(*trace.DefinitionRef, in.DefinitionRef) {
		return domain.E("invalid_argument", "评价版本与原任务实际使用的固定定义不一致；旧未绑定任务不能归到新版本")
	}
	return nil
}

// This command writes only the human judgment and its original command receipt.
// It never mutates Production, findings, scripts, versions, billing or Runtime.
func (s *Store) RecordCreativeTeamEvaluation(ctx context.Context, p Principal, in creativeteam.EvaluationRequest) (creativeteam.EvaluationReceipt, error) {
	var out creativeteam.EvaluationReceipt
	if err := creativeTeamEvaluationValidate(in); err != nil {
		return out, err
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	q := creativeteam.TraceQuery{ProjectID: in.ProjectID, BranchID: in.BranchID}
	if err = creativeTeamInsightAuthorizeTx(ctx, tx, p, q); err != nil {
		return out, err
	}
	old, found, err := LoadCreativeTeamCommandTx(ctx, tx, p, in.CommandID, creativeTeamEvaluationKind, in)
	if err != nil {
		return out, err
	}
	if found {
		if err = json.Unmarshal(old, &out); err != nil {
			return out, err
		}
		return out, tx.Commit(ctx)
	}
	trace, err := creativeTeamTraceTx(ctx, tx, p, q, in.TaskID, in.Generation)
	if err != nil {
		return out, err
	}
	if err = creativeTeamEvaluationBind(in, trace); err != nil {
		return out, err
	}
	if in.ArtifactID != "" {
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM production_artifacts WHERE id=$1 AND task_id=$2 AND generation=$3 AND run_id=$4)`, in.ArtifactID, in.TaskID, in.Generation, trace.RunID).Scan(&exists); err != nil {
			return out, err
		}
		if !exists {
			return out, domain.E("invalid_argument", "所选产物不属于原任务代次")
		}
	}
	// Source/input digests come exclusively from the original immutable binding.
	out = creativeteam.EvaluationReceipt{CommandID: in.CommandID, Kind: creativeTeamEvaluationKind, Status: "recorded", Evaluation: creativeteam.Evaluation{EvaluationRequest: in, RunID: trace.RunID, PlanID: trace.PlanID, SourceDigest: trace.SourceDigest, InputDigest: trace.InputDigest, CreatedAt: time.Now().UTC()}}
	ref, _ := json.Marshal(in.DefinitionRef)
	original, _ := json.Marshal(map[string]any{"planId": trace.PlanID, "taskId": trace.TaskID, "generation": trace.Generation, "runId": trace.RunID, "definitionRef": trace.DefinitionRef, "recipeRef": trace.RecipeRef, "memberId": trace.MemberID})
	_, err = tx.Exec(ctx, `INSERT INTO creative_team_evaluations(id,workspace_id,user_id,project_id,branch_id,task_id,generation,definition_ref,artifact_id,run_id,source_digest,input_digest,score,verdict,comment,original_refs,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,'')::uuid,$10,$11,$12,$13,$14,$15,$16,$17)`, in.CommandID, p.WorkspaceID, p.UserID, in.ProjectID, in.BranchID, in.TaskID, in.Generation, ref, in.ArtifactID, trace.RunID, trace.SourceDigest, trace.InputDigest, *in.Score, in.Verdict, in.Comment, original, out.Evaluation.CreatedAt)
	if err != nil {
		return creativeteam.EvaluationReceipt{}, err
	}
	if err = SaveCreativeTeamCommandTx(ctx, tx, p, in.CommandID, creativeTeamEvaluationKind, in, out); err != nil {
		return creativeteam.EvaluationReceipt{}, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) CreativeTeamEvaluations(ctx context.Context, p Principal, q creativeteam.TraceQuery) (creativeteam.EvaluationList, error) {
	out := creativeteam.EvaluationList{Evaluations: []creativeteam.Evaluation{}, ObservedAt: time.Now().UTC()}
	limit, err := creativeTeamInsightLimit(q.Limit)
	if err != nil {
		return out, err
	}
	scope := creativeTeamInsightScopeHash(p, q, "evaluations")
	c, err := creativeTeamInsightDecodeCursor(q.Cursor, scope)
	if err != nil {
		return out, err
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = creativeTeamInsightAuthorizeTx(ctx, tx, p, q); err != nil {
		return out, err
	}
	args := []any{p.WorkspaceID, p.UserID, q.ProjectID, q.BranchID}
	where := ""
	if q.Cursor != "" {
		where = ` AND (e.created_at,e.id)<($5,$6::uuid)`
		args = append(args, c.At, c.ID)
	}
	args = append(args, limit+1)
	// Join the original author/run/generation again; stored scope is not a grant.
	query := `SELECT e.id::text,e.task_id::text,e.generation,e.definition_ref,COALESCE(e.artifact_id::text,''),e.score,e.verdict,e.comment,e.run_id::text,t.plan_id,e.source_digest,e.input_digest,e.created_at FROM creative_team_evaluations e JOIN production_task_runs g ON g.task_id=e.task_id::text AND g.generation=e.generation AND g.run_id=e.run_id::text JOIN production_tasks t ON t.id=g.task_id JOIN production_plans p ON p.id=t.plan_id WHERE e.workspace_id=$1 AND e.user_id=$2 AND e.project_id=$3 AND e.branch_id=$4 AND p.workspace_id=e.workspace_id::text AND p.actor_id=e.user_id::text AND p.project_id=e.project_id::text AND p.branch_id=e.branch_id::text` + where + ` ORDER BY e.created_at DESC,e.id DESC LIMIT $` + strconv.Itoa(len(args))
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var v creativeteam.Evaluation
		var ref []byte
		var score int
		v.ProjectID = q.ProjectID
		v.BranchID = q.BranchID
		if err = rows.Scan(&v.CommandID, &v.TaskID, &v.Generation, &ref, &v.ArtifactID, &score, &v.Verdict, &v.Comment, &v.RunID, &v.PlanID, &v.SourceDigest, &v.InputDigest, &v.CreatedAt); err != nil {
			rows.Close()
			return out, err
		}
		v.Score = &score
		if err = json.Unmarshal(ref, &v.DefinitionRef); err != nil {
			rows.Close()
			return out, err
		}
		out.Evaluations = append(out.Evaluations, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	more := len(out.Evaluations) > limit
	if more {
		out.Evaluations = out.Evaluations[:limit]
	}
	next := ""
	if more {
		last := out.Evaluations[len(out.Evaluations)-1]
		next = creativeTeamInsightEncodeCursor(creativeTeamInsightCursor{Scope: scope, At: last.CreatedAt, ID: last.CommandID})
	}
	out.Coverage = creativeTeamInsightCoverage(len(out.Evaluations), limit, more, next)
	return out, tx.Commit(ctx)
}
