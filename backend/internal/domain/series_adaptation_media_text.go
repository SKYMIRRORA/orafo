package domain

import (
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"
)

// This is an explicit source selection, never OCR or an inferred transcript.
// An author-supplied manuscript has no timing until the author maps it.
type SeriesManuscriptPinV1 struct {
	EntityID   string `json:"entityId"`
	Revision   int64  `json:"revision"`
	TextSHA256 string `json:"textSHA256"`
}
type SeriesManuscriptV1 struct {
	Text      string                 `json:"text"`
	Confirmed bool                   `json:"confirmed"`
	Document  *SeriesManuscriptPinV1 `json:"document,omitempty"`
}
type SeriesTranscriptPinV1 struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
}
type SeriesMediaTextSelectionV1 struct {
	Kind       string                 `json:"kind"`
	Manuscript *SeriesManuscriptV1    `json:"manuscript,omitempty"`
	Transcript *SeriesTranscriptPinV1 `json:"transcript,omitempty"`
}
type SeriesTranscriptSnapshotV1 struct {
	ID       string             `json:"id"`
	Revision int64              `json:"revision"`
	Source   TranscriptSource   `json:"source"`
	Document TranscriptDocument `json:"document"`
}

func (v SeriesMediaTextSelectionV1) Validate() error {
	switch v.Kind {
	case "manuscript":
		if v.Manuscript == nil || v.Transcript != nil {
			return seriesInvalid("请选择唯一的原文来源")
		}
		m := v.Manuscript
		if !m.Confirmed || !utf8.ValidString(m.Text) || strings.TrimSpace(m.Text) == "" || utf8.RuneCountInString(m.Text) > 32000 {
			return seriesInvalid("请提供完整原文并确认与本次原件相符，最多32000字；不会截断")
		}
		if p := m.Document; p != nil && (!ValidProjectRecipeID(p.EntityID) || p.Revision < 1 || p.TextSHA256 != ScriptHash(m.Text)) {
			return seriesInvalid("所选文稿版本与原文不同")
		}
	case "transcript":
		if v.Transcript == nil || v.Manuscript != nil || !ValidProjectRecipeID(v.Transcript.ID) || v.Transcript.Revision < 1 {
			return seriesInvalid("请选择完整的已校对转录版本")
		}
	default:
		return seriesInvalid("不支持此原文来源")
	}
	return nil
}

// Independent of SeriesMasterDigestV1 to avoid a validation recursion. Callers
// only expose these units after checking the complete master proof.
func SeriesMediaTextUnitsV1(m SeriesMediaSelectionV1, snapshot *SeriesTranscriptSnapshotV1) ([]SeriesTextSourceUnitV1, error) {
	out := []SeriesTextSourceUnitV1{}
	if m.Text == nil {
		if snapshot != nil {
			return nil, seriesInvalid("未选择转录却带有转录内容")
		}
		return out, nil
	}
	if e := m.Text.Validate(); e != nil {
		return nil, e
	}
	if m.Text.Kind == "manuscript" {
		if snapshot != nil {
			return nil, seriesInvalid("人工原文不能冒充转录")
		}
		draft := m.Text.Manuscript
		revision := int64(1)
		anchor := m.TakeID
		if draft.Document != nil {
			revision, anchor = draft.Document.Revision, draft.Document.EntityID
		}
		// Newlines express the author's paragraph boundaries; no invented word
		// alignment or time is attached. Preserve each nonblank paragraph bytes.
		for i, text := range strings.Split(draft.Text, "\n") {
			if strings.TrimSpace(text) == "" {
				continue
			}
			id := SeriesAdaptationDerivedIDV1(m.TakeID, "source-manuscript", ScriptHash(draft.Text)+"/"+strconv.Itoa(i))
			u := SeriesTextUnitV1{ID: id, Revision: revision, Text: text, TextSHA256: ScriptHash(text)}
			if e := u.Validate(); e != nil {
				return nil, e
			}
			out = append(out, SeriesTextSourceUnitV1{Unit: u, AnchorKind: "human-manuscript", AnchorID: anchor})
		}
	} else {
		p := m.Text.Transcript
		if snapshot == nil || snapshot.ID != p.ID || snapshot.Revision != p.Revision {
			return nil, seriesInvalid("原转录完整快照与所选修订不同")
		}
		s, d := snapshot.Source, snapshot.Document
		if s.EntityID != m.EntityID || s.TakeID != m.TakeID || s.AssetID != m.AssetID || s.SHA256 != m.SHA256 || s.Timebase != 1000 || s.StartTick > m.Range.StartTick || s.EndTick < m.Range.EndTick || d.SchemaVersion != 1 || d.Segments == nil {
			return nil, seriesInvalid("原转录没有完整覆盖所选原件范围")
		}
		seen := map[string]bool{}
		last := int64(-1)
		for _, segment := range d.Segments {
			if !ValidProjectRecipeID(segment.ID) || seen[segment.ID] || segment.StartTick < s.StartTick || segment.EndTick <= segment.StartTick || segment.EndTick > s.EndTick || segment.StartTick < last {
				return nil, seriesInvalid("原转录段落与源时间证明不完整")
			}
			seen[segment.ID], last = true, segment.StartTick
			if segment.EndTick <= m.Range.StartTick || segment.StartTick >= m.Range.EndTick || strings.TrimSpace(segment.Text) == "" {
				continue
			}
			if segment.Alignment != "human_checked" {
				return nil, seriesInvalid("本次所用转录仍有未人工校对的段落")
			}
			if segment.StartTick < m.Range.StartTick || segment.EndTick > m.Range.EndTick {
				return nil, seriesInvalid("原件范围切入了文字段落，请先明确校时边界或调整使用范围")
			}
			u := SeriesTextUnitV1{ID: segment.ID, Revision: snapshot.Revision, Text: segment.Text, TextSHA256: ScriptHash(segment.Text)}
			if e := u.Validate(); e != nil {
				return nil, e
			}
			out = append(out, SeriesTextSourceUnitV1{Unit: u, AnchorKind: "human-checked-transcript", AnchorID: snapshot.ID, Range: &SeriesTimeRangeV1{StartTick: segment.StartTick, EndTick: segment.EndTick, Timebase: 1000}})
		}
	}
	if len(out) < 1 || len(out) > 480 {
		return nil, seriesInvalid("原文须包含1至480段完整内容；不会截断或把空文稿视为完成")
	}
	return out, nil
}

func (v *SeriesMediaTextSelectionV1) UnmarshalJSON(raw []byte) error {
	var k struct {
		Kind string `json:"kind"`
	}
	if e := json.Unmarshal(raw, &k); e != nil {
		return e
	}
	if k.Kind != "manuscript" && k.Kind != "transcript" {
		return seriesInvalid("不支持此原文来源")
	}
	type plain SeriesMediaTextSelectionV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"kind", k.Kind}, nil); e != nil {
		return e
	}
	*v = SeriesMediaTextSelectionV1(p)
	return v.Validate()
}
func (v *SeriesManuscriptV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesManuscriptV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"text", "confirmed"}, []string{"document"}); e != nil {
		return e
	}
	*v = SeriesManuscriptV1(p)
	return nil
}
func (v *SeriesManuscriptPinV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesManuscriptPinV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"entityId", "revision", "textSHA256"}, nil); e != nil {
		return e
	}
	*v = SeriesManuscriptPinV1(p)
	return nil
}
func (v *SeriesTranscriptPinV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesTranscriptPinV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"id", "revision"}, nil); e != nil {
		return e
	}
	*v = SeriesTranscriptPinV1(p)
	return nil
}
