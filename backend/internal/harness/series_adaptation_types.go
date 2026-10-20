package harness

import (
	"orafo/internal/domain"
	"time"
)

type SeriesAdaptationWorkspaceV1 struct {
	SourceConfirmedDigest string                      `json:"sourceConfirmedDigest"`
	MatrixConfirmedDigest string                      `json:"matrixConfirmedDigest"`
	Protections           []domain.SeriesProtectionV1 `json:"protections"`
}

type SeriesAdaptationRequestV1 struct {
	SchemaVersion   int                            `json:"schemaVersion"`
	InvocationID    string                         `json:"invocationId"`
	BranchID        string                         `json:"branchId"`
	SkillRef        string                         `json:"skillRef"`
	MethodSelection MethodSelection                `json:"methodSelection"`
	Input           domain.SeriesAdaptationInputV1 `json:"input"`
	MaxConcurrent   int                            `json:"maxConcurrent"`
}

func (v SeriesAdaptationRequestV1) validate(scope Scope) error {
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, v.InvocationID, v.MethodSelection.InstallID, v.MethodSelection.DependencyLockID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("SERIES_ADAPTATION_INVALID", "原方法、范围与固定安装身份不完整")
		}
	}
	if v.SchemaVersion != 1 || v.BranchID != scope.BranchID || v.SkillRef == "" || v.MethodSelection.ExpectedRevision < 1 || v.MaxConcurrent < 1 || v.MaxConcurrent > 4 {
		return invocationError("SERIES_ADAPTATION_INVALID", "本次方法版本或同时制作上限无效")
	}
	return runtimeDomainError(v.Input.Validate())
}
func (v *SeriesAdaptationRequestV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAdaptationRequestV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"schemaVersion", "invocationId", "branchId", "skillRef", "methodSelection", "input", "maxConcurrent"}, nil); e != nil {
		return invocationError("SERIES_ADAPTATION_INVALID", "系列适配请求包含无效、重复或缺失字段")
	}
	*v = SeriesAdaptationRequestV1(p)
	return nil
}

type CreateSeriesAdaptationV1 struct {
	Request            SeriesAdaptationRequestV1 `json:"request"`
	ExpectedPlanDigest string                    `json:"expectedPlanDigest"`
}

func (v *CreateSeriesAdaptationV1) UnmarshalJSON(raw []byte) error {
	type plain CreateSeriesAdaptationV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"request", "expectedPlanDigest"}, nil); e != nil {
		return invocationError("SERIES_ADAPTATION_INVALID", "请核对本次完整适配方案")
	}
	*v = CreateSeriesAdaptationV1(p)
	return nil
}

type SeriesAdaptationPreviewV1 struct {
	SchemaVersion  int                                  `json:"schemaVersion"`
	Kind           string                               `json:"kind"`
	Scope          SkillInvocationScopeV1               `json:"scope"`
	Request        SeriesAdaptationRequestV1            `json:"request"`
	DependencyLock MethodDependencyLock                 `json:"dependencyLock"`
	Plan           domain.SeriesAdaptationInitialPlanV1 `json:"plan"`
	PlanDigest     string                               `json:"planDigest"`
}
type SeriesAdaptationAdmissionV1 struct {
	SchemaVersion    int                        `json:"schemaVersion"`
	Kind             string                     `json:"kind"`
	State            string                     `json:"state"`
	InvocationID     string                     `json:"invocationId"`
	Scope            SkillInvocationScopeV1     `json:"scope"`
	Request          *CreateSeriesAdaptationV1  `json:"request"`
	CanonicalRequest string                     `json:"canonicalRequest"`
	RequestHash      string                     `json:"requestHash"`
	Preview          *SeriesAdaptationPreviewV1 `json:"preview"`
	Code             string                     `json:"code"`
	Message          string                     `json:"message"`
	RecordedAt       *time.Time                 `json:"recordedAt"`
}
