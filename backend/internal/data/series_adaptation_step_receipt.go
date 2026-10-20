package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

func normalizeSeriesStep(v domain.SeriesStepPlanV1) domain.SeriesStepPlanV1 {
	var body domain.Row
	if json.Unmarshal(v.Command.Payload, &body) == nil && body != nil {
		v.Command.Payload = marshalJSON(body)
	}
	return v
}
func seriesStepCanonical(v domain.SeriesStepPlanV1) (string, string) {
	v = normalizeSeriesStep(v)
	raw := marshalJSON(struct {
		Scope   domain.SeriesScopeV1    `json:"scope"`
		Request domain.SeriesStepPlanV1 `json:"request"`
	}{v.Scope, v})
	return string(raw), Hash(string(raw))
}

const seriesStepColumns = `operation_id::text,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at`

func scanSeriesStepReceipt(row pgx.Row) (out domain.SeriesStepReceiptV1, e error) {
	var raw []byte
	var id, parent, kind, state, canonical, hash string
	var at time.Time
	if e = row.Scan(&id, &parent, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return out, e
	}
	bad := func() (domain.SeriesStepReceiptV1, error) {
		return domain.SeriesStepReceiptV1{}, seriesStepConflict("原适配修改回执无法完整核对")
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "series-step-receipt" || out.Request == nil || out.OperationID != id || out.InvocationID != parent || out.State != state || out.CanonicalRequest != canonical || out.RequestHash != hash || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.Message == "" {
		return bad()
	}
	normalized := normalizeSeriesStep(*out.Request)
	out.Request = &normalized
	r := normalized.Request
	if validateSeriesStep(normalized) != nil || out.Scope != normalized.Scope || r.InvocationID != parent || r.OperationID != id || kind != "step:"+r.Kind {
		return bad()
	}
	c, h := seriesStepCanonical(normalized)
	if c != canonical || h != hash {
		return bad()
	}
	switch state {
	case "received":
		if out.Result != nil || out.AppliedAt != nil || out.Revision != r.ExpectedRevision || out.Code != "SERIES_STEP_RECEIVED" {
			return bad()
		}
	case "rejected":
		if out.Result != nil || out.AppliedAt != nil || out.Revision != r.ExpectedRevision || !permanentSeriesStepCode(out.Code) {
			return bad()
		}
	case "applied":
		result := out.Result
		if result == nil || out.AppliedAt == nil || out.AppliedAt.Before(*out.RecordedAt) || out.Revision != r.ExpectedRevision+1 || out.Code != "SERIES_STEP_APPLIED" || result.CommandID != normalized.Command.CommandID || result.EventID < 1 || result.BranchID != out.Scope.BranchID || result.BranchHeadRevision < 1 || result.Replayed || !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(result.Changes)), marshalJSON(normalized.Changes)) {
			return bad()
		}
	default:
		return bad()
	}
	return out, nil
}
func (s *Store) SeriesAdaptationStepReceipt(ctx context.Context, p Principal, project, branch, parent, id string) (domain.SeriesStepReceiptV1, error) {
	out := domain.SeriesStepReceiptV1{SchemaVersion: 1, Kind: "series-step-receipt", Scope: seriesStepScope(p, project, branch), InvocationID: parent, OperationID: id, State: "not_found", Code: "SERIES_STEP_NOT_FOUND", Message: "尚未读到原操作，请保留原记录核对"}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(id) {
		return out, domain.E("series_action_invalid", "原操作身份无效")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storySourceAccess(ctx, tx, p, project, branch, false); e != nil {
		return out, e
	}
	var actor string
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM series_adaptation_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, p.WorkspaceID, project, branch).Scan(&actor); e != nil {
		return out, e
	}
	if actor != p.UserID {
		return out, domain.E("not_found", "此身份不能读取原修改证明")
	}
	v, e := scanSeriesStepReceipt(tx.QueryRow(ctx, `SELECT `+seriesStepColumns+` FROM series_adaptation_actions WHERE operation_id=$1`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if v.Scope != out.Scope || v.InvocationID != parent {
		return out, domain.E("not_found", "此身份不能读取原修改证明")
	}
	return v, nil
}

// A durable received record owns the original command. GET is inspection only;
// only an explicit same-plan retry may finish a reserved local operation.
func (s *Store) ReserveSeriesAdaptationStep(ctx context.Context, p Principal, project string, plan domain.SeriesStepPlanV1) (domain.SeriesStepReceiptV1, error) {
	var out domain.SeriesStepReceiptV1
	plan = normalizeSeriesStep(plan)
	if e := validateSeriesStep(plan); e != nil {
		return out, e
	}
	r := plan.Request
	if plan.Scope != seriesStepScope(p, project, r.BranchID) {
		return out, domain.E("not_found", "原修改不属于当前身份")
	}
	canonical, hash := seriesStepCanonical(plan)
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockSeriesStep(ctx, tx, r.InvocationID); e != nil {
		return out, e
	}
	row, e := storyStepProject(ctx, tx, p, project, r.BranchID)
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "series-action:"+r.OperationID); e != nil {
		return out, e
	}
	old, e := scanSeriesStepReceipt(tx.QueryRow(ctx, `SELECT `+seriesStepColumns+` FROM series_adaptation_actions WHERE operation_id=$1`, r.OperationID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, domain.E("idempotency_conflict", "原修改身份不能换用另一份内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if e = CheckProjectProductionAllowedTx(ctx, tx, p.WorkspaceID, project); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, canonicalCommandLockID(plan.Command.CommandID)); e != nil {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1 UNION ALL SELECT 1 FROM text_revision_admissions WHERE id=$1 UNION ALL SELECT 1 FROM series_adaptation_steps WHERE command_id=$1 UNION ALL SELECT 1 FROM story_method_operations WHERE command_id=$1 UNION ALL SELECT 1 FROM character_method_actions WHERE command_id=$1 UNION ALL SELECT 1 FROM narration_method_steps WHERE command_id=$1 UNION ALL SELECT 1 FROM product_visual_method_commands WHERE command_id=$1)`, plan.Command.CommandID).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, seriesStepConflict("原命令身份已被占用")
	}
	compiled, e := compileSeriesStep(ctx, tx, p, row, r)
	if e != nil {
		return out, e
	}
	if !sameTextRevisionJSON(marshalJSON(compiled), marshalJSON(plan)) {
		return out, seriesStepConflict("核对后的完整修改或来源已变化")
	}
	tag, e := tx.Exec(ctx, `UPDATE series_adaptation_invocations SET spent=jsonb_set(spent,'{commands}',to_jsonb(COALESCE((spent->>'commands')::integer,0)+1)) WHERE invocation_id=$1 AND COALESCE((spent->>'commands')::integer,0)<(plan->'input'->'budget'->>'maxCommands')::integer`, r.InvocationID)
	if e != nil {
		return out, e
	}
	if tag.RowsAffected() != 1 {
		return out, domain.E("series_budget_exceeded", "本次本地修改额度已用完，原记录仍可核对")
	}
	if r.Kind == "speech" && r.Speech.Kind == "transcribe" {
		source, err := seriesTranscriptionSource(plan)
		if err != nil {
			return out, err
		}
		tag, err := tx.Exec(ctx, `UPDATE series_adaptation_invocations SET spent=jsonb_set(jsonb_set(spent,'{asrRequests}',to_jsonb(COALESCE((spent->>'asrRequests')::integer,0)+1)),'{asrMilliseconds}',to_jsonb(COALESCE((spent->>'asrMilliseconds')::bigint,0)+$2::bigint)) WHERE invocation_id=$1 AND COALESCE((spent->>'asrRequests')::integer,0)<(plan->'input'->'budget'->>'maxASRRequests')::integer AND COALESCE((spent->>'asrMilliseconds')::bigint,0)+$2::bigint<=(plan->'input'->'budget'->>'maxASRMilliseconds')::bigint`, r.InvocationID, source.EndTick-source.StartTick)
		if err != nil {
			return out, err
		}
		if tag.RowsAffected() != 1 {
			return out, domain.E("series_budget_exceeded", "本次转录次数或固定区间额度不足，未另发请求")
		}
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = domain.SeriesStepReceiptV1{SchemaVersion: 1, Kind: "series-step-receipt", Scope: plan.Scope, InvocationID: r.InvocationID, OperationID: r.OperationID, State: "received", Request: &plan, CanonicalRequest: canonical, RequestHash: hash, Revision: r.ExpectedRevision, Code: "SERIES_STEP_RECEIVED", Message: "原适配操作已保留，尚待写入", RecordedAt: &at}
	if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_actions(operation_id,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,'received',$4,$5,$6,$7)`, r.OperationID, r.InvocationID, "step:"+r.Kind, canonical, hash, marshalJSON(out), at); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_steps(operation_id,invocation_id,command_id) VALUES($1,$2,$3)`, r.OperationID, r.InvocationID, plan.Command.CommandID); e != nil {
		return out, e
	}
	out, e = scanSeriesStepReceipt(tx.QueryRow(ctx, `SELECT `+seriesStepColumns+` FROM series_adaptation_actions WHERE operation_id=$1`, r.OperationID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (s *Store) ExecuteSeriesAdaptationStep(ctx context.Context, p Principal, project string, in domain.SeriesExecuteStepV1) (domain.SeriesStepReceiptV1, error) {
	in.Plan = normalizeSeriesStep(in.Plan)
	receipt, e := s.ReserveSeriesAdaptationStep(ctx, p, project, in.Plan)
	if e != nil || receipt.State != "received" {
		return receipt, e
	}
	c := in.Plan.Command
	c.EditLeases = in.EditLeases
	if _, e = s.execute(ctx, p, c, &seriesCommandBridge{plan: in.Plan}); e != nil {
		var de *domain.Error
		if errors.As(e, &de) && !de.Retryable && permanentSeriesStepCode(de.Code) {
			return s.rejectSeriesAdaptationStep(ctx, p, project, in.Plan, de)
		}
		return receipt, e
	}
	r := in.Plan.Request
	return s.SeriesAdaptationStepReceipt(ctx, p, project, r.BranchID, r.InvocationID, r.OperationID)
}
func permanentSeriesStepCode(code string) bool {
	switch code {
	case "series_action_conflict", "series_source_changed", "revision_conflict", "source_changed", "no_change", "already_exists", "constraint_violation", "speech_segment_locked", "speech_source_conflict", "outcome_unknown":
		return true
	}
	return false
}
func (s *Store) rejectSeriesAdaptationStep(ctx context.Context, p Principal, project string, plan domain.SeriesStepPlanV1, cause *domain.Error) (domain.SeriesStepReceiptV1, error) {
	var out domain.SeriesStepReceiptV1
	r := plan.Request
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockSeriesStep(ctx, tx, r.InvocationID); e != nil {
		return out, e
	}
	if _, e = storyStepProject(ctx, tx, p, project, r.BranchID); e != nil {
		return out, e
	}
	out, e = scanSeriesStepReceipt(tx.QueryRow(ctx, `SELECT `+seriesStepColumns+` FROM series_adaptation_actions WHERE operation_id=$1`, r.OperationID))
	if e != nil {
		return out, e
	}
	canonical, hash := seriesStepCanonical(plan)
	if out.CanonicalRequest != canonical || out.RequestHash != hash {
		return out, seriesStepConflict("原修改证明不一致")
	}
	if out.State != "received" {
		return out, nil
	}
	var applied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, plan.Command.CommandID).Scan(&applied); e != nil {
		return out, e
	}
	if applied {
		return out, seriesStepConflict("原修改已有实际写入，不能改为拒绝")
	}
	out.State = "rejected"
	out.Code = cause.Code
	out.Message = cause.Message
	if _, e = tx.Exec(ctx, `UPDATE series_adaptation_actions SET state='rejected',receipt=$2 WHERE operation_id=$1 AND state='received'`, r.OperationID, marshalJSON(out)); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
