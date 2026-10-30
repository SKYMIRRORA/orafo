package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/drama"
)

func validateDramaSpecialtyRequest(in DramaPrepareRequest) error {
	if err := validateDramaSpecialtySelection(in.TaskType, in.SpecialtySelection); err != nil {
		return err
	}
	if !isSpecialtyTask(in.TaskType) {
		return nil
	}
	// A new preparation must choose the installed immutable revision. Runtime
	// source rechecks validate the original stored profile instead of resolving
	// its prose from the newest installed catalog.
	if _, err := resolveDramaSpecialtyContext(in.TaskType, in.SpecialtySelection); err != nil {
		return err
	}
	if in.PlanID != "" || in.PlanSelection != nil || in.TeamRecipeSelection != nil || in.StorySeriesSelection != nil || in.WritingPlanContext != nil || in.MemoryRetrieval != nil || in.KnowledgePreview != nil || in.CandidateArtifactID != "" || in.ReplaceTaskID != "" || in.ReworkReceiptID != "" || len(in.RecheckFindingIDs) > 0 {
		return invocationError("DRAMA_SPECIALTY_COMBINATION_UNSUPPORTED", "专项须单独明确准备与确认；不会借用团队、交接、知识或原任务权限")
	}
	return nil
}
func dramaSpecialtySelectionFor(b DramaTaskBinding) *DramaSpecialtySelection {
	if b.Specialty == nil {
		return nil
	}
	return &b.Specialty.Selection
}
func resolveCreativeTeamForTaskTx(ctx context.Context, tx pgx.Tx, workspace, role, taskType string, recipe *creativeteam.RuntimeSelection) (creativeteam.RuntimeBinding, error) {
	if isSpecialtyTask(taskType) {
		if recipe != nil {
			return creativeteam.RuntimeBinding{}, invocationError("DRAMA_SPECIALTY_COMBINATION_UNSUPPORTED", "专项未登记团队配方组合")
		}
		return data.ResolveSpecialtyCreativeTeamRuntimeTx(ctx, tx, workspace, role, taskType)
	}
	return data.ResolveSelectedCreativeTeamRuntimeTx(ctx, tx, workspace, role, taskType, recipe)
}
func decorateDramaSpecialtyPolicy(policy *DramaPreparePolicy, scope Scope, specialty *DramaSpecialtyContext) {
	if specialty == nil {
		return
	}
	ref := specialty.Profile.Ref
	policy.SpecialtyProfileRef = &ref
	policy.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "disabled"}
	policy.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "disabled"}
	policy.PolicyDigest = ""
	policy.PolicyDigest = dramaHash(map[string]any{"scope": invocationIdentity(scope), "policy": policy})
}
func dramaSpecialtyContextCost(c *DramaSpecialtyContext, taskType string) int {
	if c == nil {
		return 0
	}
	task, _ := drama.SpecialtyTask(taskType)
	return len(c.Profile.Profile.ProfessionalPrompt) + len(marshal(c.Profile.Profile.QualityChecklist)) + len(task.Instructions) + len(marshal(task.PayloadSchema)) + len(creativeteam.PublicPolicy)
}
func checkDramaSpecialtyBinding(b DramaTaskBinding) error {
	if !isSpecialtyTask(b.TaskType) {
		if b.Specialty != nil {
			return invocationError("DRAMA_SPECIALTY_INVALID", "原普通任务不能夹带专项")
		}
		return nil
	}
	if b.Specialty == nil || b.CreativeTeam == nil || b.CreativeTeam.Legacy || b.CreativeTeam.RecipeRef != nil || len(b.MemorySelections) > 0 || len(b.KnowledgeSelections) > 0 || b.WritingPlan != nil || b.StorySeries != nil {
		return invocationError("DRAMA_SPECIALTY_INVALID", "专项缺原固定绑定或夹带未登记上下文")
	}
	if err := creativeteam.CheckSpecialtyBinding(&b.Specialty.Profile, b.TaskType, b.RoleID); err != nil {
		return invocationError("DRAMA_SPECIALTY_INVALID", err.Error())
	}
	if b.Specialty.Selection.ProfileRef != b.Specialty.Profile.Ref {
		return invocationError("DRAMA_SPECIALTY_INVALID", "专项原选择与固定快照不同")
	}
	return nil
}

func (r *Repository) DramaSpecialtyPreparePolicy(ctx context.Context, scope Scope, target, taskType string, selection *DramaSpecialtySelection) (DramaPreparePolicy, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return DramaPreparePolicy{}, err
	}
	defer tx.Rollback(ctx)
	out, err := resolveDramaSpecialtyPreparePolicyTx(ctx, tx, scope, target, taskType, selection)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}
func resolveDramaSpecialtyPreparePolicyTx(ctx context.Context, tx pgx.Tx, scope Scope, target, taskType string, selection *DramaSpecialtySelection) (DramaPreparePolicy, error) {
	task, err := drama.Task(taskType)
	if err != nil {
		return DramaPreparePolicy{}, err
	}
	profile, err := resolveDramaSpecialtyContext(taskType, selection)
	if err != nil || profile == nil {
		if err == nil {
			err = invocationError("DRAMA_SPECIALTY_REQUIRED", "须明确选择专项")
		}
		return DramaPreparePolicy{}, err
	}
	if err = productionAuthority(ctx, tx, scope, scope.ActorID, true); err != nil {
		return DramaPreparePolicy{}, err
	}
	var revision int64
	if err = tx.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 FOR SHARE`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&revision); err != nil {
		return DramaPreparePolicy{}, err
	}
	if _, _, err = dramaSpecialtySourceResourcesTx(ctx, tx, scope, target, revision, taskType, selection); err != nil {
		return DramaPreparePolicy{}, err
	}
	team, err := data.ResolveSpecialtyCreativeTeamRuntimeTx(ctx, tx, scope.WorkspaceID, task.RoleID, taskType)
	if err != nil {
		return DramaPreparePolicy{}, err
	}
	out, err := assembleDramaPreparePolicy(scope, target, task, team)
	if err != nil {
		return out, err
	}
	decorateDramaSpecialtyPolicy(&out, scope, profile)
	return out, nil
}

type dramaSpecialtyRead struct {
	InputRefID   string `json:"inputRefId"`
	SourceDigest string `json:"sourceDigest"`
	SourceSchema string `json:"sourceSchema"`
	DataJSON     string `json:"dataJson"`
	Coverage     struct {
		ReadReceiptID string `json:"readReceiptId"`
		Complete      bool   `json:"complete"`
	} `json:"coverage"`
}

func dramaSpecialtyReadInput(b DramaTaskBinding, args json.RawMessage, callID string) (json.RawMessage, error) {
	if err := checkDramaSpecialtyBinding(b); err != nil {
		return nil, err
	}
	var request struct {
		InputRefID string `json:"inputRefId"`
	}
	if err := drama.StrictDecode(args, &request); err != nil {
		return nil, err
	}
	if request.InputRefID != "specialty-source" || len(b.Resources) != 1 {
		return nil, invocationError("DRAMA_SPECIALTY_SOURCE_INVALID", "专项只能读取完整原证据资源")
	}
	resource := b.Resources[0]
	var source dramaSpecialtySource
	task, _ := drama.SpecialtyTask(b.TaskType)
	if resource.InputRefID != "specialty-source" || resource.Kind != "specialty_evidence" || resource.Digest != dramaHash(json.RawMessage(resource.Data)) || drama.StrictDecode(resource.Data, &source) != nil || source.SourceSchema != task.SourceAdapter || !json.Valid([]byte(source.DataJSON)) {
		return nil, invocationError("DRAMA_SPECIALTY_SOURCE_INVALID", "固定专项证据或完整摘要不同")
	}
	out := dramaSpecialtyRead{InputRefID: resource.InputRefID, SourceDigest: resource.Digest, SourceSchema: source.SourceSchema, DataJSON: source.DataJSON}
	out.Coverage.ReadReceiptID, out.Coverage.Complete = callID, true
	return marshal(out), nil
}

func validateDramaSpecialtyEvidence(b DramaTaskBinding, payload json.RawMessage, receipts []json.RawMessage) error {
	if err := checkDramaSpecialtyBinding(b); err != nil {
		return err
	}
	var body struct {
		Evidence struct {
			SourceRefIDs   []string `json:"sourceRefIds"`
			ReadReceiptIDs []string `json:"readReceiptIds"`
		} `json:"evidence"`
	}
	if json.Unmarshal(payload, &body) != nil || len(body.Evidence.SourceRefIDs) != 1 || body.Evidence.SourceRefIDs[0] != "specialty-source" || len(body.Evidence.ReadReceiptIDs) != 1 {
		return invocationError("DRAMA_SPECIALTY_EVIDENCE_REQUIRED", "专项结果须引用本代实际完整读取回执")
	}
	for _, receipt := range receipts {
		var read dramaSpecialtyRead
		if json.Unmarshal(receipt, &read) != nil || !read.Coverage.Complete || read.Coverage.ReadReceiptID != body.Evidence.ReadReceiptIDs[0] {
			continue
		}
		expected, err := dramaSpecialtyReadInput(b, marshal(map[string]any{"inputRefId": "specialty-source"}), read.Coverage.ReadReceiptID)
		if err == nil && dramaJSONEqual(receipt, expected) {
			return validateDramaSpecialtyPayloadSource(b, payload)
		}
	}
	return invocationError("DRAMA_SPECIALTY_EVIDENCE_REQUIRED", "未找到本代完整原证据读取，不能把准备或自报complete当读取")
}
func validateDramaSpecialtyFinalTx(ctx context.Context, tx pgx.Tx, b DramaTaskBinding, payload json.RawMessage) error {
	task, ok := drama.SpecialtyTask(b.TaskType)
	if !ok {
		return invocationError("DRAMA_SPECIALTY_INVALID", "专项最终任务未登记")
	}
	receipts, err := (&Repository{}).DramaReadReceiptsTx(ctx, tx, b)
	if err != nil {
		return err
	}
	if err = validateDramaSpecialtyEvidence(b, payload, receipts); err != nil {
		return err
	}
	var exists bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM drama_agent_proposals WHERE task_id=$1 AND generation=$2 AND operation_id=$3 AND input_digest=$4 AND payload=$5::jsonb)`, b.TaskID, b.Generation, task.SubmitOperation, b.InputDigest, payload).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return invocationError("DRAMA_SUBMISSION_REQUIRED", "专项最终回复须与本代已提交的完整产物逐项一致")
	}
	return nil
}
