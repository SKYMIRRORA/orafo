package harness

import (
	"orafo/internal/domain"
	"time"
)

type ProductVisualMethodRenderRequestV1 struct {
	Action     domain.ProductVisualActionV1 `json:"action"`
	OutputSize string                       `json:"outputSize"`
	Design     domain.ProductVisualEntityV1 `json:"design"`
}

func (v ProductVisualMethodRenderRequestV1) validate(scope Scope) error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if v.Action.BranchID != scope.BranchID || !domain.ValidID(v.Design.EntityID) || v.Design.Revision < 1 || (v.OutputSize != "square" && v.OutputSize != "portrait" && v.OutputSize != "landscape") {
		return invocationError("PRODUCT_VISUAL_RENDER_INVALID", "请固定原尺寸与已保存设计版本")
	}
	return nil
}
func (v *ProductVisualMethodRenderRequestV1) UnmarshalJSON(raw []byte) error {
	type plain ProductVisualMethodRenderRequestV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"action", "outputSize", "design"}); e != nil {
		return e
	}
	*v = ProductVisualMethodRenderRequestV1(p)
	return nil
}

type ProductVisualMethodRenderPreviewV1 struct {
	SchemaVersion             int                                `json:"schemaVersion"`
	Kind                      string                             `json:"kind"`
	Request                   ProductVisualMethodRenderRequestV1 `json:"request"`
	RenderID                  string                             `json:"renderId"`
	Width                     int                                `json:"width"`
	Height                    int                                `json:"height"`
	Background                domain.ProductVisualCandidateV1    `json:"background"`
	ProfileDigest             string                             `json:"profileDigest"`
	SavedDesignSHA256         string                             `json:"savedDesignSha256"`
	RenderSpecificationSHA256 string                             `json:"renderSpecificationSha256"`
	ProviderOperations        int                                `json:"providerOperations"`
	Digest                    string                             `json:"digest"`
}
type CreateProductVisualMethodRenderV1 struct {
	Request               ProductVisualMethodRenderRequestV1 `json:"request"`
	ExpectedPreviewDigest string                             `json:"expectedPreviewDigest"`
}

func (v *CreateProductVisualMethodRenderV1) UnmarshalJSON(raw []byte) error {
	type plain CreateProductVisualMethodRenderV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"request", "expectedPreviewDigest"}); e != nil {
		return e
	}
	*v = CreateProductVisualMethodRenderV1(p)
	return nil
}

type ProductVisualMethodRenderReceiptV1 struct {
	SchemaVersion    int                                 `json:"schemaVersion"`
	Kind             string                              `json:"kind"`
	State            string                              `json:"state"`
	Scope            SkillInvocationScopeV1              `json:"scope"`
	InvocationID     string                              `json:"invocationId"`
	MessageID        string                              `json:"messageId"`
	Request          *CreateProductVisualMethodRenderV1  `json:"request"`
	CanonicalRequest string                              `json:"canonicalRequest"`
	RequestHash      string                              `json:"requestHash"`
	Preview          *ProductVisualMethodRenderPreviewV1 `json:"preview"`
	Revision         int64                               `json:"revision"`
	Code             string                              `json:"code"`
	Message          string                              `json:"message"`
	RecordedAt       *time.Time                          `json:"recordedAt"`
}

// Internal immutable proof, reconstructed by the actual method admission.
// It is not accepted by the hidden renderer's caller JSON.
type productVisualMethodRenderParent struct {
	Request           ProductVisualMethodRenderRequestV1 `json:"request"`
	Background        domain.ProductVisualCandidateV1    `json:"background"`
	BackgroundLayerID string                             `json:"backgroundLayerId"`
}
