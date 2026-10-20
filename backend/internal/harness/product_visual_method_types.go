package harness

import (
	"orafo/internal/domain"
	"time"
)

type ProductVisualInvocationRequestV1 struct {
	SchemaVersion   int                         `json:"schemaVersion"`
	InvocationID    string                      `json:"invocationId"`
	BranchID        string                      `json:"branchId"`
	SkillRef        string                      `json:"skillRef"`
	MethodSelection MethodSelection             `json:"methodSelection"`
	Input           domain.ProductVisualInputV1 `json:"input"`
}

func (v ProductVisualInvocationRequestV1) validate(scope Scope) error {
	if v.SchemaVersion != 1 || v.BranchID != scope.BranchID || v.Input.Source.BranchID != v.BranchID || v.SkillRef == "" || v.MethodSelection.ExpectedRevision < 1 {
		return invocationError("PRODUCT_VISUAL_METHOD_INVALID", "方法、分支与固定安装选择不完整")
	}
	for _, id := range []string{v.InvocationID, v.BranchID, v.MethodSelection.InstallID, v.MethodSelection.DependencyLockID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("PRODUCT_VISUAL_METHOD_INVALID", "方法身份必须是规范UUID")
		}
	}
	if e := domain.ValidateProductVisualInput(v.Input); e != nil {
		return runtimeDomainError(e)
	}
	return nil
}

type ProductVisualInvocationPreviewV1 struct {
	SchemaVersion         int                                `json:"schemaVersion"`
	Kind                  string                             `json:"kind"`
	Scope                 SkillInvocationScopeV1             `json:"scope"`
	Request               ProductVisualInvocationRequestV1   `json:"request"`
	DependencyLock        MethodDependencyLock               `json:"dependencyLock"`
	Source                domain.FrozenProductVisualSourceV1 `json:"source"`
	Plan                  domain.ProductVisualPlanV1         `json:"plan"`
	RendererProfileDigest string                             `json:"rendererProfileDigest"`
	Digest                string                             `json:"digest"`
}
type CreateProductVisualInvocationV1 struct {
	Request               ProductVisualInvocationRequestV1 `json:"request"`
	ExpectedPreviewDigest string                           `json:"expectedPreviewDigest"`
}
type ProductVisualInvocationReceiptV1 struct {
	SchemaVersion    int                               `json:"schemaVersion"`
	Kind             string                            `json:"kind"`
	State            string                            `json:"state"`
	Scope            SkillInvocationScopeV1            `json:"scope"`
	InvocationID     string                            `json:"invocationId"`
	Request          *CreateProductVisualInvocationV1  `json:"request"`
	CanonicalRequest string                            `json:"canonicalRequest"`
	RequestHash      string                            `json:"requestHash"`
	Preview          *ProductVisualInvocationPreviewV1 `json:"preview"`
	Code             string                            `json:"code"`
	Message          string                            `json:"message"`
	RecordedAt       *time.Time                        `json:"recordedAt"`
}

func (v *ProductVisualInvocationRequestV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualInvocationRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"schemaVersion", "invocationId", "branchId", "skillRef", "methodSelection", "input"}); e != nil {
		return e
	}
	*v = ProductVisualInvocationRequestV1(p)
	return nil
}
func (v *CreateProductVisualInvocationV1) UnmarshalJSON(raw []byte) error {
	type plain CreateProductVisualInvocationV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"request", "expectedPreviewDigest"}); e != nil {
		return e
	}
	*v = CreateProductVisualInvocationV1(p)
	return nil
}
