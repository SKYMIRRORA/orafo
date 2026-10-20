package domain

type ResearchMethodTextUndoRequestV1 struct {
	Action              ResearchMethodActionV1 `json:"action"`
	OriginalMessageID   string                 `json:"originalMessageId"`
	BeforeWorkingDigest string                 `json:"beforeWorkingDigest"`
	Confirmed           bool                   `json:"confirmed"`
	Reason              string                 `json:"reason"`
}

func (v ResearchMethodTextUndoRequestV1) Validate() error {
	if e := v.Action.Validate(); e != nil {
		return e
	}
	if !ValidProjectRecipeID(v.OriginalMessageID) || v.OriginalMessageID == v.Action.MessageID || !ValidSHA256(v.BeforeWorkingDigest) || !v.Confirmed || !researchText(v.Reason, 4000, false) {
		return E("research_undo_invalid", "请核对原新稿与当前修订并明确撤销理由")
	}
	return nil
}
func (v *ResearchMethodTextUndoRequestV1) UnmarshalJSON(raw []byte) error {
	type plain ResearchMethodTextUndoRequestV1
	return DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"action", "originalMessageId", "beforeWorkingDigest", "confirmed", "reason"}, nil)
}
