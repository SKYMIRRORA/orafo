package domain

import (
	"math/big"
)

const ReferenceVideoSoundCommand = "reference-video.sound.apply"

type ReferenceVideoSoundStartV1 struct {
	Language    string `json:"language"`
	Granularity string `json:"granularity"`
}
type ReferenceVideoSoundCorrectV1 struct {
	TranscriptID     string                   `json:"transcriptId"`
	ExpectedRevision int64                    `json:"expectedRevision"`
	Patches          []TranscriptSegmentPatch `json:"patches,omitempty"`
	Resegment        *TranscriptResegmentV1   `json:"resegment,omitempty"`
}
type ReferenceVideoSoundRequestV1 struct {
	SchemaVersion          int                           `json:"schemaVersion"`
	CommandID              string                        `json:"commandId"`
	BranchID               string                        `json:"branchId"`
	ExpectedReviewRevision int64                         `json:"expectedReviewRevision"`
	ExpectedReviewDigest   string                        `json:"expectedReviewDigest"`
	Kind                   string                        `json:"kind"`
	Start                  *ReferenceVideoSoundStartV1   `json:"start,omitempty"`
	Correct                *ReferenceVideoSoundCorrectV1 `json:"correct,omitempty"`
	Reason                 string                        `json:"reason"`
}

func (v ReferenceVideoSoundRequestV1) Validate() error {
	if v.SchemaVersion != 1 || !ValidID(v.CommandID) || !ValidID(v.BranchID) || v.ExpectedReviewRevision < 1 || v.ExpectedReviewRevision >= 9007199254740991 || !ValidSHA256(v.ExpectedReviewDigest) || !referenceText(v.Reason, 1000, true) {
		return referenceInvalid("声音操作须固定原分析、版本与明确理由")
	}
	switch v.Kind {
	case "start":
		if v.Start == nil || v.Correct != nil {
			return referenceInvalid("开始转录须明确语言和时间粒度")
		}
		allowed := map[string]bool{"": true, "zh": true, "yue": true, "en": true, "ja": true, "ko": true, "th": true, "vi": true, "id": true, "ms": true, "fil": true, "ar": true, "tr": true, "fr": true, "de": true, "es": true, "it": true, "pt": true, "pl": true, "ru": true, "uk": true}
		if !allowed[v.Start.Language] || (v.Start.Granularity != "sentence" && v.Start.Granularity != "word") {
			return referenceInvalid("不支持所选语言或转录粒度")
		}
	case "correct":
		if v.Start != nil || v.Correct == nil || !ValidID(v.Correct.TranscriptID) || v.Correct.ExpectedRevision < 1 || v.Correct.ExpectedRevision >= 9007199254740991 || (v.Correct.Resegment == nil) == (v.Correct.Patches == nil) || len(v.Correct.Patches) > 1000 {
			return referenceInvalid("校正须固定唯一转录版本，并选择句段校正或手动拆合")
		}
		if v.Correct.Resegment == nil && len(v.Correct.Patches) == 0 {
			return referenceInvalid("校正内容不能为空")
		}
	default:
		return referenceInvalid("未支持的声音操作")
	}
	return nil
}
func (v *ReferenceVideoSoundRequestV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoSoundRequestV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"schemaVersion", "commandId", "branchId", "expectedReviewRevision", "expectedReviewDigest", "kind", "reason"}); e != nil {
		return e
	}
	*v = ReferenceVideoSoundRequestV1(p)
	return v.Validate()
}
func (v *ReferenceVideoSoundStartV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoSoundStartV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"language", "granularity"}); e != nil {
		return e
	}
	*v = ReferenceVideoSoundStartV1(p)
	return nil
}
func (v *ReferenceVideoSoundCorrectV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoSoundCorrectV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"transcriptId", "expectedRevision"}); e != nil {
		return e
	}
	*v = ReferenceVideoSoundCorrectV1(p)
	return nil
}

type ReferenceVideoSoundRangeV1 struct {
	StartTick int64 `json:"startTick"`
	EndTick   int64 `json:"endTick"`
	Timebase  int64 `json:"timebase"`
}

// ASR's existing original-asset seek uses integer milliseconds. This adapter
// deliberately rejects nonzero video origins and multiple audio tracks until
// their exact audio/container origin mapping is implemented.
func ReferenceVideoSoundRange(r ReferenceVideoRangeV1, originPTS int64, audioStreams int) (ReferenceVideoSoundRangeV1, error) {
	var out ReferenceVideoSoundRangeV1
	if e := r.Validate(); e != nil {
		return out, e
	}
	if originPTS != 0 || audioStreams != 1 || r.StartPTS < 0 {
		return out, E("reference_video_sound_unsupported", "此原件的音轨或时间起点暂不支持准确转录；可继续人工声音观察")
	}
	convert := func(pts int64, ceil bool) (int64, bool) {
		n := new(big.Int).Mul(big.NewInt(pts), big.NewInt(r.TimeBase.Numerator))
		n.Mul(n, big.NewInt(1000))
		q, rem := new(big.Int), new(big.Int)
		q.QuoRem(n, big.NewInt(r.TimeBase.Denominator), rem)
		if ceil && rem.Sign() > 0 {
			q.Add(q, big.NewInt(1))
		}
		return q.Int64(), q.IsInt64()
	}
	a, ok := convert(r.StartPTS, true)
	b, ok2 := convert(r.EndPTS, false)
	if !ok || !ok2 || a < 0 || b <= a || b-a > 120000 {
		return out, E("reference_video_sound_unsupported", "向内映射后的原片转录区间无效或超过120秒")
	}
	return ReferenceVideoSoundRangeV1{a, b, 1000}, nil
}

type ReferenceVideoSoundPlanV1 struct {
	SchemaVersion      int                          `json:"schemaVersion"`
	Kind               string                       `json:"kind"`
	AnalysisID         string                       `json:"analysisId"`
	Request            ReferenceVideoSoundRequestV1 `json:"request"`
	Source             ReferenceVideoSourceV1       `json:"source"`
	SourceRange        ReferenceVideoSoundRangeV1   `json:"sourceRange"`
	ProviderRequests   int                          `json:"providerRequests"`
	Changes            []Change                     `json:"changes"`
	CommandScope       Scope                        `json:"commandScope"`
	ExpectedRevisions  map[string]int64             `json:"expectedRevisions"`
	VolatileFields     []string                     `json:"volatileFields"`
	RequiredEditLeases []LeaseResource              `json:"requiredEditLeases"`
	Digest             string                       `json:"digest"`
}
type ReferenceVideoSoundSubmitV1 struct {
	Request    ReferenceVideoSoundRequestV1 `json:"request"`
	PlanDigest string                       `json:"planDigest"`
	Confirmed  bool                         `json:"confirmed"`
	EditLeases []EditLeaseProof             `json:"editLeases,omitempty"`
}

func (v ReferenceVideoSoundSubmitV1) Validate() error {
	if e := v.Request.Validate(); e != nil {
		return e
	}
	if !v.Confirmed || !ValidSHA256(v.PlanDigest) {
		return referenceInvalid("声音操作前须明确确认实际完整预览")
	}
	return nil
}
func (v *ReferenceVideoSoundSubmitV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoSoundSubmitV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"request", "planDigest", "confirmed"}); e != nil {
		return e
	}
	*v = ReferenceVideoSoundSubmitV1(p)
	return v.Validate()
}
