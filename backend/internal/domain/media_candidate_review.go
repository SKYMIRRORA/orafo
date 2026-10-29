package domain

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

const MediaCandidateReviewSaveCommand = "media.candidate.review.save"
const MediaCandidateReviewMaxBytes int64 = 128 << 20

type MediaReviewRate struct {
	Numerator   int64 `json:"numerator"`
	Denominator int64 `json:"denominator"`
}
type MediaCandidateSourcePin struct {
	ProjectID        string          `json:"projectId"`
	BranchID         string          `json:"branchId"`
	EntityID         string          `json:"entityId"`
	EntityRevision   int64           `json:"entityRevision"`
	UsageID          string          `json:"usageId"`
	UsageRevision    int64           `json:"usageRevision"`
	TimelineID       string          `json:"timelineId"`
	TrackID          string          `json:"trackId"`
	TrackKind        string          `json:"trackKind"`
	OldTakeID        string          `json:"oldTakeId"`
	StartTick        int64           `json:"startTick"`
	SourceInTick     int64           `json:"sourceInTick"`
	DurationTick     int64           `json:"durationTick"`
	PlaybackRate     MediaReviewRate `json:"playbackRate"`
	TakeID           string          `json:"takeId"`
	TakeRevision     int64           `json:"takeRevision"`
	AssetID          string          `json:"assetId"`
	SHA256           string          `json:"sha256"`
	Size             int64           `json:"size"`
	MimeType         string          `json:"mimeType"`
	DurationMS       int64           `json:"durationMs"`
	ProvenanceSHA256 string          `json:"provenanceSha256"`
}
type MediaReviewWindow struct {
	Kind      string `json:"kind"`
	StartTick int64  `json:"startTick"`
	EndTick   int64  `json:"endTick"`
	Timebase  int    `json:"timebase"`
}
type MediaReviewCoverage struct {
	StartTick int64 `json:"startTick"`
	EndTick   int64 `json:"endTick"`
}
type MediaReviewPlayback struct {
	Loaded   bool                  `json:"loaded"`
	Ended    bool                  `json:"ended"`
	Coverage []MediaReviewCoverage `json:"coverage"`
}
type MediaReviewObservation struct {
	State string `json:"state"`
	Text  string `json:"text"`
}
type MediaCandidateReview struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Source        MediaCandidateSourcePin `json:"source"`
	Window        MediaReviewWindow       `json:"window"`
	Playback      MediaReviewPlayback     `json:"playback"`
	Picture       MediaReviewObservation  `json:"picture"`
	Sound         MediaReviewObservation  `json:"sound"`
	Decision      string                  `json:"decision"`
	Issues        []string                `json:"issues"`
	Confirmed     bool                    `json:"confirmed"`
	Reason        string                  `json:"reason"`
	Recheck       *MediaCandidateRecheck  `json:"recheck,omitempty"`
}
type MediaCandidateReviewSaveInput struct {
	ID       string               `json:"id"`
	Document MediaCandidateReview `json:"document"`
}
type MediaCandidateReviewUsePin struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Digest   string `json:"digest"`
}

func mediaReviewInvalid(message string) error { return E("media_review_invalid", message) }
func MediaCandidateReviewDigest(v any) string { return ProductVisualHash(v) }
func (p MediaCandidateSourcePin) Validate() error {
	for _, id := range []string{p.ProjectID, p.BranchID, p.EntityID, p.UsageID, p.TimelineID, p.TrackID, p.OldTakeID, p.TakeID, p.AssetID} {
		if !ValidProjectRecipeID(id) {
			return mediaReviewInvalid("媒体与使用位置身份无效")
		}
	}
	if p.EntityRevision < 1 || p.UsageRevision < 1 || p.TakeRevision < 1 || p.Size < 1 || p.Size > MediaCandidateReviewMaxBytes || !filmReviewHash.MatchString(p.SHA256) || !filmReviewHash.MatchString(p.ProvenanceSHA256) || p.StartTick < 0 || p.SourceInTick < 0 || p.DurationTick < 1 || p.DurationTick > 9007199254740991 || p.PlaybackRate.Numerator < 1 || p.PlaybackRate.Denominator < 1 || p.PlaybackRate.Numerator > 1000000 || p.PlaybackRate.Denominator > 1000000 {
		return mediaReviewInvalid("媒体指纹、版本或使用时间无效")
	}
	if p.TrackKind != "video" && p.TrackKind != "audio" {
		return mediaReviewInvalid("只支持原画面或声音轨道")
	}
	if !strings.HasPrefix(p.MimeType, "image/") && !strings.HasPrefix(p.MimeType, "video/") && !strings.HasPrefix(p.MimeType, "audio/") {
		return mediaReviewInvalid("此素材不是可预览媒体")
	}
	if !strings.HasPrefix(p.MimeType, "image/") && p.DurationMS < 1 {
		return mediaReviewInvalid("动态媒体缺少真实时长")
	}
	return nil
}
func MediaReviewCoverageContains(coverage []MediaReviewCoverage, start, end int64) bool {
	if start < 0 || end <= start {
		return false
	}
	cursor := start
	for _, c := range coverage {
		if c.EndTick <= cursor {
			continue
		}
		if c.StartTick > cursor {
			return false
		}
		cursor = c.EndTick
		if cursor >= end {
			return true
		}
	}
	return false
}
func (v MediaCandidateReview) Validate() error {
	if v.SchemaVersion != 1 {
		return mediaReviewInvalid("人审版本不支持")
	}
	if e := v.Source.Validate(); e != nil {
		return e
	}
	if v.Playback.Coverage == nil || v.Issues == nil || len(v.Playback.Coverage) > 64 || len(v.Issues) > 12 || !v.Confirmed || !mediaReviewText(v.Reason, 1000, true) {
		return mediaReviewInvalid("请明确确认核对范围与理由，数组不得缺省")
	}
	image := strings.HasPrefix(v.Source.MimeType, "image/")
	audio := strings.HasPrefix(v.Source.MimeType, "audio/")
	if v.Window.Timebase != 1000 || v.Window.StartTick < 0 || image && (v.Window.Kind != "still" || v.Window.StartTick != 0 || v.Window.EndTick != 0) || !image && (v.Window.Kind != "range" || v.Window.EndTick <= v.Window.StartTick || v.Window.EndTick > v.Source.DurationMS) {
		return mediaReviewInvalid("核对范围必须对应真实素材，图片不伪造播放范围")
	}
	last := int64(-1)
	for _, c := range v.Playback.Coverage {
		if image || !v.Playback.Loaded || c.StartTick < 0 || c.EndTick <= c.StartTick || c.EndTick > v.Source.DurationMS || c.StartTick <= last {
			return mediaReviewInvalid("播放事件覆盖必须有序且不重叠，不能以跳转填补未播放范围")
		}
		last = c.EndTick
	}
	for _, o := range []MediaReviewObservation{v.Picture, v.Sound} {
		if o.State != "observed" && o.State != "inferred" && o.State != "uncertain" && o.State != "not_reviewed" {
			return mediaReviewInvalid("请区分亲自观察、推断、不确定与未核对")
		}
		if !mediaReviewText(o.Text, 2000, o.State != "not_reviewed") || o.State == "not_reviewed" && o.Text != "" {
			return mediaReviewInvalid("未核对项不填写观察结论，其他状态须说明依据")
		}
		if o.State == "observed" && (!v.Playback.Loaded || !image && !MediaReviewCoverageContains(v.Playback.Coverage, v.Window.StartTick, v.Window.EndTick)) {
			return mediaReviewInvalid("亲自观察范围必须有对应载入或连续播放事件；未覆盖部分不能当作看听过")
		}
	}
	if image && v.Sound.State != "not_reviewed" || audio && v.Picture.State != "not_reviewed" {
		return mediaReviewInvalid("图片不能声称已听，纯声音不能声称已看画面")
	}
	if v.Decision != "usable" && v.Decision != "needs_changes" {
		return mediaReviewInvalid("请选择可用于本范围或需要修改")
	}
	for _, i := range v.Issues {
		if !mediaReviewText(i, 500, true) {
			return mediaReviewInvalid("问题说明无效")
		}
	}
	if v.Decision == "needs_changes" && len(v.Issues) == 0 {
		return mediaReviewInvalid("需要修改时请保留明确问题")
	}
	if v.Decision == "usable" {
		// Video picture tracks can also contribute the original audio stream to
		// the real render. This first adapter has no independently verified
		// silent-stream exception; absent/claimed metadata never waives either
		// human observation, and adoption must never silently mute the asset.
		if strings.HasPrefix(v.Source.MimeType, "video/") && (v.Picture.State != "observed" || v.Sound.State != "observed") {
			return mediaReviewInvalid("视频原声音可能一同进入成片，须在同一确认范围亲自核对画面与声音；不能凭无声或未知元数据跳过")
		}
		o := v.Picture
		if v.Source.TrackKind == "audio" {
			o = v.Sound
		}
		if o.State != "observed" {
			return mediaReviewInvalid("用于当前轨道前，需要亲自核对该轨道使用的画面或声音")
		}
	}
	return ValidateMediaCandidateRecheck(v, v.Recheck)
}
func mediaReviewText(s string, max int, required bool) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && (!required || strings.TrimSpace(s) != "")
}
func CanonicalMediaCandidateReviewPayload(raw json.RawMessage) (json.RawMessage, error) {
	var v MediaCandidateReviewSaveInput
	if e := StrictFilmJSON(raw, &v, []string{"id", "document"}); e != nil {
		return nil, e
	}
	if !ValidProjectRecipeID(v.ID) {
		return nil, mediaReviewInvalid("人审记录身份无效")
	}
	if e := v.Document.Validate(); e != nil {
		return nil, e
	}
	return json.Marshal(v)
}
