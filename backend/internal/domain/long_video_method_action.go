package domain

// Author review is a separate action over an exact saved draft, never a model field.
type LongVideoMethodActionV1 struct {
	SchemaVersion    int                        `json:"schemaVersion"`
	InvocationID     string                     `json:"invocationId"`
	BranchID         string                     `json:"branchId"`
	MessageID        string                     `json:"messageId"`
	Kind             string                     `json:"kind"`
	ExpectedRevision int64                      `json:"expectedRevision"`
	DraftRevision    int64                      `json:"draftRevision"`
	DraftDigest      string                     `json:"draftDigest"`
	Origin           string                     `json:"origin,omitempty"`
	Draft            *LongVideoMethodProposalV1 `json:"draft,omitempty"`
	Review           *LongVideoMethodReviewV1   `json:"review,omitempty"`
}
type LongVideoMethodReviewV1 struct {
	SourceDigest              string   `json:"sourceDigest"`
	PreviewDigest             string   `json:"previewDigest"`
	AcknowledgedDiagnosticIDs []string `json:"acknowledgedDiagnosticIds"`
	CutListeningConfirmed     bool     `json:"cutListeningConfirmed"`
	ContextConfirmed          bool     `json:"contextConfirmed"`
}

func (v LongVideoMethodActionV1) Validate() error {
	for _, id := range []string{v.InvocationID, v.BranchID, v.MessageID} {
		if !ValidProjectRecipeID(id) {
			return E("long_video_method_invalid", "原方法、分支与操作身份不完整")
		}
	}
	if v.SchemaVersion != 1 || v.ExpectedRevision < 1 || v.DraftRevision < 0 {
		return E("long_video_method_invalid", "操作需固定当前方法和作者稿修订")
	}
	switch v.Kind {
	case "save":
		if v.Review != nil || v.Draft == nil || v.Draft.Validate() != nil || (v.Origin != "model-candidate" && v.Origin != "manual-after-failed") {
			return E("long_video_method_invalid", "需完整短片作者稿与明确原候选或失败后手写来源")
		}
	case "review", "adopt":
		if v.Draft != nil || v.Origin != "" || v.DraftRevision < 1 || !ValidSHA256(v.DraftDigest) {
			return E("long_video_method_invalid", "核对与采用需绑定完整已保存作者稿")
		}
		if v.Kind == "review" && (v.Review == nil || !ValidSHA256(v.Review.SourceDigest) || !ValidSHA256(v.Review.PreviewDigest) || v.Review.AcknowledgedDiagnosticIDs == nil || !v.Review.CutListeningConfirmed || !v.Review.ContextConfirmed) {
			return E("long_video_review_required", "请独立核对实际保存稿的源语境、切口试听与全部诊断")
		}
		if v.Kind == "adopt" && v.Review != nil {
			return E("long_video_method_invalid", "采用不能夹带或覆盖独立核对")
		}
	case "pause", "resume", "cancel":
		if v.Draft != nil || v.Origin != "" || v.Review != nil {
			return E("long_video_method_invalid", "控制动作不能夹带作者稿")
		}
	default:
		return E("long_video_method_invalid", "此短片动作尚未实现")
	}
	return nil
}
func (v *LongVideoMethodReviewV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodReviewV1
	return StrictFilmJSON(b, (*p)(v), []string{"sourceDigest", "previewDigest", "acknowledgedDiagnosticIds", "cutListeningConfirmed", "contextConfirmed"})
}
func (v *LongVideoMethodActionV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodActionV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "invocationId", "branchId", "messageId", "kind", "expectedRevision", "draftRevision", "draftDigest"})
}
