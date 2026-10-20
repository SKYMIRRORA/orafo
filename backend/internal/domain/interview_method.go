package domain

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"strings"
)

const InterviewMethodProfileV1 = "interview-program-v1"
const InterviewMethodRefV1 = "orafo.interview-program@0.1.0"
const InterviewProgramCommandV1 = "interview.program.apply"

type InterviewMethodExecutionV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	Adapter       string `json:"adapter"`
	PackageSHA256 string `json:"packageSHA256"`
}

func (v InterviewMethodExecutionV1) Validate() error {
	if v.SchemaVersion != 1 || v.Adapter != InterviewMethodProfileV1 || !ValidSHA256(v.PackageSHA256) {
		return E("interview_method_invalid", "访谈执行合同无效")
	}
	return nil
}

type InterviewMethodSourceSelectionV1 struct {
	TranscriptID   string `json:"transcriptId"`
	Revision       int64  `json:"revision"`
	DocumentSHA256 string `json:"documentSHA256"`
	MediaSHA256    string `json:"mediaSHA256"`
}

func (v InterviewMethodSourceSelectionV1) Validate() error {
	if !ValidProjectRecipeID(v.TranscriptID) || v.Revision < 1 || !ValidSHA256(v.DocumentSHA256) || !ValidSHA256(v.MediaSHA256) {
		return E("interview_source_invalid", "需要固定原转录身份、修订、完整文稿与媒体摘要")
	}
	return nil
}

type InterviewMethodSourceV1 struct {
	Selection        InterviewMethodSourceSelectionV1 `json:"selection"`
	EntityRevision   int64                            `json:"entityRevision"`
	TakeRevision     int64                            `json:"takeRevision"`
	Title            string                           `json:"title"`
	Media            TranscriptSource                 `json:"media"`
	Document         TranscriptDocument               `json:"document"`
	OriginalDocument TranscriptDocument               `json:"originalDocument"`
	Digest           string                           `json:"digest"`
}
type InterviewContextGuardV1 struct {
	SegmentID          string   `json:"segmentId"`
	RequiredSegmentIDs []string `json:"requiredSegmentIds"`
	Reason             string   `json:"reason"`
}
type InterviewMethodInputV1 struct {
	Source                 InterviewMethodSourceSelectionV1 `json:"source"`
	Goal                   string                           `json:"goal"`
	Audience               string                           `json:"audience"`
	RequiredKeepIDs        []string                         `json:"requiredKeepIds"`
	ContextGuards          []InterviewContextGuardV1        `json:"contextGuards"`
	MaxProgramDurationTick int64                            `json:"maxProgramDurationTick"`
	MaxOutputTokens        int                              `json:"maxOutputTokens"`
	MaxDurationSeconds     int                              `json:"maxDurationSeconds"`
}

func (v InterviewMethodInputV1) Validate() error {
	if v.Source.Validate() != nil || !interviewText(v.Goal, 2000) || !interviewText(v.Audience, 500) || v.RequiredKeepIDs == nil || v.ContextGuards == nil || len(v.RequiredKeepIDs) > 120 || len(v.ContextGuards) > 120 || v.MaxProgramDurationTick < 1000 || v.MaxProgramDurationTick > 3600000 || v.MaxOutputTokens < 2048 || v.MaxOutputTokens > 32768 || v.MaxDurationSeconds < 60 || v.MaxDurationSeconds > 86400 {
		return E("interview_method_invalid", "节目目标、保留范围、时长与有限预算不完整")
	}
	seen := map[string]bool{}
	for _, id := range v.RequiredKeepIDs {
		if !ValidProjectRecipeID(id) || seen[id] {
			return E("interview_method_invalid", "禁删句段身份重复或无效")
		}
		seen[id] = true
	}
	seen = map[string]bool{}
	for _, g := range v.ContextGuards {
		if !ValidProjectRecipeID(g.SegmentID) || seen[g.SegmentID] || len(g.RequiredSegmentIDs) < 1 || len(g.RequiredSegmentIDs) > 12 || !interviewText(g.Reason, 500) {
			return E("interview_method_invalid", "上下文保护需要原句段、必要语境和理由")
		}
		seen[g.SegmentID] = true
		required := map[string]bool{}
		for _, id := range g.RequiredSegmentIDs {
			if !ValidProjectRecipeID(id) || required[id] || id == g.SegmentID {
				return E("interview_method_invalid", "必要语境句段重复或无效")
			}
			required[id] = true
		}
	}
	return nil
}

type InterviewChapterV1 struct {
	Key        string   `json:"key"`
	Title      string   `json:"title"`
	Synopsis   string   `json:"synopsis"`
	SegmentIDs []string `json:"segmentIds"`
}
type InterviewDecisionV1 struct {
	SegmentID string `json:"segmentId"`
	Action    string `json:"action"`
	Reason    string `json:"reason"`
}
type InterviewExcerptV1 struct {
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	ChapterKeys []string `json:"chapterKeys"`
	ContextNote string   `json:"contextNote"`
}
type InterviewCoverV1 struct {
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
}
type InterviewMethodProposalV1 struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Title         string                `json:"title"`
	Chapters      []InterviewChapterV1  `json:"chapters"`
	Decisions     []InterviewDecisionV1 `json:"decisions"`
	Excerpts      []InterviewExcerptV1  `json:"excerpts"`
	Cover         InterviewCoverV1      `json:"cover"`
}

func interviewText(v string, max int) bool { return strings.TrimSpace(v) != "" && comicText(v, max) }
func (v InterviewMethodProposalV1) Validate() error {
	if v.SchemaVersion != 1 || !interviewText(v.Title, 120) || len(v.Chapters) < 1 || len(v.Chapters) > 12 || len(v.Decisions) < 1 || len(v.Decisions) > 120 || v.Excerpts == nil || len(v.Excerpts) > 3 || !interviewText(v.Cover.Title, 120) || !interviewText(v.Cover.Subtitle, 200) {
		return E("interview_proposal_invalid", "完整提案需要章节、每句删改理由、有限片段与可编辑封面文字")
	}
	kept := map[string]bool{}
	for i, c := range v.Chapters {
		if c.Key != fmt.Sprintf("c%d", i+1) || !interviewText(c.Title, 120) || !interviewText(c.Synopsis, 1000) || len(c.SegmentIDs) < 1 || len(c.SegmentIDs) > 120 {
			return E("interview_proposal_invalid", "章节顺序、标题、梗概与句段不完整")
		}
		for _, id := range c.SegmentIDs {
			if !ValidProjectRecipeID(id) || kept[id] {
				return E("interview_proposal_invalid", "每个保留句段只能进入一个章节")
			}
			kept[id] = true
		}
	}
	seen := map[string]bool{}
	for _, d := range v.Decisions {
		if !ValidProjectRecipeID(d.SegmentID) || seen[d.SegmentID] || !interviewText(d.Reason, 1000) || (d.Action != "keep" && d.Action != "remove") || (d.Action == "keep") != kept[d.SegmentID] {
			return E("interview_proposal_invalid", "每句决定须与章节保留范围完全对应")
		}
		seen[d.SegmentID] = true
	}
	for id := range kept {
		if !seen[id] {
			return E("interview_proposal_invalid", "保留句段没有对应明确决定")
		}
	}
	for i, e := range v.Excerpts {
		if e.Key != fmt.Sprintf("e%d", i+1) || !interviewText(e.Title, 120) || !interviewText(e.ContextNote, 1000) || len(e.ChapterKeys) < 1 || len(e.ChapterKeys) > 3 {
			return E("interview_proposal_invalid", "片段需要完整章节及上下文说明")
		}
		last := -2
		for _, key := range e.ChapterKeys {
			at := -1
			for n, c := range v.Chapters {
				if c.Key == key {
					at = n
				}
			}
			if at < 0 || last >= 0 && at != last+1 {
				return E("interview_proposal_invalid", "片段章节必须是明确连续的节目区间")
			}
			last = at
		}
	}
	return nil
}
func ValidateInterviewProposalSourceV1(in InterviewMethodInputV1, s InterviewMethodSourceV1, p InterviewMethodProposalV1) error {
	copy := s
	copy.Digest = ""
	if in.Validate() != nil || p.Validate() != nil || s.Selection != in.Source || s.Digest != InterviewMethodHash(copy) || s.Selection.DocumentSHA256 != InterviewMethodHash(s.Document) || s.Selection.MediaSHA256 != s.Media.SHA256 || len(s.Document.Segments) != len(p.Decisions) || len(s.Document.Segments) > 120 || s.OriginalDocument.SchemaVersion != 1 || len(s.OriginalDocument.Segments) < 1 {
		return E("interview_source_changed", "提案必须逐句对应原完整转录与媒体")
	}
	known := map[string]TranscriptSegment{}
	kept := map[string]bool{}
	for i, seg := range s.Document.Segments {
		known[seg.ID] = seg
		if p.Decisions[i].SegmentID != seg.ID {
			return E("interview_proposal_invalid", "删改决定不能遗漏或替换原句段")
		}
		kept[seg.ID] = p.Decisions[i].Action == "keep"
	}
	var total int64
	for _, c := range p.Chapters {
		for _, id := range c.SegmentIDs {
			seg, ok := known[id]
			if !ok {
				return E("interview_proposal_invalid", "章节引用了来源之外的句段")
			}
			total += seg.EndTick - seg.StartTick
		}
	}
	if total < 1000 || total > in.MaxProgramDurationTick {
		return E("interview_duration_invalid", "节目实际保留时长超出固定目标")
	}
	for _, id := range in.RequiredKeepIDs {
		if !kept[id] {
			return E("interview_protected_segment", "禁删段必须完整保留，不能通过确认绕过")
		}
	}
	for _, g := range in.ContextGuards {
		if _, ok := known[g.SegmentID]; !ok {
			return E("interview_source_invalid", "受保护内容不在原转录")
		}
		for _, id := range g.RequiredSegmentIDs {
			if _, ok := known[id]; !ok || kept[g.SegmentID] && !kept[id] {
				return E("interview_context_required", "保留内容缺少明确保护的必要语境")
			}
		}
	}
	for _, e := range p.Excerpts {
		var duration int64
		included := map[string]bool{}
		for _, key := range e.ChapterKeys {
			for _, c := range p.Chapters {
				if c.Key == key {
					for _, id := range c.SegmentIDs {
						duration += known[id].EndTick - known[id].StartTick
						included[id] = true
					}
				}
			}
		}
		if duration > 180000 {
			return E("interview_excerpt_invalid", "短片段最长三分钟，超出时需要另设节目版本")
		}
		for _, g := range in.ContextGuards {
			if included[g.SegmentID] {
				for _, id := range g.RequiredSegmentIDs {
					if !included[id] {
						return E("interview_context_required", "短片段不能省略受保护内容的必要语境")
					}
				}
			}
		}
	}
	return nil
}

type InterviewReviewCheckV1 struct {
	ID              string   `json:"id"`
	Kind            string   `json:"kind"`
	SegmentIDs      []string `json:"segmentIds"`
	SourceStartTick int64    `json:"sourceStartTick"`
	SourceEndTick   int64    `json:"sourceEndTick"`
	Text            string   `json:"text"`
	ContextBefore   string   `json:"contextBefore"`
	ContextAfter    string   `json:"contextAfter"`
	Reason          string   `json:"reason"`
}

func InterviewReviewChecksV1(in InterviewMethodInputV1, s InterviewMethodSourceV1, p InterviewMethodProposalV1) ([]InterviewReviewCheckV1, error) {
	if e := ValidateInterviewProposalSourceV1(in, s, p); e != nil {
		return nil, e
	}
	out := []InterviewReviewCheckV1{}
	segs := map[string]TranscriptSegment{}
	indexes := map[string]int{}
	for i, seg := range s.Document.Segments {
		segs[seg.ID] = seg
		indexes[seg.ID] = i
	}
	check := func(id, kind, segment, reason string) InterviewReviewCheckV1 {
		v := segs[segment]
		i := indexes[segment]
		c := InterviewReviewCheckV1{ID: id, Kind: kind, SegmentIDs: []string{segment}, SourceStartTick: v.StartTick, SourceEndTick: v.EndTick, Text: v.Text, Reason: reason}
		if i > 0 {
			c.ContextBefore = s.Document.Segments[i-1].Text
		}
		if i+1 < len(s.Document.Segments) {
			c.ContextAfter = s.Document.Segments[i+1].Text
		}
		return c
	}
	for _, d := range p.Decisions {
		if d.Action == "remove" {
			out = append(out, check("remove:"+d.SegmentID, "remove", d.SegmentID, d.Reason))
		}
	}
	last := ""
	for _, c := range p.Chapters {
		for _, id := range c.SegmentIDs {
			if last != "" {
				a, b := segs[last], segs[id]
				reason := fmt.Sprintf("源时间 %d → %d 毫秒；核对切口及原前后语境", a.EndTick, b.StartTick)
				kind := "source-cut"
				if a.EndTick != b.StartTick {
					kind = "source-jump"
				}
				item := check("cut:"+last+":"+id, kind, id, reason)
				item.SegmentIDs = []string{last, id}
				out = append(out, item)
			}
			for _, other := range s.Document.Segments {
				if other.ID != id && other.StartTick < segs[id].EndTick && other.EndTick > segs[id].StartTick {
					item := check("overlap:"+id+":"+other.ID, "overlapping-speech", id, "保留范围包含其他句段或重叠讲话；说话人标签不会分离音轨")
					item.SegmentIDs = []string{id, other.ID}
					out = append(out, item)
				}
			}
			last = id
		}
	}
	for _, e := range p.Excerpts {
		item := InterviewReviewCheckV1{ID: "excerpt:" + e.Key, Kind: "excerpt-context", SegmentIDs: []string{}, Reason: e.ContextNote}
		literal := []string{}
		for _, key := range e.ChapterKeys {
			for _, chapter := range p.Chapters {
				if chapter.Key == key {
					for _, id := range chapter.SegmentIDs {
						item.SegmentIDs = append(item.SegmentIDs, id)
						literal = append(literal, segs[id].Text)
					}
				}
			}
		}
		first, last := item.SegmentIDs[0], item.SegmentIDs[len(item.SegmentIDs)-1]
		item.SourceStartTick, item.SourceEndTick = segs[first].StartTick, segs[last].EndTick
		if i := indexes[first]; i > 0 {
			item.ContextBefore = s.Document.Segments[i-1].Text
		}
		if i := indexes[last]; i+1 < len(s.Document.Segments) {
			item.ContextAfter = s.Document.Segments[i+1].Text
		}
		item.Text = e.Title + "\n\n" + strings.Join(literal, "\n\n")
		out = append(out, item)
	}
	out = append(out, InterviewReviewCheckV1{ID: "cover", Kind: "cover-copy", SegmentIDs: []string{}, Text: p.Cover.Title, Reason: p.Cover.Subtitle})
	return out, nil
}
func InterviewMethodID(id, label string) string {
	return uuid.NewSHA1(uuid.MustParse(id), []byte(InterviewMethodProfileV1+":"+label)).String()
}
func InterviewMethodHash(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		return ""
	}
	return ScriptHash(string(b))
}
func (v *InterviewMethodExecutionV1) UnmarshalJSON(b []byte) error {
	type p InterviewMethodExecutionV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "adapter", "packageSHA256"})
}
func (v *InterviewMethodSourceV1) UnmarshalJSON(b []byte) error {
	type p InterviewMethodSourceV1
	return StrictFilmJSON(b, (*p)(v), []string{"selection", "entityRevision", "takeRevision", "title", "media", "document", "originalDocument", "digest"})
}
func (v *InterviewMethodSourceSelectionV1) UnmarshalJSON(b []byte) error {
	type p InterviewMethodSourceSelectionV1
	return StrictFilmJSON(b, (*p)(v), []string{"transcriptId", "revision", "documentSHA256", "mediaSHA256"})
}
func (v *InterviewMethodInputV1) UnmarshalJSON(b []byte) error {
	type p InterviewMethodInputV1
	return StrictFilmJSON(b, (*p)(v), []string{"source", "goal", "audience", "requiredKeepIds", "contextGuards", "maxProgramDurationTick", "maxOutputTokens", "maxDurationSeconds"})
}
func (v *InterviewContextGuardV1) UnmarshalJSON(b []byte) error {
	type p InterviewContextGuardV1
	return StrictFilmJSON(b, (*p)(v), []string{"segmentId", "requiredSegmentIds", "reason"})
}
func (v *InterviewMethodProposalV1) UnmarshalJSON(b []byte) error {
	type p InterviewMethodProposalV1
	return StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "title", "chapters", "decisions", "excerpts", "cover"})
}
func (v *InterviewChapterV1) UnmarshalJSON(b []byte) error {
	type p InterviewChapterV1
	return StrictFilmJSON(b, (*p)(v), []string{"key", "title", "synopsis", "segmentIds"})
}
func (v *InterviewDecisionV1) UnmarshalJSON(b []byte) error {
	type p InterviewDecisionV1
	return StrictFilmJSON(b, (*p)(v), []string{"segmentId", "action", "reason"})
}
func (v *InterviewExcerptV1) UnmarshalJSON(b []byte) error {
	type p InterviewExcerptV1
	return StrictFilmJSON(b, (*p)(v), []string{"key", "title", "chapterKeys", "contextNote"})
}
func (v *InterviewCoverV1) UnmarshalJSON(b []byte) error {
	type p InterviewCoverV1
	return StrictFilmJSON(b, (*p)(v), []string{"title", "subtitle"})
}
