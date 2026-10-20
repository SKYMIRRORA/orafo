package data

import "orafo/internal/domain"

func (x *commandTx) narrationSentenceTranscription(r domain.NarrationStepRequestV1, s narrationStepState) (domain.Command, error) {
	c := x.c
	a := r.Operation.Alignment
	if s.Plan.Input.OutputMode != "dub" || a == nil {
		return c, narrationStepConflict("单句对齐需要本次明确采用的配音")
	}
	candidate, e := narrationOwnedSoundCandidate(x, r, s, a.OperationID, a.SegmentID, a.TakeID, a.CandidateDigest)
	if e != nil {
		return c, e
	}
	row, e := x.load("speechDocument", s.Plan.SpeechDocumentID, false)
	if e != nil {
		return c, e
	}
	doc, e := decodeSpeech(row)
	if e != nil {
		return c, e
	}
	found := false
	for _, part := range doc.Segments {
		if part.ID != a.SegmentID {
			continue
		}
		voice, ok := domain.SpeechVoice(doc, part.VoiceVersionID)
		found = ok && domain.SpeechSelectionCurrent(part, voice) && part.SelectedTakeID == a.TakeID
	}
	if !found {
		return c, narrationStepConflict("请先采用与当前本句、声线和送读一致的声音")
	}
	asset, e := x.load("asset", candidate.AssetID, false)
	if e != nil {
		return c, e
	}
	if domain.String(asset, "sha256") != candidate.SHA256 || int64(domain.Number(asset, "size")) != candidate.Bytes {
		return c, narrationStepConflict("原本句声音字节已变化")
	}
	duration := int64(domain.Number(asset, "duration_ms"))
	// Existing ASR takes integer milliseconds. Preserve the full original WAV and
	// its sample count; ASR covers all complete milliseconds, never pads a tail.
	if duration < 1 || duration > 500000 || duration != candidate.Samples*1000/int64(candidate.SampleRate) {
		return c, narrationStepConflict("实际声音时长不可核对或超过单任务范围，未截断转录")
	}
	c.Type = "transcript.start"
	c.Payload = marshalJSON(domain.Row{"entityId": s.Plan.OutputEntityID, "takeId": a.TakeID, "startTick": 0, "endTick": duration, "language": s.Plan.Input.Language, "granularity": "sentence"})
	return c, nil
}
