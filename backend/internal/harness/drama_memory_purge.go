package harness

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

const dramaMemoryEntryMatch = `EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(%s->'memorySelections','[]'::jsonb)) s CROSS JOIN LATERAL jsonb_array_elements(COALESCE(s->'entries','[]'::jsonb)) e WHERE e->>'memoryId'=$3)`

// Only typed identity fields survive. The production binding and original step
// must remain discoverable so an unknown attempt is read, never reclassified as
// an ordinary Run or recompiled from a forgotten prompt.
const dramaMemoryRunMetadataSQL = `jsonb_strip_nulls(jsonb_build_object(
 'id',id,'sessionId',session_id,'scope',data->'scope',
 'modality',data->'modality','mode',data->'mode','state',state,
 'revision',revision,'planRevision',plan_revision,'step',step,'control',control,
 'budget',data->'budget','createdAt',created_at,'updatedAt',updated_at,
 'productionTaskId',data->'productionTaskId','productionGeneration',data->'productionGeneration',
 'productionDomain',CASE WHEN data->'productionDomain' IS NULL THEN NULL ELSE jsonb_build_object('schemaVersion',data#>'{productionDomain,schemaVersion}','kind',data#>'{productionDomain,kind}','invocationId',data#>'{productionDomain,invocationId}','operationId',data#>'{productionDomain,operationId}','itemId',data#>'{productionDomain,itemId}','generation',data#>'{productionDomain,generation}','sourceDigest',data#>'{productionDomain,sourceDigest}') END,
 'skillRef',data->'skillRef',
 'contextPolicy',CASE WHEN data->'contextPolicy' IS NULL THEN NULL ELSE jsonb_build_object('schemaVersion',data#>'{contextPolicy,schemaVersion}','algorithm',data#>'{contextPolicy,algorithm}') END,
 'prompt',CASE WHEN data->'prompt' IS NULL THEN NULL ELSE jsonb_build_object('id',data#>'{prompt,id}','version',data#>'{prompt,version}','modality',data#>'{prompt,modality}','capabilityId',data#>'{prompt,capabilityId}','status',data#>'{prompt,status}') END,
 'memoryPayloadDeleted',true))`

// This gate reads the current durable binding under the existing caller's
// project/plan locks. An in-flight frozen copy cannot undo a later invalidation.
func CheckDramaMemoryStateTx(ctx context.Context, tx pgx.Tx, task string, generation int) error {
	var invalidated, deleted bool
	e := tx.QueryRow(ctx, `SELECT COALESCE((binding->>'memoryInvalidated')::boolean,false),COALESCE((binding->>'memoryPayloadDeleted')::boolean,false) FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, task, generation).Scan(&invalidated, &deleted)
	if e != nil {
		return e
	}
	if deleted {
		return memoryUnavailable("制作记忆已遗忘，仅保留原任务元信息")
	}
	if invalidated {
		return memoryUnavailable("项目记忆已变化，旧检索失效；请明确重新查询，不自动换记忆")
	}
	return nil
}
func DramaMemoryTombstoneReportTx(ctx context.Context, tx pgx.Tx, task string, generation int) (map[string]any, bool, error) {
	var deleted bool
	var run string
	e := tx.QueryRow(ctx, `SELECT COALESCE((b.binding->>'memoryPayloadDeleted')::boolean,false),g.run_id FROM drama_agent_task_bindings b JOIN production_task_runs g ON g.task_id=b.task_id AND g.generation=b.generation WHERE b.task_id=$1 AND b.generation=$2`, task, generation).Scan(&deleted, &run)
	if e != nil {
		return nil, false, e
	}
	if !deleted {
		return nil, false, nil
	}
	return map[string]any{"taskId": task, "generation": generation, "runId": run, "payloadDeleted": true, "memoryPayloadDeleted": true}, true, nil
}

func dramaMemoryMetadata(raw json.RawMessage) json.RawMessage {
	var v map[string]json.RawMessage
	_ = json.Unmarshal(raw, &v)
	out := map[string]json.RawMessage{"memoryPayloadDeleted": json.RawMessage(`true`), "payloadDeleted": json.RawMessage(`true`)}
	for _, k := range []string{"schemaVersion", "id", "commandId", "planId", "taskId", "taskType", "generation", "runId", "artifactId", "inputDigest", "sourceDigest", "producerTaskId", "producerGeneration", "recipientTaskId", "recipientGeneration", "offerId", "action", "purpose", "status", "state", "roleId", "notApplied", "expectedPlanRevision", "expectedTaskRevision", "targetTaskType", "findingIds", "invalidateTaskIds", "reworkReceiptId", "binding"} {
		if value, ok := v[k]; ok && k != "binding" {
			out[k] = value
		}
	}
	return marshal(out)
}
func redactDramaMemoryContainer(raw json.RawMessage) json.RawMessage {
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil {
		return dramaMemoryMetadata(raw)
	}
	value["memoryInvalidated"] = json.RawMessage(`true`)
	value["memoryPayloadDeleted"] = json.RawMessage(`true`)
	if resources, ok := value["resources"]; ok {
		var list []map[string]json.RawMessage
		_ = json.Unmarshal(resources, &list)
		for _, r := range list {
			r["data"] = json.RawMessage(`{"payloadDeleted":true}`)
		}
		value["resources"] = marshal(list)
	}
	if _, ok := value["manifest"]; ok {
		value["manifest"] = json.RawMessage(`{"payloadDeleted":true}`)
	}
	if frozen, ok := value["frozen"]; ok {
		var f map[string]json.RawMessage
		_ = json.Unmarshal(frozen, &f)
		meta := map[string]json.RawMessage{}
		for _, k := range []string{"objectId", "objectRevision", "type", "capturedAt"} {
			if v, ok := f[k]; ok {
				meta[k] = v
			}
		}
		meta["memoryPayloadDeleted"] = json.RawMessage(`true`)
		value["frozen"] = marshal(meta)
	}
	return marshal(value)
}

// All writes share the original memory transaction and project lock. Changing
// any project memory conservatively invalidates selected snapshots; forgetting
// erases only snapshots whose direct OR inherited entry IDs name that memory.
func invalidateDramaMemoryProjectTx(ctx context.Context, tx pgx.Tx, workspace, project, id string, forget bool) error {
	for _, q := range []string{
		`UPDATE drama_agent_prepares SET snapshot=jsonb_set(snapshot,'{memoryInvalidated}','true'::jsonb) WHERE workspace_id=$1 AND project_id=$2 AND jsonb_array_length(COALESCE(snapshot->'memorySelections','[]'::jsonb))>0`,
		`UPDATE drama_agent_task_bindings b SET binding=jsonb_set(b.binding,'{memoryInvalidated}','true'::jsonb) FROM production_tasks t JOIN production_plans p ON p.id=t.plan_id WHERE t.id=b.task_id AND p.workspace_id=$1 AND p.project_id=$2 AND jsonb_array_length(COALESCE(b.binding->'memorySelections','[]'::jsonb))>0`,
	} {
		if _, e := tx.Exec(ctx, q, workspace, project); e != nil {
			return e
		}
	}
	if !forget {
		return nil
	}
	// Prepare records can contain derived candidate/source bodies even before a
	// Run exists. Preserve request hashes and every original identity.
	rows, e := tx.Query(ctx, `SELECT command_id,snapshot FROM drama_agent_prepares WHERE workspace_id=$1 AND project_id=$2 AND EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(snapshot->'memorySelections','[]')) s CROSS JOIN LATERAL jsonb_array_elements(COALESCE(s->'entries','[]')) x WHERE x->>'memoryId'=$3)`, workspace, project, id)
	if e != nil {
		return e
	}
	type record struct {
		id  string
		raw json.RawMessage
	}
	prepares := []record{}
	for rows.Next() {
		var p record
		if e = rows.Scan(&p.id, &p.raw); e != nil {
			rows.Close()
			return e
		}
		prepares = append(prepares, p)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, p := range prepares {
		if _, e = tx.Exec(ctx, `UPDATE drama_agent_prepares SET snapshot=$2 WHERE command_id=$1`, p.id, redactDramaMemoryContainer(p.raw)); e != nil {
			return e
		}
	}
	rows, e = tx.Query(ctx, `SELECT b.task_id,b.generation,g.run_id,b.binding FROM drama_agent_task_bindings b JOIN production_tasks t ON t.id=b.task_id JOIN production_plans p ON p.id=t.plan_id JOIN production_task_runs g ON g.task_id=b.task_id AND g.generation=b.generation WHERE p.workspace_id=$1 AND p.project_id=$2 AND EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(b.binding->'memorySelections','[]')) s CROSS JOIN LATERAL jsonb_array_elements(COALESCE(s->'entries','[]')) x WHERE x->>'memoryId'=$3)`, workspace, project, id)
	if e != nil {
		return e
	}
	type affected struct {
		task, run  string
		generation int
		binding    json.RawMessage
	}
	affectedRuns := []affected{}
	for rows.Next() {
		var a affected
		if e = rows.Scan(&a.task, &a.generation, &a.run, &a.binding); e != nil {
			rows.Close()
			return e
		}
		affectedRuns = append(affectedRuns, a)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, a := range affectedRuns {
		if _, e = tx.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$3 WHERE task_id=$1 AND generation=$2`, a.task, a.generation, redactDramaMemoryContainer(a.binding)); e != nil {
			return e
		}
		for _, q := range []string{
			`UPDATE drama_agent_proposals SET payload=jsonb_build_object('payloadDeleted',true,'memoryPayloadDeleted',true,'proposalId',id,'taskId',task_id,'generation',generation,'operationId',operation_id,'inputDigest',input_digest) WHERE task_id=$1 AND generation=$2`,
			`UPDATE drama_agent_tool_calls SET request='{"payloadDeleted":true}',result=CASE WHEN result IS NULL THEN NULL ELSE '{"payloadDeleted":true,"memoryPayloadDeleted":true}'::jsonb END,error=CASE WHEN error IS NULL THEN NULL ELSE '{"payloadDeleted":true}'::jsonb END WHERE task_id=$1 AND generation=$2`,
			`UPDATE production_artifacts SET report=jsonb_build_object('payloadDeleted',true,'memoryPayloadDeleted',true,'artifactId',id,'taskId',task_id,'generation',generation,'runId',run_id) WHERE task_id=$1 AND generation=$2`,
			`UPDATE drama_agent_findings SET finding=jsonb_build_object('payloadDeleted',true,'memoryPayloadDeleted',true,'findingId',id) WHERE task_id=$1 AND generation=$2`,
			`UPDATE drama_agent_finding_reviews SET decision=jsonb_build_object('payloadDeleted',true,'memoryPayloadDeleted',true,'findingId',finding_id,'artifactId',artifact_id) WHERE reviewer_task_id=$1 AND reviewer_generation=$2 OR finding_id IN(SELECT id FROM drama_agent_findings WHERE task_id=$1 AND generation=$2)`,
			`UPDATE production_handoffs SET package=jsonb_build_object('payloadDeleted',true,'memoryPayloadDeleted',true,'handoffId',id) WHERE task_id=$1 AND generation=$2`,
			`UPDATE drama_agent_handoff_events SET receipt=jsonb_build_object('payloadDeleted',true,'memoryPayloadDeleted',true,'offerId',offer_id,'artifactId',artifact_id,'producerTaskId',producer_task_id,'producerGeneration',producer_generation,'recipientTaskId',recipient_task_id,'recipientGeneration',recipient_generation) WHERE producer_task_id=$1 AND producer_generation=$2 OR recipient_task_id=$1 AND recipient_generation=$2`,
			`UPDATE drama_agent_commands SET request=request-'reason',receipt=(receipt-'reason')||'{"payloadDeleted":true,"memoryPayloadDeleted":true}'::jsonb WHERE method='rework.prepare' AND command_id IN(SELECT command_id FROM drama_agent_reworks WHERE task_id=$1 AND generation=$2)`,
			`UPDATE drama_agent_reworks SET receipt=(receipt-'reason')||'{"payloadDeleted":true,"memoryPayloadDeleted":true}'::jsonb WHERE task_id=$1 AND generation=$2`,
			`UPDATE production_task_runs SET frozen=jsonb_build_object('objectRevision',frozen->'objectRevision','memoryPayloadDeleted',true) WHERE task_id=$1 AND generation=$2`,
			`UPDATE production_tasks SET frozen=jsonb_build_object('objectRevision',frozen->'objectRevision','memoryPayloadDeleted',true) WHERE id=$1 AND generation=$2`,
		} {
			if _, e = tx.Exec(ctx, q, a.task, a.generation); e != nil {
				return e
			}
		}
		// Queue spool cleanup even for unknown operations, preserving status,
		// provider operation IDs, token counts and all billing ledger rows.
		for _, q := range []string{
			`INSERT INTO runtime_payload_purge(operation_id,run_id) SELECT operation_id,run_id FROM runtime_attempts WHERE run_id=$1 ON CONFLICT(operation_id) DO UPDATE SET completed_at=NULL,requested_at=now()`,
			`UPDATE runtime_attempts SET request='{"payloadDeleted":true}',render=` + memoryAttemptMetadataSQL + `,result=` + memoryResultMetadataSQL + `,error=` + memoryErrorMetadataSQL + ` WHERE run_id=$1`,
			`UPDATE runtime_runs SET data=` + dramaMemoryRunMetadataSQL + `,result=` + memoryResultMetadataSQL + ` WHERE id=$1`,
			`UPDATE runtime_events SET payload=jsonb_build_object('payloadDeleted',true,'operationId',payload->>'operationId') WHERE run_id=$1`,
			`UPDATE runtime_checkpoints SET snapshot='{"payloadDeleted":true}' WHERE run_id=$1`,
			`UPDATE runtime_inputs SET text='' WHERE run_id=$1`,
		} {
			if _, e = tx.Exec(ctx, q, a.run); e != nil {
				return e
			}
		}
	}
	return nil
}
