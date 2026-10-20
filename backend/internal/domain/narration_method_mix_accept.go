package domain

type NarrationMixAcceptanceV1 struct {
	OperationID      string `json:"operationId"`
	TakeID           string `json:"takeId"`
	PlanDigest       string `json:"planDigest"`
	Listened         bool   `json:"listened"`
	SubtitlesChecked bool   `json:"subtitlesChecked"`
}

func (v NarrationMixAcceptanceV1) Validate() error {
	if !ValidProjectRecipeID(v.OperationID) || !ValidProjectRecipeID(v.TakeID) || !ValidSHA256(v.PlanDigest) || !v.Listened || !v.SubtitlesChecked {
		return E("narration_action_invalid", "请先试听完整混音并核对字幕，再明确采用")
	}
	return nil
}
func (v *NarrationMixAcceptanceV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationMixAcceptanceV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"operationId", "takeId", "planDigest", "listened", "subtitlesChecked"}, nil); e != nil {
		return e
	}
	*v = NarrationMixAcceptanceV1(p)
	return v.Validate()
}

type NarrationAcceptedMixV1 struct {
	OperationID string `json:"operationId"`
	TakeID      string `json:"takeId"`
	PlanDigest  string `json:"planDigest"`
	MessageID   string `json:"messageId"`
	CommandID   string `json:"commandId"`
}
