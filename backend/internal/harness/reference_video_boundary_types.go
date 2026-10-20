package harness

import "orafo/internal/domain"

const referenceVideoBoundaryRecipe = "reference-video.boundaries-v1"

type ReferenceVideoBoundaryInputV1 struct {
	AnalysisID             string                            `json:"analysisId"`
	ExpectedReviewRevision int64                             `json:"expectedReviewRevision"`
	ExpectedReviewDigest   string                            `json:"expectedReviewDigest"`
	Selection              domain.ReferenceVideoBoundariesV1 `json:"selection"`
}

func (v ReferenceVideoBoundaryInputV1) Validate() error {
	if !domain.ValidID(v.AnalysisID) || v.ExpectedReviewRevision < 1 || v.ExpectedReviewRevision >= 9007199254740991 || !domain.ValidSHA256(v.ExpectedReviewDigest) {
		return referenceVideoError("REFERENCE_VIDEO_INVALID", "人工边界需固定原分析版本")
	}
	return v.Selection.Validate()
}
func (v *ReferenceVideoBoundaryInputV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoBoundaryInputV1
	var p plain
	if e := domain.StrictFilmJSON(b, &p, []string{"analysisId", "expectedReviewRevision", "expectedReviewDigest", "selection"}); e != nil {
		return e
	}
	*v = ReferenceVideoBoundaryInputV1(p)
	return v.Validate()
}
