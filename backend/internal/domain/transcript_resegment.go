package domain

// TranscriptResegmentV1 replaces one consecutive saved segment span. All output
// identities and source links are explicit author input, not provider facts.
type TranscriptResegmentV1 struct {
	SourceSegmentIDs []string                       `json:"sourceSegmentIds"`
	Segments         []TranscriptResegmentSegmentV1 `json:"segments"`
	ConfirmTiming    bool                           `json:"confirmTiming"`
}
type TranscriptResegmentSegmentV1 struct {
	ID               string   `json:"id"`
	SourceSegmentIDs []string `json:"sourceSegmentIds"`
	StartTick        int64    `json:"startTick"`
	EndTick          int64    `json:"endTick"`
	Text             string   `json:"text"`
	SpeakerID        string   `json:"speakerId"`
}

func (v *TranscriptResegmentV1) UnmarshalJSON(raw []byte) error {
	type plain TranscriptResegmentV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"sourceSegmentIds", "segments", "confirmTiming"}); e != nil {
		return E("invalid_argument", "重分段需要完整来源、输出句段与明确时间确认")
	}
	*v = TranscriptResegmentV1(p)
	return nil
}
func (v *TranscriptResegmentSegmentV1) UnmarshalJSON(raw []byte) error {
	type plain TranscriptResegmentSegmentV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"id", "sourceSegmentIds", "startTick", "endTick", "text", "speakerId"}); e != nil {
		return E("invalid_argument", "新句段需要完整身份、来源、作者填写的起止时间、文字与说话人")
	}
	*v = TranscriptResegmentSegmentV1(p)
	return nil
}
