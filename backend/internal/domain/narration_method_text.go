package domain

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

type NarrationTextSpeakerV1 struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Confirmed bool   `json:"confirmed"`
}
type NarrationSourceFragmentV1 struct {
	TranscriptID       string `json:"transcriptId"`
	TranscriptRevision int64  `json:"transcriptRevision"`
	SegmentID          string `json:"segmentId"`
	StartMS            int64  `json:"startMs"`
	EndMS              int64  `json:"endMs"`
}
type NarrationTextSentenceV1 struct {
	ID                  string                      `json:"id"`
	SpeakerID           string                      `json:"speakerId"`
	Text                string                      `json:"text"`
	PauseAfterMS        int                         `json:"pauseAfterMs"`
	Source              []NarrationSourceFragmentV1 `json:"source"`
	BoundaryNeedsReview bool                        `json:"boundaryNeedsReview"`
	TextConfirmed       bool                        `json:"textConfirmed"`
}
type NarrationTextDraftV1 struct {
	SchemaVersion int                       `json:"schemaVersion"`
	SourceDigest  string                    `json:"sourceDigest"`
	Speakers      []NarrationTextSpeakerV1  `json:"speakers"`
	Sentences     []NarrationTextSentenceV1 `json:"sentences"`
}

// Initial text is a draft, never a human review. Actual ASR records are passed
// only after their original job/Take/Asset proof has been checked by the caller.
func NarrationInitialTextDraftV1(parent string, source NarrationMethodSourceSnapshotV1, transcript *NarrationMethodTranscriptSnapshotV1) (NarrationTextDraftV1, error) {
	var out NarrationTextDraftV1
	digest, e := NarrationSourceSnapshotDigestV1(source)
	if e != nil {
		return out, e
	}
	if !ValidProjectRecipeID(parent) {
		return out, E("narration_text_invalid", "原制作身份无效")
	}
	out = NarrationTextDraftV1{SchemaVersion: 1, SourceDigest: digest, Speakers: []NarrationTextSpeakerV1{}, Sentences: []NarrationTextSentenceV1{}}
	if source.Selection.Kind == "manuscript" {
		if transcript != nil {
			return out, E("narration_text_invalid", "文稿初稿不能夹带没有发生的转录")
		}
		role := NarrationMethodDerivedID(parent, "speaker", "manuscript")
		out.Speakers = append(out.Speakers, NarrationTextSpeakerV1{ID: role, Label: "旁白"})
		// Keep every original rune, including whitespace. Punctuation splitting
		// is editable and carries no inferred speaker identity or confirmation.
		var pieces []string
		last := 0
		for i, r := range source.Selection.Manuscript.Text {
			end := i + utf8.RuneLen(r)
			if strings.ContainsRune("。？！!?\n", r) {
				piece := source.Selection.Manuscript.Text[last:end]
				if strings.TrimSpace(piece) != "" {
					pieces = append(pieces, piece)
					last = end
				}
			}
		}
		if tail := source.Selection.Manuscript.Text[last:]; tail != "" {
			if strings.TrimSpace(tail) == "" && len(pieces) > 0 {
				pieces[len(pieces)-1] += tail
			} else {
				pieces = append(pieces, tail)
			}
		}
		if len(pieces) > 120 {
			return out, E("narration_text_limit", "原文超过120句，请明确整理后再继续；未截取任何句子")
		}
		for i, text := range pieces {
			out.Sentences = append(out.Sentences, NarrationTextSentenceV1{ID: NarrationMethodDerivedID(parent, "sentence", strconv.Itoa(i)), SpeakerID: role, Text: text, Source: []NarrationSourceFragmentV1{}})
		}
	} else {
		if transcript == nil {
			transcript = source.Transcript
		}
		if transcript == nil {
			return out, E("narration_transcript_required", "请先读取原转录任务的实际结果")
		}
		m := source.Media
		t := transcript
		if !ValidProjectRecipeID(t.ID) || t.Revision < 1 || t.Source.TakeID != m.TakeID || t.Source.AssetID != m.AssetID || t.Source.SHA256 != m.SHA256 || t.Source.Timebase != 1000 || t.Source.StartTick > m.StartMS || t.Source.EndTick < m.EndMS {
			return out, E("narration_transcript_mismatch", "原转录与本次固定音轨范围不一致")
		}
		labels := map[string]string{}
		for _, speaker := range t.Document.Speakers {
			labels[speaker.ID] = speaker.Label
		}
		used := map[string]string{}
		for _, s := range t.Document.Segments {
			start, end := s.StartTick, s.EndTick
			if start < m.StartMS {
				start = m.StartMS
			}
			if end > m.EndMS {
				end = m.EndMS
			}
			if end <= start || strings.TrimSpace(s.Text) == "" {
				continue
			}
			if !ValidProjectRecipeID(s.ID) || s.StartTick < t.Source.StartTick || s.EndTick > t.Source.EndTick || s.EndTick <= s.StartTick {
				return out, E("narration_transcript_mismatch", "转录句段源时间无效")
			}
			role, ok := used[s.SpeakerID]
			if !ok {
				role = NarrationMethodDerivedID(parent, "speaker", s.SpeakerID)
				label := labels[s.SpeakerID]
				if strings.TrimSpace(label) == "" {
					label = "说话人" + strconv.Itoa(len(used)+1)
				}
				used[s.SpeakerID] = role
				out.Speakers = append(out.Speakers, NarrationTextSpeakerV1{ID: role, Label: label})
			}
			out.Sentences = append(out.Sentences, NarrationTextSentenceV1{ID: NarrationMethodDerivedID(parent, "transcript-sentence", s.ID), SpeakerID: role, Text: s.Text, Source: []NarrationSourceFragmentV1{{TranscriptID: t.ID, TranscriptRevision: t.Revision, SegmentID: s.ID, StartMS: start, EndMS: end}}, BoundaryNeedsReview: start != s.StartTick || end != s.EndTick})
		}
	}
	return out, ValidateNarrationTextDraftV1(out, false)
}
func ValidateNarrationTextDraftV1(v NarrationTextDraftV1, confirmed bool) error {
	if v.SchemaVersion != 1 || !ValidSHA256(v.SourceDigest) || len(v.Sentences) < 1 || len(v.Sentences) > 120 || len(v.Speakers) < 1 || len(v.Speakers) > 120 {
		return E("narration_text_invalid", "请核对完整非空文稿与说话人，最多120句")
	}
	roles := map[string]bool{}
	used := map[string]bool{}
	ids := map[string]bool{}
	total := 0
	for _, s := range v.Speakers {
		if !ValidProjectRecipeID(s.ID) || roles[s.ID] || !utf8.ValidString(s.Label) || strings.TrimSpace(s.Label) == "" || utf8.RuneCountInString(s.Label) > 100 || confirmed && !s.Confirmed {
			return E("narration_speaker_review_required", "请明确核对每个实际说话人标签")
		}
		roles[s.ID] = true
	}
	for _, s := range v.Sentences {
		if !ValidProjectRecipeID(s.ID) || ids[s.ID] || !roles[s.SpeakerID] || !utf8.ValidString(s.Text) || strings.TrimSpace(s.Text) == "" || s.PauseAfterMS < 0 || s.PauseAfterMS > 5000 || s.Source == nil {
			return E("narration_text_invalid", "句段身份、非空文字、说话人或停顿不完整")
		}
		ids[s.ID] = true
		used[s.SpeakerID] = true
		total += utf8.RuneCountInString(s.Text)
		if confirmed && (!s.TextConfirmed || s.BoundaryNeedsReview) {
			return E("narration_text_review_required", "请核对每句文字及固定范围边界后再确认")
		}
		refs := map[string]bool{}
		for _, r := range s.Source {
			if !ValidProjectRecipeID(r.TranscriptID) || r.TranscriptRevision < 1 || !ValidProjectRecipeID(r.SegmentID) || r.StartMS < 0 || r.EndMS <= r.StartMS || refs[r.TranscriptID+":"+r.SegmentID] {
				return E("narration_text_invalid", "句段原转录映射无效")
			}
			refs[r.TranscriptID+":"+r.SegmentID] = true
		}
	}
	if total > 32000 {
		return E("narration_text_limit", "文稿超过32000字，未自动截断")
	}
	if len(roles) != len(used) {
		return E("narration_text_invalid", "请移除没有对应句子的说话人")
	}
	return nil
}
func NarrationTextDraftDigestV1(v NarrationTextDraftV1) (string, error) {
	if e := ValidateNarrationTextDraftV1(v, false); e != nil {
		return "", e
	}
	b, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	return ScriptHash(string(b)), nil
}

func (v *NarrationTextDraftV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationTextDraftV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"schemaVersion", "sourceDigest", "speakers", "sentences"}, nil); e != nil {
		return e
	}
	*v = NarrationTextDraftV1(p)
	return ValidateNarrationTextDraftV1(*v, false)
}
func (v *NarrationTextSentenceV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationTextSentenceV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"id", "speakerId", "text", "pauseAfterMs", "source", "boundaryNeedsReview", "textConfirmed"}, nil); e != nil {
		return e
	}
	*v = NarrationTextSentenceV1(p)
	return nil
}
func (v *NarrationTextSpeakerV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationTextSpeakerV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"id", "label", "confirmed"}, nil); e != nil {
		return e
	}
	*v = NarrationTextSpeakerV1(p)
	return nil
}
func (v *NarrationSourceFragmentV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationSourceFragmentV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"transcriptId", "transcriptRevision", "segmentId", "startMs", "endMs"}, nil); e != nil {
		return e
	}
	*v = NarrationSourceFragmentV1(p)
	return nil
}
