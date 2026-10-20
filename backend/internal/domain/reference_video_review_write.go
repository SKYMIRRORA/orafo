package domain

import "encoding/json"

type ReferenceVideoReviewWriteV1 struct {
	SchemaVersion    int                          `json:"schemaVersion"`
	OperationID      string                       `json:"operationId"`
	BranchID         string                       `json:"branchId"`
	ExpectedRevision int64                        `json:"expectedRevision"`
	ExpectedDigest   string                       `json:"expectedDigest"`
	SegmentID        string                       `json:"segmentId"`
	Kind             string                       `json:"kind"`
	Observation      *ReferenceVideoObservationV1 `json:"observation,omitempty"`
	Draft            *ReferenceVideoShotDraftV1   `json:"draft,omitempty"`
}

func (v ReferenceVideoReviewWriteV1) Validate() error {
	if v.SchemaVersion != 1 || !ValidID(v.OperationID) || !ValidID(v.BranchID) || !ValidID(v.SegmentID) || v.ExpectedRevision < 1 || v.ExpectedRevision >= 9007199254740991 || !referenceHash(v.ExpectedDigest) {
		return referenceInvalid("保存需原版本、摘要与完整操作身份")
	}
	switch v.Kind {
	case "observation":
		if v.Observation == nil || v.Draft != nil {
			return referenceInvalid("观察操作只能携带明确观察")
		}
		return v.Observation.Validate()
	case "draft":
		if v.Draft == nil || v.Observation != nil {
			return referenceInvalid("改写操作只能携带自己的镜头稿")
		}
		return v.Draft.Validate()
	default:
		return referenceInvalid("不支持此分析保存操作")
	}
}
func (v *ReferenceVideoReviewWriteV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoReviewWriteV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"schemaVersion", "operationId", "branchId", "expectedRevision", "expectedDigest", "segmentId", "kind"}); e != nil {
		return e
	}
	*v = ReferenceVideoReviewWriteV1(p)
	return v.Validate()
}
func ApplyReferenceVideoReviewWrite(prior ReferenceVideoReviewDocumentV1, r ReferenceVideoReviewWriteV1) (ReferenceVideoReviewDocumentV1, error) {
	if e := prior.Validate(); e != nil {
		return ReferenceVideoReviewDocumentV1{}, e
	}
	if e := r.Validate(); e != nil {
		return ReferenceVideoReviewDocumentV1{}, e
	}
	if prior.Source.BranchID != r.BranchID || prior.Revision != r.ExpectedRevision || prior.Digest != r.ExpectedDigest {
		return ReferenceVideoReviewDocumentV1{}, ReferenceVideoConflict("原分析版本已改变，请保留本机草稿重新核对")
	}
	// Clone so previews cannot mutate an already-published original document.
	raw, _ := json.Marshal(prior)
	var out ReferenceVideoReviewDocumentV1
	_ = json.Unmarshal(raw, &out)
	found := false
	for i := range out.Segments {
		if out.Segments[i].ID == r.SegmentID {
			found = true
			if r.Kind == "observation" {
				out.Segments[i].Observation = r.Observation
			} else {
				if out.Segments[i].Observation == nil {
					return out, ReferenceVideoConflict("此段观察尚未明确核对，不能保存用于采用的改写稿")
				}
				out.Segments[i].Draft = r.Draft
			}
			break
		}
	}
	if !found {
		return out, ReferenceVideoConflict("此段已被拆分或合并，请重新核对")
	}
	out.Revision++
	out.Digest = ReferenceVideoReviewDigest(out)
	return out, out.Validate()
}
func ReferenceVideoConflict(message string) error { return E("reference_video_conflict", message) }
