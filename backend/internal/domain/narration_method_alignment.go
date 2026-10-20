package domain

// Sentence identity belongs to the original speech draft. Transcript segments
// retain their own ASR/manual identities; a sentence can map to many segments.
type NarrationSentenceAlignmentV1 struct {
	SentenceID  string                              `json:"sentenceId"`
	OperationID string                              `json:"operationId"`
	Transcript  NarrationMethodTranscriptSnapshotV1 `json:"transcript"`
}
type NarrationAlignmentEditV1 struct {
	Transcript FilmRevisionRefV1        `json:"transcript"`
	Patches    []TranscriptSegmentPatch `json:"patches,omitempty"`
	Resegment  *TranscriptResegmentV1   `json:"resegment,omitempty"`
	Speakers   []TranscriptSpeaker      `json:"speakers,omitempty"`
}

func (v NarrationAlignmentEditV1) Validate(kind string) error {
	if !ValidProjectRecipeID(v.Transcript.ID) || v.Transcript.Revision < 1 {
		return E("narration_action_invalid", "请保留原转录身份和修订")
	}
	valid := false
	switch kind {
	case "alignment-correct":
		valid = len(v.Patches) > 0 && len(v.Patches) <= 1000 && v.Resegment == nil && v.Speakers == nil
	case "alignment-resegment":
		valid = v.Patches == nil && v.Resegment != nil && v.Speakers == nil
	case "alignment-speakers":
		valid = v.Patches == nil && v.Resegment == nil && len(v.Speakers) > 0 && len(v.Speakers) <= 120
	}
	if !valid {
		return E("narration_action_invalid", "请选择一项完整的文字、时间或说话人修改")
	}
	return nil
}
func (v *NarrationAlignmentEditV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationAlignmentEditV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"transcript"}, []string{"patches", "resegment", "speakers"}); e != nil {
		return e
	}
	*v = NarrationAlignmentEditV1(p)
	return nil
}

// Original source snapshots never change. These live readings are separate so
// a saved correction is visible without rewriting the admitted ASR evidence.
type NarrationCurrentAlignmentV1 struct {
	SentenceID       string                               `json:"sentenceId"`
	OriginalRevision int64                                `json:"originalRevision"`
	Transcript       *NarrationMethodTranscriptSnapshotV1 `json:"transcript"`
	Code             string                               `json:"code"`
	Message          string                               `json:"message"`
}
