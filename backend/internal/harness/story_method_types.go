package harness

import (
	"orafo/internal/domain"
	"time"
)

type StoryMethodInvocationRequestV1 struct {
	SchemaVersion   int                        `json:"schemaVersion"`
	InvocationID    string                     `json:"invocationId"`
	BranchID        string                     `json:"branchId"`
	SkillRef        string                     `json:"skillRef"`
	MethodSelection MethodSelection            `json:"methodSelection"`
	Input           domain.StoryMethodInputV1  `json:"input"`
	Budget          domain.StoryMethodBudgetV1 `json:"budget"`
	MaxConcurrent   int                        `json:"maxConcurrent"`
}
type CreateStoryMethodInvocationV1 struct {
	Request            StoryMethodInvocationRequestV1 `json:"request"`
	ExpectedPlanDigest string                         `json:"expectedPlanDigest"`
}
type StoryMethodPreviewV1 struct {
	SchemaVersion  int                                 `json:"schemaVersion"`
	Kind           string                              `json:"kind"`
	Request        StoryMethodInvocationRequestV1      `json:"request"`
	Scope          SkillInvocationScopeV1              `json:"scope"`
	DependencyLock MethodDependencyLock                `json:"dependencyLock"`
	Source         *domain.StoryMethodSourceSnapshotV1 `json:"source"`
	Expansion      domain.StoryMethodExpansionV1       `json:"expansion"`
	PlanDigest     string                              `json:"planDigest"`
}
type StoryMethodAdmissionV1 struct {
	SchemaVersion    int                            `json:"schemaVersion"`
	Kind             string                         `json:"kind"`
	State            string                         `json:"state"`
	InvocationID     string                         `json:"invocationId"`
	Scope            SkillInvocationScopeV1         `json:"scope"`
	Request          *CreateStoryMethodInvocationV1 `json:"request"`
	CanonicalRequest string                         `json:"canonicalRequest"`
	RequestHash      string                         `json:"requestHash"`
	Preview          *StoryMethodPreviewV1          `json:"preview"`
	Code             string                         `json:"code"`
	Message          string                         `json:"message"`
	RecordedAt       *time.Time                     `json:"recordedAt"`
}

func validateStoryMethodRequest(scope Scope, in StoryMethodInvocationRequestV1) error {
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, in.InvocationID, in.MethodSelection.InstallID, in.MethodSelection.DependencyLockID} {
		if !domain.ValidProjectRecipeID(id) {
			return &RuntimeError{"STORY_METHOD_INVALID", "本次方法、范围与固定安装身份不完整"}
		}
	}
	if in.SchemaVersion != 1 || in.BranchID != scope.BranchID || in.MethodSelection.ExpectedRevision < 1 || in.MaxConcurrent < 1 || in.MaxConcurrent > 4 || in.SkillRef == "" {
		return &RuntimeError{"STORY_METHOD_INVALID", "请核对固定方法版本、方案和并行数量"}
	}
	if e := in.Input.Validate(); e != nil {
		return runtimeDomainError(e)
	}
	return runtimeDomainError(in.Budget.Validate())
}

type StoryMethodRunRefV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	InvocationID  string `json:"invocationId"`
	GroupID       string `json:"groupId"`
	ItemID        string `json:"itemId"`
	Generation    int    `json:"generation"`
	OperationID   string `json:"operationId"`
	SourceDigest  string `json:"sourceDigest"`
}
