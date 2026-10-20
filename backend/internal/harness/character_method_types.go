package harness

import (
	"orafo/internal/domain"
	"time"
)

type CharacterMethodInvocationRequestV1 struct {
	SchemaVersion   int                           `json:"schemaVersion"`
	InvocationID    string                        `json:"invocationId"`
	BranchID        string                        `json:"branchId"`
	SkillRef        string                        `json:"skillRef"`
	MethodSelection MethodSelection               `json:"methodSelection"`
	Input           domain.CharacterMethodInputV1 `json:"input"`
}

func (v CharacterMethodInvocationRequestV1) validate(scope Scope) error {
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.ActorID, scope.BranchID, v.InvocationID, v.MethodSelection.InstallID, v.MethodSelection.DependencyLockID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("CHARACTER_METHOD_INVALID", "原方法、范围及固定安装身份不完整")
		}
	}
	if v.SchemaVersion != 1 || v.BranchID != scope.BranchID || v.Input.Source.BranchID != v.BranchID || v.SkillRef == "" || v.MethodSelection.ExpectedRevision < 1 {
		return invocationError("CHARACTER_METHOD_INVALID", "固定方法版本与原方案不一致")
	}
	return runtimeDomainError(v.Input.Validate())
}
func (v *CharacterMethodInvocationRequestV1) UnmarshalJSON(raw []byte) error {
	type plain CharacterMethodInvocationRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"schemaVersion", "invocationId", "branchId", "skillRef", "methodSelection", "input"}); e != nil {
		return e
	}
	*v = CharacterMethodInvocationRequestV1(p)
	return nil
}

type CreateCharacterMethodInvocationV1 struct {
	Request            CharacterMethodInvocationRequestV1 `json:"request"`
	ExpectedPlanDigest string                             `json:"expectedPlanDigest"`
}

func (v *CreateCharacterMethodInvocationV1) UnmarshalJSON(raw []byte) error {
	type plain CreateCharacterMethodInvocationV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"request", "expectedPlanDigest"}); e != nil {
		return e
	}
	*v = CreateCharacterMethodInvocationV1(p)
	return nil
}

type CharacterMethodPreviewV1 struct {
	SchemaVersion  int                                 `json:"schemaVersion"`
	Kind           string                              `json:"kind"`
	Scope          SkillInvocationScopeV1              `json:"scope"`
	Request        CharacterMethodInvocationRequestV1  `json:"request"`
	DependencyLock MethodDependencyLock                `json:"dependencyLock"`
	Plan           domain.CharacterMethodInitialPlanV1 `json:"plan"`
	PlanDigest     string                              `json:"planDigest"`
}
type CharacterMethodAdmissionV1 struct {
	SchemaVersion    int                                `json:"schemaVersion"`
	Kind             string                             `json:"kind"`
	State            string                             `json:"state"`
	InvocationID     string                             `json:"invocationId"`
	Scope            SkillInvocationScopeV1             `json:"scope"`
	Request          *CreateCharacterMethodInvocationV1 `json:"request,omitempty"`
	CanonicalRequest string                             `json:"canonicalRequest"`
	RequestHash      string                             `json:"requestHash"`
	Preview          *CharacterMethodPreviewV1          `json:"preview,omitempty"`
	Code             string                             `json:"code"`
	Message          string                             `json:"message"`
	RecordedAt       *time.Time                         `json:"recordedAt,omitempty"`
}
