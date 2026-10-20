package data

import (
	"encoding/json"
	"orafo/internal/domain"
)

// New reuse decisions require both the immutable result and today's complete
// utterance. Already committed ASR dispatch calls only the immutable proof,
// because its original job must never silently switch to today's spoken text.
func (x *commandTx) seriesSpeechCandidate(r domain.SeriesStepRequestV1, s seriesStepState, operationID, segmentID, takeID, candidateDigest string) (domain.SeriesAudioCandidateV1, error) {
	candidate, e := x.seriesSpeechCandidateProof(r, s, operationID, segmentID, takeID, candidateDigest)
	if e != nil {
		return candidate, e
	}
	var pin []byte
	if e = x.tx.QueryRow(x.ctx, `SELECT pin FROM series_adaptation_generations WHERE invocation_id=$1 AND operation_id=$2 AND variant_key=$3 AND kind='tts' AND state='delivered'`, r.InvocationID, operationID, r.VariantKey).Scan(&pin); e != nil {
		return candidate, e
	}
	if e = x.seriesPaidSpeechCurrent(r, s, pin, segmentID); e != nil {
		return candidate, e
	}
	return candidate, nil
}

// Completed audio is dependent on its own frozen utterance, voice and reading,
// not on later crop/caption geometry or another sentence. New paid dispatch
// retains the original full revision/plan CAS in the Harness admission path.
func (x *commandTx) seriesPaidSpeechCurrent(r domain.SeriesStepRequestV1, s seriesStepState, pin []byte, segmentID string) error {
	type selection struct {
		DocumentID              string `json:"documentId"`
		SegmentID               string `json:"segmentId"`
		ExpectedContentRevision int64  `json:"expectedContentRevision"`
		VoiceVersionID          string `json:"voiceVersionId"`
		ReadingID               string `json:"readingId,omitempty"`
	}
	var p struct {
		Request struct {
			ExpectedAudioDigest string    `json:"expectedAudioDigest"`
			Segment             selection `json:"segment"`
		} `json:"request"`
		Segment struct {
			selection
			EntityID string                         `json:"entityId"`
			Text     string                         `json:"text"`
			Voice    domain.VoiceVersion            `json:"voice"`
			Digest   string                         `json:"digest"`
			Reading  *domain.ConfirmedSpeechReading `json:"reading,omitempty"`
		} `json:"segment"`
	}
	if json.Unmarshal(pin, &p) != nil || p.Request.Segment != p.Segment.selection || p.Request.Segment.SegmentID != segmentID || p.Request.Segment.DocumentID != domain.SeriesSpeechDocumentIDV1(r.InvocationID, r.VariantKey) || p.Segment.EntityID != domain.SeriesSpeechEntityIDV1(r.InvocationID, r.VariantKey) || !domain.ValidSHA256(p.Request.ExpectedAudioDigest) || p.Request.ExpectedAudioDigest != p.Segment.Digest {
		return seriesStepConflict("原付费声音的完整句稿证明不一致")
	}
	row, e := x.load("speechDocument", p.Request.Segment.DocumentID, false)
	if e != nil {
		return e
	}
	doc, e := decodeSpeech(row)
	if e != nil {
		return e
	}
	if domain.ValidateSpeechDocument(doc) != nil || len(doc.Segments) != len(s.Draft.TargetText) {
		return seriesStepConflict("请先保存当前完整配音稿")
	}
	found := false
	for i, part := range doc.Segments {
		target := s.Draft.TargetText[i]
		if part.ID != target.ID || part.Text != target.Text {
			return seriesStepConflict("当前声稿未对应已核对的完整译文")
		}
		if part.ID != segmentID {
			continue
		}
		found = true
		voice, ok := domain.SpeechVoice(doc, part.VoiceVersionID)
		reading := ""
		if part.Reading != nil {
			reading = part.Reading.ID
		}
		if !ok || part.ReadingNeedsConfirmation || p.Request.Segment.ExpectedContentRevision != part.ContentRevision || p.Request.Segment.VoiceVersionID != part.VoiceVersionID || p.Request.Segment.ReadingID != reading || p.Segment.Text != part.Text || p.Segment.Voice != voice || p.Segment.Digest != domain.SpeechSegmentDigest(part, voice) || !sameTextRevisionJSON(marshalJSON(p.Segment.Reading), marshalJSON(part.Reading)) {
			return seriesStepConflict("本句文字、声线或送读已改变，不能将旧音频视为新稿结果")
		}
	}
	if !found {
		return seriesStepConflict("当前稿中已没有原声音句段")
	}
	return nil
}
