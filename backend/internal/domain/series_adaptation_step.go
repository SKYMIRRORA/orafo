package domain

import "time"

// One original business command, derived only from the admitted version.
// This first operation creates its output location; it is not a render or
// an approval, and cannot borrow the master artwork as a generated target.
type SeriesStepRequestV1 struct {
	Speech                  *SeriesSpeechOperationV1   `json:"speech,omitempty"`
	Package                 *SeriesPackageAcceptanceV1 `json:"package,omitempty"`
	Candidate               *SeriesBoardCandidateV1    `json:"candidate,omitempty"`
	SchemaVersion           int                        `json:"schemaVersion"`
	InvocationID            string                     `json:"invocationId"`
	OperationID             string                     `json:"operationId"`
	BranchID                string                     `json:"branchId"`
	ExpectedRevision        int64                      `json:"expectedRevision"`
	VariantKey              string                     `json:"variantKey"`
	ExpectedVariantRevision int64                      `json:"expectedVariantRevision"`
	ExpectedPlanDigest      string                     `json:"expectedPlanDigest"`
	Kind                    string                     `json:"kind"`
}

func (v SeriesStepRequestV1) Validate() error {
	if v.Kind != "speech" && v.Speech != nil || v.Kind == "speech" && (v.Speech == nil || v.Speech.Validate() != nil || v.Candidate != nil || v.Package != nil) {
		return E("series_action_invalid", "本次声音修改不能混用其他操作")
	}
	if v.Kind == "package-publish" {
		if v.SchemaVersion != 1 || v.Package == nil || v.Package.Validate() != nil || v.Candidate != nil || v.VariantKey != "" || v.ExpectedVariantRevision != 0 || v.ExpectedPlanDigest != v.Package.Plan.Digest || v.InvocationID != v.Package.Plan.Manifest.Request.InvocationID || v.BranchID != v.Package.Plan.Manifest.Request.BranchID || v.ExpectedRevision != v.Package.Plan.Manifest.Request.ExpectedRevision || !ValidProjectRecipeID(v.OperationID) {
			return E("series_action_invalid", "请保留本次完整多版包与原发布身份")
		}
		return nil
	}
	if v.Package != nil {
		return E("series_action_invalid", "此操作不能附带多版包")
	}
	if v.SchemaVersion != 1 || v.ExpectedRevision < 1 || v.ExpectedVariantRevision < 1 || !ValidSHA256(v.ExpectedPlanDigest) || (v.Kind != "output-create" && v.Kind != "candidate-adopt" && v.Kind != "speech") {
		return E("series_action_invalid", "本次只建立已确认版本的实际输出位置")
	}
	if v.Kind == "output-create" && v.Candidate != nil || v.Kind == "candidate-adopt" && (v.Candidate == nil || v.Candidate.Validate() != nil) {
		return E("series_action_invalid", "原采用须固定已核对的真实候选")
	}
	for _, id := range []string{v.InvocationID, v.OperationID, v.BranchID, v.VariantKey} {
		if !ValidProjectRecipeID(id) {
			return E("series_action_invalid", "请保留原制作、版本与操作身份")
		}
	}
	return nil
}
func (v *SeriesStepRequestV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesStepRequestV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"schemaVersion", "invocationId", "operationId", "branchId", "expectedRevision", "variantKey", "expectedVariantRevision", "expectedPlanDigest", "kind"}, []string{"candidate", "package", "speech"}); e != nil {
		return e
	}
	*v = SeriesStepRequestV1(p)
	return v.Validate()
}

type SeriesStepPlanV1 struct {
	SchemaVersion      int                     `json:"schemaVersion"`
	Kind               string                  `json:"kind"`
	Scope              SeriesScopeV1           `json:"scope"`
	Request            SeriesStepRequestV1     `json:"request"`
	Command            Command                 `json:"command"`
	Changes            []Change                `json:"changes"`
	ReadResources      []FilmResourceVersionV1 `json:"readResources"`
	RequiredEditLeases []LeaseResource         `json:"requiredEditLeases"`
	DraftDigest        string                  `json:"draftDigest"`
	Digest             string                  `json:"digest"`
}
type SeriesExecuteStepV1 struct {
	Plan       SeriesStepPlanV1 `json:"plan"`
	EditLeases []EditLeaseProof `json:"editLeases"`
}
type SeriesStepReceiptV1 struct {
	SchemaVersion    int               `json:"schemaVersion"`
	Kind             string            `json:"kind"`
	State            string            `json:"state"`
	Scope            SeriesScopeV1     `json:"scope"`
	InvocationID     string            `json:"invocationId"`
	OperationID      string            `json:"operationId"`
	Request          *SeriesStepPlanV1 `json:"request"`
	CanonicalRequest string            `json:"canonicalRequest"`
	RequestHash      string            `json:"requestHash"`
	Revision         int64             `json:"revision"`
	Result           *Result           `json:"result"`
	Code             string            `json:"code"`
	Message          string            `json:"message"`
	RecordedAt       *time.Time        `json:"recordedAt"`
	AppliedAt        *time.Time        `json:"appliedAt"`
}
