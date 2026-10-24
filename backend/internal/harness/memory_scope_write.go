package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
)

// Retain actual-use identities for audit after erasing all prompt content.
// Rebuild each pin from two fields rather than preserving arbitrary JSON.
const memoryAttemptMetadataSQL = `jsonb_build_object('payloadDeleted',true,'memoryIds',COALESCE(render->'memoryIds','[]'::jsonb),'memoryRetrieval',CASE WHEN render->'memoryRetrieval'->>'id' IS NULL THEN NULL ELSE jsonb_build_object('id',render->'memoryRetrieval'->>'id','digest',render->'memoryRetrieval'->>'digest') END,'memoryHistoryRetrievals',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',p->>'id','digest',p->>'digest')) FROM jsonb_array_elements(COALESCE(render->'memoryHistoryRetrievals','[]'::jsonb)) p),'[]'::jsonb))`

// Counts and receipt certainty are actual-use evidence, not prompt content.
// Preserve their absence as JSON null rather than inventing a reported zero.
const memoryResultMetadataSQL = `jsonb_strip_nulls(jsonb_build_object('payloadDeleted',true,'artifactRefs',result->'artifactRefs','providerRequestId',result->'providerRequestId','finishReason',result->'finishReason','inputTokens',result->'inputTokens','outputTokens',result->'outputTokens','outcome',result->'outcome','usageCertainty',result->'usageCertainty','providerJob',CASE WHEN result->'providerJob' IS NULL THEN NULL ELSE jsonb_build_object('id',result#>'{providerJob,id}','kind',result#>'{providerJob,kind}','configurationId',result#>'{providerJob,configurationId}','characters',result#>'{providerJob,characters}','outputSeconds',result#>'{providerJob,outputSeconds}') END,'execution',CASE WHEN result->'execution' IS NULL THEN NULL ELSE jsonb_build_object('schemaVersion',result#>'{execution,schemaVersion}','operationId',result#>'{execution,operationId}','modality',result#>'{execution,modality}','providerModel',result#>'{execution,providerModel}','providerAdapter',result#>'{execution,providerAdapter}','dispatchState',result#>'{execution,dispatchState}') END))`
const memoryErrorMetadataSQL = `CASE WHEN error IS NULL THEN NULL ELSE jsonb_strip_nulls(jsonb_build_object('payloadDeleted',true,'code',error->'code','certainty',error->'certainty','retryable',error->'retryable')) END`

func scopedMemoryTx(ctx context.Context, tx pgx.Tx, workspace, project, id string) (MemoryEntry, error) {
	var m MemoryEntry
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT id,workspace_id,project_id,actor_id,kind,predicate,value,source,status,revision,context FROM runtime_memories WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR UPDATE`, id, workspace, project).Scan(&m.ID, &m.WorkspaceID, &m.ProjectID, &m.ActorID, &m.Kind, &m.Predicate, &m.Value, &m.Source, &m.Status, &m.Revision, &raw)
	if e != nil {
		return m, e
	}
	if raw != nil {
		e = json.Unmarshal(raw, &m.Context)
	}
	return m, e
}
func guardScopedMemoryMutation(ctx context.Context, tx pgx.Tx, workspace, project, id string, revision int64, status, value string) error {
	m, e := scopedMemoryTx(ctx, tx, workspace, project, id)
	if errors.Is(e, pgx.ErrNoRows) {
		return &RuntimeError{"REVISION_CONFLICT", "Memory was changed or is unavailable"}
	}
	if e != nil {
		return e
	}
	if m.Revision != revision {
		return &RuntimeError{"REVISION_CONFLICT", "Memory was changed or is unavailable"}
	}
	if status == "deleted" || status == "disabled" || status == "contested" {
		return nil
	}
	if m.Context == nil {
		return nil
	}
	if e = validateMemoryContext(ctx, tx, &m); e != nil {
		return e
	}
	if memoryMandatory(m.Context.Role) && value != "" && value != m.Value {
		return memoryInvalid("事实/硬约束只能更正领域原件，再明确更新引用；记忆value不能覆盖")
	}
	return nil
}

type MemoryContextUpdateV1 struct {
	ProjectID        string           `json:"projectId"`
	ExpectedRevision int64            `json:"expectedRevision"`
	Context          *MemoryContextV1 `json:"context"`
	Confirm          bool             `json:"confirm"`
}

func (r *Repository) UpdateMemoryContext(ctx context.Context, scope Scope, id string, in MemoryContextUpdateV1) (MemoryEntry, error) {
	var out MemoryEntry
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out, e = updateMemoryContextTx(ctx, tx, scope, id, in)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func updateMemoryContextTx(ctx context.Context, tx pgx.Tx, scope Scope, id string, in MemoryContextUpdateV1) (MemoryEntry, error) {
	var out MemoryEntry
	var e error
	if in.ProjectID != scope.ProjectID {
		return out, memoryInvalid("项目身份不一致")
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = lockMemoryProjectTx(ctx, tx, scope.WorkspaceID, scope.ProjectID); e != nil {
		return out, e
	}
	out, e = scopedMemoryTx(ctx, tx, scope.WorkspaceID, scope.ProjectID, id)
	if e != nil {
		return out, e
	}
	if out.Revision != in.ExpectedRevision || out.Status == "deleted" {
		return out, &RuntimeError{"REVISION_CONFLICT", "记忆已更改或删除，请保留原请求并重新核对"}
	}
	if out.Context != nil && memoryMandatory(out.Context.Role) && (in.Context == nil || !memoryMandatory(in.Context.Role)) {
		return out, memoryInvalid("不能把领域事实索引降格成可自由覆盖的偏好")
	}
	out.Context = in.Context
	if e = validateMemoryContext(ctx, tx, &out); e != nil {
		return out, e
	}
	out.Status = "candidate"
	if in.Confirm {
		out.Status = "confirmed"
	}
	var raw any
	if out.Context != nil {
		raw = marshal(out.Context)
	}
	e = tx.QueryRow(ctx, `UPDATE runtime_memories SET context=$2,value=$3,source=$4,status=$5,revision=revision+1,updated_at=now(),confirmed_by=CASE WHEN $5='confirmed' THEN $6 ELSE NULL END,reviewed_at=CASE WHEN $5='confirmed' THEN now() ELSE NULL END WHERE id=$1 RETURNING revision,confirmed_by,reviewed_at,created_at`, id, raw, out.Value, out.Source, out.Status, scope.ActorID).Scan(&out.Revision, &out.ConfirmedBy, &out.ReviewedAt, &out.CreatedAt)
	if e != nil {
		return out, e
	}
	if e = invalidateDramaMemoryProjectTx(ctx, tx, scope.WorkspaceID, scope.ProjectID, id, false); e != nil {
		return out, e
	}
	return out, nil
}
func purgeMemoryRetrievalsTx(ctx context.Context, tx pgx.Tx, workspace, project, id string) error {
	if e := lockMemoryPurgeRunsTx(ctx, tx, workspace, project, id); e != nil {
		return e
	}
	if e := purgeContextMemoryTx(ctx, tx, workspace, project, id); e != nil {
		return e
	}
	// A read tool settles after its provider attempt, so that attempt's render
	// may not yet name the memory. Purge every runtime payload of that affected
	// Run, retaining adopted domain assets and accounting facts.
	_, e := tx.Exec(ctx, `INSERT INTO runtime_payload_purge(operation_id,run_id) SELECT a.operation_id,a.run_id FROM runtime_attempts a WHERE a.run_id IN(SELECT run_id FROM runtime_memory_retrievals WHERE workspace_id=$1 AND project_id=$2 AND memory_ids ? $3 AND run_id<>'') ON CONFLICT(operation_id) DO UPDATE SET completed_at=NULL,requested_at=now()`, workspace, project, id)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE runtime_attempts SET request='{"payloadDeleted":true}',render=`+memoryAttemptMetadataSQL+`,result=`+memoryResultMetadataSQL+` WHERE run_id IN(SELECT run_id FROM runtime_memory_retrievals WHERE workspace_id=$1 AND project_id=$2 AND memory_ids ? $3 AND run_id<>'')`, workspace, project, id)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE runtime_memory_retrievals SET payload_deleted=true,payload=jsonb_build_object('schemaVersion',1,'kind','memory-retrieval','id',id,'requestHash',request_hash,'state','payload_deleted','payloadDeleted',true,'scope',payload->'scope','createdAt',created_at,'decisions','[]'::jsonb,'selected','[]'::jsonb,'blockingCodes',jsonb_build_array('MEMORY_FORGOTTEN'),'filteredCounts','{}'::jsonb,'algorithm','scoped-memory-v1','digest',payload->>'digest','request',NULL) WHERE workspace_id=$1 AND project_id=$2 AND memory_ids ? $3`, workspace, project, id)
	return e
}

// Match every original payload path before touching attempts or context copies.
// Settle owns Run -> attempt locks; deletion uses the same order, sorted across
// Runs, while retaining its pre-existing project/memory transaction locks.
func lockMemoryPurgeRunsTx(ctx context.Context, tx pgx.Tx, workspace, project, memory string) error {
	rows, e := tx.Query(ctx, `SELECT r.id FROM runtime_runs r WHERE r.workspace_id=$1 AND r.project_id=$2 AND (
 r.id IN(SELECT run_id FROM runtime_memory_retrievals WHERE workspace_id=$1 AND project_id=$2 AND memory_ids ? $3 AND run_id<>'')
 OR r.id IN(SELECT run_id FROM runtime_context_snapshots WHERE workspace_id=$1 AND project_id=$2 AND memory_ids ? $3)
 OR r.id IN(SELECT run_id FROM runtime_attempts WHERE render->'memoryIds' ? $3)
 OR r.data->'frozenPrompt'->'render'->'memoryIds' ? $3
 OR r.id IN(SELECT run_id FROM runtime_payload_purge WHERE completed_at IS NULL)
 OR r.id IN(SELECT g.run_id FROM drama_agent_task_bindings b JOIN production_task_runs g ON g.task_id=b.task_id AND g.generation=b.generation WHERE EXISTS(SELECT 1 FROM jsonb_array_elements(COALESCE(b.binding->'memorySelections','[]')) s CROSS JOIN LATERAL jsonb_array_elements(COALESCE(s->'entries','[]')) x WHERE x->>'memoryId'=$3))
 ) ORDER BY r.id FOR UPDATE`, workspace, project, memory)
	if e != nil {
		return e
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			return e
		}
	}
	return rows.Err()
}
