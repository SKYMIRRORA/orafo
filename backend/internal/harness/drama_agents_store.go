package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/drama"
)

// DramaTaskBinding is immutable admission metadata, not a second task state.
// Revision fields are snapshots; current control commands use Production CAS.
type DramaTaskBinding struct {
	Specialty               *DramaSpecialtyContext       `json:"specialty,omitempty"`
	StorySeries             *DramaStorySeriesContext     `json:"storySeries,omitempty"`
	WritingPlan             *data.DramaWritingPlanPin    `json:"writingPlan,omitempty"`
	OrdinaryWritingWorkflow int                          `json:"ordinaryWritingWorkflow,omitempty"`
	TaskID                  string                       `json:"taskId"`
	Generation              int                          `json:"generation"`
	RoleID                  string                       `json:"roleId"`
	RoleRevision            int                          `json:"roleRevision"`
	TaskType                string                       `json:"taskType"`
	InputDigest             string                       `json:"inputDigest"`
	ConfigurationID         string                       `json:"configurationId"`
	PlanOrigin              *DramaTaskPlanOrigin         `json:"planOrigin,omitempty"`
	TaskRevision            int64                        `json:"taskRevision"`
	PlanRevision            int64                        `json:"planRevision"`
	Manifest                json.RawMessage              `json:"manifest"`
	Resources               []DramaFrozenResource        `json:"resources"`
	Limits                  map[string]int               `json:"limits"`
	CreativeTeam            *creativeteam.RuntimeBinding `json:"creativeTeam,omitempty"`
	DefinitionSourceDigest  string                       `json:"definitionSourceDigest,omitempty"`
	MemberID                string                       `json:"memberId,omitempty"`
	MemorySelections        []DramaMemorySelection       `json:"memorySelections,omitempty"`
	MemoryInvalidated       bool                         `json:"memoryInvalidated,omitempty"`
	MemoryPayloadDeleted    bool                         `json:"memoryPayloadDeleted,omitempty"`
	KnowledgeSelections     []DramaKnowledgeSelection    `json:"knowledgeSelections,omitempty"`
	KnowledgeInvalidated    bool                         `json:"knowledgeInvalidated,omitempty"`
	KnowledgePayloadDeleted bool                         `json:"knowledgePayloadDeleted,omitempty"`
}
type DramaFrozenResource struct {
	InputRefID string          `json:"inputRefId"`
	Kind       string          `json:"kind"`
	ID         string          `json:"id"`
	Revision   int64           `json:"revision"`
	Digest     string          `json:"digest"`
	Data       json.RawMessage `json:"data"`
}

func dramaStoreDigest(v any) string {
	digest, err := drama.Digest(v)
	if err != nil {
		return ""
	}
	return digest
}
func dramaStoreID(parts ...string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, marshal(append([]string{"drama-agents-v1"}, parts...))).String()
}
func dramaStoreError(code, message string) error { return &RuntimeError{code, message} }

func BindDramaTaskTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding) error {
	if b.TaskID == "" || b.Generation < 1 || b.RoleRevision != 1 || len(b.InputDigest) != 64 || !json.Valid(b.Manifest) || b.ConfigurationID == "" || len(b.Resources) == 0 {
		return dramaStoreError("DRAMA_BINDING_INVALID", "任务缺少固定上下文、模型配置或合同绑定")
	}
	if e := drama.ValidateCommon("ContextManifest", b.Manifest); e != nil {
		return e
	}
	seen := map[string]bool{}
	for _, resource := range b.Resources {
		if resource.InputRefID == "" || seen[resource.InputRefID] || !json.Valid(resource.Data) || resource.Digest != dramaStoreDigest(resource.Data) {
			return dramaStoreError("DRAMA_CONTEXT_RESOURCE_INVALID", "固定资源身份重复或内容摘要不匹配")
		}
		seen[resource.InputRefID] = true
	}
	var taskRevision, planRevision int64
	if e := tx.QueryRow(ctx, `SELECT t.revision,p.revision FROM production_tasks t JOIN production_plans p ON p.id=t.plan_id JOIN production_task_runs g ON g.task_id=t.id AND g.generation=$2 WHERE t.id=$1`, b.TaskID, b.Generation).Scan(&taskRevision, &planRevision); e != nil {
		return e
	}
	if b.TaskRevision == 0 {
		b.TaskRevision = taskRevision
	}
	if b.PlanRevision == 0 {
		b.PlanRevision = planRevision
	}
	_, e := tx.Exec(ctx, `INSERT INTO drama_agent_task_bindings(task_id,generation,role_id,task_type,input_digest,binding) VALUES($1,$2,$3,$4,$5,$6)`, b.TaskID, b.Generation, b.RoleID, b.TaskType, b.InputDigest, marshal(b))
	return e
}

func (r *Repository) DramaContext(ctx context.Context, run Run) (DramaTaskBinding, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return DramaTaskBinding{}, e
	}
	defer tx.Rollback(ctx)
	b, e := r.dramaContextTx(ctx, tx, run)
	if e != nil {
		return b, e
	}
	return b, tx.Commit(ctx)
}

func (r *Repository) dramaContextTx(ctx context.Context, tx pgx.Tx, run Run) (DramaTaskBinding, error) {
	b := DramaTaskBinding{}
	d := run.ProductionDomain
	if d == nil || d.Kind != "drama-agents-v1" || d.SchemaVersion != 1 || d.ItemID != run.ProductionTaskID || d.Generation != run.ProductionGeneration {
		return b, dramaStoreError("DRAMA_BINDING_INVALID", "原任务不属于此岗位领域")
	}
	// Source mutation purges consumers while holding the workspace knowledge
	// lock. Acquire it before plan/project/Run locks in every original task path.
	if e := data.LockKnowledgeReferencesTx(ctx, tx, data.Principal{UserID: run.Scope.ActorID, WorkspaceID: run.Scope.WorkspaceID}); e != nil {
		return b, e
	}
	p, e := lockProduction(ctx, tx, d.InvocationID)
	if e != nil {
		return b, e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != d.Kind || p.DomainProfile.InvocationID != p.ID || invocationIdentity(p.Scope) != invocationIdentity(run.Scope) || p.Scope.ActorID != run.Scope.ActorID {
		return b, dramaStoreError("DRAMA_SCOPE_DENIED", "固定上下文只供原工程分支的原作者任务使用")
	}
	if e = productionAuthority(ctx, tx, p.Scope, run.Scope.ActorID, true); e != nil {
		return b, e
	}
	var raw, storedRun []byte
	var runID, control string
	var generation int
	e = tx.QueryRow(ctx, `SELECT b.binding,t.run_id,t.generation,t.control,r.data FROM drama_agent_task_bindings b JOIN production_tasks t ON t.id=b.task_id JOIN production_task_runs g ON g.task_id=b.task_id AND g.generation=b.generation JOIN runtime_runs r ON r.id=g.run_id WHERE b.task_id=$1 AND b.generation=$2 AND t.plan_id=$3 AND g.run_id=$4`, d.ItemID, d.Generation, p.ID, run.ID).Scan(&raw, &runID, &generation, &control, &storedRun)
	if e != nil {
		return b, e
	}
	if e = json.Unmarshal(raw, &b); e != nil {
		return b, e
	}
	var saved Run
	if e = json.Unmarshal(storedRun, &saved); e != nil {
		return b, e
	}
	if !dramaScopeMatches(saved.Scope, run.Scope) || !dramaJSONEqual(marshal(saved.Scope.ObjectIDs), marshal(run.Scope.ObjectIDs)) || !dramaJSONEqual(marshal(saved.Scope.AllowedTools), marshal(run.Scope.AllowedTools)) || saved.Scope.AllowGeneration != run.Scope.AllowGeneration {
		return b, dramaStoreError("DRAMA_SCOPE_DENIED", "调用不能替换已落库的对象或工具白名单")
	}
	if p.Control != "" || control != "" || runID != run.ID || generation != d.Generation || b.InputDigest != d.SourceDigest || b.TaskID != d.ItemID || b.Generation != d.Generation {
		return b, dramaStoreError("DRAMA_CONTEXT_STALE", "原代次、控制状态或输入向量已变化，未继续执行")
	}
	if e = checkCreativeTeamBindingTx(ctx, tx, run.Scope.WorkspaceID, b); e != nil {
		return b, e
	}
	if e = CheckDramaMemoryStateTx(ctx, tx, b.TaskID, b.Generation); e != nil {
		return b, e
	}
	if b.WritingPlan != nil {
		if len(run.Scope.ObjectIDs) != 1 {
			return b, invocationError("DRAMA_SCOPE_DENIED", "方案上下文必须固定原目标")
		}
		if e = validateWritingPlanPinTx(ctx, tx, run.Scope, p.ID, run.Scope.ObjectIDs[0], b.WritingPlan); e != nil {
			return b, e
		}
	}
	if len(run.Scope.ObjectIDs) != 1 {
		return b, invocationError("DRAMA_SCOPE_DENIED", "项目记忆只适用于单一原任务目标")
	}
	if e = ValidateDramaMemorySelectionsTx(ctx, tx, run.Scope, run.Scope.ObjectIDs[0], run.Goal, b.MemorySelections, b.CreativeTeam); e != nil {
		return b, e
	}
	if e = ValidateDramaKnowledgeSelectionsTx(ctx, tx, run.Scope, run.Scope.ObjectIDs[0], b.TaskType, run.Goal, b.KnowledgeSelections, b.CreativeTeam); e != nil {
		return b, e
	}
	// Validation holds the original project memory lock until this transaction
	// ends. A mutation may have committed while we waited for that lock; its
	// conservative project-wide invalidation can include another target whose
	// addition does not change this retrieval's narrower scope digest.
	if e = CheckDramaMemoryStateTx(ctx, tx, b.TaskID, b.Generation); e != nil {
		return b, e
	}
	// Cross-project frozen prose is available only while the complete selected
	// set is still current and authorized, including local tool reads between
	// provider calls. Historical Run/receipt projections remain unchanged.
	if b.StorySeries != nil {
		if e = r.checkStorySeriesContextTx(ctx, tx, run.Scope, run.Scope.ObjectIDs[0], b.StorySeries); e != nil {
			return b, e
		}
	}
	return b, nil
}

// ExecuteDramaTool encloses only bounded local operations. Its request row,
// proposal and final receipt commit atomically. A network call is forbidden in fn.
func (r *Repository) ExecuteDramaTool(ctx context.Context, run Run, step int, callID, operation string, args json.RawMessage, fn func(pgx.Tx, DramaTaskBinding) (json.RawMessage, error)) (json.RawMessage, error) {
	if callID == "" || len(callID) > 200 || len(operation) > 120 || !json.Valid(args) {
		return nil, dramaStoreError("DRAMA_TOOL_CALL_INVALID", "工具调用身份或参数不完整")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	b, e := r.dramaContextTx(ctx, tx, run)
	if e != nil {
		return nil, e
	}
	if !run.Scope.AllowsTool(operation) {
		return nil, dramaStoreError("DRAMA_TOOL_DENIED", "工具不属于本任务的固定白名单")
	}
	var attemptID string
	if e = tx.QueryRow(ctx, `SELECT operation_id FROM runtime_attempts WHERE run_id=$1 AND step=$2`, run.ID, step).Scan(&attemptID); e != nil {
		return nil, e
	}
	var value any
	if e = json.Unmarshal(args, &value); e != nil {
		return nil, e
	}
	digest := dramaStoreDigest(value)
	if digest == "" {
		return nil, dramaStoreError("DRAMA_DIGEST_INVALID", "工具参数不能稳定规范化")
	}
	var oldDigest, oldOperation, status string
	var result, storedError []byte
	e = tx.QueryRow(ctx, `SELECT args_digest,operation_id,status,result,error FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2 AND call_id=$3`, b.TaskID, b.Generation, callID).Scan(&oldDigest, &oldOperation, &status, &result, &storedError)
	if e == nil {
		if oldDigest != digest || oldOperation != operation {
			return nil, dramaStoreError("DRAMA_IDEMPOTENCY_CONFLICT", "同一工具调用身份不能更换参数")
		}
		if status == "failed" {
			var old RuntimeError
			if e = json.Unmarshal(storedError, &old); e != nil {
				return nil, e
			}
			if e = tx.Commit(ctx); e != nil {
				return nil, e
			}
			return nil, &old
		}
		if status == "pending" {
			return nil, dramaStoreError("DRAMA_TOOL_RECEIPT_PENDING", "原工具回执尚未完成，只能回读原身份")
		}
		return result, tx.Commit(ctx)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	var count int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM drama_agent_tool_calls WHERE task_id=$1 AND generation=$2`, b.TaskID, b.Generation).Scan(&count); e != nil {
		return nil, e
	}
	if max := b.Limits["maxToolCalls"]; max < 1 || count >= max {
		return nil, dramaStoreError("DRAMA_TOOL_LIMIT", "本任务工具调用上限已到")
	}
	_, e = tx.Exec(ctx, `INSERT INTO drama_agent_tool_calls(task_id,generation,call_id,operation_id,model_attempt_operation_id,args_digest,input_digest,request) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, b.TaskID, b.Generation, callID, operation, attemptID, digest, b.InputDigest, args)
	if e != nil {
		return nil, e
	}
	if _, e = tx.Exec(ctx, "SAVEPOINT drama_local_tool"); e != nil {
		return nil, e
	}
	result, e = fn(tx, b)
	if e == nil && (!json.Valid(result) || len(result) > 256*1024) {
		e = dramaStoreError("DRAMA_TOOL_RESULT_INVALID", "工具结果超限或不是完整JSON")
	}
	if e != nil {
		if _, rollback := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT drama_local_tool"); rollback != nil {
			return nil, rollback
		}
		failure := &RuntimeError{"DRAMA_TOOL_FAILED", "本地工具失败，原调用回执已保留"}
		var known *RuntimeError
		if errors.As(e, &known) {
			failure = known
		}
		if _, save := tx.Exec(ctx, `UPDATE drama_agent_tool_calls SET status='failed',error=$4,completed_at=now() WHERE task_id=$1 AND generation=$2 AND call_id=$3`, b.TaskID, b.Generation, callID, marshal(failure)); save != nil {
			return nil, save
		}
		if commit := tx.Commit(ctx); commit != nil {
			return nil, commit
		}
		return nil, failure
	}
	_, e = tx.Exec(ctx, `UPDATE drama_agent_tool_calls SET status='succeeded',result=$4,completed_at=now() WHERE task_id=$1 AND generation=$2 AND call_id=$3`, b.TaskID, b.Generation, callID, result)
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return result, nil
}

func (r *Repository) SaveDramaProposalTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding, callID, operation string, payload json.RawMessage) (string, error) {
	if err := CheckDramaMemoryStateTx(ctx, tx, b.TaskID, b.Generation); err != nil {
		return "", err
	}
	if !json.Valid(payload) {
		return "", dramaStoreError("DRAMA_PROPOSAL_INVALID", "提案不是完整JSON")
	}
	id := dramaStoreID(b.TaskID, fmt.Sprint(b.Generation), callID)
	digest := dramaStoreDigest(json.RawMessage(payload))
	var old string
	e := tx.QueryRow(ctx, `SELECT payload_digest FROM drama_agent_proposals WHERE id=$1`, id).Scan(&old)
	if e == nil {
		if old != digest {
			return "", dramaStoreError("DRAMA_IDEMPOTENCY_CONFLICT", "原提案身份不能更换内容")
		}
		return id, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return "", e
	}
	_, e = tx.Exec(ctx, `INSERT INTO drama_agent_proposals(id,task_id,generation,call_id,operation_id,input_digest,payload,payload_digest) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, b.TaskID, b.Generation, callID, operation, b.InputDigest, payload, digest)
	return id, e
}

func (r *Repository) SaveDramaFinalResult(ctx context.Context, run Run, step int, raw json.RawMessage) (string, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return "", e
	}
	defer tx.Rollback(ctx)
	b, e := r.dramaContextTx(ctx, tx, run)
	if e != nil {
		return "", e
	}
	if e = validateWritingPlanReadsTx(ctx, tx, b); e != nil {
		return "", e
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1 AND step=$2)`, run.ID, step).Scan(&exists); e != nil {
		return "", e
	}
	if !exists {
		return "", dramaStoreError("DRAMA_MODEL_RECEIPT_MISSING", "最终回复缺少真实模型步")
	}
	if isPrivateCreativeTextTask(b.TaskType) {
		var final drama.RoleResult
		if e = drama.StrictDecode(raw, &final); e != nil {
			return "", e
		}
		if final.InputDigest != b.InputDigest || final.TaskType != b.TaskType {
			return "", invocationError("DRAMA_INPUT_DIGEST_MISMATCH", "最终结果不属于本任务")
		}
		if e = drama.ValidatePayload(b.TaskType, raw); e != nil {
			return "", e
		}
		if isSpecialtyTask(b.TaskType) {
			e = validateDramaSpecialtyFinalTx(ctx, tx, b, final.Payload)
		} else {
			e = validateProfessionalFinalTx(ctx, tx, b, final.Payload)
		}
		if e != nil {
			return "", e
		}
	}
	id, e := r.SaveDramaProposalTx(ctx, tx, b, "final-result", "drama.role.result", raw)
	if e != nil {
		return "", e
	}
	return id, tx.Commit(ctx)
}

func (r *Repository) DramaFinalResult(ctx context.Context, run Run) (json.RawMessage, error) {
	var raw []byte
	e := r.Pool.QueryRow(ctx, `SELECT p.payload FROM drama_agent_proposals p JOIN production_task_runs g ON g.task_id=p.task_id AND g.generation=p.generation WHERE g.run_id=$1 AND p.operation_id='drama.role.result'`, run.ID).Scan(&raw)
	return raw, e
}

// canonical request identity never includes client-chosen actor or scope.
func dramaCommandReplayTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, command, method string, input any) (json.RawMessage, bool, error) {
	if _, e := uuid.Parse(command); e != nil {
		return nil, false, dramaStoreError("DRAMA_COMMAND_INVALID", "命令必须有稳定UUID")
	}
	var actor, oldMethod, digest string
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT actor_id,method,request_hash,receipt FROM drama_agent_commands WHERE command_id=$1`, command).Scan(&actor, &oldMethod, &digest, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if e != nil {
		return nil, false, e
	}
	if actor != p.Scope.ActorID || oldMethod != method || digest != dramaStoreDigest(input) {
		return nil, false, dramaStoreError("DRAMA_IDEMPOTENCY_CONFLICT", "同一命令不能更换作者、用途或参数")
	}
	return raw, true, nil
}
func saveDramaCommandTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, command, method string, input, receipt any) error {
	_, e := tx.Exec(ctx, `INSERT INTO drama_agent_commands(command_id,plan_id,actor_id,method,request_hash,request,receipt) VALUES($1,$2,$3,$4,$5,$6,$7)`, command, p.ID, p.Scope.ActorID, method, dramaStoreDigest(input), marshal(input), marshal(receipt))
	return e
}
func dramaScopeMatches(a, b Scope) bool {
	return a.WorkspaceID == b.WorkspaceID && a.ProjectID == b.ProjectID && a.BranchID == b.BranchID && a.ActorID == b.ActorID
}
func dramaFindResource(b DramaTaskBinding, kind, id, digest string) bool {
	for _, v := range b.Resources {
		if v.Kind == kind && v.ID == id && v.Digest == digest {
			return true
		}
	}
	return false
}
func dramaJSONEqual(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && bytes.Equal(marshal(x), marshal(y))
}
func dramaNonempty(v []string) bool {
	for _, s := range v {
		if strings.TrimSpace(s) == "" {
			return false
		}
	}
	return len(v) > 0
}
