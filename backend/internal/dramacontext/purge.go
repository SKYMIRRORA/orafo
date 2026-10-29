package dramacontext

// This package owns only derivative erasure in an existing transaction. Callers
// own authentication and source-scope locks. It never changes canonical content,
// original adoption receipts, attempt identity/status, provider IDs or billing.
import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"strings"
)

func marshalJSON(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

const AttemptMetadataSQL = `jsonb_build_object('payloadDeleted',true,'knowledgeIds',COALESCE(render->'knowledgeIds','[]'::jsonb),'knowledgeSelections',COALESCE((SELECT jsonb_agg(jsonb_build_object('schemaVersion',s->'schemaVersion','pin',jsonb_build_object('id',s#>'{pin,id}','digest',s#>'{pin,digest}'),'inherited',s->'inherited','entries',COALESCE((SELECT jsonb_agg(jsonb_build_object('knowledgeId',e->'knowledgeId','revision',e->'revision','documentDigest',e->'documentDigest','permissionRevision',e->'permissionRevision','permissionDigest',e->'permissionDigest')) FROM jsonb_array_elements(COALESCE(s->'entries','[]'::jsonb)) e),'[]'::jsonb))) FROM jsonb_array_elements(COALESCE(render->'knowledgeSelections','[]'::jsonb)) s),'[]'::jsonb),'memoryIds',COALESCE(render->'memoryIds','[]'::jsonb),'memoryRetrieval',CASE WHEN render->'memoryRetrieval'->>'id' IS NULL THEN NULL ELSE jsonb_build_object('id',render->'memoryRetrieval'->>'id','digest',render->'memoryRetrieval'->>'digest') END,'memoryHistoryRetrievals',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',p->>'id','digest',p->>'digest')) FROM jsonb_array_elements(COALESCE(render->'memoryHistoryRetrievals','[]'::jsonb)) p),'[]'::jsonb))`

// Counts and receipt certainty are actual-use evidence, not prompt content.
// Preserve their absence as JSON null rather than inventing a reported zero.
const ResultMetadataSQL = `jsonb_strip_nulls(jsonb_build_object('payloadDeleted',true,'artifactRefs',result->'artifactRefs','providerRequestId',result->'providerRequestId','finishReason',result->'finishReason','inputTokens',result->'inputTokens','outputTokens',result->'outputTokens','outcome',result->'outcome','usageCertainty',result->'usageCertainty','providerJob',CASE WHEN result->'providerJob' IS NULL THEN NULL ELSE jsonb_build_object('id',result#>'{providerJob,id}','kind',result#>'{providerJob,kind}','configurationId',result#>'{providerJob,configurationId}','characters',result#>'{providerJob,characters}','outputSeconds',result#>'{providerJob,outputSeconds}') END,'execution',CASE WHEN result->'execution' IS NULL THEN NULL ELSE jsonb_build_object('schemaVersion',result#>'{execution,schemaVersion}','operationId',result#>'{execution,operationId}','modality',result#>'{execution,modality}','providerModel',result#>'{execution,providerModel}','providerAdapter',result#>'{execution,providerAdapter}','dispatchState',result#>'{execution,dispatchState}') END))`
const ErrorMetadataSQL = `CASE WHEN error IS NULL THEN NULL ELSE jsonb_strip_nulls(jsonb_build_object('payloadDeleted',true,'code',error->'code','certainty',error->'certainty','retryable',error->'retryable')) END`

const runIdentityMetadataSQL = `jsonb_strip_nulls(jsonb_build_object(
 'id',id,'sessionId',session_id,'scope',data->'scope',
 'modality',data->'modality','mode',data->'mode','state',state,
 'revision',revision,'planRevision',plan_revision,'step',step,'control',control,
 'budget',data->'budget','createdAt',created_at,'updatedAt',updated_at,
 'productionTaskId',data->'productionTaskId','productionGeneration',data->'productionGeneration',
 'productionDomain',CASE WHEN data->'productionDomain' IS NULL THEN NULL ELSE jsonb_build_object('schemaVersion',data#>'{productionDomain,schemaVersion}','kind',data#>'{productionDomain,kind}','invocationId',data#>'{productionDomain,invocationId}','operationId',data#>'{productionDomain,operationId}','itemId',data#>'{productionDomain,itemId}','generation',data#>'{productionDomain,generation}','sourceDigest',data#>'{productionDomain,sourceDigest}') END,
 'skillRef',data->'skillRef',
 'contextPolicy',CASE WHEN data->'contextPolicy' IS NULL THEN NULL ELSE jsonb_build_object('schemaVersion',data#>'{contextPolicy,schemaVersion}','algorithm',data#>'{contextPolicy,algorithm}') END,
 'prompt',CASE WHEN data->'prompt' IS NULL THEN NULL ELSE jsonb_build_object('id',data#>'{prompt,id}','version',data#>'{prompt,version}','modality',data#>'{prompt,modality}','capabilityId',data#>'{prompt,capabilityId}','status',data#>'{prompt,status}') END,
 'memoryPayloadDeleted',data->'memoryPayloadDeleted','knowledgePayloadDeleted',data->'knowledgePayloadDeleted'))`

// Keep both durable facts when the same Run is erased by different context
// sources. Do not rename keys in this expression: duplicate JSON keys could
// replace the newly set true with an older false or null.
const RunMetadataSQL = `(` + runIdentityMetadataSQL + ` || jsonb_build_object('memoryPayloadDeleted',true))`
const KnowledgeRunMetadataSQL = `(` + runIdentityMetadataSQL + ` || jsonb_build_object('knowledgePayloadDeleted',true))`

func runMetadataSQL(knowledge bool) string {
	if knowledge {
		return KnowledgeRunMetadataSQL
	}
	return RunMetadataSQL
}

func frozenMetadataSQL(knowledge bool) string {
	flag := "memoryPayloadDeleted"
	if knowledge {
		flag = "knowledgePayloadDeleted"
	}
	return `jsonb_strip_nulls(jsonb_build_object('objectRevision',frozen->'objectRevision','memoryPayloadDeleted',frozen->'memoryPayloadDeleted','knowledgePayloadDeleted',frozen->'knowledgePayloadDeleted')) || jsonb_build_object('` + flag + `',true)`
}

// These projections already distinguish the two context kinds. Execute them
// directly rather than passing them through sqlFor's one-kind name mapping.
// Only original identity fields survive; the other context's prior deletion
// fact must not disappear when a second source is erased.
func derivativeMetadataSQL(column, identityPairs string, knowledge bool) string {
	flag := "memoryPayloadDeleted"
	if knowledge {
		flag = "knowledgePayloadDeleted"
	}
	if identityPairs != "" {
		identityPairs = "," + identityPairs
	}
	return `jsonb_strip_nulls(jsonb_build_object('payloadDeleted',true,'memoryPayloadDeleted',` + column + `->'memoryPayloadDeleted','knowledgePayloadDeleted',` + column + `->'knowledgePayloadDeleted'` + identityPairs + `)) || jsonb_build_object('` + flag + `',true)`
}

func MemoryMetadata(raw json.RawMessage) json.RawMessage {
	var v map[string]json.RawMessage
	_ = json.Unmarshal(raw, &v)
	out := map[string]json.RawMessage{"memoryPayloadDeleted": json.RawMessage(`true`), "payloadDeleted": json.RawMessage(`true`)}
	for _, k := range []string{"knowledgeInvalidated", "knowledgePayloadDeleted"} {
		if b, ok := v[k]; ok {
			out[k] = b
		}
	}
	for _, k := range []string{"schemaVersion", "id", "commandId", "planId", "taskId", "taskType", "generation", "runId", "artifactId", "inputDigest", "sourceDigest", "producerTaskId", "producerGeneration", "recipientTaskId", "recipientGeneration", "offerId", "action", "purpose", "status", "state", "roleId", "notApplied", "expectedPlanRevision", "expectedTaskRevision", "targetTaskType", "findingIds", "invalidateTaskIds", "reworkReceiptId", "binding"} {
		if value, ok := v[k]; ok && k != "binding" {
			out[k] = value
		}
	}
	return marshalJSON(out)
}
func RedactMemoryContainer(raw json.RawMessage) json.RawMessage {
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil {
		return MemoryMetadata(raw)
	}
	value["memoryInvalidated"] = json.RawMessage(`true`)
	value["memoryPayloadDeleted"] = json.RawMessage(`true`)
	if resources, ok := value["resources"]; ok {
		var list []map[string]json.RawMessage
		_ = json.Unmarshal(resources, &list)
		for _, r := range list {
			r["data"] = json.RawMessage(`{"payloadDeleted":true}`)
		}
		value["resources"] = marshalJSON(list)
	}
	if _, ok := value["manifest"]; ok {
		value["manifest"] = json.RawMessage(`{"payloadDeleted":true}`)
	}
	if frozen, ok := value["frozen"]; ok {
		var f map[string]json.RawMessage
		_ = json.Unmarshal(frozen, &f)
		meta := map[string]json.RawMessage{}
		for _, k := range []string{"objectId", "objectRevision", "type", "capturedAt", "knowledgePayloadDeleted"} {
			if v, ok := f[k]; ok {
				meta[k] = v
			}
		}
		meta["memoryPayloadDeleted"] = json.RawMessage(`true`)
		value["frozen"] = marshalJSON(meta)
	}
	return marshalJSON(value)
}

func sqlFor(q string, knowledge bool) string {
	if !knowledge || strings.HasPrefix(q, "UPDATE runtime_") || strings.HasPrefix(q, "INSERT INTO runtime_") || strings.HasPrefix(q, "UPDATE production_task_runs SET frozen=") || strings.HasPrefix(q, "UPDATE production_tasks SET frozen=") {
		return q
	}
	q = strings.ReplaceAll(q, "project_id=$2", "project_id::text LIKE $2")
	q = strings.ReplaceAll(q, "memorySelections", "knowledgeSelections")
	q = strings.ReplaceAll(q, "->>'memoryId'", "->>'knowledgeId'")
	q = strings.ReplaceAll(q, "memoryInvalidated", "knowledgeInvalidated")
	q = strings.ReplaceAll(q, "memoryPayloadDeleted", "knowledgePayloadDeleted")
	// Knowledge invalidation is identity-specific across all workspace projects.
	q = strings.ReplaceAll(q, "AND ($3::text IS NOT NULL)", "AND EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(snapshot->'knowledgeSelections','[]'::jsonb)) s CROSS JOIN LATERAL jsonb_array_elements(COALESCE(s->'entries','[]'::jsonb)) e WHERE e->>'knowledgeId'=$3)")
	if strings.Contains(q, "UPDATE drama_agent_task_bindings") {
		q = strings.ReplaceAll(q, "COALESCE(snapshot->'knowledgeSelections'", "COALESCE(b.binding->'knowledgeSelections'")
	}
	return q
}
func redact(raw json.RawMessage, knowledge bool) json.RawMessage {
	if !knowledge {
		return RedactMemoryContainer(raw)
	}
	// Reuse identical structural projection while keeping the other context's
	// flags intact; the replacement below touches only our generated field names.
	var v map[string]json.RawMessage
	_ = json.Unmarshal(raw, &v)
	out := RedactMemoryContainer(raw)
	var m map[string]json.RawMessage
	_ = json.Unmarshal(out, &m)
	delete(m, "memoryInvalidated")
	delete(m, "memoryPayloadDeleted")
	if b, ok := v["memoryInvalidated"]; ok {
		m["memoryInvalidated"] = b
	}
	if b, ok := v["memoryPayloadDeleted"]; ok {
		m["memoryPayloadDeleted"] = b
	}
	m["knowledgeInvalidated"] = json.RawMessage(`true`)
	m["knowledgePayloadDeleted"] = json.RawMessage(`true`)
	if f, ok := m["frozen"]; ok {
		var z map[string]json.RawMessage
		_ = json.Unmarshal(f, &z)
		delete(z, "memoryPayloadDeleted")
		var oldFrozen map[string]json.RawMessage
		_ = json.Unmarshal(v["frozen"], &oldFrozen)
		if old, ok := oldFrozen["memoryPayloadDeleted"]; ok {
			z["memoryPayloadDeleted"] = old
		}
		z["knowledgePayloadDeleted"] = json.RawMessage(`true`)
		m["frozen"] = marshalJSON(z)
	}
	return marshalJSON(m)
}
func InvalidateMemoryProjectTx(ctx context.Context, tx pgx.Tx, workspace, project, id string, forget bool) error {
	return invalidateTx(ctx, tx, workspace, project, id, forget, false)
}
func InvalidateKnowledgeTx(ctx context.Context, tx pgx.Tx, workspace, id string, erase bool) error {
	if erase {
		rows, e := tx.Query(ctx, `SELECT r.id FROM runtime_runs r WHERE r.workspace_id=$1 AND r.id IN(SELECT g.run_id FROM drama_agent_task_bindings b JOIN production_tasks t ON t.id=b.task_id JOIN production_plans p ON p.id=t.plan_id JOIN production_task_runs g ON g.task_id=b.task_id AND g.generation=b.generation WHERE p.workspace_id=$1 AND EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(b.binding->'knowledgeSelections','[]'::jsonb)) s CROSS JOIN LATERAL jsonb_array_elements(COALESCE(s->'entries','[]'::jsonb)) e WHERE e->>'knowledgeId'=$2)) ORDER BY r.id FOR UPDATE`, workspace, id)
		if e != nil {
			return e
		}
		for rows.Next() {
			var run string
			if e = rows.Scan(&run); e != nil {
				rows.Close()
				return e
			}
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
	}
	return invalidateTx(ctx, tx, workspace, "%", id, erase, true)
}

func invalidateTx(ctx context.Context, tx pgx.Tx, workspace, project, id string, forget bool, knowledge bool) error {
	for _, q := range []string{
		`UPDATE drama_agent_prepares SET snapshot=jsonb_set(snapshot,'{memoryInvalidated}','true'::jsonb) WHERE workspace_id=$1 AND project_id=$2 AND jsonb_array_length(COALESCE(snapshot->'memorySelections','[]'::jsonb))>0 AND ($3::text IS NOT NULL)`,
		`UPDATE drama_agent_task_bindings b SET binding=jsonb_set(b.binding,'{memoryInvalidated}','true'::jsonb) FROM production_tasks t JOIN production_plans p ON p.id=t.plan_id WHERE t.id=b.task_id AND p.workspace_id=$1 AND p.project_id=$2 AND jsonb_array_length(COALESCE(b.binding->'memorySelections','[]'::jsonb))>0 AND ($3::text IS NOT NULL)`,
	} {
		if _, e := tx.Exec(ctx, sqlFor(q, knowledge), workspace, project, id); e != nil {
			return e
		}
	}
	if knowledge {
		if _, e := tx.Exec(ctx, `UPDATE drama_knowledge_previews SET invalidated=true,payload_deleted=payload_deleted OR $3 WHERE workspace_id=$1 AND EXISTS(SELECT 1 FROM jsonb_array_elements(refs) e WHERE e->>'knowledgeId'=$2)`, workspace, id, forget); e != nil {
			return e
		}
	}
	if !forget {
		return nil
	}
	// Prepare records can contain derived candidate/source bodies even before a
	// Run exists. Preserve request hashes and every original identity.
	rows, e := tx.Query(ctx, sqlFor(`SELECT command_id,snapshot FROM drama_agent_prepares WHERE workspace_id=$1 AND project_id=$2 AND EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(snapshot->'memorySelections','[]')) s CROSS JOIN LATERAL jsonb_array_elements(COALESCE(s->'entries','[]')) x WHERE x->>'memoryId'=$3)`, knowledge), workspace, project, id)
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
		if _, e = tx.Exec(ctx, `UPDATE drama_agent_prepares SET snapshot=$2 WHERE command_id=$1`, p.id, redact(p.raw, knowledge)); e != nil {
			return e
		}
	}
	rows, e = tx.Query(ctx, sqlFor(`SELECT b.task_id,b.generation,g.run_id,b.binding FROM drama_agent_task_bindings b JOIN production_tasks t ON t.id=b.task_id JOIN production_plans p ON p.id=t.plan_id JOIN production_task_runs g ON g.task_id=b.task_id AND g.generation=b.generation WHERE p.workspace_id=$1 AND p.project_id=$2 AND EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(b.binding->'memorySelections','[]')) s CROSS JOIN LATERAL jsonb_array_elements(COALESCE(s->'entries','[]')) x WHERE x->>'memoryId'=$3)`, knowledge), workspace, project, id)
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
		if _, e = tx.Exec(ctx, `UPDATE drama_agent_task_bindings SET binding=$3 WHERE task_id=$1 AND generation=$2`, a.task, a.generation, redact(a.binding, knowledge)); e != nil {
			return e
		}
		for _, q := range []string{
			`UPDATE drama_agent_proposals SET payload=` + derivativeMetadataSQL("payload", `'proposalId',id,'taskId',task_id,'generation',generation,'operationId',operation_id,'inputDigest',input_digest`, knowledge) + ` WHERE task_id=$1 AND generation=$2`,
			`UPDATE drama_agent_tool_calls SET request='{"payloadDeleted":true}',result=CASE WHEN result IS NULL THEN NULL ELSE ` + derivativeMetadataSQL("result", "", knowledge) + ` END,error=CASE WHEN error IS NULL THEN NULL ELSE '{"payloadDeleted":true}'::jsonb END WHERE task_id=$1 AND generation=$2`,
			`UPDATE production_artifacts SET report=` + derivativeMetadataSQL("report", `'artifactId',id,'taskId',task_id,'generation',generation,'runId',run_id`, knowledge) + ` WHERE task_id=$1 AND generation=$2`,
			`UPDATE drama_agent_findings SET finding=` + derivativeMetadataSQL("finding", `'findingId',id`, knowledge) + ` WHERE task_id=$1 AND generation=$2`,
			`UPDATE drama_agent_finding_reviews SET decision=` + derivativeMetadataSQL("decision", `'findingId',finding_id,'artifactId',artifact_id`, knowledge) + ` WHERE reviewer_task_id=$1 AND reviewer_generation=$2 OR finding_id IN(SELECT id FROM drama_agent_findings WHERE task_id=$1 AND generation=$2)`,
			`UPDATE production_handoffs SET package=` + derivativeMetadataSQL("package", `'handoffId',id`, knowledge) + ` WHERE task_id=$1 AND generation=$2`,
			`UPDATE drama_agent_handoff_events SET receipt=` + derivativeMetadataSQL("receipt", `'offerId',offer_id,'artifactId',artifact_id,'producerTaskId',producer_task_id,'producerGeneration',producer_generation,'recipientTaskId',recipient_task_id,'recipientGeneration',recipient_generation`, knowledge) + ` WHERE producer_task_id=$1 AND producer_generation=$2 OR recipient_task_id=$1 AND recipient_generation=$2`,
		} {
			if _, e = tx.Exec(ctx, q, a.task, a.generation); e != nil {
				return e
			}
		}
		for _, q := range []string{
			`UPDATE drama_agent_commands SET request=request-'reason',receipt=(receipt-'reason')||'{"payloadDeleted":true,"memoryPayloadDeleted":true}'::jsonb WHERE method='rework.prepare' AND command_id IN(SELECT command_id FROM drama_agent_reworks WHERE task_id=$1 AND generation=$2)`,
			`UPDATE drama_agent_reworks SET receipt=(receipt-'reason')||'{"payloadDeleted":true,"memoryPayloadDeleted":true}'::jsonb WHERE task_id=$1 AND generation=$2`,
			`UPDATE production_task_runs SET frozen=` + frozenMetadataSQL(knowledge) + ` WHERE task_id=$1 AND generation=$2`,
			`UPDATE production_tasks SET frozen=` + frozenMetadataSQL(knowledge) + ` WHERE id=$1 AND generation=$2`,
		} {
			if _, e = tx.Exec(ctx, sqlFor(q, knowledge), a.task, a.generation); e != nil {
				return e
			}
		}
		// Queue spool cleanup even for unknown operations, preserving status,
		// provider operation IDs, token counts and all billing ledger rows.
		for _, q := range []string{
			`INSERT INTO runtime_payload_purge(operation_id,run_id) SELECT operation_id,run_id FROM runtime_attempts WHERE run_id=$1 ON CONFLICT(operation_id) DO UPDATE SET completed_at=NULL,requested_at=now()`,
			`UPDATE runtime_attempts SET request='{"payloadDeleted":true}',render=` + AttemptMetadataSQL + `,result=` + ResultMetadataSQL + `,error=` + ErrorMetadataSQL + ` WHERE run_id=$1`,
			`UPDATE runtime_runs SET data=` + runMetadataSQL(knowledge) + `,result=` + ResultMetadataSQL + ` WHERE id=$1`,
			`UPDATE runtime_events SET payload=jsonb_build_object('payloadDeleted',true,'operationId',payload->>'operationId') WHERE run_id=$1`,
			`UPDATE runtime_checkpoints SET snapshot='{"payloadDeleted":true}' WHERE run_id=$1`,
			`UPDATE runtime_inputs SET text='' WHERE run_id=$1`,
		} {
			if _, e = tx.Exec(ctx, sqlFor(q, knowledge), a.run); e != nil {
				return e
			}
		}
	}
	return nil
}
