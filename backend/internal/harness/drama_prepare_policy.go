package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

// DramaPreparePolicy is the creator-facing preparation contract, not the
// Developer's professional prompt or a permission to dispatch a model.
type DramaPreparePolicy struct {
	SpecialtyProfileRef *creativeteam.SpecialtyProfileRef `json:"specialtyProfileRef,omitempty"`
	ProjectID           string                            `json:"projectId"`
	BranchID            string                            `json:"branchId"`
	TargetObjectID      string                            `json:"targetObjectId"`
	TaskType            string                            `json:"taskType"`
	RoleID              string                            `json:"roleId"`
	RoleRevision        int                               `json:"roleRevision"`
	Available           bool                              `json:"available"`
	PolicyDigest        string                            `json:"policyDigest"`
	DefinitionSource    string                            `json:"definitionSource"`
	DefinitionRef       *creativeteam.Ref                 `json:"definitionRef,omitempty"`
	RecipeRef           *creativeteam.Ref                 `json:"recipeRef,omitempty"`
	SlotID              string                            `json:"slotId,omitempty"`
	MemberName          string                            `json:"memberName,omitempty"`
	Limits              map[string]int                    `json:"limits"`
	MemoryPolicy        creativeteam.RetrievalPolicy      `json:"memoryPolicy"`
	KnowledgePolicy     creativeteam.RetrievalPolicy      `json:"knowledgePolicy"`
	Model               string                            `json:"model,omitempty"`
	ConfigurationID     string                            `json:"configurationId,omitempty"`
}

// Historical prepared policies predate one or both retrieval controls. Keep
// those fields absent instead of inventing an invalid empty mode or resolving
// a current developer definition into an original immutable receipt.
func (p DramaPreparePolicy) MarshalJSON() ([]byte, error) {
	type policy DramaPreparePolicy
	out := struct {
		policy
		MemoryPolicy    *creativeteam.RetrievalPolicy `json:"memoryPolicy,omitempty"`
		KnowledgePolicy *creativeteam.RetrievalPolicy `json:"knowledgePolicy,omitempty"`
	}{policy: policy(p)}
	if p.MemoryPolicy.Mode != "" {
		out.MemoryPolicy = &p.MemoryPolicy
	}
	if p.KnowledgePolicy.Mode != "" {
		out.KnowledgePolicy = &p.KnowledgePolicy
	}
	return json.Marshal(out)
}

// The private snapshot retains CreativeTeam for admission/compilation. HTTP
// returns only this allowlisted projection of that original snapshot; it never
// resolves current active configuration while recovering an older prepare.
type DramaPreparedPublic struct {
	StorySeries             *DramaStorySeriesSummary  `json:"storySeries,omitempty"`
	WritingPlan             *data.DramaWritingPlanPin `json:"writingPlan,omitempty"`
	OrdinaryWritingWorkflow int                       `json:"ordinaryWritingWorkflow,omitempty"`
	CommandID               string                    `json:"commandId"`
	Request                 DramaPrepareRequest       `json:"request"`
	RoleID                  string                    `json:"roleId"`
	InputDigest             string                    `json:"inputDigest"`
	ConfigurationID         string                    `json:"configurationId"`
	Resources               []DramaFrozenResource     `json:"resources"`
	Frozen                  ProductionFrozen          `json:"frozen"`
	InputVector             map[string]any            `json:"inputVector"`
	ApprovalRequired        string                    `json:"approvalRequired"`
	DefinitionSourceDigest  string                    `json:"definitionSourceDigest,omitempty"`
	PreparationPolicy       *DramaPreparePolicy       `json:"preparationPolicy,omitempty"`
	MemorySelections        []DramaMemorySelection    `json:"memorySelections,omitempty"`
	MemoryInvalidated       bool                      `json:"memoryInvalidated,omitempty"`
	MemoryPayloadDeleted    bool                      `json:"memoryPayloadDeleted,omitempty"`
	KnowledgeSelections     []DramaKnowledgeSelection `json:"knowledgeSelections,omitempty"`
	KnowledgeInvalidated    bool                      `json:"knowledgeInvalidated,omitempty"`
	KnowledgePayloadDeleted bool                      `json:"knowledgePayloadDeleted,omitempty"`
}

func dramaPreparedPublic(in DramaPrepared) DramaPreparedPublic {
	return DramaPreparedPublic{StorySeries: dramaSeriesSummary(in.StorySeries), WritingPlan: in.WritingPlan, OrdinaryWritingWorkflow: in.OrdinaryWritingWorkflow, CommandID: in.CommandID, Request: in.Request, RoleID: in.RoleID, InputDigest: in.InputDigest, ConfigurationID: in.ConfigurationID, Resources: in.Resources, Frozen: in.Frozen, InputVector: in.InputVector, ApprovalRequired: in.ApprovalRequired, DefinitionSourceDigest: in.DefinitionSourceDigest, PreparationPolicy: in.PreparationPolicy, MemorySelections: in.MemorySelections, MemoryInvalidated: in.MemoryInvalidated, MemoryPayloadDeleted: in.MemoryPayloadDeleted, KnowledgeSelections: in.KnowledgeSelections, KnowledgeInvalidated: in.KnowledgeInvalidated, KnowledgePayloadDeleted: in.KnowledgePayloadDeleted}
}

func (r *Repository) DramaPreparePolicy(ctx context.Context, scope Scope, target, taskType string, selection ...*creativeteam.RuntimeSelection) (DramaPreparePolicy, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return DramaPreparePolicy{}, err
	}
	defer tx.Rollback(ctx)
	out, err := resolveDramaPreparePolicyTx(ctx, tx, scope, target, taskType, selection...)
	if err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

// Shared by the read-only endpoint and actual Prepare's transaction. Existing
// production authority, source eligibility and configuration locks are retained;
// no Run, command, provider quote, approval or configuration is written.
func resolveDramaPreparePolicyTx(ctx context.Context, tx pgx.Tx, scope Scope, target, taskType string, selection ...*creativeteam.RuntimeSelection) (DramaPreparePolicy, error) {
	task, err := drama.Task(taskType)
	if err != nil {
		return DramaPreparePolicy{}, err
	}
	if !domain.ValidID(target) || !domain.ValidID(scope.ProjectID) || !domain.ValidID(scope.BranchID) || !domain.ValidID(scope.WorkspaceID) || !domain.ValidID(scope.ActorID) {
		return DramaPreparePolicy{}, invocationError("DRAMA_SCOPE_INVALID", "准备策略需要明确工程、分支、目标和当前作者")
	}
	if err = data.LockKnowledgeReferencesTx(ctx, tx, data.Principal{UserID: scope.ActorID, WorkspaceID: scope.WorkspaceID}); err != nil {
		return DramaPreparePolicy{}, err
	}
	if err = productionAuthority(ctx, tx, scope, scope.ActorID, true); err != nil {
		return DramaPreparePolicy{}, err
	}
	var revision int64
	if err = tx.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id::text=$1 AND workspace_id::text=$2 AND project_id::text=$3 AND branch_id::text=$4 FOR SHARE`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&revision); err != nil {
		if err == pgx.ErrNoRows {
			return DramaPreparePolicy{}, invocationError("DRAMA_SCOPE_DENIED", "目标不在当前工程与分支")
		}
		return DramaPreparePolicy{}, err
	}
	_, resources, err := dramaTaskSourceResourcesTx(ctx, tx, scope, target, revision, taskType)
	if err != nil {
		return DramaPreparePolicy{}, err
	}
	if task.RoleID == "director" && !isProfessionalTask(taskType) {
		if err = validateDramaDirectorSourceTx(ctx, tx, scope, target, resources); err != nil {
			return DramaPreparePolicy{}, err
		}
	}
	var selected *creativeteam.RuntimeSelection
	if len(selection) > 1 {
		return DramaPreparePolicy{}, invocationError("DRAMA_REQUEST_INVALID", "one explicit recipe slot is required")
	}
	if len(selection) == 1 {
		selected = selection[0]
	}
	team, err := data.ResolveSelectedCreativeTeamRuntimeTx(ctx, tx, scope.WorkspaceID, task.RoleID, taskType, selected)
	if err != nil {
		return DramaPreparePolicy{}, err
	}
	return assembleDramaPreparePolicy(scope, target, task, team)
}

func assembleDramaPreparePolicy(scope Scope, target string, task drama.TaskDefinition, team creativeteam.RuntimeBinding) (DramaPreparePolicy, error) {
	out := DramaPreparePolicy{ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: target, TaskType: task.TaskType, RoleID: task.RoleID, RoleRevision: 1, Available: true, DefinitionSource: "legacy_builtin", Limits: map[string]int{}}
	out.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "disabled"}
	out.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "disabled"}
	registered, err := drama.Task(task.TaskType)
	if err != nil || registered.RoleID != task.RoleID {
		return DramaPreparePolicy{}, invocationError("DRAMA_TASK_UNAVAILABLE", "准备策略不能扩大已注册的岗位任务")
	}
	for key, value := range creativeteam.HardLimits() {
		out.Limits[key] = int(value)
	}
	if team.Legacy {
		if team.Definition != nil || team.DefinitionRef != nil || team.Recipe != nil || team.RecipeRef != nil {
			return DramaPreparePolicy{}, invocationError("DRAMA_TEAM_INVALID", "旧合同不能夹带专业定义")
		}
	} else {
		if team.Definition == nil || team.DefinitionRef == nil || team.Definition.RoleID == nil || *team.Definition.RoleID != task.RoleID || team.DefinitionRef.Kind != creativeteam.DefinitionKind || team.DefinitionRef.ID != team.Definition.PersonaID || !creativeteam.ValidRef(*team.DefinitionRef) || creativeteam.Digest(marshal(team.Definition)) != team.DefinitionRef.Digest {
			return DramaPreparePolicy{}, invocationError("DRAMA_TEAM_INVALID", "固定专业定义与岗位或摘要不符")
		}
		if err = creativeteam.CheckTask(*team.Definition, task.TaskType); err != nil {
			return DramaPreparePolicy{}, invocationError("DRAMA_TEAM_INVALID", err.Error())
		}
		for key, value := range out.Limits {
			cap, ok := team.Definition.Limits[key]
			if !ok || cap < 0 {
				return DramaPreparePolicy{}, invocationError("DRAMA_TEAM_LIMIT", "专业配置缺少完整有限上限")
			}
			if cap < int64(value) {
				out.Limits[key] = int(cap)
			}
		}
		out.DefinitionSource = "creative_team"
		out.DefinitionRef = team.DefinitionRef
		out.RecipeRef = team.RecipeRef
		if isProfessionalTask(task.TaskType) && team.RecipeRef != nil {
			out.SlotID = team.SlotID
		}
		out.MemberName = team.MemberName
		out.MemoryPolicy = team.Definition.MemoryPolicy
		out.KnowledgePolicy = DramaKnowledgePolicyForTask(task.TaskType, team.Definition.KnowledgePolicy)
	}
	if out.Limits["deadlineMs"] < 1000 {
		return DramaPreparePolicy{}, invocationError("DRAMA_TEAM_LIMIT", "专业期限小于原预算可表达的最少一秒，当前任务不可准备")
	}
	// Scope includes the current actor. A same-name target, task or configuration
	// in a different project/branch is never the same preparation policy.
	out.PolicyDigest = dramaHash(map[string]any{"scope": invocationIdentity(scope), "policy": out})
	return out, nil
}

func (s *Service) dramaPreparePolicyHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		writeDramaError(w, invocationError("DRAMA_REQUEST_INVALID", "准备策略查询编码无效"))
		return
	}
	allowed := map[string]bool{"projectId": true, "branchId": true, "targetObjectId": true, "taskType": true, "teamRecipeSelection": true, "specialtySelection": true}
	for key, values := range q {
		if !allowed[key] || len(values) != 1 || values[0] == "" {
			writeDramaError(w, invocationError("DRAMA_REQUEST_INVALID", "准备策略查询包含未知、重复或空字段"))
			return
		}
	}
	if (len(q) != 4 && !(len(q) == 5 && (q.Get("teamRecipeSelection") != "" || q.Get("specialtySelection") != ""))) || !domain.ValidID(q.Get("projectId")) || !domain.ValidID(q.Get("branchId")) || !domain.ValidID(q.Get("targetObjectId")) {
		writeDramaError(w, invocationError("DRAMA_SCOPE_INVALID", "请选择明确工程、分支和目标"))
		return
	}
	if err = s.authorizeProfessionalHTTP(r, q.Get("taskType")); err != nil {
		writeDramaError(w, err)
		return
	}
	scope, err := s.dramaHTTPScope(r, q.Get("projectId"), q.Get("branchId"))
	if err != nil {
		writeDramaError(w, err)
		return
	}
	selection, parseErr := creativeteam.ParseRuntimeSelection(q.Get("teamRecipeSelection"))
	if parseErr != nil {
		writeDramaError(w, invocationError("DRAMA_REQUEST_INVALID", parseErr.Error()))
		return
	}
	profileSelection, parseErr := parseDramaSpecialtySelection(q.Get("specialtySelection"))
	if parseErr != nil {
		writeDramaError(w, invocationError("DRAMA_REQUEST_INVALID", parseErr.Error()))
		return
	}
	var out DramaPreparePolicy
	if isSpecialtyTask(q.Get("taskType")) {
		if selection != nil {
			writeDramaError(w, invocationError("DRAMA_SPECIALTY_COMBINATION_UNSUPPORTED", "专项未登记团队组合"))
			return
		}
		out, err = s.Repo.DramaSpecialtyPreparePolicy(r.Context(), scope, q.Get("targetObjectId"), q.Get("taskType"), profileSelection)
	} else {
		if profileSelection != nil {
			writeDramaError(w, invocationError("DRAMA_SPECIALTY_INVALID", "普通任务不能夹带专项"))
			return
		}
		out, err = s.Repo.DramaPreparePolicy(r.Context(), scope, q.Get("targetObjectId"), q.Get("taskType"), selection)
	}
	if err != nil {
		writeDramaError(w, err)
		return
	}
	if isPrivateCreativeTextTask(q.Get("taskType")) && s.Gateway != nil {
		capability, configuration, e := s.Gateway.MethodConfiguration("text.generate")
		if e != nil {
			writeDramaError(w, e)
			return
		}
		out.Model, out.ConfigurationID = capability.Model, configuration
	}
	writeJSON(w, http.StatusOK, out)
}
