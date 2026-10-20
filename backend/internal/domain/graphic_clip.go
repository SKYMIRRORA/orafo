package domain

import (
	"bytes"
	"encoding/json"
	"math/big"
	"strings"
	"unicode/utf8"
)

const GraphicMotionModelV1 = "linear-fade-ticks-v1"
const graphicMaxSafeTick int64 = 9007199254740991

// Entry and exit are protected durations. Extending the clip changes hold only.
type GraphicTimingV1 struct {
	Version         int   `json:"version"`
	Timebase        int   `json:"timebase"`
	DurationTick    int64 `json:"durationTick"`
	EntryTick       int64 `json:"entryTick"`
	ExitTick        int64 `json:"exitTick"`
	MinimumHoldTick int64 `json:"minimumHoldTick"`
}
type GraphicPhaseV1 struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}
type GraphicPhasesV1 struct {
	Entry    GraphicPhaseV1 `json:"entry"`
	Hold     GraphicPhaseV1 `json:"hold"`
	Exit     GraphicPhaseV1 `json:"exit"`
	HoldTick int64          `json:"holdTick"`
}

func graphicTick(n int64, min int64) bool { return n >= min && n <= graphicMaxSafeTick }
func graphicInvalid() error {
	return E("graphic_invalid", "动态包装对象、来源或时点无法完整核对")
}
func (v GraphicTimingV1) Phases() (GraphicPhasesV1, error) {
	if v.Version != 1 || v.Timebase != 1000 || !graphicTick(v.DurationTick, 1) || !graphicTick(v.EntryTick, 0) || !graphicTick(v.ExitTick, 0) || !graphicTick(v.MinimumHoldTick, 0) {
		return GraphicPhasesV1{}, graphicInvalid()
	}
	// All fields are <= 2^53-1, so the sum of three fits in int64.
	if v.DurationTick < v.EntryTick+v.ExitTick+v.MinimumHoldTick {
		return GraphicPhasesV1{}, E("graphic_duration_too_short", "总时长不足，请保留入场、退场和最低可读保持时间")
	}
	exit := v.DurationTick - v.ExitTick
	return GraphicPhasesV1{Entry: GraphicPhaseV1{0, v.EntryTick}, Hold: GraphicPhaseV1{v.EntryTick, exit}, Exit: GraphicPhaseV1{exit, v.DurationTick}, HoldTick: exit - v.EntryTick}, nil
}
func (v GraphicTimingV1) ResizeHold(duration int64) (GraphicTimingV1, error) {
	v.DurationTick = duration
	_, err := v.Phases()
	return v, err
}

// OpacityRatio returns the exact linear model used at the output frame's local
// tick. No wall clock or scaled keyframe positions enter preview or export.
func (v GraphicTimingV1) OpacityRatio(tick int64) (numerator, denominator int64, err error) {
	p, e := v.Phases()
	if e != nil {
		return 0, 0, e
	}
	if tick < 0 || tick >= v.DurationTick {
		return 0, 1, nil
	}
	if v.EntryTick > 0 && tick < v.EntryTick {
		return tick, v.EntryTick, nil
	}
	if v.ExitTick > 0 && tick >= p.Exit.Start {
		return v.DurationTick - tick, v.ExitTick, nil
	}
	return 1, 1, nil
}

type GraphicSourceAnchorV1 struct {
	Kind                  string `json:"kind"`
	TranscriptID          string `json:"transcriptId"`
	TranscriptRevision    int64  `json:"transcriptRevision"`
	SegmentID             string `json:"segmentId"`
	SegmentText           string `json:"segmentText"`
	SourceStartTick       int64  `json:"sourceStartTick"`
	SourceEndTick         int64  `json:"sourceEndTick"`
	TakeID                string `json:"takeId"`
	AssetID               string `json:"assetId"`
	AssetSHA256           string `json:"assetSHA256"`
	UsageID               string `json:"usageId"`
	UsageRevision         int64  `json:"usageRevision"`
	OffsetTick            int64  `json:"offsetTick"`
	LastResolvedStartTick int64  `json:"lastResolvedStartTick"`
}

func (v GraphicSourceAnchorV1) Validate() error {
	if v.Kind != "transcript-segment-usage" {
		return graphicInvalid()
	}
	for _, id := range []string{v.TranscriptID, v.SegmentID, v.TakeID, v.AssetID, v.UsageID} {
		if !ValidProjectRecipeID(id) {
			return graphicInvalid()
		}
	}
	if !graphicTick(v.TranscriptRevision, 1) || !graphicTick(v.UsageRevision, 1) || !graphicTick(v.SourceStartTick, 0) || !graphicTick(v.SourceEndTick, 1) || v.SourceEndTick <= v.SourceStartTick || !graphicTick(v.LastResolvedStartTick, 0) || v.OffsetTick < -graphicMaxSafeTick || v.OffsetTick > graphicMaxSafeTick || !ValidSHA256(v.AssetSHA256) || !utf8.ValidString(v.SegmentText) || strings.TrimSpace(v.SegmentText) == "" || len(v.SegmentText) > 4096 {
		return graphicInvalid()
	}
	return nil
}

type GraphicAbsoluteAnchorV1 struct {
	Kind           string                 `json:"kind"`
	StartTick      int64                  `json:"startTick"`
	PreviousSource *GraphicSourceAnchorV1 `json:"previousSource,omitempty"`
}

// The wire is a strict discriminated union. It cannot combine absolute and
// source fields, and startTick=0 remains an explicit field on the wire.
type GraphicAnchorV1 struct {
	Absolute *GraphicAbsoluteAnchorV1
	Source   *GraphicSourceAnchorV1
}

func (v GraphicAnchorV1) Validate() error {
	if (v.Absolute == nil) == (v.Source == nil) {
		return graphicInvalid()
	}
	if v.Source != nil {
		return v.Source.Validate()
	}
	if v.Absolute.Kind != "absolute" || !graphicTick(v.Absolute.StartTick, 0) {
		return graphicInvalid()
	}
	if v.Absolute.PreviousSource != nil {
		return v.Absolute.PreviousSource.Validate()
	}
	return nil
}
func (v GraphicAnchorV1) MarshalJSON() ([]byte, error) {
	if err := v.Validate(); err != nil {
		return nil, err
	}
	if v.Absolute != nil {
		return json.Marshal(v.Absolute)
	}
	return json.Marshal(v.Source)
}
func graphicExact(raw []byte, required []string, optional ...string) error {
	// Reuse the original duplicate-key and unknown-field reader below, while
	// requiring all fields so zero cannot be silently supplied for missing data.
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return graphicInvalid()
	}
	allowed := map[string]bool{}
	for _, key := range required {
		allowed[key] = true
		if b, ok := fields[key]; !ok || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
			return graphicInvalid()
		}
	}
	for _, key := range optional {
		allowed[key] = true
	}
	for key, b := range fields {
		if !allowed[key] || bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
			return graphicInvalid()
		}
	}
	return nil
}

var graphicSourceFields = []string{"kind", "transcriptId", "transcriptRevision", "segmentId", "segmentText", "sourceStartTick", "sourceEndTick", "takeId", "assetId", "assetSHA256", "usageId", "usageRevision", "offsetTick", "lastResolvedStartTick"}

func (v *GraphicAnchorV1) UnmarshalJSON(raw []byte) error {
	var kind struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal(raw, &kind) != nil {
		return graphicInvalid()
	}
	var next GraphicAnchorV1
	switch kind.Kind {
	case "absolute":
		if graphicExact(raw, []string{"kind", "startTick"}, "previousSource") != nil {
			return graphicInvalid()
		}
		var a GraphicAbsoluteAnchorV1
		if StrictFilmJSON(raw, &a, []string{"kind", "startTick"}) != nil {
			return graphicInvalid()
		}
		var fields map[string]json.RawMessage
		_ = json.Unmarshal(raw, &fields)
		if b, ok := fields["previousSource"]; ok && graphicExact(b, graphicSourceFields) != nil {
			return graphicInvalid()
		}
		next.Absolute = &a
	case "transcript-segment-usage":
		if graphicExact(raw, graphicSourceFields) != nil {
			return graphicInvalid()
		}
		var a GraphicSourceAnchorV1
		if StrictFilmJSON(raw, &a, graphicSourceFields) != nil {
			return graphicInvalid()
		}
		next.Source = &a
	default:
		return graphicInvalid()
	}
	if err := next.Validate(); err != nil {
		return err
	}
	*v = next
	return nil
}

type GraphicSourceViewV1 struct {
	Alignment          string `json:"-"` // Current transcript state, not part of the pinned anchor wire.
	TranscriptID       string `json:"transcriptId"`
	TranscriptRevision int64  `json:"transcriptRevision"`
	SegmentID          string `json:"segmentId"`
	SegmentText        string `json:"segmentText"`
	SourceStartTick    int64  `json:"sourceStartTick"`
	SourceEndTick      int64  `json:"sourceEndTick"`
	TakeID             string `json:"takeId"`
	AssetID            string `json:"assetId"`
	AssetSHA256        string `json:"assetSHA256"`
}
type GraphicUsageViewV1 struct {
	ID             string         `json:"id"`
	Revision       int64          `json:"revision"`
	TakeID         string         `json:"takeId"`
	Kind           string         `json:"kind"`
	StartTick      int64          `json:"startTick"`
	DurationTick   int64          `json:"durationTick"`
	SourceInTick   int64          `json:"sourceInTick"`
	Timebase       int64          `json:"timebase"`
	SourceTimebase int64          `json:"sourceTimebase"`
	PlaybackRate   RenderRational `json:"playbackRate"`
}
type GraphicAnchorResolutionV1 struct {
	State                 string `json:"state"`
	StartTick             int64  `json:"startTick"`
	Reason                string `json:"reason,omitempty"`
	SourceRevisionChanged bool   `json:"sourceRevisionChanged"`
	UsageRevisionChanged  bool   `json:"usageRevisionChanged"`
}

func GraphicSourceStartOnUsageV1(sourceStart int64, u GraphicUsageViewV1) (int64, error) {
	if !graphicTick(sourceStart, 0) || !graphicTick(u.StartTick, 0) || !graphicTick(u.DurationTick, 1) || !graphicTick(u.SourceInTick, 0) || !graphicTick(u.SourceTimebase, 1) || !graphicTick(u.PlaybackRate.Numerator, 1) || !graphicTick(u.PlaybackRate.Denominator, 1) || u.Kind != "media" || u.Timebase != 1000 {
		return 0, graphicInvalid()
	}
	// Work entirely in rational source milliseconds, exactly as caption mapping.
	sourceIn := new(big.Rat).SetFrac(new(big.Int).Mul(big.NewInt(u.SourceInTick), big.NewInt(1000)), big.NewInt(u.SourceTimebase))
	delta := new(big.Rat).Sub(new(big.Rat).SetInt64(sourceStart), sourceIn)
	rate := new(big.Rat).SetFrac(big.NewInt(u.PlaybackRate.Numerator), big.NewInt(u.PlaybackRate.Denominator))
	window := new(big.Rat).Mul(new(big.Rat).SetInt64(u.DurationTick), rate)
	if delta.Sign() < 0 || delta.Cmp(window) >= 0 {
		return 0, E("graphic_target_not_visible", "这句对白的起点不在此使用范围，请调整剪辑或另选对白")
	}
	timelineDelta := new(big.Rat).Quo(delta, rate)
	q, r := new(big.Int), new(big.Int)
	q.QuoRem(timelineDelta.Num(), timelineDelta.Denom(), r)
	if r.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	q.Add(q, big.NewInt(u.StartTick))
	if !q.IsInt64() || !graphicTick(q.Int64(), 0) {
		return 0, graphicInvalid()
	}
	return q.Int64(), nil
}
func ResolveGraphicAnchorV1(a GraphicAnchorV1, s *GraphicSourceViewV1, u *GraphicUsageViewV1) GraphicAnchorResolutionV1 {
	previous := int64(0)
	if a.Source != nil && graphicTick(a.Source.LastResolvedStartTick, 0) {
		previous = a.Source.LastResolvedStartTick
	}
	failure := func(state, reason string) GraphicAnchorResolutionV1 {
		return GraphicAnchorResolutionV1{State: state, StartTick: previous, Reason: reason}
	}
	if a.Validate() != nil {
		return failure("invalid", "包装位置锚无法核对")
	}
	if a.Absolute != nil {
		return GraphicAnchorResolutionV1{State: "resolved", StartTick: a.Absolute.StartTick}
	}
	v := a.Source
	if s == nil || u == nil || s.TranscriptID != v.TranscriptID || s.SegmentID != v.SegmentID || u.ID != v.UsageID {
		return failure("orphaned", "目标对白或这次使用位置已不存在，保留原位置等待重新绑定")
	}
	if s.TakeID != v.TakeID || s.AssetID != v.AssetID || s.AssetSHA256 != v.AssetSHA256 || u.TakeID != v.TakeID || s.SegmentText != v.SegmentText || s.SourceStartTick != v.SourceStartTick || s.SourceEndTick != v.SourceEndTick {
		return failure("needs-review", "这句对白的原文、来源或时点已变化，请核对后重新绑定")
	}
	if s.Alignment == "text_changed" {
		return failure("needs-review", "这句原文已修订，请先在转录中核对原时点，再重新绑定包装")
	}
	start, err := GraphicSourceStartOnUsageV1(s.SourceStartTick, *u)
	if err != nil {
		return failure("invalid", err.Error())
	}
	start += v.OffsetTick // Each is bounded to 2^53-1, so addition fits int64.
	if !graphicTick(start, 0) {
		return failure("invalid", "包装起点超出时间线范围")
	}
	return GraphicAnchorResolutionV1{State: "resolved", StartTick: start, SourceRevisionChanged: s.TranscriptRevision != v.TranscriptRevision, UsageRevisionChanged: u.Revision != v.UsageRevision}
}
func FreezeGraphicAnchorV1(a GraphicAnchorV1, r GraphicAnchorResolutionV1) (GraphicAnchorV1, error) {
	if a.Validate() != nil || !graphicTick(r.StartTick, 0) {
		return GraphicAnchorV1{}, graphicInvalid()
	}
	next := GraphicAbsoluteAnchorV1{Kind: "absolute", StartTick: r.StartTick}
	if a.Source != nil {
		copy := *a.Source
		next.PreviousSource = &copy
	} else if a.Absolute.PreviousSource != nil {
		copy := *a.Absolute.PreviousSource
		next.PreviousSource = &copy
	}
	return GraphicAnchorV1{Absolute: &next}, nil
}
