package domain

// Author review is a separate action over an exact saved draft, never a model field.
type InterviewMethodActionV1 struct {
	ChecksDigest         string                     `json:"checksDigest,omitempty"`
	AcknowledgedCheckIDs []string                   `json:"acknowledgedCheckIds,omitempty"`
	SchemaVersion        int                        `json:"schemaVersion"`
	InvocationID         string                     `json:"invocationId"`
	BranchID             string                     `json:"branchId"`
	MessageID            string                     `json:"messageId"`
	Kind                 string                     `json:"kind"`
	ExpectedRevision     int64                      `json:"expectedRevision"`
	DraftRevision        int64                      `json:"draftRevision"`
	DraftDigest          string                     `json:"draftDigest"`
	Origin               string                     `json:"origin,omitempty"`
	Draft                *InterviewMethodProposalV1 `json:"draft,omitempty"`
}

func (v InterviewMethodActionV1) Validate() error {
	for _, id := range []string{v.InvocationID, v.BranchID, v.MessageID} {
		if !ValidProjectRecipeID(id) {
			return E("interview_method_invalid", "原方法、分支与操作身份不完整")
		}
	}
	if v.SchemaVersion != 1 || v.ExpectedRevision < 1 || v.DraftRevision < 0 {
		return E("interview_method_invalid", "操作需固定当前方法和作者稿修订")
	}
	switch v.Kind {
	case "save":
		if v.ChecksDigest != "" || v.AcknowledgedCheckIDs != nil {
			return E("interview_method_invalid", "改稿不能夹带语境审核")
		}
		if v.Draft == nil || v.Draft.Validate() != nil || (v.Origin != "model-candidate" && v.Origin != "manual-after-failed") {
			return E("interview_method_invalid", "需完整逐句删改作者稿与明确原候选或失败后手写来源")
		}
	case "review", "adopt":
		if v.Draft != nil || v.Origin != "" || v.DraftRevision < 1 || !ValidSHA256(v.DraftDigest) {
			return E("interview_method_invalid", "核对与采用需绑定完整已保存作者稿")
		}
		if v.Kind == "review" && (!ValidSHA256(v.ChecksDigest) || v.AcknowledgedCheckIDs == nil || len(v.AcknowledgedCheckIDs) > 16000) || v.Kind == "adopt" && (v.ChecksDigest != "" || v.AcknowledgedCheckIDs != nil) {
			return E("interview_method_invalid", "审核需要逐项原语境检查，采用另绑已核对的作者稿")
		}
	case "pause", "resume", "cancel":
		if v.ChecksDigest != "" || v.AcknowledgedCheckIDs != nil {
			return E("interview_method_invalid", "控制不能夹带语境审核")
		}
		if v.Draft != nil || v.Origin != "" {
			return E("interview_method_invalid", "控制动作不能夹带作者稿")
		}
	default:
		return E("interview_method_invalid", "此节目动作尚未实现")
	}
	return nil
}
func (v *InterviewMethodActionV1) UnmarshalJSON(b []byte) error {
	type p InterviewMethodActionV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "invocationId", "branchId", "messageId", "kind", "expectedRevision", "draftRevision", "draftDigest"})
}
