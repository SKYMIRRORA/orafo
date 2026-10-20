package domain

import (
	"encoding/json"
	"strings"
	"time"
)

type SeriesBoardCandidateV1 struct {
	Video               *SeriesVideoCandidateFactsV1 `json:"video,omitempty"`
	RunID               string                       `json:"runId"`
	TakeID              string                       `json:"takeId"`
	AssetID             string                       `json:"assetId"`
	SHA256              string                       `json:"sha256"`
	Bytes               int64                        `json:"bytes"`
	Width               int                          `json:"width"`
	Height              int                          `json:"height"`
	PreviewDigest       string                       `json:"previewDigest"`
	SourceProjectSHA256 string                       `json:"sourceProjectSHA256"`
}

type SeriesVideoCandidateFactsV1 struct {
	PlanDigest       string `json:"planDigest"`
	ReportDigest     string `json:"reportDigest"`
	DurationMS       int64  `json:"durationMS"`
	FrameCount       int64  `json:"frameCount"`
	AudioSampleCount int64  `json:"audioSampleCount"`
	HasAudio         bool   `json:"hasAudio"`
}

func (v SeriesBoardCandidateV1) Validate() error {
	maxBytes := int64(48 * 1024 * 1024)
	if v.Video != nil {
		maxBytes = 1 << 30
		x := v.Video
		if !ValidSHA256(x.PlanDigest) || !ValidSHA256(x.ReportDigest) || x.DurationMS <= 0 || x.DurationMS > SeriesAdaptationMaxMillisecondsV1 || x.DurationMS%40 != 0 || x.FrameCount != x.DurationMS/40 || x.AudioSampleCount != x.DurationMS*48 {
			return E("series_candidate_invalid", "原视频候选的完整输出事实无法核验")
		}
	}
	if !ValidProjectRecipeID(v.RunID) || !ValidProjectRecipeID(v.TakeID) || !ValidProjectRecipeID(v.AssetID) || !ValidSHA256(v.SHA256) || !ValidSHA256(v.PreviewDigest) || !ValidSHA256(v.SourceProjectSHA256) || v.Bytes <= 0 || v.Bytes > maxBytes || v.Width < 16 || v.Height < 16 || v.Width > 4320 || v.Height > 4320 || int64(v.Width)*int64(v.Height) > 16777216 {
		return E("series_candidate_invalid", "原图像候选资料无法完整核验")
	}
	return nil
}
func (v *SeriesBoardCandidateV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesBoardCandidateV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"runId", "takeId", "assetId", "sha256", "bytes", "width", "height", "previewDigest", "sourceProjectSHA256"}, []string{"video"}); e != nil {
		return e
	}
	*v = SeriesBoardCandidateV1(p)
	return v.Validate()
}
func (v *SeriesVideoCandidateFactsV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesVideoCandidateFactsV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"planDigest", "reportDigest", "durationMS", "frameCount", "audioSampleCount", "hasAudio"}, nil); e != nil {
		return e
	}
	*v = SeriesVideoCandidateFactsV1(p)
	return nil
}
func SeriesBoardCandidateDigestV1(v SeriesBoardCandidateV1) (string, error) {
	if e := v.Validate(); e != nil {
		return "", e
	}
	raw, e := json.Marshal(v)
	if e != nil {
		return "", e
	}
	return ScriptHash(string(raw)), nil
}

type SeriesCandidateDecisionV1 struct {
	TimingConfirmed   bool   `json:"timingConfirmed,omitempty"`
	AudioConfirmed    bool   `json:"audioConfirmed,omitempty"`
	CandidateDigest   string `json:"candidateDigest"`
	Decision          string `json:"decision"`
	ContentConfirmed  bool   `json:"contentConfirmed"`
	LayoutConfirmed   bool   `json:"layoutConfirmed"`
	SafeAreaConfirmed bool   `json:"safeAreaConfirmed"`
	Notes             string `json:"notes"`
}

func (v SeriesCandidateDecisionV1) Validate() error {
	if !ValidSHA256(v.CandidateDigest) || len([]rune(v.Notes)) > 4000 || v.Decision != "pass" && v.Decision != "reject" {
		return E("series_review_invalid", "请明确核对本版候选和审核意见")
	}
	if v.Decision == "pass" && (!v.ContentConfirmed || !v.LayoutConfirmed || !v.SafeAreaConfirmed) {
		return E("series_review_invalid", "内容、版式与安全区需逐项明确核对")
	}
	if v.Decision == "reject" && strings.TrimSpace(v.Notes) == "" {
		return E("series_review_invalid", "请保留本版需要改进的原因")
	}
	return nil
}
func (v SeriesCandidateDecisionV1) ValidateForCandidate(c SeriesBoardCandidateV1) error {
	if e := v.Validate(); e != nil {
		return e
	}
	if c.Video != nil && v.Decision == "pass" && (!v.TimingConfirmed || !v.AudioConfirmed) {
		return E("series_review_invalid", "本版画面时序与声音处理需分别明确核对")
	}
	if c.Video == nil && (v.TimingConfirmed || v.AudioConfirmed) {
		return E("series_review_invalid", "静态图像不应出现视频核对结果")
	}
	return nil
}
func (v *SeriesCandidateDecisionV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesCandidateDecisionV1
	var p plain
	if e := seriesJSON(raw, &p, []string{"candidateDigest", "decision", "contentConfirmed", "layoutConfirmed", "safeAreaConfirmed", "notes"}, []string{"timingConfirmed", "audioConfirmed"}); e != nil {
		return e
	}
	*v = SeriesCandidateDecisionV1(p)
	return v.Validate()
}

type SeriesCandidateReviewV1 struct {
	OperationID string                    `json:"operationId"`
	ActorID     string                    `json:"actorId"`
	Decision    SeriesCandidateDecisionV1 `json:"decision"`
	RecordedAt  time.Time                 `json:"recordedAt"`
}

// Adoption retains the reviewed generation even when a later draft/candidate
// is being prepared. It is never inferred from a currently selected Take.
type SeriesCandidateAdoptionV1 struct {
	Candidate   SeriesBoardCandidateV1  `json:"candidate"`
	Review      SeriesCandidateReviewV1 `json:"review"`
	CommandID   string                  `json:"commandId"`
	OperationID string                  `json:"operationId"`
	PlanDigest  string                  `json:"planDigest"`
}

func (v SeriesCandidateAdoptionV1) Validate() error {
	h, e := SeriesBoardCandidateDigestV1(v.Candidate)
	if e != nil || v.Review.Decision.ValidateForCandidate(v.Candidate) != nil || v.Review.Decision.Decision != "pass" || v.Review.Decision.CandidateDigest != h || !ValidProjectRecipeID(v.Review.ActorID) || !ValidProjectRecipeID(v.Review.OperationID) || v.Review.RecordedAt.IsZero() || !ValidProjectRecipeID(v.OperationID) || v.CommandID != SeriesAdaptationDerivedIDV1(v.OperationID, "command", "candidate-adopt") || !ValidSHA256(v.PlanDigest) {
		return E("series_candidate_invalid", "本版原采用记录无法完整核验")
	}
	return nil
}
