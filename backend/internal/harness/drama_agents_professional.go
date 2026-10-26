package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/drama"
)

func isProfessionalTask(taskType string) bool { _, ok := drama.ProfessionalTask(taskType); return ok }

// Settlement and explicit Production controls must compare the same registered
// source projection used at preparation and every provider send gate.
func professionalTaskFrozenTx(ctx context.Context, tx pgx.Tx, plan ProductionPlan, task ProductionTask) (ProductionFrozen, bool, error) {
	if plan.DomainProfile == nil || plan.DomainProfile.Kind != drama.Profile {
		return ProductionFrozen{}, false, nil
	}
	var taskType string
	err := tx.QueryRow(ctx, `SELECT task_type FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, task.ID, task.Generation).Scan(&taskType)
	if err != nil {
		return ProductionFrozen{}, true, err
	}
	if !isProfessionalTask(taskType) {
		return ProductionFrozen{}, false, nil
	}
	frozen, _, err := dramaTaskSourceResourcesTx(ctx, tx, plan.Scope, task.Spec.TargetObjectID, task.Frozen.ObjectRevision, taskType)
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
	if err := a.Repo.Pool.QueryRow(ctx, `SELECT task_type FROM drama_agent_task_bindings WHERE task_id=$1 AND generation=$2`, run.ProductionTaskID, run.ProductionGeneration).Scan(&taskType); err != nil {
		return err
	}
	if !isProfessionalTask(taskType) {
		return nil
	}
	if a.DramaDeveloperAuthorize == nil {
		return invocationError("AUTH_REVOKED", "专业岗位派发需要当前开发者授权")
	}
	return a.DramaDeveloperAuthorize(ctx, run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID)
}

// Source material is frozen from the actual scoped object, independently of the
// author's goal. Metadata describes an asset; it never claims a media observation.
func dramaTaskSourceResourcesTx(ctx context.Context, tx pgx.Tx, scope Scope, target string, expected int64, taskType string) (ProductionFrozen, []DramaFrozenResource, error) {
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
	InputRefID   string          `json:"inputRefId"`
	SourceDigest string          `json:"sourceDigest"`
	Data         json.RawMessage `json:"data"`
	Coverage     struct {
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
	for _, source := range binding.Resources {
		if source.InputRefID != in.InputRefID || !professionalReadableResource(binding, source) {
			continue
		}
		if !json.Valid(source.Data) || source.Digest != dramaHash(json.RawMessage(source.Data)) {
			return nil, invocationError("DRAMA_RESOURCE_INVALID", "固定来源摘要不符")
		}
		out := professionalRead{InputRefID: source.InputRefID, SourceDigest: source.Digest, Data: source.Data}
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
	for _, source := range binding.Resources {
		if professionalReadableResource(binding, source) {
			refs[source.InputRefID] = source.Digest
		}
	}
	for _, raw := range receipts {
		var read professionalRead
		if json.Unmarshal(raw, &read) != nil || !read.Coverage.Complete || refs[read.InputRefID] != read.SourceDigest || read.Coverage.ReadReceiptID == "" {
			return invocationError("DRAMA_READ_RECEIPT_INVALID", "专业读取回执与本代固定来源不符")
		}
		reads[read.Coverage.ReadReceiptID] = read.InputRefID
	}
	if len(refs) == 0 || len(in.Evidence.SourceRefIDs) != len(refs) || len(in.Evidence.ReadReceiptIDs) == 0 {
		return invocationError("DRAMA_READ_REQUIRED", "结果必须引用实际读取的固定来源和原回执")
	}
	seen := map[string]bool{}
	for _, id := range in.Evidence.SourceRefIDs {
		if refs[id] == "" || seen[id] {
			return invocationError("DRAMA_READ_REQUIRED", "结果须逐项引用本次全部固定专业来源")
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
