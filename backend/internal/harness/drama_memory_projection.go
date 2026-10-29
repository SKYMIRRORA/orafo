package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type dramaMemoryMetadataQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func dramaMemoryArtifactMetadata(ctx context.Context, q dramaMemoryMetadataQuery, plan, artifact string) (map[string]any, bool, bool, error) {
	var task, run, target string
	var generation int
	var raw json.RawMessage
	e := q.QueryRow(ctx, `SELECT a.task_id,a.generation,a.run_id,COALESCE(t.spec->>'targetObjectId',''),b.binding FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN drama_agent_task_bindings b ON b.task_id=a.task_id AND b.generation=a.generation WHERE a.id=$1 AND t.plan_id=$2`, artifact, plan).Scan(&task, &generation, &run, &target, &raw)
	if e != nil {
		return nil, false, false, e
	}
	var state struct {
		MemoryInvalidated       bool `json:"memoryInvalidated"`
		MemoryPayloadDeleted    bool `json:"memoryPayloadDeleted"`
		KnowledgeInvalidated    bool `json:"knowledgeInvalidated"`
		KnowledgePayloadDeleted bool `json:"knowledgePayloadDeleted"`
	}
	if e = json.Unmarshal(raw, &state); e != nil {
		return nil, false, false, e
	}
	return map[string]any{"artifactId": artifact, "taskId": task, "generation": generation, "runId": run, "sourceEntityId": target, "memoryInvalidated": state.MemoryInvalidated, "memoryPayloadDeleted": state.MemoryPayloadDeleted, "knowledgeInvalidated": state.KnowledgeInvalidated, "knowledgePayloadDeleted": state.KnowledgePayloadDeleted}, state.MemoryInvalidated || state.KnowledgeInvalidated, state.MemoryPayloadDeleted || state.KnowledgePayloadDeleted, nil
}

func dramaContextResultProjection(result domain.Result, meta map[string]any) any {
	memoryDeleted, _ := meta["memoryPayloadDeleted"].(bool)
	knowledgeDeleted, _ := meta["knowledgePayloadDeleted"].(bool)
	if !memoryDeleted && !knowledgeDeleted {
		return result
	}
	result.Changes = []domain.Change{}
	var out map[string]any
	_ = json.Unmarshal(marshal(result), &out)
	if memoryDeleted {
		out["memoryPayloadDeleted"] = true
	}
	if knowledgeDeleted {
		out["knowledgePayloadDeleted"] = true
	}
	return out
}
func dramaMemoryResultProjection(result domain.Result, deleted bool) any {
	if !deleted {
		return result
	}
	result.Changes = []domain.Change{}
	var out map[string]any
	_ = json.Unmarshal(marshal(result), &out)
	out["memoryPayloadDeleted"] = true
	return out
}
