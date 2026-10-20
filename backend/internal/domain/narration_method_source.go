package domain

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

type NarrationManuscriptPinV1 struct {
	EntityID   string `json:"entityId"`
	Revision   int64  `json:"revision"`
	TextSHA256 string `json:"textSHA256"`
}
type NarrationManuscriptSourceV1 struct {
	Text     string                    `json:"text"`
	Document *NarrationManuscriptPinV1 `json:"document,omitempty"`
}
type NarrationTranscriptPinV1 struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
}
type NarrationMediaSourceV1 struct {
	EntityID       string                    `json:"entityId"`
	EntityRevision int64                     `json:"entityRevision"`
	TakeID         string                    `json:"takeId"`
	TakeRevision   int64                     `json:"takeRevision"`
	AssetID        string                    `json:"assetId"`
	SHA256         string                    `json:"sha256"`
	StartTick      int64                     `json:"startTick"`
	EndTick        int64                     `json:"endTick"`
	Timebase       int64                     `json:"timebase"`
	Transcript     *NarrationTranscriptPinV1 `json:"transcript,omitempty"`
}

// A selection is not proof: the data resolver must read current authorized
// rows, hash/inspect actual media and bind the requested transcript range.
type NarrationMethodSourceV1 struct {
	Kind       string                       `json:"kind"`
	Manuscript *NarrationManuscriptSourceV1 `json:"manuscript,omitempty"`
	Media      *NarrationMediaSourceV1      `json:"media,omitempty"`
}

func (v NarrationMethodSourceV1) Validate() error {
	bad := func() error {
		return E("narration_source_invalid", "请选择完整文稿或明确固定音视频来源，不能混合两种来源")
	}
	switch v.Kind {
	case "manuscript":
		if v.Manuscript == nil || v.Media != nil {
			return bad()
		}
		s := v.Manuscript
		if !utf8.ValidString(s.Text) || strings.TrimSpace(s.Text) == "" || utf8.RuneCountInString(s.Text) > 32000 {
			return E("narration_source_invalid", "请填写完整原文，当前最多32000字；不会自动截取")
		}
		if p := s.Document; p != nil {
			if !ValidProjectRecipeID(p.EntityID) || p.Revision < 1 || !ValidSHA256(p.TextSHA256) || p.TextSHA256 != ScriptHash(s.Text) {
				return E("narration_source_invalid", "文稿版本与完整原文摘要不一致")
			}
		}
	case "media":
		if v.Media == nil || v.Manuscript != nil {
			return bad()
		}
		s := v.Media
		if !ValidProjectRecipeID(s.EntityID) || s.EntityRevision < 1 || !ValidProjectRecipeID(s.TakeID) || s.TakeRevision < 1 || !ValidProjectRecipeID(s.AssetID) || !ValidSHA256(s.SHA256) {
			return E("narration_source_invalid", "音视频原件与采用版本不完整")
		}
		// Subtract only after ordering/nonnegative checks, so overflow cannot
		// turn an oversized interval into an admitted short range.
		if s.Timebase != 1000 || s.StartTick < 0 || s.EndTick <= s.StartTick || s.EndTick-s.StartTick > 500000 {
			return E("narration_source_invalid", "请明确本次原件范围，最多500秒；不会自动截取")
		}
		if p := s.Transcript; p != nil {
			if !ValidProjectRecipeID(p.ID) || p.Revision < 1 {
				return E("narration_source_invalid", "已有转录须明确原身份与修订")
			}
		}
	default:
		return bad()
	}
	return nil
}
func (v *NarrationMethodSourceV1) UnmarshalJSON(raw []byte) error {
	var kind struct {
		Kind string `json:"kind"`
	}
	if e := json.Unmarshal(raw, &kind); e != nil {
		return e
	}
	keys := []string{"kind"}
	switch kind.Kind {
	case "manuscript":
		keys = append(keys, "manuscript")
	case "media":
		keys = append(keys, "media")
	default:
		return E("narration_source_invalid", "不支持此旁白来源")
	}
	type plain NarrationMethodSourceV1
	var p plain
	if e := narrationMethodJSON(raw, &p, keys, nil); e != nil {
		return e
	}
	*v = NarrationMethodSourceV1(p)
	return v.Validate()
}
func (v *NarrationManuscriptSourceV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationManuscriptSourceV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"text"}, []string{"document"}); e != nil {
		return e
	}
	*v = NarrationManuscriptSourceV1(p)
	return nil
}
func (v *NarrationMediaSourceV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationMediaSourceV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"entityId", "entityRevision", "takeId", "takeRevision", "assetId", "sha256", "startTick", "endTick", "timebase"}, []string{"transcript"}); e != nil {
		return e
	}
	*v = NarrationMediaSourceV1(p)
	return nil
}

type NarrationMethodInputV1 struct {
	Source      NarrationMethodSourceV1 `json:"source"`
	OutputMode  string                  `json:"outputMode"`
	OutputTitle string                  `json:"outputTitle"`
	Language    string                  `json:"language"`
}

func (v NarrationMethodInputV1) Validate() error {
	if e := v.Source.Validate(); e != nil {
		return e
	}
	if v.OutputMode != "preserve-audio" && v.OutputMode != "dub" || v.Source.Kind == "manuscript" && v.OutputMode != "dub" {
		return E("narration_input_invalid", "文稿须明确制作配音，媒体可保留原声或明确重新配音")
	}
	if !utf8.ValidString(v.OutputTitle) || strings.TrimSpace(v.OutputTitle) == "" || utf8.RuneCountInString(v.OutputTitle) > 200 || !utf8.ValidString(v.Language) || strings.TrimSpace(v.Language) == "" || len(v.Language) > 32 {
		return E("narration_input_invalid", "请明确输出名称与原内容语言")
	}
	return nil
}
func (v *NarrationMethodInputV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationMethodInputV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"source", "outputMode", "outputTitle", "language"}, nil); e != nil {
		return e
	}
	*v = NarrationMethodInputV1(p)
	return v.Validate()
}

func (v *NarrationManuscriptPinV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationManuscriptPinV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"entityId", "revision", "textSHA256"}, nil); e != nil {
		return e
	}
	*v = NarrationManuscriptPinV1(p)
	return nil
}
func (v *NarrationTranscriptPinV1) UnmarshalJSON(raw []byte) error {
	type plain NarrationTranscriptPinV1
	var p plain
	if e := narrationMethodJSON(raw, &p, []string{"id", "revision"}, nil); e != nil {
		return e
	}
	*v = NarrationTranscriptPinV1(p)
	return nil
}
