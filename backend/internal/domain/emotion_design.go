package domain

import (
	"bytes"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	EmotionDesignFormat        = "orafo:emotion-design:v1"
	EmotionDesignSave          = "emotion.design.save"
	EmotionDesignReviewCommand = "emotion.design.review"
	EmotionDesignMaxBytes      = 256 << 10
	EmotionDesignMaxBeats      = 64
	EmotionDesignMaxReveals    = 32
)

var emotionHashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type EmotionSource struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	SHA256   string `json:"sha256"`
}
type EmotionIntent struct {
	Audience    string   `json:"audience"`
	Context     string   `json:"context"`
	Medium      string   `json:"medium"`
	Primary     []string `json:"primary"`
	Secondary   []string `json:"secondary"`
	Aftertaste  string   `json:"aftertaste"`
	Constraints []string `json:"constraints"`
}
type EmotionAnchor struct {
	SourceKind     string `json:"sourceKind"`
	SourceID       string `json:"sourceId"`
	SourceRevision int64  `json:"sourceRevision"`
	BlockID        string `json:"blockId,omitempty"`
	BlockRevision  int64  `json:"blockRevision,omitempty"`
	BlockSHA256    string `json:"blockSHA256,omitempty"`
	Start          int    `json:"start"`
	End            int    `json:"end"`
	Quote          string `json:"quote"`
	SHA256         string `json:"sha256"`
}
type EmotionBeat struct {
	ID      string        `json:"id"`
	Title   string        `json:"title"`
	Anchor  EmotionAnchor `json:"anchor"`
	Event   string        `json:"event"`
	Choice  string        `json:"choice"`
	Cost    string        `json:"cost"`
	Feeling string        `json:"feeling"`
}
type EmotionReveal struct {
	ID             string   `json:"id"`
	Fact           string   `json:"fact"`
	SetupBeatIDs   []string `json:"setupBeatIds"`
	RevealBeatID   string   `json:"revealBeatId"`
	PayoffBeatIDs  []string `json:"payoffBeatIds"`
	AudienceBefore string   `json:"audienceBefore"`
	AudienceAfter  string   `json:"audienceAfter"`
}
type EmotionFinding struct {
	ID       string         `json:"id"`
	BeatID   string         `json:"beatId,omitempty"`
	RevealID string         `json:"revealId,omitempty"`
	Code     string         `json:"code"`
	Message  string         `json:"message"`
	Severity string         `json:"severity"`
	Status   string         `json:"status"`
	Anchor   *EmotionAnchor `json:"anchor,omitempty"`
}
type EmotionReview struct {
	Method       string           `json:"method"`
	NoteRevision int64            `json:"noteRevision"`
	Source       *EmotionSource   `json:"source"`
	DesignDigest string           `json:"designDigest"`
	BeatIDs      []string         `json:"beatIds"`
	Findings     []EmotionFinding `json:"findings"`
}
type EmotionDesignRecord struct {
	Format         string          `json:"format"`
	SchemaVersion  int             `json:"schemaVersion"`
	OwnerProjectID string          `json:"ownerProjectId"`
	OwnerBranchID  string          `json:"ownerBranchId"`
	OwnerEntityID  string          `json:"ownerEntityId"`
	Source         *EmotionSource  `json:"source"`
	Intent         EmotionIntent   `json:"intent"`
	Beats          []EmotionBeat   `json:"beats"`
	Reveals        []EmotionReveal `json:"reveals"`
	Review         *EmotionReview  `json:"review,omitempty"`
}
type EmotionDesignSaveInput struct {
	EntityID string          `json:"entityId"`
	RecordID string          `json:"recordId"`
	Source   *EmotionSource  `json:"source"`
	Intent   EmotionIntent   `json:"intent"`
	Beats    []EmotionBeat   `json:"beats"`
	Reveals  []EmotionReveal `json:"reveals"`
	Rebind   bool            `json:"rebind"`
}
type EmotionDesignReviewInput struct {
	EntityID string         `json:"entityId"`
	RecordID string         `json:"recordId"`
	Source   *EmotionSource `json:"source"`
	BeatIDs  []string       `json:"beatIds"`
}

// Reuse duplicate-key and escaped-Unicode validation without imposing the text
// revision contract's prohibition on this contract's explicit null source.
func decodeEmotionJSON(raw []byte, out any, required []string) error {
	if len(raw) > EmotionDesignMaxBytes {
		return E("emotion_design_invalid", "情绪设计记录超过256 KiB，请减少节拍或引用范围")
	}
	var wrapped struct {
		Value any `json:"value"`
	}
	wire := append(append([]byte(`{"value":`), raw...), '}')
	if e := DecodeTextRevisionObjectStrict(wire, &wrapped, []string{"value"}, nil); e != nil {
		return E("emotion_design_invalid", "情绪设计JSON格式、重复字段或Unicode无效")
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil || fields == nil {
		return E("emotion_design_invalid", "情绪设计需要明确的对象")
	}
	for _, key := range required {
		if _, ok := fields[key]; !ok {
			return E("emotion_design_invalid", "情绪设计缺少必填字段："+key)
		}
	}
	var value any
	if e := json.Unmarshal(raw, &value); e != nil || !emotionJSONNulls(value, "") {
		return E("emotion_design_invalid", "除未绑定原稿的source外，情绪设计字段不能为null")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil || d.Decode(new(any)) != io.EOF {
		return E("emotion_design_invalid", "情绪设计字段类型或结构不正确")
	}
	return nil
}
func emotionJSONNulls(v any, key string) bool {
	if v == nil {
		return key == "source"
	}
	switch a := v.(type) {
	case map[string]any:
		for k, b := range a {
			if !emotionJSONNulls(b, k) {
				return false
			}
		}
	case []any:
		for _, b := range a {
			if !emotionJSONNulls(b, "") {
				return false
			}
		}
	}
	return true
}
func DecodeEmotionDesignSave(raw []byte) (EmotionDesignSaveInput, error) {
	var v EmotionDesignSaveInput
	e := decodeEmotionJSON(raw, &v, []string{"entityId", "recordId", "source", "intent", "beats", "reveals"})
	if e == nil {
		e = v.Validate()
	}
	return v, e
}
func DecodeEmotionDesignReview(raw []byte) (EmotionDesignReviewInput, error) {
	var v EmotionDesignReviewInput
	e := decodeEmotionJSON(raw, &v, []string{"entityId", "recordId", "source", "beatIds"})
	if e == nil && (!ValidID(v.EntityID) || !ValidID(v.RecordID) || v.EntityID == v.RecordID || v.Source == nil || v.Source.Validate() != nil || len(v.BeatIDs) == 0 || len(v.BeatIDs) > EmotionDesignMaxBeats) {
		e = E("emotion_review_invalid", "局部审校需要当前原稿与1–64个关键节拍")
	}
	seen := map[string]bool{}
	for _, id := range v.BeatIDs {
		if !ValidID(id) || seen[id] {
			e = E("emotion_review_invalid", "审校节拍身份无效或重复")
		}
		seen[id] = true
	}
	return v, e
}
func DecodeEmotionDesignRecord(content string) (EmotionDesignRecord, error) {
	var v EmotionDesignRecord
	e := decodeEmotionJSON([]byte(content), &v, []string{"format", "schemaVersion", "ownerProjectId", "ownerBranchId", "ownerEntityId", "source", "intent", "beats", "reveals"})
	if e == nil {
		e = v.Validate()
	}
	return v, e
}
func emotionText(s string, max int) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= max
}
func emotionRevision(n int64) bool { return n > 0 && n <= 9007199254740991 }
func (v EmotionSource) Validate() error {
	if (v.Kind != "entity" && v.Kind != "script") || !ValidID(v.ID) || !emotionRevision(v.Revision) || !emotionHashPattern.MatchString(v.SHA256) {
		return E("emotion_source_changed", "情绪设计的原稿身份、版本或摘要无效")
	}
	return nil
}
func (v EmotionAnchor) Validate() error {
	if (v.SourceKind != "entity" && v.SourceKind != "script") || !ValidID(v.SourceID) || !emotionRevision(v.SourceRevision) || v.Start < 0 || v.End <= v.Start || v.End > 10000000 || !emotionText(v.Quote, 4000) || utf8.RuneCountInString(v.Quote) != v.End-v.Start || !emotionHashPattern.MatchString(v.SHA256) || ScriptHash(v.Quote) != v.SHA256 {
		return E("emotion_anchor_invalid", "关键节拍引用需要有效的Unicode字符区间、原文与摘要")
	}
	if v.SourceKind == "script" {
		if !ValidID(v.BlockID) || !emotionRevision(v.BlockRevision) || !emotionHashPattern.MatchString(v.BlockSHA256) {
			return E("emotion_anchor_invalid", "结构化稿必须引用真实原文块及修订")
		}
	} else if v.BlockID != "" || v.BlockRevision != 0 || v.BlockSHA256 != "" {
		return E("emotion_anchor_invalid", "普通原稿不能伪造结构化块")
	}
	return nil
}
func (v EmotionIntent) Validate() error {
	if !emotionText(v.Audience, 1000) || !emotionText(v.Context, 1000) || !emotionText(v.Aftertaste, 500) || v.Primary == nil || v.Secondary == nil || v.Constraints == nil || len(v.Primary) > 2 || len(v.Secondary) > 3 || len(v.Constraints) > 20 {
		return E("emotion_design_invalid", "创作意图文字或感受数量超出范围")
	}
	switch v.Medium {
	case "text", "image", "image_sequence", "audio", "video", "mixed":
	default:
		return E("emotion_design_invalid", "请选择真实的目标媒介")
	}
	for _, group := range [][]string{v.Primary, v.Secondary, v.Constraints} {
		seen := map[string]bool{}
		for _, s := range group {
			if strings.TrimSpace(s) == "" || !emotionText(s, 500) || seen[s] {
				return E("emotion_design_invalid", "感受和限制需要不重复的有效文字")
			}
			seen[s] = true
		}
	}
	return nil
}
func (v EmotionDesignSaveInput) Validate() error {
	if !ValidID(v.EntityID) || !ValidID(v.RecordID) || v.EntityID == v.RecordID || v.Beats == nil || v.Reveals == nil || len(v.Beats) > EmotionDesignMaxBeats || len(v.Reveals) > EmotionDesignMaxReveals {
		return E("emotion_design_invalid", "情绪设计身份或关键节拍数量无效")
	}
	if e := v.Intent.Validate(); e != nil {
		return e
	}
	if v.Source == nil {
		if len(v.Beats) > 0 || len(v.Reveals) > 0 {
			return E("emotion_anchor_invalid", "未绑定原稿时只能保存创作意图")
		}
	} else if e := v.Source.Validate(); e != nil {
		return e
	}
	ids := map[string]bool{}
	beats := map[string]bool{}
	for _, b := range v.Beats {
		if !ValidID(b.ID) || ids[b.ID] || strings.TrimSpace(b.Title) == "" || !emotionText(b.Title, 120) || !emotionText(b.Event, 1000) || !emotionText(b.Choice, 500) || !emotionText(b.Cost, 500) || !emotionText(b.Feeling, 200) {
			return E("emotion_design_invalid", "关键节拍身份、标题或文字无效")
		}
		if e := b.Anchor.Validate(); e != nil {
			return e
		}
		ids[b.ID] = true
		beats[b.ID] = true
	}
	for _, r := range v.Reveals {
		if !ValidID(r.ID) || ids[r.ID] || strings.TrimSpace(r.Fact) == "" || !emotionText(r.Fact, 1000) || !emotionText(r.AudienceBefore, 1000) || !emotionText(r.AudienceAfter, 1000) || r.SetupBeatIDs == nil || r.PayoffBeatIDs == nil || len(r.SetupBeatIDs) > 16 || len(r.PayoffBeatIDs) > 16 || !beats[r.RevealBeatID] {
			return E("emotion_design_invalid", "信息揭示必须引用已保存的真实关键节拍")
		}
		ids[r.ID] = true
		for _, group := range [][]string{r.SetupBeatIDs, r.PayoffBeatIDs} {
			seen := map[string]bool{}
			for _, id := range group {
				if !beats[id] || seen[id] {
					return E("emotion_design_invalid", "铺垫或回收节拍不存在或重复")
				}
				seen[id] = true
			}
		}
	}
	return nil
}
func (v EmotionDesignRecord) Validate() error {
	if v.Format != EmotionDesignFormat || v.SchemaVersion != 1 || !ValidID(v.OwnerProjectID) || !ValidID(v.OwnerBranchID) || !ValidID(v.OwnerEntityID) {
		return E("emotion_design_invalid", "情绪设计附件归属或格式无效")
	}
	in := EmotionDesignSaveInput{EntityID: v.OwnerEntityID, RecordID: ID(), Source: v.Source, Intent: v.Intent, Beats: v.Beats, Reveals: v.Reveals}
	if e := in.Validate(); e != nil {
		return e
	}
	if v.Review != nil {
		r := v.Review
		if r.Method != "deterministic" || !emotionRevision(r.NoteRevision) || r.Source == nil || r.Source.Validate() != nil || !emotionHashPattern.MatchString(r.DesignDigest) || len(r.BeatIDs) == 0 || len(r.BeatIDs) > EmotionDesignMaxBeats || r.Findings == nil || len(r.Findings) > 512 {
			return E("emotion_review_invalid", "已保存的局部审校记录无效")
		}
		beats := map[string]EmotionAnchor{}
		reveals := map[string]bool{}
		for _, b := range v.Beats {
			beats[b.ID] = b.Anchor
		}
		for _, reveal := range v.Reveals {
			reveals[reveal.ID] = true
		}
		selected := map[string]bool{}
		for _, id := range r.BeatIDs {
			if _, ok := beats[id]; !ok || selected[id] {
				return E("emotion_review_invalid", "审校范围必须引用不重复的已存节拍")
			}
			selected[id] = true
		}
		if r.DesignDigest != EmotionDesignDigest(v) {
			return E("emotion_review_invalid", "审校与已保存设计的摘要不一致")
		}
		findingIDs := map[string]bool{}
		for _, f := range r.Findings {
			_, hasBeat := beats[f.BeatID]
			if !ValidID(f.ID) || findingIDs[f.ID] || (f.BeatID != "" && !hasBeat) || (f.RevealID != "" && !reveals[f.RevealID]) || f.Code == "" || !emotionText(f.Code, 100) || strings.TrimSpace(f.Message) == "" || !emotionText(f.Message, 1000) || (f.Severity != "warning" && f.Severity != "suggestion") || f.Status != "open" {
				return E("emotion_review_invalid", "已保存的局部审校问题无效")
			}
			findingIDs[f.ID] = true
			if f.Anchor != nil {
				if e := f.Anchor.Validate(); e != nil {
					return e
				}
			}
		}
	}
	return nil
}

// The digest identifies the authored design, separately from a later review.
func EmotionDesignDigest(v EmotionDesignRecord) string {
	v.Review = nil
	raw, _ := json.Marshal(v)
	return ScriptHash(string(raw))
}
func EmotionNoteReserved(row Row) bool {
	if row == nil {
		return false
	}
	properties := DecodeRow(row["properties"])
	switch tags := properties["tags"].(type) {
	case []any:
		for _, tag := range tags {
			if tag == EmotionDesignFormat {
				return true
			}
		}
	case []string:
		for _, tag := range tags {
			if tag == EmotionDesignFormat {
				return true
			}
		}
	}
	var head struct {
		Format string `json:"format"`
	}
	return json.Unmarshal([]byte(String(row, "content")), &head) == nil && head.Format == EmotionDesignFormat
}

// Only the existing script envelope is decoded. Other JSON-looking prose stays
// byte-for-byte prose, matching the editor's readScriptContent behavior.
func EmotionEntityText(content string) string {
	var v struct {
		Format string  `json:"format"`
		Text   *string `json:"text"`
	}
	if json.Unmarshal([]byte(content), &v) == nil && v.Format == "orafo-script-v1" && v.Text != nil {
		return *v.Text
	}
	return content
}
