package harness

import (
	"errors"
	"fmt"
	"orafo/internal/domain"
	"strings"
	"time"
)

// Agent definitions are executable contracts. Deterministic recipes are labeled
// as such; they do not pretend that a model has authored or reviewed the work.
type ProductionRole struct {
	ID             string   `json:"id"`
	Revision       int      `json:"revision"`
	Name           string   `json:"name"`
	Responsibility string   `json:"responsibility"`
	Recipes        []string `json:"recipes"`
	OutputContract string   `json:"outputContract"`
}

func ProductionRoles() []ProductionRole {
	return []ProductionRole{
		{ID: "script_editor", Revision: 1, Name: "文稿与编辑", Responsibility: "整理已有文稿或在授权范围生成文稿候选；不采纳、不覆盖正文", Recipes: []string{"text.prepare", "provider.text"}, OutputContract: "至少一个同对象、同分支的非空文本候选"},
		{ID: "media_producer", Revision: 1, Name: "影像制作", Responsibility: "按固定目标和预算制作图片候选；不采纳、不替换剪辑", Recipes: []string{"provider.image"}, OutputContract: "至少一个同对象、同分支的可解码图片候选"},
		{ID: "technical_reviewer", Revision: 1, Name: "素材技术检查", Responsibility: "读取授权素材并核对实际字节和登记信息，不判断审美质量", Recipes: []string{"asset.inspect"}, OutputContract: "引用真实素材的 SHA256、字节数与类型检查报告"},
	}
}

type ProductionTaskSpec struct {
	Size            string   `json:"size,omitempty"`
	CreativeMatters []string `json:"creativeMatters,omitempty"`
	LocalID         string   `json:"localId"`
	RoleID          string   `json:"roleId"`
	RoleRevision    int      `json:"roleRevision"`
	Recipe          string   `json:"recipe"`
	TargetObjectID  string   `json:"targetObjectId"`
	SourceAssetID   string   `json:"sourceAssetId,omitempty"`
	Goal            string   `json:"goal"`
	DependsOn       []string `json:"dependsOn"`
	RequiresReview  bool     `json:"requiresReview"`
	Budget          Budget   `json:"budget"`
}
type ProductionSpec struct {
	DomainProfile *ProductionDomainProfileV1 `json:"domainProfile,omitempty"`
	Goal          string                     `json:"goal"`
	MaxConcurrent int                        `json:"maxConcurrent"`
	Budget        Budget                     `json:"budget"`
	Tasks         []ProductionTaskSpec       `json:"tasks"`
}
type ProductionFrozen struct {
	ObjectID       string                     `json:"objectId"`
	ObjectRevision int64                      `json:"objectRevision"`
	Title          string                     `json:"title"`
	Type           string                     `json:"type"`
	Content        string                     `json:"content"`
	Properties     map[string]any             `json:"properties"`
	Constraints    []map[string]any           `json:"constraints"`
	Asset          map[string]any             `json:"asset,omitempty"`
	CapturedAt     time.Time                  `json:"capturedAt"`
	Brief          *domain.BriefInputSnapshot `json:"brief,omitempty"`
}
type ProductionTask struct {
	ID         string             `json:"id"`
	PlanID     string             `json:"planId"`
	Revision   int64              `json:"revision"`
	Generation int                `json:"generation"`
	RunID      string             `json:"runId"`
	State      string             `json:"state"`
	Control    string             `json:"control,omitempty"`
	Reason     string             `json:"reason,omitempty"`
	Spec       ProductionTaskSpec `json:"spec"`
	Frozen     ProductionFrozen   `json:"frozen"`
	AssigneeID string             `json:"assigneeId,omitempty"`
	CreatedAt  time.Time          `json:"createdAt"`
	UpdatedAt  time.Time          `json:"updatedAt"`
}
type ProductionArtifact struct {
	ID             string         `json:"id"`
	TaskID         string         `json:"taskId"`
	Generation     int            `json:"generation"`
	RunID          string         `json:"runId"`
	Kind           string         `json:"kind"`
	Refs           []string       `json:"refs"`
	Report         map[string]any `json:"report"`
	Checks         []string       `json:"checks"`
	ContractPassed bool           `json:"contractPassed"`
	SourceRevision int64          `json:"sourceRevision"`
	Disposition    string         `json:"disposition"`
	CreatedAt      time.Time      `json:"createdAt"`
}
type ProductionHandoff struct {
	ID         string         `json:"id"`
	TaskID     string         `json:"taskId"`
	Generation int            `json:"generation"`
	ActorID    string         `json:"actorId"`
	Package    map[string]any `json:"package"`
	Status     string         `json:"status"`
	CreatedAt  time.Time      `json:"createdAt"`
}
type ProductionPlan struct {
	DomainProfile *ProductionDomainProfileV1 `json:"domainProfile,omitempty"`
	ID            string                     `json:"id"`
	RunID         string                     `json:"runId"`
	Revision      int64                      `json:"revision"`
	Scope         Scope                      `json:"scope"`
	Spec          ProductionSpec             `json:"spec"`
	Control       string                     `json:"control,omitempty"`
	State         State                      `json:"state"`
	Reason        string                     `json:"reason,omitempty"`
	Tasks         []ProductionTask           `json:"tasks"`
	Artifacts     []ProductionArtifact       `json:"artifacts"`
	Inputs        []ProductionInput          `json:"inputs"`
	Handoffs      []ProductionHandoff        `json:"handoffs"`
	CreatedAt     time.Time                  `json:"createdAt"`
}
type ProductionTaskChange struct {
	Goal                   string `json:"goal,omitempty"`
	SourceAssetID          string `json:"sourceAssetId,omitempty"`
	ExpectedObjectRevision int64  `json:"expectedObjectRevision"`
}
type ProductionReturn struct {
	ArtifactRefs           []string `json:"artifactRefs"`
	ExpectedObjectRevision int64    `json:"expectedObjectRevision"`
	Note                   string   `json:"note"`
}
type ProductionInput struct {
	MessageID             string                          `json:"messageId"`
	PlanID                string                          `json:"planId"`
	ActorID               string                          `json:"actorId"`
	Kind                  string                          `json:"kind"`
	TaskIDs               []string                        `json:"taskIds"`
	ExpectedPlanRevision  int64                           `json:"expectedPlanRevision"`
	ExpectedTaskRevisions map[string]int64                `json:"expectedTaskRevisions"`
	Text                  string                          `json:"text,omitempty"`
	Changes               map[string]ProductionTaskChange `json:"changes,omitempty"`
	Returns               map[string]ProductionReturn     `json:"returns,omitempty"`
	Receipt               string                          `json:"receipt"`
	Result                map[string]any                  `json:"result"`
	ReceivedAt            time.Time                       `json:"receivedAt"`
	AppliedAt             *time.Time                      `json:"appliedAt,omitempty"`
}

// The workflow receives identifiers/status only; material, prompts and reports
// remain in PostgreSQL and the artifact store, outside Temporal history.
type ProductionDispatch struct {
	ExecutionKind string                      `json:"executionKind,omitempty"`
	Domain        *ProductionDomainDispatchV1 `json:"domain,omitempty"`
	TaskID        string                      `json:"taskId"`
	RunID         string                      `json:"runId"`
	Generation    int                         `json:"generation"`
	Provider      bool                        `json:"provider"`
}
type ProductionTick struct {
	Done     bool                 `json:"done"`
	Dispatch []ProductionDispatch `json:"dispatch"`
	Reason   string               `json:"reason,omitempty"`
}

func (s *ProductionSpec) Validate() error {
	if s.DomainProfile != nil {
		return errors.New("PRODUCTION_DOMAIN_ADMISSION_REQUIRED: domain profile must use its actual dedicated admission")
	}
	if strings.TrimSpace(s.Goal) == "" || len(s.Goal) > 8000 || len(s.Tasks) < 1 || len(s.Tasks) > 16 || s.MaxConcurrent < 1 || s.MaxConcurrent > 4 {
		return errors.New("PLAN_INVALID: goal and 1–16 tasks, concurrency 1–4 required")
	}
	s.Budget.Defaults()
	if e := s.Budget.Validate(); e != nil {
		return e
	}
	ids := map[string]int{}
	steps, images, tokens := 0, 0, 0
	for i := range s.Tasks {
		t := &s.Tasks[i]
		if e := validateProductionImageSize(t.Recipe, t.Size); e != nil {
			return e
		}
		if e := validateCreativeMatters(*t); e != nil {
			return e
		}
		if t.LocalID == "" || len(t.LocalID) > 80 || strings.TrimSpace(t.Goal) == "" || len(t.Goal) > 8000 {
			return errors.New("TASK_INVALID: local identity and goal required")
		}
		if _, exists := ids[t.LocalID]; exists {
			return errors.New("TASK_ID_DUPLICATE")
		}
		ids[t.LocalID] = i
		valid := false
		for _, role := range ProductionRoles() {
			if role.ID == t.RoleID && role.Revision == t.RoleRevision {
				for _, recipe := range role.Recipes {
					valid = valid || recipe == t.Recipe
				}
			}
		}
		if !valid {
			return fmt.Errorf("AGENT_CONTRACT_MISMATCH: %s cannot execute %s", t.RoleID, t.Recipe)
		}
		t.Budget.Defaults()
		if e := t.Budget.Validate(); e != nil {
			return e
		}
		if t.Budget.MaxSteps != 1 {
			return errors.New("ROLE_RECIPE_SINGLE_STEP_REQUIRED: each version-1 specialist has one output operation")
		}
		if t.Recipe == "provider.image" && t.Budget.MaxImages != 1 {
			return errors.New("ROLE_RECIPE_SINGLE_IMAGE_REQUIRED")
		}
		if t.Budget.MaxDurationSeconds > s.Budget.MaxDurationSeconds {
			return errors.New("TASK_DEADLINE_EXCEEDS_PLAN")
		}
		steps += t.Budget.MaxSteps
		images += t.Budget.MaxImages
		tokens += t.Budget.MaxOutputTokens
		if t.Recipe == "provider.image" && t.Budget.MaxImages < 1 {
			return errors.New("IMAGE_BUDGET_REQUIRED")
		}
		if !strings.HasPrefix(t.Recipe, "provider.") && t.Budget.MaxImages != 0 {
			return errors.New("LOCAL_RECIPE_IMAGE_BUDGET_INVALID")
		}
	}
	if steps > s.Budget.MaxSteps || images > s.Budget.MaxImages || tokens > s.Budget.MaxOutputTokens {
		return errors.New("TASK_ALLOCATIONS_EXCEED_PLAN_BUDGET")
	}
	visited := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		if visited[id] == 1 {
			return errors.New("TASK_DEPENDENCY_CYCLE")
		}
		if visited[id] == 2 {
			return nil
		}
		visited[id] = 1
		for _, dep := range s.Tasks[ids[id]].DependsOn {
			if _, ok := ids[dep]; !ok {
				return errors.New("TASK_DEPENDENCY_MISSING")
			}
			if e := visit(dep); e != nil {
				return e
			}
		}
		visited[id] = 2
		return nil
	}
	for id := range ids {
		if e := visit(id); e != nil {
			return e
		}
	}
	return nil
}
