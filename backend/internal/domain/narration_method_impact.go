package domain

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// These facts are compiled from resolved old/current speech documents. This is
// not an authorization endpoint or permission to dispatch any provider call.
// A changed input may be satisfied by an existing exact candidate; redo is
// always an explicit subsequent action against the persisted method budget.
type NarrationMethodSpeechImpactV1 struct {
	BeforeDigest         string   `json:"beforeDigest"`
	AfterDigest          string   `json:"afterDigest"`
	AudioInputChanged    []string `json:"audioInputChanged"`
	AlignmentNeedsReview []string `json:"alignmentNeedsReview"`
	CaptionTextChanged   []string `json:"captionTextChanged"`
	RetainedAudio        []string `json:"retainedAudio"`
	RemovedSentences     []string `json:"removedSentences"`
	RecalculateOffsets   []string `json:"recalculateOffsets"`
	MixNeedsReview       bool     `json:"mixNeedsReview"`
	PackageNeedsReview   bool     `json:"packageNeedsReview"`
}

func ValidateNarrationSpeechDocumentV1(d SpeechDocument, allowEmpty bool) error {
	if e := ValidateSpeechDocument(d); e != nil {
		return e
	}
	if len(d.Segments) > 120 || !allowEmpty && len(d.Segments) == 0 {
		return E("narration_sentences_invalid", "本次需要1至120个完整句段，不会自动截取")
	}
	n := 0
	for _, s := range d.Segments {
		n += utf8.RuneCountInString(s.Text)
		if !utf8.ValidString(s.Text) || strings.TrimSpace(s.Text) == "" {
			return E("narration_sentences_invalid", "每个句段必须有完整文字")
		}
		if _, ok := SpeechVoice(d, s.VoiceVersionID); !ok {
			return E("narration_sentences_invalid", "每个配音句段须指定真实声线版本")
		}
	}
	if n > 32000 {
		return E("narration_sentences_invalid", "完整文稿超过当前32000字上限，不会自动截取")
	}
	return nil
}
func PlanNarrationSpeechImpactV1(before, after SpeechDocument) (NarrationMethodSpeechImpactV1, error) {
	r := NarrationMethodSpeechImpactV1{AudioInputChanged: []string{}, AlignmentNeedsReview: []string{}, CaptionTextChanged: []string{}, RetainedAudio: []string{}, RemovedSentences: []string{}, RecalculateOffsets: []string{}}
	if e := ValidateNarrationSpeechDocumentV1(before, true); e != nil {
		return r, e
	}
	if e := ValidateNarrationSpeechDocumentV1(after, false); e != nil {
		return r, e
	}
	a, _ := json.Marshal(before)
	b, _ := json.Marshal(after)
	r.BeforeDigest = ScriptHash(string(a))
	r.AfterDigest = ScriptHash(string(b))
	old := map[string]SpeechSegment{}
	position := map[string]int{}
	for i, s := range before.Segments {
		old[s.ID] = s
		position[s.ID] = i
	}
	first := len(after.Segments)
	mark := func(i int) {
		if i < first {
			first = i
		}
		r.MixNeedsReview = true
	}
	seen := map[string]bool{}
	for i, s := range after.Segments {
		seen[s.ID] = true
		p, exists := old[s.ID]
		v, _ := SpeechVoice(after, s.VoiceVersionID)
		pv, _ := SpeechVoice(before, p.VoiceVersionID)
		inputChanged := !exists || SpeechSegmentDigest(p, pv) != SpeechSegmentDigest(s, v)
		sourceChanged := !exists || p.SelectedTakeID != s.SelectedTakeID || p.SelectedDigest != s.SelectedDigest
		textChanged := !exists || p.Text != s.Text
		if inputChanged {
			r.AudioInputChanged = append(r.AudioInputChanged, s.ID)
		}
		if textChanged {
			r.CaptionTextChanged = append(r.CaptionTextChanged, s.ID)
		}
		if inputChanged || sourceChanged || textChanged || s.ReadingNeedsConfirmation || s.SelectionNeedsReview {
			r.AlignmentNeedsReview = append(r.AlignmentNeedsReview, s.ID)
		}
		if exists && !inputChanged && !sourceChanged && s.SelectedTakeID != "" {
			r.RetainedAudio = append(r.RetainedAudio, s.ID)
		}
		if inputChanged || sourceChanged || !exists || position[s.ID] != i {
			mark(i)
		}
		// A pause follows the source audio. It changes the next sentence's
		// placement, never this sentence's original ASR/audio identity.
		if exists && p.PauseAfterMS != s.PauseAfterMS {
			mark(i + 1)
		}
	}
	for i, s := range before.Segments {
		if !seen[s.ID] {
			r.RemovedSentences = append(r.RemovedSentences, s.ID)
			mark(i)
		}
	}
	for i := first; i < len(after.Segments); i++ {
		r.RecalculateOffsets = append(r.RecalculateOffsets, after.Segments[i].ID)
	}
	r.PackageNeedsReview = r.MixNeedsReview || len(r.AlignmentNeedsReview) > 0 || len(r.CaptionTextChanged) > 0
	return r, nil
}
