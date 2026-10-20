package domain

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"reflect"
	"strings"
)

const LongVideoMethodProfileV1 = "long-video-recut-v1"
const LongVideoMethodRefV1 = "orafo.long-video-recut@0.1.0"
const LongVideoCommand = "longVideo.program.apply"

type LongVideoMethodExecutionV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	Adapter       string `json:"adapter"`
	PackageSHA256 string `json:"packageSHA256"`
}

func (v LongVideoMethodExecutionV1) Validate() error {
	if v.SchemaVersion != 1 || v.Adapter != LongVideoMethodProfileV1 || !ValidSHA256(v.PackageSHA256) {
		return E("long_video_method_invalid", "长片拆短片执行合同无效")
	}
	return nil
}

type LongVideoMethodTranscriptRefV1 struct {
	TranscriptID  string `json:"transcriptId"`
	Revision      int64  `json:"revision"`
	ContentSHA256 string `json:"contentSHA256"`
}
type LongVideoMethodSourceSelectionV1 struct {
	Transcripts []LongVideoMethodTranscriptRefV1 `json:"transcripts"`
}

func (v LongVideoMethodSourceSelectionV1) Validate() error {
	if len(v.Transcripts) < 1 || len(v.Transcripts) > 16 {
		return E("long_video_source_invalid", "请选择同一原片的完整连续校正转录，最多16份")
	}
	seen := map[string]bool{}
	for _, r := range v.Transcripts {
		if !ValidID(r.TranscriptID) || seen[r.TranscriptID] || r.Revision < 1 || !ValidSHA256(r.ContentSHA256) {
			return E("long_video_source_invalid", "每份转录需固定真实身份、修订与完整typed摘要")
		}
		seen[r.TranscriptID] = true
	}
	return nil
}

type LongVideoMethodMediaProofV1 struct {
	SHA256       string `json:"sha256"`
	Size         int64  `json:"size"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	DurationTick int64  `json:"durationTick"`
	VideoCodec   string `json:"videoCodec"`
	AudioCodec   string `json:"audioCodec"`
	ProbeSHA256  string `json:"probeSHA256"`
}
type LongVideoMethodTranscriptPartV1 struct {
	Selection        LongVideoMethodTranscriptRefV1 `json:"selection"`
	Media            TranscriptSource               `json:"media"`
	Document         TranscriptDocument             `json:"document"`
	OriginalDocument TranscriptDocument             `json:"originalDocument"`
	OriginalSHA256   string                         `json:"originalSHA256"`
}
type LongVideoMethodSourceV1 struct {
	Selection LongVideoMethodSourceSelectionV1  `json:"selection"`
	Parts     []LongVideoMethodTranscriptPartV1 `json:"parts"`
	Media     TranscriptSource                  `json:"media"`
	Document  TranscriptDocument                `json:"document"`
	Proof     LongVideoMethodMediaProofV1       `json:"proof"`
	Digest    string                            `json:"digest"`
}
type LongVideoMethodProtectedRangeV1 struct {
	ID        string `json:"id"`
	StartTick int64  `json:"startTick"`
	EndTick   int64  `json:"endTick"`
	Reason    string `json:"reason"`
}
type LongVideoMethodInputV1 struct {
	Source             LongVideoMethodSourceSelectionV1  `json:"source"`
	Goal               string                            `json:"goal"`
	TargetAudience     string                            `json:"targetAudience"`
	Count              int                               `json:"count"`
	MinDurationTick    int64                             `json:"minDurationTick"`
	MaxDurationTick    int64                             `json:"maxDurationTick"`
	Formats            []string                          `json:"formats"`
	ProtectedRanges    []LongVideoMethodProtectedRangeV1 `json:"protectedRanges"`
	MaxOutputTokens    int                               `json:"maxOutputTokens"`
	MaxDurationSeconds int                               `json:"maxDurationSeconds"`
}

func longVideoText(s string, n int) bool {
	return strings.TrimSpace(s) != "" && len([]rune(s)) <= n && !strings.ContainsRune(s, 0)
}
func (v LongVideoMethodInputV1) Validate() error {
	if e := v.Source.Validate(); e != nil {
		return e
	}
	if !longVideoText(v.Goal, 2000) || !longVideoText(v.TargetAudience, 500) || v.Count < 1 || v.Count > 3 || v.MinDurationTick < 5000 || v.MaxDurationTick < v.MinDurationTick || v.MaxDurationTick > 180000 || len(v.Formats) < 1 || len(v.Formats) > 2 || v.ProtectedRanges == nil || len(v.ProtectedRanges) > 20 || v.MaxOutputTokens < 1024 || v.MaxOutputTokens > 16384 || v.MaxDurationSeconds < 60 || v.MaxDurationSeconds > 14400 {
		return E("long_video_method_invalid", "需要明确受众、1至3条短片、5至180秒时长、比例、禁删范围和有限预算")
	}
	seen := map[string]bool{}
	for _, f := range v.Formats {
		if (f != "vertical" && f != "horizontal") || seen[f] {
			return E("long_video_method_invalid", "输出比例必须是独立且不重复的横版或竖版")
		}
		seen[f] = true
	}
	seen = map[string]bool{}
	for _, r := range v.ProtectedRanges {
		if !ValidID(r.ID) || seen[r.ID] || r.StartTick < 0 || r.EndTick <= r.StartTick || r.EndTick > 3600000 || !longVideoText(r.Reason, 500) {
			return E("long_video_protection_invalid", "禁删范围需要稳定身份、实际原片毫秒和明确原因")
		}
		seen[r.ID] = true
	}
	return nil
}

type LongVideoMethodEntryV1 struct {
	Key             string `json:"key"`
	SegmentID       string `json:"segmentId"`
	SourceStartTick int64  `json:"sourceStartTick"`
	SourceEndTick   int64  `json:"sourceEndTick"`
	CaptionText     string `json:"captionText"`
	Reason          string `json:"reason"`
}
type LongVideoMethodVariantV1 struct {
	Format string     `json:"format"`
	Visual ClipVisual `json:"visual"`
}
type LongVideoMethodShortV1 struct {
	Key              string                     `json:"key"`
	Title            string                     `json:"title"`
	Hook             string                     `json:"hook"`
	Reason           string                     `json:"reason"`
	Entries          []LongVideoMethodEntryV1   `json:"entries"`
	Variants         []LongVideoMethodVariantV1 `json:"variants"`
	CoverSourceTick  int64                      `json:"coverSourceTick"`
	CoverTitle       string                     `json:"coverTitle"`
	BRollSuggestions []string                   `json:"bRollSuggestions"`
}
type LongVideoMethodProposalV1 struct {
	SchemaVersion int                      `json:"schemaVersion"`
	Title         string                   `json:"title"`
	Shorts        []LongVideoMethodShortV1 `json:"shorts"`
}

func (v LongVideoMethodProposalV1) Validate() error {
	if v.SchemaVersion != 1 || !longVideoText(v.Title, 120) || len(v.Shorts) < 1 || len(v.Shorts) > 3 {
		return E("long_video_proposal_invalid", "需要完整的1至3条短片提案")
	}
	for i, s := range v.Shorts {
		if s.Key != fmt.Sprintf("s%d", i+1) || !longVideoText(s.Title, 120) || !longVideoText(s.Hook, 500) || !longVideoText(s.Reason, 1000) || len(s.Entries) < 1 || len(s.Entries) > 40 || len(s.Variants) < 1 || len(s.Variants) > 2 || s.CoverSourceTick < 0 || s.CoverSourceTick > 3600000 || !longVideoText(s.CoverTitle, 120) || s.BRollSuggestions == nil || len(s.BRollSuggestions) > 5 {
			return E("long_video_proposal_invalid", "每条短片需明确片段、保留理由、比例与封面来源建议")
		}
		for j, e := range s.Entries {
			if e.Key != fmt.Sprintf("e%d", j+1) || !ValidID(e.SegmentID) || e.SourceStartTick < 0 || e.SourceEndTick <= e.SourceStartTick || e.SourceEndTick > 3600000 || !longVideoText(e.CaptionText, 4000) || !longVideoText(e.Reason, 500) {
				return E("long_video_proposal_invalid", "片段必须绑定实际句段和原片整数毫秒，不能用改字隐式剪媒体")
			}
		}
		seen := map[string]bool{}
		for _, f := range s.Variants {
			if (f.Format != "vertical" && f.Format != "horizontal") || seen[f.Format] || f.Visual.Validate() != nil {
				return E("long_video_proposal_invalid", "每个比例需独立完整的可编辑画面参数")
			}
			seen[f.Format] = true
		}
		for _, r := range s.BRollSuggestions {
			if !longVideoText(r, 500) {
				return E("long_video_proposal_invalid", "B-roll只能先是有来源要求的文字建议，不能冒充已添加媒体")
			}
		}
	}
	return nil
}

// Model and author drafts share shape, never share authority. This validation
// binds actual source sentence IDs, selected duration and mandatory protection.
func ValidateLongVideoMethodDraftV1(in LongVideoMethodInputV1, source LongVideoMethodSourceV1, p LongVideoMethodProposalV1) error {
	if e := in.Validate(); e != nil {
		return e
	}
	if e := p.Validate(); e != nil {
		return e
	}
	if !reflect.DeepEqual(in.Source, source.Selection) || len(p.Shorts) != in.Count {
		return E("long_video_source_changed", "提案需完整绑定原来源和授权短片数量")
	}
	segs := map[string]TranscriptSegment{}
	for _, s := range source.Document.Segments {
		segs[s.ID] = s
	}
	protected := map[string]bool{}
	for _, s := range p.Shorts {
		duration := int64(0)
		cover := false
		if len(s.Variants) != len(in.Formats) {
			return E("long_video_proposal_invalid", "每条短片必须完整包含授权比例")
		}
		for _, f := range in.Formats {
			ok := false
			for _, v := range s.Variants {
				ok = ok || v.Format == f
			}
			if !ok {
				return E("long_video_proposal_invalid", "每条短片比例与原要求不同")
			}
		}
		for _, e := range s.Entries {
			seg, ok := segs[e.SegmentID]
			if !ok || e.SourceStartTick < source.Media.StartTick || e.SourceEndTick > source.Media.EndTick || e.SourceStartTick >= seg.EndTick || e.SourceEndTick <= seg.StartTick {
				return E("long_video_source_invalid", "片段不在实际原片与所选句段内")
			}
			// Keep adjacent uncaptioned pauses when a protected range is continuous.
			// Another real sentence still needs its own caption and entry; extending
			// into its speech must never silently omit that original source text.
			for _, other := range source.Document.Segments {
				if other.ID != seg.ID && other.StartTick < e.SourceEndTick && other.EndTick > e.SourceStartTick {
					return E("long_video_context_required", "跨句或重叠讲话请逐句核对，字幕与原时间映射不能省略")
				}
			}
			duration += e.SourceEndTick - e.SourceStartTick
			cover = cover || (s.CoverSourceTick >= e.SourceStartTick && s.CoverSourceTick < e.SourceEndTick)
		}
		if duration < in.MinDurationTick || duration > in.MaxDurationTick || !cover {
			return E("long_video_duration_invalid", "实际片段总时长或封面选帧不在已保存短片范围内")
		}
		for _, r := range in.ProtectedRanges {
			if r.StartTick < source.Media.StartTick || r.EndTick > source.Media.EndTick {
				return E("long_video_protection_invalid", "禁删范围超出固定原片")
			}
			// Coverage is computed as union, including adjacent selected sentences;
			// preview context and duplicated snippets never count as retained media.
			start := r.StartTick
			intersect := false
			for _, e := range s.Entries {
				intersect = intersect || (e.SourceStartTick < r.EndTick && e.SourceEndTick > r.StartTick)
			}
			for start < r.EndTick {
				next := start
				for _, e := range s.Entries {
					if e.SourceStartTick <= start && e.SourceEndTick > next {
						next = e.SourceEndTick
					}
				}
				if next == start {
					break
				}
				start = next
			}
			if start >= r.EndTick {
				protected[r.ID] = true
			} else if intersect {
				return E("long_video_protection_violation", "任何引用禁删段的短片都必须完整保留该段")
			}
		}
	}
	for _, r := range in.ProtectedRanges {
		if !protected[r.ID] {
			return E("long_video_protection_violation", "每个禁删范围必须在至少一条短片中完整保留")
		}
	}
	return nil
}
func LongVideoMethodID(id, label string) string {
	return uuid.NewSHA1(uuid.MustParse(id), []byte(LongVideoMethodProfileV1+":"+label)).String()
}
func LongVideoMethodHash(v any) string { b, _ := json.Marshal(v); return ScriptHash(string(b)) }

func (v *LongVideoMethodExecutionV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodExecutionV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "adapter", "packageSHA256"})
}
func (v *LongVideoMethodSourceSelectionV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodSourceSelectionV1
	return StrictFilmJSON(b, (*p)(v), []string{"transcripts"})
}
func (v *LongVideoMethodTranscriptRefV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodTranscriptRefV1
	return StrictFilmJSON(b, (*p)(v), []string{"transcriptId", "revision", "contentSHA256"})
}
func (v *LongVideoMethodInputV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodInputV1
	return StrictFilmJSON(b, (*p)(v), []string{"source", "goal", "targetAudience", "count", "minDurationTick", "maxDurationTick", "formats", "protectedRanges", "maxOutputTokens", "maxDurationSeconds"})
}
func (v *LongVideoMethodProposalV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodProposalV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "title", "shorts"})
}
func (v *LongVideoMethodShortV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodShortV1
	return StrictFilmJSON(b, (*p)(v), []string{"key", "title", "hook", "reason", "entries", "variants", "coverSourceTick", "coverTitle", "bRollSuggestions"})
}
func (v *LongVideoMethodEntryV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodEntryV1
	return StrictFilmJSON(b, (*p)(v), []string{"key", "segmentId", "sourceStartTick", "sourceEndTick", "captionText", "reason"})
}
func (v *LongVideoMethodVariantV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodVariantV1
	if e := StrictFilmJSON(b, (*p)(v), []string{"format", "visual"}); e != nil {
		return e
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(b, &fields); e != nil {
		return e
	}
	actual, e := ClipVisualFrom(fields["visual"])
	if e != nil {
		return e
	}
	if actual == nil {
		return E("long_video_proposal_invalid", "每个比例需要完整实际画面参数")
	}
	v.Visual = *actual
	return nil
}
func (v *LongVideoMethodProtectedRangeV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodProtectedRangeV1
	return StrictFilmJSON(b, (*p)(v), []string{"id", "startTick", "endTick", "reason"})
}
