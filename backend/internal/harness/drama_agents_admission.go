package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/gateway"
)

// Admission is private, author-initiated text work. No tool can call it.
type DramaPrepareRequest struct {
	SpecialtySelection     *DramaSpecialtySelection       `json:"specialtySelection,omitempty"`
	StorySeriesSelection   *domain.StorySeriesSelection   `json:"storySeriesSelection,omitempty"`
	TeamRecipeSelection    *creativeteam.RuntimeSelection `json:"teamRecipeSelection,omitempty"`
	WritingPlanContext     *DramaWritingPlanContext       `json:"writingPlanContext,omitempty"`
	CommandID              string                         `json:"commandId"`
	PlanID                 string                         `json:"planId,omitempty"`
	ExpectedPlanRevision   int64                          `json:"expectedPlanRevision,omitempty"`
	TargetObjectID         string                         `json:"targetObjectId"`
	ExpectedObjectRevision int64                          `json:"expectedObjectRevision"`
	TaskType               string                         `json:"taskType"`
	ExpectedPolicyDigest   string                         `json:"expectedPolicyDigest,omitempty"`
	Goal                   string                         `json:"goal"`
	MemoryRetrieval        *MemoryRetrievalPinV1          `json:"memoryRetrieval,omitempty"`
	KnowledgePreview       *DramaKnowledgePreviewPin      `json:"knowledgePreview,omitempty"`
	CandidateArtifactID    string                         `json:"candidateArtifactId,omitempty"`
	RecheckFindingIDs      []string                       `json:"recheckFindingIds,omitempty"`
	ReplaceTaskID          string                         `json:"replaceTaskId,omitempty"`
	ExpectedTaskRevision   int64                          `json:"expectedTaskRevision,omitempty"`
	ReworkReceiptID        string                         `json:"reworkReceiptId,omitempty"`
	PlanSelection          *DramaTaskPlanSelection        `json:"planSelection,omitempty"`
	Budget                 Budget                         `json:"budget"`
	Limits                 map[string]int                 `json:"limits"`
}
type DramaPrepared struct {
	Specialty               *DramaSpecialtyContext       `json:"specialty,omitempty"`
	StorySeries             *DramaStorySeriesContext     `json:"storySeries,omitempty"`
	WritingPlan             *data.DramaWritingPlanPin    `json:"writingPlan,omitempty"`
	OrdinaryWritingWorkflow int                          `json:"ordinaryWritingWorkflow,omitempty"`
	CommandID               string                       `json:"commandId"`
	Request                 DramaPrepareRequest          `json:"request"`
	RoleID                  string                       `json:"roleId"`
	InputDigest             string                       `json:"inputDigest"`
	ConfigurationID         string                       `json:"configurationId"`
	Resources               []DramaFrozenResource        `json:"resources"`
	Frozen                  ProductionFrozen             `json:"frozen"`
	InputVector             map[string]any               `json:"inputVector"`
	ApprovalRequired        string                       `json:"approvalRequired"`
	CreativeTeam            *creativeteam.RuntimeBinding `json:"creativeTeam,omitempty"`
	PreparationPolicy       *DramaPreparePolicy          `json:"preparationPolicy,omitempty"`
	PlanOrigin              *DramaTaskPlanOrigin         `json:"planOrigin,omitempty"`
	DefinitionSourceDigest  string                       `json:"definitionSourceDigest,omitempty"`
	MemorySelections        []DramaMemorySelection       `json:"memorySelections,omitempty"`
	MemoryInvalidated       bool                         `json:"memoryInvalidated,omitempty"`
	MemoryPayloadDeleted    bool                         `json:"memoryPayloadDeleted,omitempty"`
	KnowledgeSelections     []DramaKnowledgeSelection    `json:"knowledgeSelections,omitempty"`
	KnowledgeInvalidated    bool                         `json:"knowledgeInvalidated,omitempty"`
	KnowledgePayloadDeleted bool                         `json:"knowledgePayloadDeleted,omitempty"`
}
type DramaAdmitRequest struct {
	CommandID                  string `json:"commandId"`
	PrepareCommandID           string `json:"prepareCommandId"`
	ExpectedInputDigest        string `json:"expectedInputDigest"`
	ApproveTextCalls           int    `json:"approveTextCalls"`
	ApproveOutputTokensPerCall int    `json:"approveOutputTokensPerCall"`
}

func dramaHash(v any) string {
	d, e := drama.Digest(v)
	if e != nil {
		return ""
	}
	return d
}

func validateDramaPrepare(in DramaPrepareRequest) (drama.TaskDefinition, error) {
	task, e := drama.Task(in.TaskType)
	if e != nil {
		return task, e
	}
	if e = validateDramaSpecialtyRequest(in); e != nil {
		return task, e
	}
	if e = validateDramaTaskPlanSelection(in); e != nil {
		return task, e
	}
	if e = validateWritingPlanSelection(in); e != nil {
		return task, e
	}
	if isProfessionalTask(in.TaskType) {
		review := in.TaskType == professionalReviewerTask && in.CandidateArtifactID != "" && in.ReplaceTaskID == "" && in.ReworkReceiptID == ""
		rework := in.TaskType == professionalWriterTask && in.CandidateArtifactID != "" && in.ReplaceTaskID != "" && in.ReworkReceiptID != "" && len(in.RecheckFindingIDs) == 0
		if (in.CandidateArtifactID != "" || len(in.RecheckFindingIDs) > 0 || in.ReplaceTaskID != "" || in.ReworkReceiptID != "") && !review && !rework {
			return task, invocationError("DRAMA_TASK_INPUT_UNSUPPORTED", "当前专业候选闭环仅支持同计划分集文字候选、独立文字审阅和原任务收据局部返工")
		}
		if (review || rework) && (!domain.ValidID(in.PlanID) || !domain.ValidID(in.CandidateArtifactID)) {
			return task, invocationError("DRAMA_HANDOFF_SCOPE", "专业候选须固定同计划的原产物身份")
		}
	}
	if in.ExpectedPolicyDigest != "" && !domain.ValidSHA256(in.ExpectedPolicyDigest) {
		return task, invocationError("DRAMA_POLICY_INVALID", "准备策略摘要无效")
	}
	if in.KnowledgePreview != nil && (!domain.ValidID(in.KnowledgePreview.ID) || !domain.ValidSHA256(in.KnowledgePreview.Digest)) {
		return task, invocationError("DRAMA_KNOWLEDGE_INVALID", "知识选用须提供原预览身份和完整摘要")
	}
	if _, e = uuid.Parse(in.CommandID); e != nil {
		return task, invocationError("DRAMA_COMMAND_INVALID", "需要稳定准备命令 UUID")
	}
	if _, e = uuid.Parse(in.TargetObjectID); e != nil {
		return task, invocationError("DRAMA_SCOPE_INVALID", "需要实际目标对象")
	}
	if len(in.RecheckFindingIDs) > 0 {
		if (in.TaskType != "script.recheck" && in.TaskType != professionalReviewerTask) || in.PlanID == "" || in.CandidateArtifactID == "" || len(in.RecheckFindingIDs) > 16 {
			return task, invocationError("DRAMA_RECHECK_FINDING_INVALID", "问题复验须为同计划具体候选的独立复验任务")
		}
		seen := map[string]bool{}
		for _, id := range in.RecheckFindingIDs {
			if _, err := uuid.Parse(id); err != nil || seen[id] {
				return task, invocationError("DRAMA_RECHECK_FINDING_INVALID", "复验问题身份无效或重复")
			}
			seen[id] = true
		}
	}
	if in.PlanID != "" {
		if _, e = uuid.Parse(in.PlanID); e != nil || in.ExpectedPlanRevision < 1 {
			return task, invocationError("DRAMA_PLAN_CONFLICT", "需要原计划及当前修订")
		}
	}
	if in.ExpectedObjectRevision < 1 || strings.TrimSpace(in.Goal) == "" || len(in.Goal) > 8000 {
		return task, invocationError("DRAMA_INPUT_INVALID", "需要目标版本和明确任务要求")
	}
	if e = in.Budget.Validate(); e != nil {
		return task, e
	}
	if in.Budget.MaxSteps > 8 || in.Budget.MaxImages != 0 || in.Budget.MaxAudio != 0 || in.Budget.MaxVideos != 0 {
		return task, invocationError("DRAMA_BUDGET_INVALID", "首批只允许最多八步文字任务，无媒体额度")
	}
	keys := []string{"inputTokenLimit", "outputTokenLimit", "maxModelSteps", "maxToolCalls", "maxContextBytes", "maxContextItems", "maxObservationFrames", "maxAudioSeconds", "deadlineMs", "maxSchemaRepairRounds", "maxSemanticReworkRounds"}
	if len(in.Limits) != len(keys) {
		return task, invocationError("DRAMA_LIMITS_MISSING", "必须逐项保存完整限额")
	}
	for _, k := range keys {
		v, ok := in.Limits[k]
		if !ok || v < 0 {
			return task, invocationError("DRAMA_LIMITS_MISSING", "限额缺失或为负")
		}
	}
	if in.Limits["maxModelSteps"] != in.Budget.MaxSteps || in.Limits["outputTokenLimit"] != in.Budget.MaxOutputTokens || in.Limits["deadlineMs"] != in.Budget.MaxDurationSeconds*1000 || in.Limits["maxToolCalls"] < 1 || in.Limits["maxToolCalls"] > 64 || in.Limits["maxContextBytes"] < 1024 || in.Limits["maxContextBytes"] > 2*1024*1024 || in.Limits["inputTokenLimit"] < 1024 || in.Limits["inputTokenLimit"] > 200000 || in.Limits["maxContextItems"] < 1 || in.Limits["maxContextItems"] > 16 || in.Limits["maxObservationFrames"] != 0 || in.Limits["maxAudioSeconds"] != 0 || in.Limits["maxSchemaRepairRounds"] != 0 || in.Limits["maxSemanticReworkRounds"] > 4 {
		return task, invocationError("DRAMA_LIMITS_INVALID", "限额与文字预算不符或超出首批范围")
	}
	return task, nil
}

func dramaSourceResourcesTx(ctx context.Context, tx pgx.Tx, scope Scope, target string, expected int64) (ProductionFrozen, []DramaFrozenResource, error) {
	var lockedID string
	if err := tx.QueryRow(ctx, `SELECT id::text FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 FOR SHARE`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&lockedID); err != nil {
		return ProductionFrozen{}, nil, invocationError("DRAMA_SCOPE_DENIED", "目标不在当前工程与分支")
	}
	frozen, e := freezeProduction(ctx, tx, scope, ProductionTaskSpec{TargetObjectID: target})
	if e != nil {
		return frozen, nil, e
	}
	if frozen.ObjectRevision != expected {
		return frozen, nil, invocationError("DRAMA_SOURCE_CONFLICT", "目标正文已换版，请重新准备")
	}
	var scriptID string
	var scriptRevision int64
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT id::text,revision,document FROM script_documents WHERE entity_id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 FOR SHARE`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&scriptID, &scriptRevision, &raw)
	blocks := []map[string]any{}
	scenes := []string{}
	ids := []string{}
	kind := "entity"
	id := target
	revision := frozen.ObjectRevision
	var doc domain.ScriptDocument
	if e == nil {
		revision = scriptRevision
		if e = json.Unmarshal(raw, &doc); e != nil {
			return frozen, nil, e
		}
		kind = "script"
		id = scriptID
		for _, s := range doc.Scenes {
			scenes = append(scenes, s.ID)
		}
		for _, b := range doc.Blocks {
			if strings.TrimSpace(b.Text) == "" {
				continue
			}
			scene := b.SceneID
			if scene == "" {
				scene = "unassigned-scene"
			}
			var speaker any
			if b.SpeakerEntityID != "" {
				speaker = b.SpeakerEntityID
			}
			k := b.Kind
			if !strings.Contains("|heading|action|character|dialogue|parenthetical|transition|section|synopsis|note|", "|"+k+"|") {
				k = "note"
			}
			blocks = append(blocks, map[string]any{"blockId": b.ID, "kind": k, "sceneId": scene, "speakerId": speaker, "text": b.Text})
			ids = append(ids, b.ID)
		}
	} else if errors.Is(e, pgx.ErrNoRows) {
		var visible string
		if e = tx.QueryRow(ctx, `SELECT cc.text FROM creative_entities e `+canvasEntityContentJoinSQL+` WHERE e.id::text=$1 AND e.workspace_id::text=$2 AND e.project_id::text=$3 AND e.branch_id::text=$4`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&visible); e != nil {
			return frozen, nil, e
		}
		frozen.Content = visible
		if strings.TrimSpace(frozen.Content) == "" {
			return frozen, nil, invocationError("DRAMA_SOURCE_REQUIRED", "目标没有可读取正文，不能以一句任务要求补完整剧本")
		}
		if len([]rune(frozen.Content)) > 12000 {
			return frozen, nil, invocationError("DRAMA_SOURCE_TOO_LARGE", "首批实体正文超过单块范围，请使用结构化剧本")
		}
		blocks = append(blocks, map[string]any{"blockId": "entity-body", "kind": "note", "sceneId": "source-scene", "speakerId": nil, "text": frozen.Content})
		ids = append(ids, "entity-body")
		scenes = append(scenes, "source-scene")
		raw = marshal(map[string]any{"content": frozen.Content})
	} else {
		return frozen, nil, e
	}
	if len(blocks) == 0 || len(blocks) > 200 {
		return frozen, nil, invocationError("DRAMA_SOURCE_RANGE_UNSUPPORTED", "首批需要一至二百个非空正文块；不截断后声称完整")
	}
	view := map[string]any{"scriptRefId": "script-source", "scriptRevision": revision, "documentDigest": textRevisionHash(json.RawMessage(raw)), "blocks": blocks, "sceneIds": scenes, "coverage": map[string]any{"readReceiptId": "source-read", "complete": true, "coveredIds": ids, "omittedIds": []string{}}, "nextCursor": nil}
	storyContext, contextErr := dramaStoryContextTx(ctx, tx, scope, doc, scriptID)
	if contextErr != nil {
		return frozen, nil, contextErr
	}
	if storyContext != nil {
		view["storyStateContext"] = storyContext
	}
	data := marshal(view)
	if e = drama.ValidateResult("drama.script.revision.read", data); e != nil {
		return frozen, nil, e
	}
	return frozen, []DramaFrozenResource{{InputRefID: "script-source", Kind: kind, ID: id, Revision: revision, Digest: dramaHash(json.RawMessage(data)), Data: data}}, nil
}

func (r *Repository) PrepareDrama(ctx context.Context, scope Scope, in DramaPrepareRequest, configuration string) (DramaPrepared, error) {
	out := DramaPrepared{}
	task, e := validateDramaPrepare(in)
	if e != nil {
		return out, e
	}
	if !domain.ValidSHA256(configuration) {
		return out, invocationError("DRAMA_CONFIGURATION_REQUIRED", "文字模型尚未配置")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "drama-prepare:"+in.CommandID); e != nil {
		return out, e
	}
	if e = data.LockKnowledgeReferencesTx(ctx, tx, data.Principal{UserID: scope.ActorID, WorkspaceID: scope.WorkspaceID}); e != nil {
		return out, e
	}
	if e = productionAuthority(ctx, tx, scope, scope.ActorID, true); e != nil {
		return out, e
	}
	var oldHash, actor, ws, project, branch string
	var saved []byte
	hash := dramaHash(in)
	e = tx.QueryRow(ctx, `SELECT request_hash,actor_id,workspace_id,project_id,branch_id,snapshot FROM drama_agent_prepares WHERE command_id=$1`, in.CommandID).Scan(&oldHash, &actor, &ws, &project, &branch, &saved)
	if e == nil {
		if oldHash != hash || actor != scope.ActorID || ws != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID {
			return out, invocationError("DRAMA_IDEMPOTENCY_CONFLICT", "原准备命令身份或内容不同")
		}
		e = json.Unmarshal(saved, &out)
		return out, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if in.PlanID != "" {
		p, err := lockProduction(ctx, tx, in.PlanID)
		if err != nil {
			return out, err
		}
		if err = dramaPlanOwner(p, scope); err != nil {
			return out, err
		}
		if p.Revision != in.ExpectedPlanRevision || p.State.Terminal() {
			return out, invocationError("DRAMA_PLAN_CONFLICT", "计划已有新修订或已结束")
		}
	}
	out.Frozen, out.Resources, e = dramaTaskSourceResourcesTx(ctx, tx, scope, in.TargetObjectID, in.ExpectedObjectRevision, in.TaskType, in.SpecialtySelection)
	if e != nil {
		return out, e
	}
	out.Specialty, e = resolveDramaSpecialtyContext(in.TaskType, in.SpecialtySelection)
	if e != nil {
		return out, e
	}
	if ordinaryProfessionalSource(in.TaskType, in.CandidateArtifactID, out.Resources) {
		out.OrdinaryWritingWorkflow = 1
	}
	if in.WritingPlanContext != nil {
		var extra []DramaFrozenResource
		out.WritingPlan, extra, e = writingPlanResourcesTx(ctx, tx, scope, in.PlanID, in.TargetObjectID, *in.WritingPlanContext)
		if e != nil {
			return out, e
		}
		out.Resources = append(out.Resources, extra...)
	}
	if in.ReplaceTaskID != "" && in.TaskType == "episode.revise" {
		var extra []DramaFrozenResource
		out.WritingPlan, extra, e = inheritWritingPlanReworkTx(ctx, tx, scope, in)
		if e != nil {
			return out, e
		}
		out.Resources = append(out.Resources, extra...)
	}
	if task.RoleID == "director" && !isProfessionalTask(in.TaskType) {
		if e = validateDramaDirectorSourceTx(ctx, tx, scope, in.TargetObjectID, out.Resources); e != nil {
			return out, e
		}
	}
	var materialized *DramaMaterializedCandidate
	if in.CandidateArtifactID != "" {
		previous := false
		if in.ReplaceTaskID != "" {
			var owner string
			if err := tx.QueryRow(ctx, `SELECT task_id FROM production_artifacts WHERE id=$1`, in.CandidateArtifactID).Scan(&owner); err != nil {
				return out, err
			}
			if owner == in.ReplaceTaskID && in.TaskType == professionalWriterTask && in.ReworkReceiptID != "" {
				previous = true
			} else if owner == in.ReplaceTaskID {
				return out, invocationError("DRAMA_PRIOR_CANDIDATE_UNSUPPORTED", "首批返工只针对原固定正文；自身旧候选须先明确回套，不能建立自身依赖")
			}
		}
		if in.PlanID == "" {
			return out, invocationError("DRAMA_HANDOFF_SCOPE", "候选只能来自同一现有制作计划")
		}
		var candidateResource DramaFrozenResource
		if isProfessionalTask(in.TaskType) && !previous {
			if in.TaskType != professionalHandoffRecipient {
				return out, invocationError("DRAMA_PRIOR_CANDIDATE_UNSUPPORTED", "专业返工必须固定原任务自己的上一代候选")
			}
			candidateResource, e = professionalCandidateResourceTx(ctx, tx, scope, in.PlanID, in.TargetObjectID, in.CandidateArtifactID)
		} else {
			if previous {
				if err := professionalCandidateTypeTx(ctx, tx, in.PlanID, in.CandidateArtifactID); err != nil {
					return out, err
				}
			}
			var report []byte
			var generation int
			var artifactID, producerType, producerTarget string
			e = tx.QueryRow(ctx, `SELECT a.id,a.generation,a.report,b.task_type,COALESCE(t.spec->>'targetObjectId','') FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=a.generation WHERE a.id=$1 AND t.plan_id=$2 AND t.generation=a.generation AND a.contract_passed AND a.disposition IN('delivered','accepted')`, in.CandidateArtifactID, in.PlanID).Scan(&artifactID, &generation, &report, &producerType, &producerTarget)
			if errors.Is(e, pgx.ErrNoRows) {
				return out, invocationError("DRAMA_CANDIDATE_UNAVAILABLE", "需要同计划当前代次的真实候选产物")
			}
			if e == nil && !previous && isProfessionalTask(producerType) {
				return out, invocationError("DRAMA_HANDOFF_PURPOSE_UNSUPPORTED", "专业编剧候选仅可按专业剧本审校合同交接")
			}
			if e == nil && previous && (producerType != professionalWriterTask || producerTarget != in.TargetObjectID) {
				return out, invocationError("DRAMA_REWORK_SCOPE_UNCLEAR", "专业上一代候选必须属于原任务的同一目标")
			}
			inputRefID, kind := "candidate-source", "production_artifact"
			if previous {
				inputRefID, kind = "professional-previous", "professional_previous"
			}
			candidateResource = DramaFrozenResource{InputRefID: inputRefID, Kind: kind, ID: artifactID, Revision: int64(generation), Digest: dramaHash(json.RawMessage(report)), Data: report}
		}
		if e != nil {
			return out, e
		}
		out.Resources = append(out.Resources, candidateResource)
		if !isProfessionalTask(in.TaskType) {
			out.WritingPlan, e = inheritWritingPlanTx(ctx, tx, scope, in.PlanID, in.TargetObjectID, in.CandidateArtifactID, out.WritingPlan)
			if e != nil {
				return out, e
			}
		}
		artifactID, generation := candidateResource.ID, int(candidateResource.Revision)
		if task.RoleID == "script_reviewer" && !isProfessionalTask(in.TaskType) {
			candidate, err := r.MaterializeDramaCandidateTx(ctx, tx, ProductionPlan{ID: in.PlanID}, artifactID)
			if err != nil {
				return out, err
			}
			materialized = &candidate
			data := marshal(candidate.View)
			out.Resources = append(out.Resources, DramaFrozenResource{InputRefID: "candidate-script", Kind: "candidate_script", ID: artifactID, Revision: int64(generation), Digest: dramaHash(json.RawMessage(data)), Data: data})
		}
	}
	if len(in.RecheckFindingIDs) > 0 {
		var resources []DramaFrozenResource
		var err error
		if in.TaskType == professionalReviewerTask {
			resources, err = r.professionalRecheckResourcesTx(ctx, tx, in.PlanID, in.CandidateArtifactID, in.RecheckFindingIDs)
		} else if materialized == nil {
			return out, invocationError("DRAMA_RECHECK_FINDING_INVALID", "复验缺少可读取的原候选全文")
		} else {
			resources, err = r.dramaRecheckResourcesTx(ctx, tx, in.PlanID, *materialized, in.RecheckFindingIDs)
		}
		if err != nil {
			return out, err
		}
		out.Resources = append(out.Resources, resources...)
	}
	if in.ReplaceTaskID != "" {
		if in.PlanID == "" || in.ReworkReceiptID == "" || in.ExpectedTaskRevision < 1 {
			return out, invocationError("DRAMA_REWORK_REQUIRED", "需要原任务、当前修订和真实返工准备收据")
		}
		var reworkRaw []byte
		if e = tx.QueryRow(ctx, `SELECT r.receipt FROM drama_agent_reworks r JOIN production_tasks t ON t.id=r.task_id WHERE r.id=$1 AND r.task_id=$2 AND t.plan_id=$3 AND t.generation=r.generation AND t.revision=$4`, in.ReworkReceiptID, in.ReplaceTaskID, in.PlanID, in.ExpectedTaskRevision).Scan(&reworkRaw); e != nil {
			return out, invocationError("DRAMA_REWORK_STALE", "原返工任务、代次或收据已变化")
		}
		var rework DramaReworkReceipt
		if e = json.Unmarshal(reworkRaw, &rework); e != nil {
			return out, e
		}
		if rework.TargetTaskType != in.TaskType {
			return out, invocationError("DRAMA_REWORK_SCOPE_UNCLEAR", "返工任务类型须来自原问题路由")
		}
		if in.TaskType == professionalWriterTask {
			matched := false
			for _, resource := range out.Resources {
				if resource.Kind == "professional_previous" && resource.Revision == int64(rework.Generation) {
					matched = true
				}
			}
			if !matched || rework.TargetTaskID != in.ReplaceTaskID {
				return out, invocationError("DRAMA_REWORK_STALE", "专业返工须固定原收据对应的上一代候选")
			}
		}
		out.Resources = append(out.Resources, DramaFrozenResource{InputRefID: "rework-plan", Kind: "rework_plan", ID: rework.ID, Revision: 1, Digest: dramaHash(json.RawMessage(reworkRaw)), Data: reworkRaw})
		for _, id := range rework.FindingIDs {
			var finding []byte
			var resolved bool
			if e = tx.QueryRow(ctx, `SELECT f.finding,EXISTS(SELECT 1 FROM drama_agent_finding_reviews WHERE finding_id=f.id) FROM drama_agent_findings f WHERE f.id=$1`, id).Scan(&finding, &resolved); e != nil {
				return out, e
			}
			if resolved {
				return out, invocationError("DRAMA_REWORK_STALE", "原问题已有复验决定，不能沿旧范围重新开跑")
			}
			out.Resources = append(out.Resources, DramaFrozenResource{InputRefID: "finding-" + id, Kind: "drama_finding", ID: id, Revision: 1, Digest: dramaHash(json.RawMessage(finding)), Data: finding})
		}
	}
	out.StorySeries, e = r.prepareStorySeriesContextTx(ctx, tx, scope, in)
	if e != nil {
		return out, e
	}
	if task.RoleID == "director" && !isProfessionalTask(in.TaskType) {
		out.Resources = append(out.Resources, dramaDirectorCapabilityResource())
	}
	operations, e := dramaBindingOperations(DramaTaskBinding{TaskType: in.TaskType, WritingPlan: out.WritingPlan, Resources: out.Resources})
	if e != nil {
		return out, e
	}
	ops := []string{}
	for _, o := range operations {
		ops = append(ops, o.OperationID)
	}
	slots := []map[string]any{}
	for _, res := range out.Resources {
		purpose := "source_evidence"
		trust := "quoted_source"
		if res.Kind == "production_artifact" || res.Kind == "candidate_script" {
			purpose = "candidate_for_review"
			trust = "untrusted_reference"
		}
		if writingPlanResource(res) {
			purpose = writingPlanPurpose
			trust = "untrusted_reference"
		}
		if res.Kind == "drama_finding" || res.Kind == "rework_plan" || res.Kind == "professional_previous" {
			purpose = "diagnostic_reference"
			trust = "untrusted_reference"
		}
		slots = append(slots, map[string]any{"inputRefId": res.InputRefID, "sourceRef": map[string]any{"kind": res.Kind, "id": res.ID, "revision": res.Revision, "digest": res.Digest}, "trust": trust, "purpose": purpose, "required": true, "requestedRange": map[string]any{"itemIds": []string{res.InputRefID}}})
	}
	out.CommandID = in.CommandID
	out.Request = in
	out.RoleID = task.RoleID
	out.ConfigurationID = configuration
	team, err := resolveCreativeTeamForTaskTx(ctx, tx, scope.WorkspaceID, task.RoleID, in.TaskType, in.TeamRecipeSelection)
	if err != nil {
		return out, err
	}
	out.CreativeTeam = &team
	if out.WritingPlan != nil && in.TaskType == "episode.revise" && !creativeTeamAllows(out.CreativeTeam, drama.WritingPlanReadOperation) {
		return out, invocationError("DRAMA_WRITING_PLAN_CAPABILITY_UNAVAILABLE", "当前原生编剧定义未明确许可方案读取工具，请先配置后再准备")
	}
	if in.TaskType == "shot.revise" && in.CandidateArtifactID != "" && !creativeTeamAllows(out.CreativeTeam, drama.DirectorInputReadOperation) {
		return out, invocationError("DRAMA_DIRECTOR_CANDIDATE_CAPABILITY_UNAVAILABLE", "当前固定导演定义未许可候选读取工具，不能准备此候选返工；请明确配置工具权限后再准备")
	}
	policy, err := assembleDramaPreparePolicy(scope, in.TargetObjectID, task, team)
	if err != nil {
		return out, err
	}
	decorateDramaSpecialtyPolicy(&policy, scope, out.Specialty)
	if in.ExpectedPolicyDigest != "" && in.ExpectedPolicyDigest != policy.PolicyDigest {
		return out, invocationError("DRAMA_POLICY_CHANGED", "准备前岗位配置已变化；保留原要求，重新读取实际限额后再准备")
	}
	out.PreparationPolicy = &policy
	out.PlanOrigin, err = r.checkDramaTaskPlanSelectionTx(ctx, tx, scope, in, configuration)
	if err != nil {
		return out, err
	}
	if err = checkCreativeTeamLimits(team, in.TaskType, in.Limits); err != nil {
		return out, err
	}
	out.MemorySelections, err = PrepareDramaMemorySelectionTx(ctx, tx, scope, in.TargetObjectID, in.Goal, in.MemoryRetrieval, out.CreativeTeam)
	if err != nil {
		return out, err
	}
	out.MemorySelections, err = inheritDramaMemorySelectionsTx(ctx, tx, scope, in.PlanID, in.TargetObjectID, in.Goal, out.Resources, out.MemorySelections, out.CreativeTeam)
	if err != nil {
		return out, err
	}
	out.KnowledgeSelections, err = PrepareDramaKnowledgeSelectionTx(ctx, tx, scope, in.TargetObjectID, in.TaskType, in.Goal, in.KnowledgePreview, out.CreativeTeam)
	if err != nil {
		return out, err
	}
	out.KnowledgeSelections, err = inheritDramaKnowledgeSelectionsTx(ctx, tx, scope, in.PlanID, in.TargetObjectID, in.TaskType, in.Goal, out.Resources, out.KnowledgeSelections, out.CreativeTeam)
	if err != nil {
		return out, err
	}
	// This digest deliberately excludes the preparation command and team version.
	// It identifies comparable source/goal/route inputs without claiming causality.
	out.DefinitionSourceDigest = dramaHash(map[string]any{"resources": out.Resources, "taskType": in.TaskType, "goal": in.Goal, "configuration": configuration, "scope": invocationIdentity(scope), "constraints": out.Frozen.Constraints, "limits": in.Limits, "budget": in.Budget})
	if len(out.MemorySelections) > 0 {
		out.DefinitionSourceDigest = dramaHash(map[string]any{"sourceDigest": out.DefinitionSourceDigest, "memorySelections": out.MemorySelections})
	}
	if len(out.KnowledgeSelections) > 0 {
		out.DefinitionSourceDigest = dramaHash(map[string]any{"sourceDigest": out.DefinitionSourceDigest, "knowledgeSelections": out.KnowledgeSelections})
	}
	if out.StorySeries != nil {
		out.DefinitionSourceDigest = dramaHash(map[string]any{"sourceDigest": out.DefinitionSourceDigest, "storySeries": out.StorySeries})
	}
	cat := drama.Catalog()
	catHash := textRevisionHash(cat)
	out.InputVector = map[string]any{"profile": drama.Profile, "catalogRef": map[string]any{"kind": "catalog", "id": drama.Profile, "revision": 1, "digest": catHash}, "definitionRef": map[string]any{"kind": "task_definition", "id": in.TaskType, "revision": 1, "digest": dramaHash(task)}, "qualityPolicyRef": map[string]any{"kind": "quality_policy", "id": "drama-text-v1", "revision": 1, "digest": dramaHash(task.ValidatorIDs)}, "roleId": task.RoleID, "roleRevision": 1, "taskType": in.TaskType, "operationCatalogDigest": dramaHash(ops), "limits": in.Limits, "lockedRequirementRefs": []any{}, "slots": slots}
	addCreativeTeamRefs(out.InputVector, out.CreativeTeam)
	// Goal, provider route and protections are explicit required vector inputs.
	slots = append(slots, map[string]any{"inputRefId": "task-instruction", "sourceRef": map[string]any{"kind": "instruction", "id": in.CommandID, "revision": 1, "digest": textRevisionHash(map[string]any{"goal": in.Goal, "configuration": configuration, "constraints": out.Frozen.Constraints, "scope": invocationIdentity(scope)})}, "trust": "authoritative", "purpose": "instruction", "required": true, "requestedRange": map[string]any{"itemIds": []string{"task-instruction"}}})
	if len(out.MemorySelections) > 0 {
		ref := slots[len(slots)-1]["sourceRef"].(map[string]any)
		ref["digest"] = dramaHash(map[string]any{"instructionDigest": ref["digest"], "memorySelections": out.MemorySelections})
	}
	if len(out.KnowledgeSelections) > 0 {
		ref := slots[len(slots)-1]["sourceRef"].(map[string]any)
		ref["digest"] = dramaHash(map[string]any{"instructionDigest": ref["digest"], "knowledgeSelections": out.KnowledgeSelections})
	}
	if out.PlanOrigin != nil {
		ref := slots[len(slots)-1]["sourceRef"].(map[string]any)
		ref["digest"] = dramaHash(map[string]any{"instructionDigest": ref["digest"], "planOrigin": out.PlanOrigin})
	}
	if out.WritingPlan != nil || out.OrdinaryWritingWorkflow != 0 {
		ref := slots[len(slots)-1]["sourceRef"].(map[string]any)
		ref["digest"] = dramaHash(map[string]any{"instructionDigest": ref["digest"], "writingPlan": out.WritingPlan, "ordinaryWritingWorkflow": out.OrdinaryWritingWorkflow})
	}
	if out.StorySeries != nil {
		ref := slots[len(slots)-1]["sourceRef"].(map[string]any)
		ref["digest"] = dramaHash(map[string]any{"instructionDigest": ref["digest"], "storySeries": out.StorySeries})
	}
	if out.Specialty != nil {
		ref := slots[len(slots)-1]["sourceRef"].(map[string]any)
		ref["digest"] = dramaHash(map[string]any{"instructionDigest": ref["digest"], "specialty": out.Specialty})
	}
	sort.Slice(slots, func(i, j int) bool { return slots[i]["inputRefId"].(string) < slots[j]["inputRefId"].(string) })
	out.InputVector["slots"] = slots
	if e = drama.ValidateCommon("InputVectorV1", marshal(out.InputVector)); e != nil {
		return out, e
	}
	out.InputDigest = dramaHash(out.InputVector)
	out.ApprovalRequired = fmt.Sprintf("批准最多%d次文字模型调用，每次最多%d输出token，本任务期限%d秒；准入追加任务会在原协调计划中登记相应期限分配。输入和输出按原文字服务实际计量，不批准任何媒体制作或采用", in.Budget.MaxSteps, in.Budget.MaxOutputTokens, in.Budget.MaxDurationSeconds)
	contextBytes, contextItems := dramaContextCost(out.Resources, out.StorySeries)
	contextBytes += dramaSpecialtyContextCost(out.Specialty, in.TaskType)
	if contextBytes > in.Limits["maxContextBytes"] || contextItems > in.Limits["maxContextItems"] {
		return out, invocationError("DRAMA_CONTEXT_REQUIRED_OVERFLOW", "完整材料超过固定限额")
	}
	if _, e = tx.Exec(ctx, `INSERT INTO drama_agent_prepares(command_id,actor_id,workspace_id,project_id,branch_id,request_hash,request,snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, in.CommandID, scope.ActorID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, hash, marshal(in), marshal(out)); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func dramaPlanOwner(p ProductionPlan, scope Scope) error {
	if p.DomainProfile == nil || p.DomainProfile.Kind != drama.Profile || p.DomainProfile.InvocationID != p.ID || invocationIdentity(p.Scope) != invocationIdentity(scope) {
		return invocationError("DRAMA_SCOPE_DENIED", "需要原作者同一工程与分支的专业制作计划")
	}
	return nil
}

func dramaBindingFor(p ProductionPlan, t ProductionTask, prepared DramaPrepared) DramaTaskBinding {
	binding := DramaTaskBinding{TaskID: t.ID, Generation: t.Generation, RoleID: prepared.RoleID, RoleRevision: 1, TaskType: prepared.Request.TaskType, InputDigest: prepared.InputDigest, ConfigurationID: prepared.ConfigurationID, TaskRevision: t.Revision, PlanRevision: p.Revision, Resources: prepared.Resources, Limits: prepared.Request.Limits, CreativeTeam: prepared.CreativeTeam, DefinitionSourceDigest: prepared.DefinitionSourceDigest}
	binding.StorySeries = prepared.StorySeries
	binding.MemorySelections = prepared.MemorySelections
	binding.KnowledgeSelections = prepared.KnowledgeSelections
	binding.PlanOrigin = prepared.PlanOrigin
	binding.WritingPlan = prepared.WritingPlan
	binding.Specialty = prepared.Specialty
	binding.OrdinaryWritingWorkflow = prepared.OrdinaryWritingWorkflow
	if binding.CreativeTeam != nil && !binding.CreativeTeam.Legacy {
		binding.MemberID = dramaStoreID(p.ID, t.ID, fmt.Sprint(t.Generation), binding.CreativeTeam.SlotID, binding.CreativeTeam.DefinitionRef.ID)
	}
	task, _ := drama.Task(binding.TaskType)
	ops, _ := dramaBindingOperations(binding)
	opIDs := []string{}
	for _, o := range ops {
		opIDs = append(opIDs, o.OperationID)
	}
	slots := prepared.InputVector["slots"]
	items := []any{}
	if raw := marshal(slots); len(raw) > 0 {
		var values []map[string]any
		_ = json.Unmarshal(raw, &values)
		for _, slot := range values {
			items = append(items, map[string]any{"inputRefId": slot["inputRefId"], "sourceRef": slot["sourceRef"], "trust": slot["trust"], "purpose": slot["purpose"], "required": true, "coverage": map[string]any{"inputRefId": slot["inputRefId"], "sourceRef": slot["sourceRef"], "requestedRange": slot["requestedRange"], "readRanges": []any{}, "complete": false, "nextCursor": nil}, "byteLength": 0, "tokenCount": 0, "priority": 0})
		}
	}
	manifest := map[string]any{"schemaVersion": 1, "binding": map[string]any{"profile": drama.Profile, "planId": p.ID, "planRevision": p.Revision, "taskId": t.ID, "taskRevision": t.Revision, "generation": t.Generation, "runId": t.RunID, "roleId": binding.RoleID, "roleRevision": 1, "taskType": binding.TaskType, "inputDigest": binding.InputDigest}, "scope": map[string]any{"workspaceId": p.Scope.WorkspaceID, "projectId": p.Scope.ProjectID, "branchId": p.Scope.BranchID, "actorId": p.Scope.ActorID}, "items": items, "limits": binding.Limits, "operationIds": opIDs, "requiredValidatorIds": task.ValidatorIDs, "createdAt": time.Now().UTC().Format(time.RFC3339Nano), "anchors": []any{}, "evidence": []any{}, "readReceipts": []any{}}
	addCreativeTeamRefs(manifest, binding.CreativeTeam)
	if binding.MemberID != "" {
		manifest["memberId"] = binding.MemberID
	}
	manifest["digest"] = dramaHash(manifest)
	binding.Manifest = marshal(manifest)
	return binding
}

func dramaChildRun(p ProductionPlan, t ProductionTask, b DramaTaskBinding) Run {
	scope := p.Scope
	scope.ObjectIDs = []string{t.Spec.TargetObjectID}
	scope.AllowGeneration = false
	scope.AllowedTools = []string{}
	ops, _ := dramaBindingOperations(b)
	for _, o := range ops {
		if creativeTeamAllows(b.CreativeTeam, o.OperationID) {
			scope.AllowedTools = append(scope.AllowedTools, o.OperationID)
		}
	}
	return Run{ID: t.RunID, SessionID: dramaStoreID(t.RunID, "session"), Scope: scope, Goal: t.Spec.Goal, Modality: "text", Mode: "discuss", State: Queued, Revision: 1, PlanRevision: p.Revision, Budget: t.Spec.Budget, ProductionTaskID: t.ID, ProductionGeneration: t.Generation, ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: drama.Profile, InvocationID: p.ID, OperationID: dramaStoreID(t.RunID, "admission"), ItemID: t.ID, Generation: t.Generation, SourceDigest: b.InputDigest}}
}

type DramaAdmissionReceipt struct {
	CommandID   string `json:"commandId"`
	PlanID      string `json:"planId"`
	TaskID      string `json:"taskId"`
	Generation  int    `json:"generation"`
	RunID       string `json:"runId"`
	InputDigest string `json:"inputDigest"`
}

func (r *Repository) AdmitDrama(ctx context.Context, scope Scope, in DramaAdmitRequest, configuration string) (DramaAdmissionReceipt, error) {
	out := DramaAdmissionReceipt{}
	if _, e := uuid.Parse(in.CommandID); e != nil {
		return out, invocationError("DRAMA_COMMAND_INVALID", "需要稳定准入命令 UUID")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "drama-command:"+in.CommandID); e != nil {
		return out, e
	}
	if e = data.LockKnowledgeReferencesTx(ctx, tx, data.Principal{UserID: scope.ActorID, WorkspaceID: scope.WorkspaceID}); e != nil {
		return out, e
	}
	if e = productionAuthority(ctx, tx, scope, scope.ActorID, true); e != nil {
		return out, e
	}
	var requestHash, actor string
	var receipt []byte
	e = tx.QueryRow(ctx, `SELECT request_hash,actor_id,receipt FROM drama_agent_commands WHERE command_id=$1 AND method='admit'`, in.CommandID).Scan(&requestHash, &actor, &receipt)
	if e == nil {
		if actor != scope.ActorID || requestHash != dramaHash(map[string]any{"scope": invocationIdentity(scope), "request": in}) {
			return out, invocationError("DRAMA_IDEMPOTENCY_CONFLICT", "原准入命令身份或内容不同")
		}
		e = json.Unmarshal(receipt, &out)
		return out, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT snapshot FROM drama_agent_prepares WHERE command_id=$1 AND actor_id=$2 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5`, in.PrepareCommandID, scope.ActorID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&raw)
	if e != nil {
		return out, invocationError("DRAMA_PREPARE_REQUIRED", "需要原作者当前范围的真实准备回执")
	}
	var prepared DramaPrepared
	if e = json.Unmarshal(raw, &prepared); e != nil {
		return out, e
	}
	request := prepared.Request
	if request.PlanSelection != nil && request.PlanID == "" {
		// The original prepare already has a unique plan binding. Serialize the
		// lookup too, so a second admission identity gets the original ID instead
		// of an opaque UNIQUE failure after trying to insert a second coordinator.
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "drama-plan-prepare-use:"+prepared.CommandID); e != nil {
			return out, e
		}
		var original string
		e = tx.QueryRow(ctx, `SELECT plan_id FROM drama_agent_plan_bindings WHERE prepare_command_id=$1`, prepared.CommandID).Scan(&original)
		if e == nil {
			return out, invocationError("DRAMA_PLAN_ADMISSION_CONFLICT", "这一步已有原准入记录 "+original+"，请查询原编号，不要更换命令重新派发")
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return out, e
		}
	}
	if prepared.MemoryInvalidated || prepared.MemoryPayloadDeleted {
		return out, invocationError("DRAMA_MEMORY_STALE", "原准备所用记忆已失效或被遗忘；沿原命令读取结果，重新预览后另行准备")
	}
	if prepared.KnowledgeInvalidated || prepared.KnowledgePayloadDeleted {
		return out, invocationError("DRAMA_KNOWLEDGE_STALE", "原准备所用知识已失效或撤回；保留原身份，重新确认资料后另行准备")
	}
	if e = ValidateDramaKnowledgeSelectionsTx(ctx, tx, scope, request.TargetObjectID, request.TaskType, request.Goal, prepared.KnowledgeSelections, prepared.CreativeTeam); e != nil {
		return out, e
	}
	if e = ValidateDramaMemorySelectionsTx(ctx, tx, scope, request.TargetObjectID, request.Goal, prepared.MemorySelections, prepared.CreativeTeam); e != nil {
		return out, e
	}
	// Do not replace the immutable prepared body. Re-read only the current
	// flags after waiting for the original memory-scope lock: another target's
	// new memory invalidates this project preparation without changing the
	// narrower retrieval digest.
	var memoryInvalidated, memoryPayloadDeleted bool
	if e = tx.QueryRow(ctx, `SELECT COALESCE((snapshot->>'memoryInvalidated')::boolean,false),COALESCE((snapshot->>'memoryPayloadDeleted')::boolean,false) FROM drama_agent_prepares WHERE command_id=$1 AND actor_id=$2 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5`, prepared.CommandID, scope.ActorID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&memoryInvalidated, &memoryPayloadDeleted); e != nil {
		return out, e
	}
	if memoryInvalidated || memoryPayloadDeleted {
		return out, invocationError("DRAMA_MEMORY_STALE", "等待记忆校验期间原准备已失效或被遗忘；保留原身份，明确重新预览后再准备")
	}
	var knowledgeInvalidated, knowledgePayloadDeleted bool
	if e = tx.QueryRow(ctx, `SELECT COALESCE((snapshot->>'knowledgeInvalidated')::boolean,false),COALESCE((snapshot->>'knowledgePayloadDeleted')::boolean,false) FROM drama_agent_prepares WHERE command_id=$1 AND actor_id=$2 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5`, prepared.CommandID, scope.ActorID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&knowledgeInvalidated, &knowledgePayloadDeleted); e != nil {
		return out, e
	}
	if knowledgeInvalidated || knowledgePayloadDeleted {
		return out, invocationError("DRAMA_KNOWLEDGE_STALE", "等待资料校验期间原准备已失效；保留原身份，明确重新确认后再准备")
	}
	if request.PlanID != "" {
		locked, err := lockProduction(ctx, tx, request.PlanID)
		if err != nil {
			return out, err
		}
		if err = dramaPlanOwner(locked, scope); err != nil {
			return out, err
		}
	}
	if in.ExpectedInputDigest != prepared.InputDigest || configuration != prepared.ConfigurationID || in.ApproveTextCalls != request.Budget.MaxSteps || in.ApproveOutputTokensPerCall != request.Budget.MaxOutputTokens {
		return out, invocationError("DRAMA_APPROVAL_MISMATCH", "批准必须对应原固定输入、文字配置、调用次数与每步输出额度")
	}
	if prepared.CreativeTeam != nil {
		if e = data.VerifyCreativeTeamRuntimeTx(ctx, tx, scope.WorkspaceID, prepared.RoleID, request.TaskType, *prepared.CreativeTeam); e != nil {
			return out, e
		}
	} else if e = data.CheckCreativeTeamRuntimeEnabledTx(ctx, tx, scope.WorkspaceID, prepared.RoleID, creativeteam.RuntimeBinding{Legacy: true}); e != nil {
		return out, e
	}
	if request.TaskType == "shot.revise" && request.CandidateArtifactID != "" {
		if !creativeTeamAllows(prepared.CreativeTeam, drama.DirectorInputReadOperation) {
			return out, invocationError("DRAMA_DIRECTOR_CANDIDATE_CAPABILITY_UNAVAILABLE", "原固定导演定义未许可候选读取工具，未新建运行或补充权限")
		}
		operations, err := dramaBindingOperations(DramaTaskBinding{TaskType: request.TaskType, WritingPlan: prepared.WritingPlan, Resources: prepared.Resources})
		if err != nil {
			return out, err
		}
		operationIDs := []string{}
		for _, operation := range operations {
			operationIDs = append(operationIDs, operation.OperationID)
		}
		if prepared.InputVector["operationCatalogDigest"] != dramaHash(operationIDs) {
			return out, invocationError("DRAMA_DIRECTOR_CANDIDATE_CATALOG_CHANGED", "原准备未覆盖当前候选读取工具；原准备与输入保持，请明确重新准备并批准新意图，不会扩展原运行权限")
		}
	}
	fresh, resources, e := dramaTaskSourceResourcesTx(ctx, tx, scope, request.TargetObjectID, request.ExpectedObjectRevision, request.TaskType, request.SpecialtySelection)
	if e == nil && prepared.WritingPlan != nil {
		e = validateWritingPlanPinTx(ctx, tx, scope, request.PlanID, request.TargetObjectID, prepared.WritingPlan)
	}
	if e != nil {
		return out, e
	}
	if prepared.RoleID == "director" && !isProfessionalTask(request.TaskType) {
		if e = validateDramaDirectorSourceTx(ctx, tx, scope, request.TargetObjectID, resources); e != nil {
			return out, e
		}
	}
	if !sameProductionSource(fresh, prepared.Frozen) || dramaHash(resources[0]) != dramaHash(prepared.Resources[0]) {
		return out, invocationError("DRAMA_SOURCE_CONFLICT", "准备后正文或保护项已变化")
	}
	if e = r.checkStorySeriesContextTx(ctx, tx, scope, request.TargetObjectID, prepared.StorySeries); e != nil {
		return out, e
	}
	planOrigin, err := r.checkDramaTaskPlanSelectionTx(ctx, tx, scope, request, configuration)
	if err != nil {
		return out, err
	}
	if !dramaJSONEqual(marshal(planOrigin), marshal(prepared.PlanOrigin)) {
		return out, invocationError("DRAMA_PLAN_VALIDATION_STALE", "计划校验来源已变化，请保留原要求重新核对")
	}
	p := ProductionPlan{}
	newPlan := request.PlanID == ""
	if newPlan {
		p = ProductionPlan{ID: in.CommandID, RunID: dramaStoreID(in.CommandID, "coordinator"), Revision: 1, Scope: scope, Spec: ProductionSpec{Goal: request.Goal, MaxConcurrent: 1, Budget: request.Budget, Tasks: []ProductionTaskSpec{}}, Tasks: []ProductionTask{}}
		p.Scope.ObjectIDs = []string{request.TargetObjectID}
		p.Scope.AllowedTools = []string{}
		p.Scope.AllowGeneration = false
		p.DomainProfile = &ProductionDomainProfileV1{SchemaVersion: 1, Kind: drama.Profile, InvocationID: p.ID}
		p.Spec.DomainProfile = p.DomainProfile
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+p.ID); e != nil {
			return out, e
		}
		parent := Run{ID: p.RunID, SessionID: dramaStoreID(p.ID, "session"), Scope: p.Scope, Goal: p.Spec.Goal, Modality: "coordination", Mode: "delegated", State: Queued, Revision: 1, PlanRevision: 1, Budget: p.Spec.Budget}
		if e = insertProductionRun(ctx, tx, parent); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, p.ID, p.RunID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(p.Spec)); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason) VALUES($1,1,$2,$3,'drama text task explicitly admitted')`, p.ID, marshal(p.Spec), scope.ActorID); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO drama_agent_plan_bindings(plan_id,request_hash,prepare_command_id) VALUES($1,$2,$3)`, p.ID, dramaHash(request), prepared.CommandID); e != nil {
			return out, e
		}
	} else {
		p, e = lockProduction(ctx, tx, request.PlanID)
		if e != nil {
			return out, e
		}
		if e = dramaPlanOwner(p, scope); e != nil {
			return out, e
		}
		if p.Revision != request.ExpectedPlanRevision || p.Control != "" || p.State.Terminal() {
			return out, invocationError("DRAMA_PLAN_CONFLICT", "原计划已换版、停止或结束")
		}
		// Every new generation consumes an additional explicitly approved allocation.
		p.Spec.Budget.MaxSteps += request.Budget.MaxSteps
		p.Spec.Budget.MaxOutputTokens += request.Budget.MaxOutputTokens
		// This item explicitly approves a fresh duration. Keep one parent horizon
		// covering that allocation; never accept work that is already expired.
		horizon := int(time.Since(p.CreatedAt).Seconds()) + request.Budget.MaxDurationSeconds + 1
		if horizon > p.Spec.Budget.MaxDurationSeconds {
			p.Spec.Budget.MaxDurationSeconds = horizon
		}
		if e = validateDramaCoordinationAllocation(p.Spec.Budget); e != nil {
			return out, invocationError("DRAMA_PLAN_LIMIT", "首批计划累计调用或输出分配已满，请保留原计划另作安排")
		}
		p.Revision++
	}
	if len(p.Spec.Tasks) >= 16 && request.ReplaceTaskID == "" {
		return out, invocationError("DRAMA_PLAN_LIMIT", "首批最多十六项实际任务")
	}
	for _, res := range prepared.Resources {
		if res.Kind == "production_artifact" {
			if writingPlanResource(res) {
				if err := validateWritingPlanPinTx(ctx, tx, scope, p.ID, request.TargetObjectID, prepared.WritingPlan); err != nil {
					return out, err
				}
				continue
			}
			if isProfessionalTask(request.TaskType) {
				freshResource, err := professionalCandidateResourceTx(ctx, tx, scope, p.ID, request.TargetObjectID, res.ID)
				if err != nil {
					return out, err
				}
				if request.TaskType != professionalHandoffRecipient || res.InputRefID != "candidate-source" || dramaHash(freshResource) != dramaHash(res) {
					return out, invocationError("DRAMA_CANDIDATE_CONFLICT", "原专业候选身份、代次或完整内容已变化")
				}
				continue
			}
			var digest string
			var report []byte
			var producerType string
			e = tx.QueryRow(ctx, `SELECT a.report,b.task_type FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id JOIN drama_agent_task_bindings b ON b.task_id=t.id AND b.generation=a.generation WHERE a.id=$1 AND t.plan_id=$2 AND t.generation=a.generation AND a.contract_passed AND a.disposition IN('delivered','accepted')`, res.ID, p.ID).Scan(&report, &producerType)
			if e != nil {
				return out, invocationError("DRAMA_CANDIDATE_UNAVAILABLE", "原候选不再是当前可审阅代次")
			}
			if isProfessionalTask(producerType) {
				return out, invocationError("DRAMA_HANDOFF_PURPOSE_UNSUPPORTED", "专业候选不能转换成其他岗位交接输入")
			}
			digest = dramaHash(json.RawMessage(report))
			if digest != res.Digest {
				return out, invocationError("DRAMA_CANDIDATE_CONFLICT", "原候选内容已变化")
			}
		}
	}
	if len(request.RecheckFindingIDs) > 0 {
		var resources []DramaFrozenResource
		var err error
		if request.TaskType == professionalReviewerTask {
			resources, err = r.professionalRecheckResourcesTx(ctx, tx, p.ID, request.CandidateArtifactID, request.RecheckFindingIDs)
		} else {
			var candidate DramaMaterializedCandidate
			candidate, err = r.MaterializeDramaCandidateTx(ctx, tx, p, request.CandidateArtifactID)
			if err == nil {
				resources, err = r.dramaRecheckResourcesTx(ctx, tx, p.ID, candidate, request.RecheckFindingIDs)
			}
		}
		if err != nil {
			return out, err
		}
		for _, resource := range resources {
			if !dramaFindResource(DramaTaskBinding{Resources: prepared.Resources}, "drama_finding", resource.ID, resource.Digest) {
				return out, invocationError("DRAMA_RECHECK_FINDING_INVALID", "准备后复验问题来源已变化")
			}
		}
	}
	task := ProductionTask{ID: dramaStoreID(in.CommandID, "task"), PlanID: p.ID, Revision: 1, Generation: 1, RunID: dramaStoreID(in.CommandID, "run"), State: "queued", Frozen: prepared.Frozen, Spec: ProductionTaskSpec{LocalID: "task-" + in.CommandID, RoleID: prepared.RoleID, RoleRevision: 1, Recipe: "provider.text", TargetObjectID: request.TargetObjectID, Goal: request.Goal, DependsOn: []string{}, RequiresReview: true, Budget: request.Budget}}
	if request.ReplaceTaskID != "" {
		if newPlan || request.ReworkReceiptID == "" {
			return out, invocationError("DRAMA_REWORK_REQUIRED", "修订必须引用原计划的真实返工收据")
		}
		old, err := scanProductionTask(tx.QueryRow(ctx, `SELECT `+taskColumns+` FROM production_tasks WHERE id=$1 AND plan_id=$2 FOR UPDATE`, request.ReplaceTaskID, p.ID))
		if err != nil {
			return out, err
		}
		if old.Revision != request.ExpectedTaskRevision || old.Control != "" || old.Spec.TargetObjectID != request.TargetObjectID || old.State == "accepted" || old.State == "cancelled" {
			return out, invocationError("DRAMA_TASK_CONFLICT", "返工目标已改变或已确认结束")
		}
		var stored []byte
		if e = tx.QueryRow(ctx, `SELECT receipt FROM drama_agent_reworks WHERE id=$1 AND task_id=$2 AND generation=$3`, request.ReworkReceiptID, old.ID, old.Generation).Scan(&stored); e != nil {
			return out, e
		}
		var rework DramaReworkReceipt
		if e = json.Unmarshal(stored, &rework); e != nil {
			return out, e
		}
		if rework.TargetTaskType != request.TaskType || old.Generation >= 1+request.Limits["maxSemanticReworkRounds"] {
			return out, invocationError("DRAMA_REWORK_LIMIT", "返工类型不符或已超过明确轮次")
		}
		if unresolved, err := invocationUnresolved(ctx, tx, old.RunID); err != nil {
			return out, err
		} else if unresolved {
			return out, invocationError("DRAMA_ORIGINAL_UNRESOLVED", "原请求未核明，不能新建一代替代未知结果")
		}
		var active State
		if e = tx.QueryRow(ctx, `SELECT state FROM runtime_runs WHERE id=$1`, old.RunID).Scan(&active); e != nil {
			return out, e
		}
		if !active.Terminal() {
			return out, invocationError("DRAMA_ORIGINAL_ACTIVE", "原模型任务尚未结束，不能同时派新方向")
		}
		task.ID = old.ID
		task.Generation = old.Generation + 1
		task.Revision = old.Revision + 1
		task.Spec.LocalID = old.Spec.LocalID
		task.Spec.DependsOn = old.Spec.DependsOn
		// Invalidation is diagnostic only: preserved upstream reports/fees remain immutable.
		for _, id := range rework.InvalidateTaskIDs {
			if id == old.ID {
				continue
			}
			if _, e = tx.Exec(ctx, `UPDATE production_tasks SET state='blocked',reason='DRAMA_INPUT_STALE: upstream reworked; original artifact retained',revision=revision+1 WHERE id=$1 AND plan_id=$2 AND state NOT IN('running','cancelled')`, id, p.ID); e != nil {
				return out, e
			}
		}
	}
	for _, res := range prepared.Resources {
		if res.Kind == "production_artifact" {
			var dep string
			if e = tx.QueryRow(ctx, `SELECT t.local_id FROM production_artifacts a JOIN production_tasks t ON t.id=a.task_id WHERE a.id=$1 AND t.plan_id=$2`, res.ID, p.ID).Scan(&dep); e != nil {
				return out, e
			}
			task.Spec.DependsOn = append(task.Spec.DependsOn, dep)
		}
	}
	binding := dramaBindingFor(p, task, prepared)
	if e = drama.ValidateCommon("ContextManifest", binding.Manifest); e != nil {
		return out, e
	}
	child := dramaChildRun(p, task, binding)
	// Preflight the full instructions/tool schemas and output reservation before enqueue.
	memoryMaterial, e := loadDramaMemoryTextsTx(ctx, tx, scope, request.TargetObjectID, request.Goal, binding.MemorySelections, binding.CreativeTeam)
	if e != nil {
		return out, e
	}
	knowledgeMaterial, e := loadDramaKnowledgeTextsTx(ctx, tx, scope, request.TargetObjectID, request.TaskType, request.Goal, binding.KnowledgeSelections, binding.CreativeTeam)
	if e != nil {
		return out, e
	}
	if _, e = compileDramaAgentPromptWithKnowledge(child, binding, nil, memoryMaterial, knowledgeMaterial); e != nil {
		return out, e
	}
	// This batch requires complete source reads before submission. Reject a
	// necessary full-text overflow before the first charged model request,
	// even though the initial prompt contains only the resource index.
	mandatoryReads := []gateway.Message{}
	for _, resource := range binding.Resources {
		if resource.Kind != "entity" && resource.Kind != "script" && resource.Kind != "candidate_script" && !professionalReadableResource(binding, resource) && !writingPlanResource(resource) {
			continue
		}
		mandatoryReads = append(mandatoryReads, gateway.Message{Role: "tool", ToolCallID: "preflight-only", Content: string(resource.Data)})
	}
	if _, e = compileDramaAgentPromptWithKnowledge(child, binding, mandatoryReads, memoryMaterial, knowledgeMaterial); e != nil {
		return out, e
	}
	if e = insertProductionRun(ctx, tx, child); e != nil {
		return out, e
	}
	if request.ReplaceTaskID == "" {
		_, e = tx.Exec(ctx, `INSERT INTO production_tasks(id,plan_id,local_id,run_id,spec,frozen) VALUES($1,$2,$3,$4,$5,$6)`, task.ID, p.ID, task.Spec.LocalID, task.RunID, marshal(task.Spec), marshal(task.Frozen))
		p.Spec.Tasks = append(p.Spec.Tasks, task.Spec)
	} else {
		_, e = tx.Exec(ctx, `UPDATE production_tasks SET generation=$2,revision=$3,run_id=$4,state='queued',reason='',spec=$5,frozen=$6 WHERE id=$1`, task.ID, task.Generation, task.Revision, task.RunID, marshal(task.Spec), marshal(task.Frozen))
		for i, v := range p.Spec.Tasks {
			if v.LocalID == task.Spec.LocalID {
				p.Spec.Tasks[i] = task.Spec
			}
		}
	}
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_task_runs(task_id,generation,run_id,plan_revision,spec,frozen) VALUES($1,$2,$3,$4,$5,$6)`, task.ID, task.Generation, task.RunID, p.Revision, marshal(task.Spec), marshal(task.Frozen)); e != nil {
		return out, e
	}
	if e = BindDramaTaskTx(ctx, tx, binding); e != nil {
		return out, e
	}
	if e = r.checkDramaSourcesTx(ctx, tx, child, binding); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{budget}',$2::jsonb) WHERE id=$1`, p.RunID, marshal(p.Spec.Budget)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE production_plans SET spec=$2,revision=$3,updated_at=now() WHERE id=$1`, p.ID, marshal(p.Spec), p.Revision); e != nil {
		return out, e
	}
	if newPlan {
		_, e = tx.Exec(ctx, `UPDATE production_plan_revisions SET spec=$2 WHERE plan_id=$1 AND revision=1`, p.ID, marshal(p.Spec))
	} else {
		_, e = tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason) VALUES($1,$2,$3,$4,'explicit additional drama allocation')`, p.ID, p.Revision, marshal(p.Spec), scope.ActorID)
	}
	if e != nil {
		return out, e
	}
	out = DramaAdmissionReceipt{CommandID: in.CommandID, PlanID: p.ID, TaskID: task.ID, Generation: task.Generation, RunID: task.RunID, InputDigest: binding.InputDigest}
	if _, e = tx.Exec(ctx, `INSERT INTO drama_agent_commands(command_id,plan_id,actor_id,method,request_hash,request,receipt) VALUES($1,$2,$3,'admit',$4,$5,$6)`, in.CommandID, p.ID, scope.ActorID, dramaHash(map[string]any{"scope": invocationIdentity(scope), "request": in}), marshal(in), marshal(out)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,message_id,workflow_id,kind) VALUES($1,$2,$3,'start') ON CONFLICT DO NOTHING`, p.ID, in.CommandID, "orafo-plan-"+p.ID); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
