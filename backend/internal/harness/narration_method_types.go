package harness

import (
	"orafo/internal/domain"
	"time"
)

type NarrationMethodInvocationRequestV1 struct {
	SchemaVersion   int                            `json:"schemaVersion"`
	InvocationID    string                         `json:"invocationId"`
	BranchID        string                         `json:"branchId"`
	SkillRef        string                         `json:"skillRef"`
	MethodSelection MethodSelection                `json:"methodSelection"`
	Input           domain.NarrationMethodInputV1  `json:"input"`
	Budget          domain.NarrationMethodBudgetV1 `json:"budget"`
	MaxConcurrent   int                            `json:"maxConcurrent"`
}

func (v NarrationMethodInvocationRequestV1) validate(scope Scope) error {
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.ActorID, scope.BranchID, v.InvocationID, v.MethodSelection.InstallID, v.MethodSelection.DependencyLockID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("NARRATION_METHOD_INVALID", "原方法、范围与固定安装身份不完整")
		}
	}
	if v.SchemaVersion != 1 || v.BranchID != scope.BranchID || v.SkillRef == "" || v.MethodSelection.ExpectedRevision < 1 || v.MaxConcurrent < 1 || v.MaxConcurrent > 4 {
		return invocationError("NARRATION_METHOD_INVALID", "本次方法版本或同时制作上限无效")
	}
	if e := v.Input.Validate(); e != nil {
		return runtimeDomainError(e)
	}
	return runtimeDomainError(v.Budget.Validate())
}
func (v *NarrationMethodInvocationRequestV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationMethodInvocationRequestV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"schemaVersion", "invocationId", "branchId", "skillRef", "methodSelection", "input", "budget", "maxConcurrent"}, nil); e != nil {
		return invocationError("NARRATION_METHOD_INVALID", "旁白方法请求含无效、重复或缺失字段")
	}
	*v = NarrationMethodInvocationRequestV1(p)
	return nil
}

type CreateNarrationMethodInvocationV1 struct {
	Request            NarrationMethodInvocationRequestV1 `json:"request"`
	ExpectedPlanDigest string                             `json:"expectedPlanDigest"`
}

func (v *CreateNarrationMethodInvocationV1) UnmarshalJSON(raw []byte) error {
	type plain CreateNarrationMethodInvocationV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"request", "expectedPlanDigest"}, nil); e != nil {
		return invocationError("NARRATION_METHOD_INVALID", "请核对完整旁白方案")
	}
	*v = CreateNarrationMethodInvocationV1(p)
	return nil
}

type NarrationMethodPreviewV1 struct {
	SchemaVersion  int                                 `json:"schemaVersion"`
	Kind           string                              `json:"kind"`
	Scope          SkillInvocationScopeV1              `json:"scope"`
	Request        NarrationMethodInvocationRequestV1  `json:"request"`
	DependencyLock MethodDependencyLock                `json:"dependencyLock"`
	Plan           domain.NarrationMethodInitialPlanV1 `json:"plan"`
	PlanDigest     string                              `json:"planDigest"`
}
type NarrationMethodAdmissionV1 struct {
	SchemaVersion    int                                `json:"schemaVersion"`
	Kind             string                             `json:"kind"`
	State            string                             `json:"state"`
	InvocationID     string                             `json:"invocationId"`
	Scope            SkillInvocationScopeV1             `json:"scope"`
	Request          *CreateNarrationMethodInvocationV1 `json:"request"`
	CanonicalRequest string                             `json:"canonicalRequest"`
	RequestHash      string                             `json:"requestHash"`
	Preview          *NarrationMethodPreviewV1          `json:"preview"`
	Code             string                             `json:"code"`
	Message          string                             `json:"message"`
	RecordedAt       *time.Time                         `json:"recordedAt"`
}
