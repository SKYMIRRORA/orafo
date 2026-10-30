package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

func isProfessionalTask(taskType string) bool { _, ok := drama.ProfessionalTask(taskType); return ok }

const professionalHandoffProducer = "professional.episode_writer"
const professionalHandoffRecipient = "professional.script_reviewer"

// The artifact is the original immutable reference. Its task, generation and
// Run remain in the existing Production ledger, not a parallel handoff ledger.
func professionalCandidateResourceTx(ctx context.Context, tx pgx.Tx, scope Scope, planID, target, artifactID string) (DramaFrozenResource, error) {
	// Project-wide invalidation must win even when the retrieval itself only
	// covered another target. Read original producer flags after this lock.
	if err := lockMemoryProjectTx(ctx, tx, scope.WorkspaceID, scope.ProjectID); err != nil {
		return DramaFrozenResource{}, err
	}
	var taskID, runID string
	var generation int
	var raw, bindingRaw, specRaw, frozenRaw []byte
	err := tx.QueryRow(ctx, `SELECT a.task_id,a.generation,a.run_id,a.report,b.binding,g.spec,g.frozen
		FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id
		JOIN production_plans p ON p.id=t.plan_id
		JOIN production_task_runs g ON g.task_id=t.id AND g.generation=a.generation AND g.run_id=a.run_id
		JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=a.generation
		JOIN runtime_runs r ON r.id=a.run_id
		WHERE a.id=$1 AND p.id=$2 AND p.workspace_id=$3 AND p.project_id=$4 AND p.branch_id=$5 AND p.actor_id=$6
		AND a.generation=t.generation AND a.run_id=t.run_id AND a.kind='drama.role.result'
		AND a.contract_passed AND a.disposition IN('delivered','accepted')
		AND t.state IN('delivered','accepted') AND t.control='' AND r.state='succeeded'
		AND r.workspace_id=p.workspace_id AND r.project_id=p.project_id AND r.actor_id=p.actor_id
		AND b.task_type=$7`, artifactID, planID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, professionalHandoffProducer).Scan(&taskID, &generation, &runID, &raw, &bindingRaw, &specRaw, &frozenRaw)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return DramaFrozenResource{}, err
		}
		return DramaFrozenResource{}, invocationError("DRAMA_CANDIDATE_UNAVAILABLE", "需要同一作者、计划、目标的当前专业分集编剧真实候选")
	}
	var producer DramaTaskBinding
	var spec ProductionTaskSpec
	var frozen ProductionFrozen
	var report drama.RoleResult
	if json.Unmarshal(bindingRaw, &producer) != nil || json.Unmarshal(specRaw, &spec) != nil || json.Unmarshal(frozenRaw, &frozen) != nil ||
		producer.TaskID != taskID || producer.Generation != generation || producer.TaskType != professionalHandoffProducer || producer.RoleID != "episode_writer" ||
		producer.CreativeTeam == nil || producer.CreativeTeam.Legacy || spec.TargetObjectID != target ||
		drama.StrictDecode(raw, &report) != nil || report.TaskType != producer.TaskType || report.InputDigest != producer.InputDigest || drama.ValidatePayload(producer.TaskType, raw) != nil {
		return DramaFrozenResource{}, invocationError("DRAMA_HANDOFF_CONTRACT_FAILED", "原候选的专业类型、目标、代次或完整产物合同不符")
	}
	fresh, sources, err := dramaTaskSourceResourcesTx(ctx, tx, scope, target, frozen.ObjectRevision, producer.TaskType)
	if err != nil {
		return DramaFrozenResource{}, err
	}
	originals, err := professionalReadSources(producer)
	if err != nil {
		return DramaFrozenResource{}, err
	}
	original, exists := originals["professional-source"]
	if !sameProductionSource(fresh, frozen) || !exists || len(sources) != 1 || dramaHash(sources[0]) != dramaHash(original) {
		return DramaFrozenResource{}, invocationError("DRAMA_SOURCE_CONFLICT", "原编剧依据的正文或保护项已换版；原候选只保历史")
	}
	if producer.MemoryInvalidated || producer.MemoryPayloadDeleted || producer.KnowledgeInvalidated || producer.KnowledgePayloadDeleted {
		return DramaFrozenResource{}, invocationError("DRAMA_CANDIDATE_STALE", "原候选使用的记忆或知识已失效；不能签发新的审阅输入")
	}
	if pending, err := invocationUnresolved(ctx, tx, runID); err != nil {
		return DramaFrozenResource{}, err
	} else if pending {
		return DramaFrozenResource{}, invocationError("DRAMA_ORIGINAL_UNRESOLVED", "原编剧请求未核明，仅可恢复原身份")
	}
	var finalExists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2 AND operation_id='drama.role.result' AND input_digest=$3 AND payload=$4::jsonb)`, taskID, generation, producer.InputDigest, raw).Scan(&finalExists); err != nil {
		return DramaFrozenResource{}, err
	}
	if !finalExists {
		return DramaFrozenResource{}, invocationError("DRAMA_HANDOFF_CONTRACT_FAILED", "原候选缺少同一运行的完整最终产物回执")
	}
	if err = validateProfessionalFinalTx(ctx, tx, producer, report.Payload); err != nil {
		return DramaFrozenResource{}, err
	}
	return DramaFrozenResource{InputRefID: "candidate-source", Kind: "production_artifact", ID: artifactID, Revision: int64(generation), Digest: dramaHash(json.RawMessage(raw)), Data: raw}, nil
}

// The registered review pair and the original receipt-scoped rework adapter
// share the same validated source index. Findings and rework receipts retain
// their existing metadata tools; they are not additional read authorities.
func professionalReadSources(binding DramaTaskBinding) (map[string]DramaFrozenResource, error) {
	refs := map[string]DramaFrozenResource{}
	seen := map[string]bool{}
	for _, source := range binding.Resources {
		if seen[source.InputRefID] || !json.Valid(source.Data) || source.Digest != dramaHash(json.RawMessage(source.Data)) {
			return nil, invocationError("DRAMA_RESOURCE_INVALID", "固定来源重复或完整摘要不符")
		}
		seen[source.InputRefID] = true
		if source.Kind == "drama_finding" && (binding.TaskType == professionalReviewerTask || binding.TaskType == professionalWriterTask) || source.Kind == "rework_plan" && binding.TaskType == professionalWriterTask {
			continue
		}
		if !professionalReadableResource(binding, source) {
			return nil, invocationError("DRAMA_RESOURCE_DENIED", "专业来源未绑定到本代原稿、独审候选或原问题返工")
		}
		if source.InputRefID == "candidate-source" || source.InputRefID == "professional-previous" {
			var report drama.RoleResult
			if !domain.ValidID(source.ID) || source.Revision < 1 || drama.StrictDecode(source.Data, &report) != nil || report.TaskType != professionalHandoffProducer || !domain.ValidSHA256(report.InputDigest) || drama.ValidatePayload(report.TaskType, source.Data) != nil {
				return nil, invocationError("DRAMA_HANDOFF_CONTRACT_FAILED", "专业文字来源必须是原分集编剧完整候选")
			}
		}
		refs[source.InputRefID] = source
	}
	if _, ok := refs["professional-source"]; !ok {
		return nil, invocationError("DRAMA_RESOURCE_INVALID", "缺少专业原始资料")
	}
	return refs, nil
}

// Settlement and explicit Production controls must compare the same registered
// source projection used at preparation and every provider send gate.
func professionalTaskFrozenTx(ctx context.Context, tx pgx.Tx, plan ProductionPlan, task ProductionTask) (ProductionFrozen, bool, error) {
	if plan.DomainProfile == nil || plan.DomainProfile.Kind != drama.Profile {
		return ProductionFrozen{}, false, nil
	}
	var taskType string
	var raw []byte
	err := tx.QueryRow(ctx, `SELECT task_type,binding FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, task.ID, task.Generation).Scan(&taskType, &raw)
	if err != nil {
		return ProductionFrozen{}, true, err
	}
	var binding DramaTaskBinding
	if err := json.Unmarshal(raw, &binding); err != nil {
		return ProductionFrozen{}, true, err
	}
	if binding.WritingPlan != nil {
		if err := validateWritingPlanPinTx(ctx, tx, plan.Scope, plan.ID, task.Spec.TargetObjectID, binding.WritingPlan); err != nil {
			return ProductionFrozen{}, true, err
		}
	}
	if !isPrivateCreativeTextTask(taskType) {
		return ProductionFrozen{}, false, nil
	}
	for _, resource := range binding.Resources {
		if resource.Kind != "production_artifact" {
			continue
		}
		purpose, err := dramaResourcePurpose(binding, resource.ID, resource.Digest)
		if err != nil {
			return ProductionFrozen{}, true, err
		}
		if err = validateProfessionalHandoffTx(ctx, tx, plan.Scope, plan.ID, task.Spec.TargetObjectID, binding, resource.ID, purpose); err != nil {
			return ProductionFrozen{}, true, err
		}
	}
	frozen, _, err := dramaTaskSourceResourcesTx(ctx, tx, plan.Scope, task.Spec.TargetObjectID, task.Frozen.ObjectRevision, taskType, dramaSpecialtySelectionFor(binding))
	return frozen, true, err
}

func (r *Repository) freezeProfessionalControlTx(ctx context.Context, tx pgx.Tx, plan ProductionPlan, task ProductionTask) (ProductionFrozen, error) {
	if frozen, handled, err := professionalTaskFrozenTx(ctx, tx, plan, task); handled {
		return frozen, err
	}
	return r.freezeProduction(ctx, tx, plan.Scope, task.Spec)
}

// Rechecked after Meter admission, immediately before a new provider request.
// Original settled/unknown attempts still recover through their existing path.
func (a *Activities) guardProfessionalProvider(ctx context.Context, run Run) error {
	var taskType string
	var raw []byte
	var privatePlan bool
	if err := a.Repo.Pool.QueryRow(ctx, `SELECT b.task_type,b.binding,EXISTS(SELECT 1 FROM production_tasks other JOIN drama_agent_task_bindings original ON original.task_id=other.id WHERE other.plan_id=t.plan_id AND `+privateDramaTaskSQL("original")+` AND NOT(original.task_type IN('professional.episode_writer','professional.script_reviewer') AND COALESCE(original.binding->>'ordinaryWritingWorkflow','0')='1')) FROM drama_agent_task_bindings b JOIN production_tasks t ON t.id=b.task_id WHERE b.task_id=$1 AND b.generation=$2`, run.ProductionTaskID, run.ProductionGeneration).Scan(&taskType, &raw, &privatePlan); err != nil {
		return err
	}
	if !privatePlan && !isPrivateCreativeTextTask(taskType) {
		return nil
	}
	var binding DramaTaskBinding
	if !privatePlan && json.Unmarshal(raw, &binding) == nil && ordinaryProfessionalBinding(binding) {
		return nil
	}
	if a.DramaDeveloperAuthorize == nil {
		return invocationError("AUTH_REVOKED", "专业岗位派发需要当前开发者授权")
	}
	return a.DramaDeveloperAuthorize(ctx, run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID)
}

// Source material is frozen from the actual scoped object, independently of the
// author's goal. Metadata describes an asset; it never claims a media observation.
func dramaTaskSourceResourcesTx(ctx context.Context, tx pgx.Tx, scope Scope, target string, expected int64, taskType string, specialty ...*DramaSpecialtySelection) (ProductionFrozen, []DramaFrozenResource, error) {
	if isSpecialtyTask(taskType) {
		if len(specialty) != 1 {
			return ProductionFrozen{}, nil, invocationError("DRAMA_SPECIALTY_REQUIRED", "专项缺少本代原选择")
		}
		return dramaSpecialtySourceResourcesTx(ctx, tx, scope, target, expected, taskType, specialty[0])
	}
	if !isProfessionalTask(taskType) {
		return dramaSourceResourcesTx(ctx, tx, scope, target, expected)
	}
	var locked string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 FOR SHARE`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&locked); err != nil {
		return ProductionFrozen{}, nil, invocationError("DRAMA_SCOPE_DENIED", "目标不在当前工程与分支")
	}
	frozen, err := freezeProduction(ctx, tx, scope, ProductionTaskSpec{TargetObjectID: target})
	if err != nil {
		return frozen, nil, err
	}
	if frozen.ObjectRevision != expected {
		return frozen, nil, invocationError("DRAMA_SOURCE_CONFLICT", "目标已换版，请重新准备")
	}
	var text string
	if err = tx.QueryRow(ctx, `SELECT cc.text FROM creative_entities e `+canvasEntityContentJoinSQL+` WHERE e.id::text=$1 AND e.workspace_id::text=$2 AND e.project_id::text=$3 AND e.branch_id::text=$4`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&text); err != nil {
		return frozen, nil, err
	}
	frozen.Content = text
	// Preserve registered decimals/large numbers as their exact PostgreSQL JSON
	// text. The fixed-input identity accepts safe integers, so never round source
	// facts to fit it or silently produce an empty digest for legal metadata.
	var properties, constraints []byte
	if err = tx.QueryRow(ctx, `SELECT properties FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&properties); err != nil {
		return frozen, nil, err
	}
	if err = tx.QueryRow(ctx, `SELECT COALESCE(jsonb_agg(to_jsonb(c) ORDER BY c.id),'[]') FROM constraints c WHERE workspace_id::text=$1 AND project_id::text=$2 AND branch_id::text=$3 AND entity_id::text=$4 AND enabled`, scope.WorkspaceID, scope.ProjectID, scope.BranchID, target).Scan(&constraints); err != nil {
		return frozen, nil, err
	}
	hasProperties := len(frozen.Properties) > 0
	frozen.Properties = map[string]any{"registeredMetadataJson": string(properties)}
	frozen.Constraints = []map[string]any{{"kind": "registered_constraints_json", "json": string(constraints)}}
	data := map[string]any{"entityId": target, "revision": expected, "title": frozen.Title, "type": frozen.Type, "text": text, "registeredPropertiesJson": string(properties), "registeredConstraintsJson": string(constraints), "observation": "text_and_registered_metadata_only"}
	var document []byte
	err = tx.QueryRow(ctx, `SELECT document FROM script_documents WHERE entity_id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 FOR SHARE`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&document)
	if err == nil {
		data["scriptDocumentJson"] = string(document)
		var doc domain.ScriptDocument
		if err = json.Unmarshal(document, &doc); err != nil {
			return frozen, nil, err
		}
		var scriptID string
		if err = tx.QueryRow(ctx, `SELECT id::text FROM script_documents WHERE entity_id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&scriptID); err != nil {
			return frozen, nil, err
		}
		storyContext, contextErr := dramaStoryContextTx(ctx, tx, scope, doc, scriptID)
		if contextErr != nil {
			return frozen, nil, contextErr
		}
		if storyContext != nil {
			data["storyStateContext"] = storyContext
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return frozen, nil, err
	}
	if strings.TrimSpace(text) == "" && len(document) == 0 && !hasProperties {
		return frozen, nil, invocationError("DRAMA_SOURCE_REQUIRED", "请先在工程添加实际正文或对象资料；任务要求不能代替来源")
	}
	raw := marshal(data)
	if len(raw) > 64<<10 {
		return frozen, nil, invocationError("DRAMA_SOURCE_TOO_LARGE", "完整输入超过64KiB；请明确缩小源范围后再准备，系统未截断")
	}
	digest, err := drama.Digest(json.RawMessage(raw))
	if err != nil {
		return frozen, nil, invocationError("DRAMA_SOURCE_INVALID", "完整来源无法建立稳定输入摘要，请核对实际资料")
	}
	return frozen, []DramaFrozenResource{{InputRefID: "professional-source", Kind: "entity", ID: target, Revision: expected, Digest: digest, Data: raw}}, nil
}

type professionalRead struct {
	StorySeriesContext *DramaStorySeriesContext `json:"storySeriesContext,omitempty"`
	InputRefID         string                   `json:"inputRefId"`
	SourceDigest       string                   `json:"sourceDigest"`
	Data               json.RawMessage          `json:"data"`
	Coverage           struct {
		ReadReceiptID string `json:"readReceiptId"`
		Complete      bool   `json:"complete"`
	} `json:"coverage"`
}

func dramaProfessionalRead(binding DramaTaskBinding, args json.RawMessage, callID string) (json.RawMessage, error) {
	var in struct {
		InputRefID string `json:"inputRefId"`
	}
	if err := drama.StrictDecode(args, &in); err != nil {
		return nil, err
	}
	if !isProfessionalTask(binding.TaskType) || binding.CreativeTeam == nil || binding.CreativeTeam.Legacy {
		return nil, invocationError("DRAMA_TEAM_REQUIRED", "专业任务必须使用明确启用的固定岗位配置")
	}
	refs, err := professionalReadSources(binding)
	if err != nil {
		return nil, err
	}
	if source, ok := refs[in.InputRefID]; ok {
		out := professionalRead{InputRefID: source.InputRefID, SourceDigest: source.Digest, Data: source.Data}
		if source.InputRefID == "professional-source" {
			out.StorySeriesContext = binding.StorySeries
		}
		out.Coverage.ReadReceiptID = callID
		out.Coverage.Complete = true
		return marshal(out), nil
	}
	return nil, invocationError("DRAMA_RESOURCE_DENIED", "仅可读取本次固定输入")
}

func validateProfessionalEvidence(binding DramaTaskBinding, payload json.RawMessage, receipts []json.RawMessage) error {
	if !isProfessionalTask(binding.TaskType) || binding.CreativeTeam == nil || binding.CreativeTeam.Legacy {
		return invocationError("DRAMA_TEAM_REQUIRED", "专业任务必须固定明确启用的岗位配置")
	}
	var in struct {
		Evidence struct {
			SourceRefIDs   []string `json:"sourceRefIds"`
			ReadReceiptIDs []string `json:"readReceiptIds"`
		} `json:"evidence"`
	}
	if err := json.Unmarshal(payload, &in); err != nil {
		return err
	}
	refs := map[string]string{}
	reads := map[string]string{}
	sources, err := professionalReadSources(binding)
	if err != nil {
		return err
	}
	for id, source := range sources {
		refs[id] = source.Digest
	}
	for _, raw := range receipts {
		var read professionalRead
		if json.Unmarshal(raw, &read) != nil || !read.Coverage.Complete || refs[read.InputRefID] == "" || refs[read.InputRefID] != read.SourceDigest || read.Coverage.ReadReceiptID == "" || reads[read.Coverage.ReadReceiptID] != "" || dramaHash(read.Data) != read.SourceDigest {
			return invocationError("DRAMA_READ_RECEIPT_INVALID", "专业读取回执与本代固定来源不符")
		}
		reads[read.Coverage.ReadReceiptID] = read.InputRefID
	}
	if len(refs) == 0 || len(in.Evidence.SourceRefIDs) != len(refs) || len(in.Evidence.ReadReceiptIDs) < len(refs) {
		return invocationError("DRAMA_READ_REQUIRED", "结果必须引用实际读取的固定来源和原回执")
	}
	seen := map[string]bool{}
	for _, id := range in.Evidence.SourceRefIDs {
		if seen[id] || refs[id] == "" {
			return invocationError("DRAMA_READ_REQUIRED", "结果须逐项引用本代全部固定来源，不能重复或借用其他来源")
		}
		seen[id] = true
	}
	seen = map[string]bool{}
	covered := map[string]bool{}
	for _, id := range in.Evidence.ReadReceiptIDs {
		if seen[id] || refs[reads[id]] == "" {
			return invocationError("DRAMA_READ_REQUIRED", "结果引用了未读取、重复或其他代次回执")
		}
		seen[id] = true
		covered[reads[id]] = true
	}
	if len(covered) != len(refs) {
		return invocationError("DRAMA_READ_REQUIRED", "结果缺少本次候选或旧产物的真实读取回执")
	}
	if err := validateProfessionalCandidateReview(binding, payload); err != nil {
		return err
	}
	if err := validateProfessionalReworkLocality(binding, payload); err != nil {
		return err
	}
	var document any
	if err := json.Unmarshal(payload, &document); err != nil {
		return err
	}
	return validateProfessionalSourceRefs(document, refs)
}

// Domain sections cannot smuggle additional claimed sources beside evidence.
// Ordinary creative identifiers remain proposals; only source-reference fields
// make a claim about the admitted, actually read source registry.
func validateProfessionalSourceRefs(value any, refs map[string]string) error {
	switch v := value.(type) {
	case map[string]any:
		for key, child := range v {
			if key == "sourceRefId" {
				id, ok := child.(string)
				if !ok || refs[id] == "" {
					return invocationError("DRAMA_SOURCE_REFERENCE_INVALID", "专业结果引用了未登记或未读取的来源")
				}
			}
			if key == "sourceRefIds" {
				ids, ok := child.([]any)
				if !ok {
					return invocationError("DRAMA_SOURCE_REFERENCE_INVALID", "来源引用必须为登记来源列表")
				}
				for _, item := range ids {
					id, ok := item.(string)
					if !ok || refs[id] == "" {
						return invocationError("DRAMA_SOURCE_REFERENCE_INVALID", "专业结果引用了未登记或未读取的来源")
					}
				}
			}
			if err := validateProfessionalSourceRefs(child, refs); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range v {
			if err := validateProfessionalSourceRefs(child, refs); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateProfessionalFinalTx(ctx context.Context, tx pgx.Tx, binding DramaTaskBinding, payload json.RawMessage) error {
	definition, ok := drama.ProfessionalTask(binding.TaskType)
	if !ok {
		return nil
	}
	var exists bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2 AND operation_id=$3 AND input_digest=$4 AND payload=$5::jsonb)`, binding.TaskID, binding.Generation, "drama.professional."+definition.RoleID+".submit", binding.InputDigest, payload).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return invocationError("DRAMA_SUBMISSION_REQUIRED", "最终结果须与本代已经提交的专业产物逐项一致")
	}
	return nil
}
