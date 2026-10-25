package harness

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"orafo/internal/dramacontext"
)

const dramaMemoryEntryMatch = `EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(%s->'memorySelections','[]'::jsonb)) s CROSS JOIN LATERAL jsonb_array_elements(COALESCE(s->'entries','[]'::jsonb)) e WHERE e->>'memoryId'=$3)`

// Only typed identity fields survive. The production binding and original step
// must remain discoverable so an unknown attempt is read, never reclassified as
// an ordinary Run or recompiled from a forgotten prompt.
const dramaMemoryRunMetadataSQL = dramacontext.RunMetadataSQL

// This gate reads the current durable binding under the existing caller's
// project/plan locks. An in-flight frozen copy cannot undo a later invalidation.
func CheckDramaMemoryStateTx(ctx context.Context, tx pgx.Tx, task string, generation int) error {
	var invalidated, deleted, knowledgeInvalidated, knowledgeDeleted bool
	e := tx.QueryRow(ctx, `SELECT COALESCE((binding->>'memoryInvalidated')::boolean,false),COALESCE((binding->>'memoryPayloadDeleted')::boolean,false),COALESCE((binding->>'knowledgeInvalidated')::boolean,false),COALESCE((binding->>'knowledgePayloadDeleted')::boolean,false) FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, task, generation).Scan(&invalidated, &deleted, &knowledgeInvalidated, &knowledgeDeleted)
	if e != nil {
		return e
	}
	if deleted {
		return memoryUnavailable("制作记忆已遗忘，仅保留原任务元信息")
	}
	if invalidated {
		return memoryUnavailable("项目记忆已变化，旧检索失效；请明确重新查询，不自动换记忆")
	}
	if knowledgeDeleted {
		return invocationError("DRAMA_KNOWLEDGE_STALE", "知识输入已撤回或改版，仅保留原任务元信息")
	}
	if knowledgeInvalidated {
		return invocationError("DRAMA_KNOWLEDGE_STALE", "知识或模型输入许可已变化；须明确重新选用，不自动替换")
	}
	return nil
}
func DramaMemoryTombstoneReportTx(ctx context.Context, tx pgx.Tx, task string, generation int) (map[string]any, bool, error) {
	var deleted, knowledgeDeleted bool
	var run string
	e := tx.QueryRow(ctx, `SELECT COALESCE((b.binding->>'memoryPayloadDeleted')::boolean,false),COALESCE((b.binding->>'knowledgePayloadDeleted')::boolean,false),g.run_id FROM drama_agent_task_bindings b JOIN production_task_runs g ON g.task_id=b.task_id AND g.generation=b.generation WHERE b.task_id=$1 AND b.generation=$2`, task, generation).Scan(&deleted, &knowledgeDeleted, &run)
	if e != nil {
		return nil, false, e
	}
	if !deleted && !knowledgeDeleted {
		return nil, false, nil
	}
	out := map[string]any{"taskId": task, "generation": generation, "runId": run, "payloadDeleted": true}
	if deleted {
		out["memoryPayloadDeleted"] = true
	}
	if knowledgeDeleted {
		out["knowledgePayloadDeleted"] = true
	}
	return out, true, nil
}

func dramaMemoryMetadata(raw json.RawMessage) json.RawMessage {
	return dramacontext.MemoryMetadata(raw)
}
func redactDramaMemoryContainer(raw json.RawMessage) json.RawMessage {
	return dramacontext.RedactMemoryContainer(raw)
}
func invalidateDramaMemoryProjectTx(ctx context.Context, tx pgx.Tx, workspace, project, id string, forget bool) error {
	return dramacontext.InvalidateMemoryProjectTx(ctx, tx, workspace, project, id, forget)
}
