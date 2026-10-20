package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"math"
	"strings"
	"unicode/utf8"
)

// ReferenceVideoPurposeV1 records author intent, not a machine observation.
type ReferenceVideoPurposeV1 struct {
	Goal       string   `json:"goal"`
	Dimensions []string `json:"dimensions"`
}

func (v ReferenceVideoPurposeV1) Validate() error {
	if !referenceText(v.Goal, 500, true) || len(v.Dimensions) < 1 || len(v.Dimensions) > 4 {
		return referenceInvalid("分析目标与维度不完整")
	}
	seen := map[string]bool{}
	for _, d := range v.Dimensions {
		if seen[d] || (d != "narrative" && d != "composition-camera" && d != "people-action" && d != "sound-rhythm") {
			return referenceInvalid("分析维度无效或重复")
		}
		seen[d] = true
	}
	return nil
}
func (v *ReferenceVideoPurposeV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoPurposeV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"goal", "dimensions"}); e != nil {
		return e
	}
	*v = ReferenceVideoPurposeV1(p)
	return v.Validate()
}
func referenceText(s string, max int, required bool) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && (!required || strings.TrimSpace(s) != "")
}

type ReferenceVideoObservationFieldV1 struct {
	State string `json:"state"`
	Text  string `json:"text"`
}

func (v ReferenceVideoObservationFieldV1) Validate() error {
	if v.State != "observed" && v.State != "inferred" && v.State != "uncertain" {
		return referenceInvalid("请明确区分观察、推断与未确定")
	}
	if !referenceText(v.Text, 500, v.State != "uncertain") {
		return referenceInvalid("观察文字无效或超过500字")
	}
	return nil
}
func (v *ReferenceVideoObservationFieldV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoObservationFieldV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"state", "text"}); e != nil {
		return e
	}
	*v = ReferenceVideoObservationFieldV1(p)
	return v.Validate()
}

type ReferenceVideoObservationV1 struct {
	Picture      ReferenceVideoObservationFieldV1 `json:"picture"`
	PeopleAction ReferenceVideoObservationFieldV1 `json:"peopleAction"`
	Composition  ReferenceVideoObservationFieldV1 `json:"composition"`
	SoundRhythm  ReferenceVideoObservationFieldV1 `json:"soundRhythm"`
	Confirmed    bool                             `json:"confirmed"`
	Reason       string                           `json:"reason"`
}

func (v ReferenceVideoObservationV1) Validate() error {
	if !v.Confirmed || !referenceText(v.Reason, 1000, true) {
		return referenceInvalid("保存观察需要明确人工确认与理由")
	}
	for _, f := range []ReferenceVideoObservationFieldV1{v.Picture, v.PeopleAction, v.Composition, v.SoundRhythm} {
		if e := f.Validate(); e != nil {
			return e
		}
	}
	return nil
}
func (v *ReferenceVideoObservationV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoObservationV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"picture", "peopleAction", "composition", "soundRhythm", "confirmed", "reason"}); e != nil {
		return e
	}
	*v = ReferenceVideoObservationV1(p)
	return v.Validate()
}

type ReferenceVideoShotDraftV1 struct {
	Title           string  `json:"title"`
	Content         string  `json:"content"`
	DurationSeconds float64 `json:"durationSeconds"`
}

func (v ReferenceVideoShotDraftV1) Validate() error {
	if !referenceText(v.Title, 200, true) || !referenceText(v.Content, 10000, true) || math.IsNaN(v.DurationSeconds) || math.IsInf(v.DurationSeconds, 0) || v.DurationSeconds <= 0 || v.DurationSeconds > 600 {
		return referenceInvalid("新镜头需明确标题、自己的描述和有效时长")
	}
	return nil
}
func (v *ReferenceVideoShotDraftV1) UnmarshalJSON(b []byte) error {
	type plain ReferenceVideoShotDraftV1
	var p plain
	if e := StrictFilmJSON(b, &p, []string{"title", "content", "durationSeconds"}); e != nil {
		return e
	}
	*v = ReferenceVideoShotDraftV1(p)
	return v.Validate()
}

// These pins name authorized PNG evidence; no filesystem path is public.
type ReferenceVideoFramePinV1 struct {
	OperationID          string `json:"operationId"`
	SegmentIndex         int    `json:"segmentIndex"`
	RequestedBoundaryPTS int64  `json:"requestedBoundaryPTS"`
	FrameIndex           int    `json:"frameIndex"`
	ActualFramePTS       int64  `json:"actualFramePTS"`
	RGBSHA256            string `json:"rgbSha256"`
	PNGSHA256            string `json:"pngSha256"`
	PNGBytes             int64  `json:"pngBytes"`
}
type ReferenceVideoReviewSegmentV1 struct {
	ID               string                       `json:"id"`
	SourceSegmentIDs []string                     `json:"sourceSegmentIds"`
	StartPTS         int64                        `json:"startPTS"`
	EndPTS           int64                        `json:"endPTS"`
	Origin           string                       `json:"origin"`
	Evidence         ReferenceVideoFramePinV1     `json:"evidence"`
	Observation      *ReferenceVideoObservationV1 `json:"observation"`
	Draft            *ReferenceVideoShotDraftV1   `json:"draft"`
}
type ReferenceVideoReviewDocumentV1 struct {
	SchemaVersion  int                             `json:"schemaVersion"`
	Kind           string                          `json:"kind"`
	AnalysisID     string                          `json:"analysisId"`
	AnalysisDigest string                          `json:"analysisDigest"`
	ResultHash     string                          `json:"resultHash"`
	Source         ReferenceVideoSourceV1          `json:"source"`
	Range          ReferenceVideoRangeV1           `json:"range"`
	Revision       int64                           `json:"revision"`
	Segments       []ReferenceVideoReviewSegmentV1 `json:"segments"`
	Digest         string                          `json:"digest"`
}

func ReferenceVideoReviewID(operation, slot string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo.reference-video.review.v1\x00"+operation+"\x00"+slot)).String()
}
func ReferenceVideoReviewDigest(v ReferenceVideoReviewDocumentV1) string {
	v.Digest = ""
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func (v ReferenceVideoReviewDocumentV1) Validate() error {
	if v.SchemaVersion != 1 || v.Kind != "reference-video-review" || !ValidID(v.AnalysisID) || !referenceHash(v.AnalysisDigest) || !referenceHash(v.ResultHash) || v.Revision < 1 || v.Revision > 9007199254740991 || len(v.Segments) < 1 || len(v.Segments) > 32 || v.Digest != ReferenceVideoReviewDigest(v) {
		return referenceInvalid("分析版本身份或完整摘要不一致")
	}
	if e := v.Source.Validate(); e != nil {
		return e
	}
	if e := v.Range.Validate(); e != nil {
		return e
	}
	ids := map[string]bool{}
	next := v.Range.StartPTS
	for _, s := range v.Segments {
		f := s.Evidence
		if !ValidID(s.ID) || ids[s.ID] || s.StartPTS != next || s.EndPTS <= s.StartPTS || s.EndPTS > v.Range.EndPTS || (s.Origin != "algorithm-candidate" && s.Origin != "human-boundary-input") || !ValidID(f.OperationID) || f.SegmentIndex < 0 || f.SegmentIndex > 31 || f.FrameIndex < 0 || f.RequestedBoundaryPTS != s.StartPTS || f.ActualFramePTS > s.StartPTS || !referenceHash(f.RGBSHA256) || !referenceHash(f.PNGSHA256) || f.PNGBytes < 1 || f.PNGBytes > 64<<20 {
			return referenceInvalid("分段或原帧来源不完整")
		}
		ids[s.ID] = true
		next = s.EndPTS
		parents := map[string]bool{}
		for _, id := range s.SourceSegmentIDs {
			if !ValidID(id) || parents[id] {
				return referenceInvalid("旧段来源身份无效")
			}
			parents[id] = true
		}
		if s.SourceSegmentIDs == nil {
			return referenceInvalid("来源段列表不可缺失")
		}
		if s.Observation != nil {
			if e := s.Observation.Validate(); e != nil {
				return e
			}
		}
		if s.Draft != nil {
			if e := s.Draft.Validate(); e != nil {
				return e
			}
		}
	}
	if next != v.Range.EndPTS {
		return referenceInvalid("分段未完整覆盖固定范围")
	}
	return nil
}

// New boundaries retain identity and reviewed text only for unchanged exact
// source intervals and frame bytes. A split/merge cannot inherit confirmation.
func AdvanceReferenceVideoBoundaries(prior ReferenceVideoReviewDocumentV1, operation string, segments []ReferenceVideoReviewSegmentV1) (ReferenceVideoReviewDocumentV1, error) {
	if e := prior.Validate(); e != nil {
		return ReferenceVideoReviewDocumentV1{}, e
	}
	if !ValidID(operation) {
		return ReferenceVideoReviewDocumentV1{}, referenceInvalid("新取帧操作身份无效")
	}
	out := prior
	out.Revision++
	out.Segments = make([]ReferenceVideoReviewSegmentV1, len(segments))
	for i, s := range segments {
		s.ID = ReferenceVideoReviewID(operation, fmt.Sprintf("segment:%d", i))
		s.SourceSegmentIDs = []string{}
		s.Observation = nil
		s.Draft = nil
		s.Origin = "human-boundary-input"
		for _, old := range prior.Segments {
			if old.StartPTS < s.EndPTS && old.EndPTS > s.StartPTS {
				s.SourceSegmentIDs = append(s.SourceSegmentIDs, old.ID)
			}
			if old.StartPTS == s.StartPTS && old.EndPTS == s.EndPTS && old.Evidence.ActualFramePTS == s.Evidence.ActualFramePTS && old.Evidence.RGBSHA256 == s.Evidence.RGBSHA256 && old.Evidence.PNGSHA256 == s.Evidence.PNGSHA256 {
				// Preserve the existing evidence operation too: no new frame reference is
				// needed for an unchanged segment, and its prior audit lineage remains.
				s = old
				break
			}
		}
		out.Segments[i] = s
	}
	out.Digest = ReferenceVideoReviewDigest(out)
	return out, out.Validate()
}
