package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
	"reflect"
	"strings"
)

func validateCreativeMatters(t ProductionTaskSpec) error {
	seen := map[string]bool{}
	if len(t.CreativeMatters) > 2 {
		return creativeError("DECISION_INVALID", "最多两个已支持的创作决定事项")
	}
	for _, m := range t.CreativeMatters {
		if !creativeMatter(m) || seen[m] || (t.Recipe != "provider.text" && t.Recipe != "provider.image") {
			return creativeError("DECISION_INVALID", "只允许文字或图像生产声明已支持的决定事项")
		}
		seen[m] = true
	}
	return nil
}
func creativeTaskPins(ctx context.Context, q branchQuery, p ProductionPlan, t ProductionTask) ([]CreativePinV1, error) {
	pins := []CreativePinV1{}
	for _, matter := range t.Spec.CreativeMatters {
		var raw []byte
		e := q.QueryRow(ctx, `SELECT data FROM creative_decision_requests WHERE task_id=$1 AND generation=$2 AND matter=$3`, t.ID, t.Generation, matter).Scan(&raw)
		if errors.Is(e, pgx.ErrNoRows) {
			return nil, creativeError("DECISION_REQUIRED", "该任务仍有待建立或回答的方向问题")
		}
		if e != nil {
			return nil, e
		}
		var v CreativeRecordV1
		if e = json.Unmarshal(raw, &v); e != nil {
			return nil, e
		}
		v, e = creativeEffective(ctx, q, v, p, t)
		if e != nil {
			return nil, e
		}
		if v.InvalidationCode != "" {
			return nil, creativeError(v.InvalidationCode, "原决定已失效，不能继续派发")
		}
		if v.EffectiveState != "resolved" {
			return nil, creativeError("DECISION_REQUIRED", "该任务仍等待明确方向决定")
		}
		pins = append(pins, creativeRecordPin(v))
	}
	return pins, nil
}
func (r *Repository) appendCreativeDecisionContext(ctx context.Context, run Run, render *PromptRender) error {
	if run.ProductionTaskID == "" {
		return nil
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	t, e := r.ProductionTask(ctx, run.ProductionTaskID)
	if e != nil {
		return e
	}
	if len(t.Spec.CreativeMatters) == 0 {
		return nil
	}
	p, e := creativePlan(ctx, tx, t.PlanID)
	if e != nil {
		return e
	}
	t, e = creativeTask(ctx, tx, t.ID, t.PlanID)
	if e != nil {
		return e
	}
	if t.RunID != run.ID || t.Generation != run.ProductionGeneration {
		return creativeError("DECISION_PLAN_SUPERSEDED", "原任务代次已变化")
	}
	if e = creativeMember(ctx, tx, run.Scope, run.Scope.ActorID); e != nil {
		return e
	}
	pins, e := creativeTaskPins(ctx, tx, p, t)
	if e != nil {
		return e
	}
	render.CreativeDecisions = pins
	for _, pin := range pins {
		render.Messages = append(render.Messages, gateway.Message{Role: "user", Content: pin.Content})
		render.Sources = append(render.Sources, SourceMap{MessageIndex: len(render.Messages) - 1, Source: "creative-decision:" + pin.RequestID, Revision: pin.Revision})
	}
	return tx.Commit(ctx)
}

// Acquire production before Run, matching correction/takeover and decision writes.
func lockCreativeAttempt(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.ProductionTaskID == "" {
		return nil
	}
	var plan string
	var spec []byte
	e := tx.QueryRow(ctx, `SELECT plan_id,spec FROM production_tasks WHERE id=$1`, run.ProductionTaskID).Scan(&plan, &spec)
	if e != nil {
		return e
	}
	var t ProductionTaskSpec
	if e = json.Unmarshal(spec, &t); e != nil {
		return e
	}
	if len(t.CreativeMatters) == 0 {
		return nil
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+plan)
	if e != nil {
		return e
	}
	// Domain commands take the project lock before modifying source rows. Hold
	// it before memory/Run locks and through the final source check + intent.
	return creativeWriteAuthority(ctx, tx, run.Scope, run.Scope.ActorID)
}
func validateCreativeAttempt(ctx context.Context, tx pgx.Tx, run Run, a Attempt) error {
	if run.ProductionTaskID == "" {
		if len(a.Render.CreativeDecisions) > 0 {
			return creativeError("DECISION_CONTEXT_INVALID", "普通任务不能伪造创作决定")
		}
		return nil
	}
	var planID string
	if e := tx.QueryRow(ctx, `SELECT plan_id FROM production_tasks WHERE id=$1`, run.ProductionTaskID).Scan(&planID); e != nil {
		return e
	}
	t, e := creativeTask(ctx, tx, run.ProductionTaskID, planID)
	if e != nil {
		return e
	}
	if len(t.Spec.CreativeMatters) == 0 {
		if len(a.Render.CreativeDecisions) > 0 {
			return creativeError("DECISION_CONTEXT_INVALID", "未声明来源的任务不能使用决定")
		}
		return nil
	}
	p, e := creativePlan(ctx, tx, t.PlanID)
	if e != nil {
		return e
	}
	if p.Scope.WorkspaceID != run.Scope.WorkspaceID || p.Scope.ProjectID != run.Scope.ProjectID || p.Scope.BranchID != run.Scope.BranchID || t.RunID != run.ID || t.Generation != run.ProductionGeneration {
		return creativeError("DECISION_PLAN_SUPERSEDED", "原决定任务代次已变化")
	}
	if e = creativeMember(ctx, tx, run.Scope, run.Scope.ActorID); e != nil {
		return e
	}
	pins, e := creativeTaskPins(ctx, tx, p, t)
	if e != nil {
		return e
	}
	if !equalCreativePins(pins, a.Render.CreativeDecisions) || !reflect.DeepEqual(a.Request.Messages, a.Render.Messages) {
		return creativeError("DECISION_CONTEXT_INVALID", "实际派发上下文与固定方向不一致")
	}
	sources := 0
	seenSources := map[string]bool{}
	for _, source := range a.Render.Sources {
		if !strings.HasPrefix(source.Source, "creative-decision:") {
			continue
		}
		sources++
		if seenSources[source.Source] {
			return creativeError("DECISION_CONTEXT_INVALID", "方向来源不能重复替代另一项决定")
		}
		seenSources[source.Source] = true
		found := false
		for _, pin := range pins {
			if source.Source == "creative-decision:"+pin.RequestID && source.Revision == pin.Revision && source.MessageIndex >= 0 && source.MessageIndex < len(a.Render.Messages) {
				m := a.Render.Messages[source.MessageIndex]
				found = m.Role == "user" && m.Content == pin.Content && len(m.ToolCalls) == 0 && m.ToolCallID == ""
			}
		}
		if !found {
			return creativeError("DECISION_CONTEXT_INVALID", "方向来源映射不一致")
		}
	}
	if sources != len(pins) {
		return creativeError("DECISION_CONTEXT_INVALID", "实际消息缺少固定的方向来源")
	}
	for _, pin := range pins {
		matches := 0
		for _, m := range a.Render.Messages {
			if m.Role == "user" && m.Content == pin.Content {
				matches++
			}
		}
		if matches != 1 {
			return creativeError("DECISION_CONTEXT_INVALID", "方向消息被删除或重复")
		}
	}
	for _, pin := range pins {
		v, err := creativeLoad(ctx, tx, pin.RequestID)
		if err != nil {
			return err
		}
		if err = creativeWriteAuthority(ctx, tx, run.Scope, v.Profile.DeciderID); err != nil {
			return err
		}
		if _, e = tx.Exec(ctx, `INSERT INTO creative_decision_consumptions(operation_id,request_id,run_id,proof) VALUES($1,$2,$3,$4) ON CONFLICT(operation_id,request_id) DO NOTHING`, a.OperationID, pin.RequestID, run.ID, marshal(pin)); e != nil {
			return e
		}
	}
	return nil
}
