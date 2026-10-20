package domain

import (
	"math"
	"math/big"
	"strings"
)

const AudioRenderKindV1 = "audio-render"
const AudioRenderCompilerV1 = "orafo-audio-render-v1"
const AudioRenderProfileV1 = "ffmpeg-audio-delivery-v1"
const AudioRenderEngineV1 = "orafo-ffmpeg-audio-delivery-v1"
const AudioRenderPolicyV1 = "ffmpeg-audio-delivery-bus-v1"

// This contract is sample based and is never a V2/V3/V4 executable video plan.
type AudioRenderProfile struct {
	ID                 string `json:"id"`
	RendererVersion    string `json:"rendererVersion"`
	ProbeSchemaVersion int    `json:"probeSchemaVersion"`
	FFmpegBuildDigest  string `json:"ffmpegBuildDigest"`
	FFprobeBuildDigest string `json:"ffprobeBuildDigest"`
	MeasurementVersion string `json:"measurementVersion"`
	EncodingPolicy     string `json:"encodingPolicy"`
	Digest             string `json:"digest"`
}
type AudioRenderOutputV1 struct {
	Mode                string `json:"mode"`
	Container           string `json:"container"`
	Codec               string `json:"codec"`
	SampleRate          int    `json:"sampleRate"`
	Channels            int    `json:"channels"`
	ChannelLayout       string `json:"channelLayout"`
	BitsPerSample       int    `json:"bitsPerSample"`
	Timebase            int64  `json:"timebase"`
	ProgramDurationTick int64  `json:"programDurationTick"`
	AudioSampleCount    int64  `json:"audioSampleCount"`
	Normalization       string `json:"normalization"`
	DitherPolicy        string `json:"ditherPolicy"`
	DurationPolicy      string `json:"durationPolicy"`
}
type AudioRenderExclusionV1 struct {
	UsageID string          `json:"usageId"`
	AssetID string          `json:"assetId,omitempty"`
	TrackID string          `json:"trackId"`
	Program RenderTickRange `json:"program"`
	Reason  string          `json:"reason"`
}
type AudioRenderPlanV1 struct {
	Kind             string                   `json:"kind"`
	SchemaVersion    int                      `json:"schemaVersion"`
	CompilerVersion  string                   `json:"compilerVersion"`
	PlanDigest       string                   `json:"planDigest"`
	Scope            RenderScope              `json:"scope"`
	ExecutionProfile AudioRenderProfile       `json:"executionProfile"`
	Output           AudioRenderOutputV1      `json:"output"`
	Tracks           []RenderTrack            `json:"tracks"`
	Sources          []RenderSource           `json:"sources"`
	Usages           []RenderUsage            `json:"usages"`
	Audio            RenderAudioV4            `json:"audio"`
	Exclusions       []AudioRenderExclusionV1 `json:"exclusions"`
}

func AudioRenderProfileDigestV1(p AudioRenderProfile) string { p.Digest = ""; return RenderDigest(p) }
func AudioRenderPlanDigestV1(p AudioRenderPlanV1) string     { p.PlanDigest = ""; return RenderDigest(p) }
func AudioRenderProbeDigestV1(s RenderSource) string {
	return RenderDigest(struct {
		Kind    string
		Streams []RenderStream
	}{"audio-source-v1", s.Streams})
}
func AudioRenderAudioPolicyV1() RenderAudioV4 {
	p := RenderAudioV4{PolicyVersion: AudioRenderPolicyV1, EnvelopeEngine: RenderAudioEnvelopeEngineV4, SampleRate: 48000, Channels: 2, ChannelLayout: "stereo", SampleFormat: "float64", Mix: "sum", Normalize: false, Gap: "zero", GainRange: [2]int{0, 4}, Contributors: []RenderAudioContributorV4{}, Limiter: RenderLimiter{Engine: "ffmpeg-alimiter-v2", Limit: .95, InputGain: 1, OutputGain: 1, AutoLevel: false, AttackMs: 5, ReleaseMs: 50, AutoRelease: false, AutoReleaseLevel: .5, LatencyCompensation: true}, Tail: "flush-then-trim-pad-to-output-sample-count"}
	p.PolicyDigest = RenderAudioDigestV4(p)
	return p
}
func ValidateAudioRenderProfileV1(p AudioRenderProfile) error {
	if p.ID != AudioRenderProfileV1 || p.RendererVersion != AudioRenderEngineV1 || p.ProbeSchemaVersion != 1 || p.MeasurementVersion != "orafo-ebur128-measure-v1" || p.EncodingPolicy != "pcm-s24le-no-dither-v1" || !ValidSHA256(p.FFmpegBuildDigest) || !ValidSHA256(p.FFprobeBuildDigest) || p.Digest != AudioRenderProfileDigestV1(p) {
		return E("audio_render_unsupported", "固定音频执行环境身份无效")
	}
	return nil
}

// ValidateAudioRenderPlanV1 verifies rehashed persisted plans. Snapshot intent is
// checked separately by recompiling against the saved snapshot and probe facts.
func ValidateAudioRenderPlanV1(p AudioRenderPlanV1) error {
	bad := func() error {
		return E("audio_render_unsupported", "独立音频计划、样本范围或来源关系无效")
	}
	if p.Kind != AudioRenderKindV1 || p.SchemaVersion != 1 || p.CompilerVersion != AudioRenderCompilerV1 || !ValidSHA256(p.PlanDigest) || p.PlanDigest != AudioRenderPlanDigestV1(p) || ValidateAudioRenderProfileV1(p.ExecutionProfile) != nil {
		return bad()
	}
	s := p.Scope
	for _, id := range []string{s.WorkspaceID, s.ProjectID, s.BranchID, s.TimelineID} {
		if !ValidID(id) {
			return bad()
		}
	}
	if s.ProjectRevision < 1 || s.BranchHeadRevision < 1 || s.TimelineRevision < 1 || !ValidSHA256(s.SnapshotDigest) {
		return bad()
	}
	o := p.Output
	if o.Mode != "final" || o.Container != "wav" || o.Codec != "pcm_s24le" || o.SampleRate != 48000 || o.Channels != 2 || o.ChannelLayout != "stereo" || o.BitsPerSample != 24 || o.Timebase != 1000 || o.ProgramDurationTick < 1 || o.ProgramDurationTick > 3600000 || o.AudioSampleCount != o.ProgramDurationTick*48 || o.Normalization != "none" || o.DitherPolicy != "none-v1" || o.DurationPolicy != "timeline-program-exact-ms-v1" {
		return bad()
	}
	if p.Tracks == nil || p.Sources == nil || p.Usages == nil || p.Exclusions == nil || p.Audio.Contributors == nil || len(p.Audio.Contributors) == 0 || len(p.Usages)+len(p.Exclusions) > 150 || len(p.Sources) > 150 {
		return bad()
	}
	expected := AudioRenderAudioPolicyV1()
	if p.Audio.PolicyDigest != expected.PolicyDigest || RenderAudioDigestV4(p.Audio) != expected.PolicyDigest {
		return bad()
	}
	tracks := map[string]RenderTrack{}
	for _, t := range p.Tracks {
		if !ValidID(t.ID) || t.Revision < 1 || tracks[t.ID].ID != "" {
			return bad()
		}
		switch t.Kind {
		case "video", "image", "audio", "dialogue", "music", "sfx", "caption":
		default:
			return bad()
		}
		tracks[t.ID] = t
	}
	sources := map[string]RenderSource{}
	var total int64
	rat := func(r RenderRational) (*big.Rat, bool) {
		if r.Denominator <= 0 || !RenderSafeInteger(float64(r.Numerator)) || !RenderSafeInteger(float64(r.Denominator)) {
			return nil, false
		}
		return new(big.Rat).SetFrac64(r.Numerator, r.Denominator), true
	}
	for _, src := range p.Sources {
		if !ValidID(src.AssetID) || sources[src.AssetID].AssetID != "" || src.ProjectID != s.ProjectID || !ValidSHA256(src.SHA256) || src.Size <= 0 || src.Size > 4<<30 || src.Image != nil || src.Streams == nil || src.ProbeDigest != AudioRenderProbeDigestV1(src) {
			return bad()
		}
		total += src.Size
		if !strings.HasPrefix(src.MIMEType, "audio/") && !strings.HasPrefix(src.MIMEType, "video/") && !strings.HasPrefix(src.MIMEType, "image/") {
			return bad()
		}
		seen := map[int]bool{}
		last := -1
		for _, st := range src.Streams {
			tb, ok := rat(st.Timebase)
			if st.Index <= last || st.Index < 0 || st.Index > 63 || seen[st.Index] || st.Codec == "" || (st.Type != "audio" && st.Type != "video") || !ok || tb.Sign() <= 0 || st.DurationPTS <= 0 || !RenderSafeInteger(float64(st.DurationPTS)) || st.StartPTS != 0 {
				return bad()
			}
			seen[st.Index] = true
			last = st.Index
			if st.Type == "audio" && (st.SampleRate <= 0 || st.SampleRate > 192000 || (st.Channels != 1 && st.Channels != 2) || (st.Channels == 1 && st.ChannelLayout != "mono") || (st.Channels == 2 && st.ChannelLayout != "stereo")) {
				return bad()
			}
		}
		if strings.HasPrefix(src.MIMEType, "image/") && len(src.Streams) != 0 {
			return bad()
		}
		sources[src.AssetID] = src
	}
	if total > 4<<30 {
		return bad()
	}
	usages := map[string]RenderUsage{}
	referencedSources := map[string]bool{}
	var end int64
	for _, u := range p.Usages {
		t, ok := tracks[u.TrackID]
		src, has := sources[u.AssetID]
		if !ok || !has || t.Kind == "caption" || t.Revision != u.TrackRevision || !ValidID(u.UsageID) || usages[u.UsageID].UsageID != "" || !ValidID(u.EntityID) || !ValidID(u.TakeID) || u.UsageRevision < 1 || u.EntityRevision < 1 || u.TakeRevision < 1 || u.Program.Timebase != 1000 || u.Source.Timebase != 1000 || u.Program.StartTick < 0 || u.Program.EndTick <= u.Program.StartTick || u.Program.EndTick > o.ProgramDurationTick || math.IsNaN(u.GainLinear) || math.IsInf(u.GainLinear, 0) || u.GainLinear < 0 || u.GainLinear > 4 {
			return bad()
		}
		rate, ok := rat(u.PlaybackRate)
		a, aok := rat(u.Source.Start)
		b, bok := rat(u.Source.End)
		if !ok || !aok || !bok || a.Sign() < 0 || rate.Cmp(big.NewRat(1, 8)) < 0 || rate.Cmp(big.NewRat(8, 1)) > 0 || new(big.Rat).Add(a, new(big.Rat).Mul(big.NewRat(u.Program.EndTick-u.Program.StartTick, 1), rate)).Cmp(b) != 0 {
			return bad()
		}
		found := false
		for _, st := range src.Streams {
			if st.Type == "audio" {
				tb, _ := rat(st.Timebase)
				bound := new(big.Rat).Mul(big.NewRat(st.DurationPTS*1000, 1), tb)
				if b.Cmp(bound) > 0 {
					return bad()
				}
				found = true
				break
			}
		}
		if !found {
			return bad()
		}
		end = max(end, u.Program.EndTick)
		usages[u.UsageID] = u
		referencedSources[u.AssetID] = true
	}
	seen := map[string]bool{}
	for _, a := range p.Audio.Contributors {
		u, ok := usages[a.UsageID]
		t := tracks[u.TrackID]
		if !ok || seen[a.UsageID] || a.SourceAssetID != u.AssetID || a.GainLinear != u.GainLinear || a.Muted != t.Muted || a.ProgramStartSample != u.Program.StartTick*48 || a.ProgramEndSampleExclusive != u.Program.EndTick*48 || a.Tempo.Engine != "ffmpeg-atempo-v1" || len(a.Tempo.Stages) == 0 || len(a.Tempo.Stages) > 4 {
			return bad()
		}
		seen[a.UsageID] = true
		for _, st := range sources[u.AssetID].Streams {
			if st.Type == "audio" {
				matrix := [][]float64{{1, 0}, {0, 1}}
				if st.Channels == 1 {
					matrix = [][]float64{{1}, {1}}
				}
				if a.StreamIndex != st.Index || RenderDigest(a.ChannelMatrix) != RenderDigest(matrix) {
					return bad()
				}
				break
			}
		}
		product := big.NewRat(1, 1)
		for _, stage := range a.Tempo.Stages {
			r, ok := rat(stage)
			if !ok || r.Cmp(big.NewRat(1, 2)) < 0 || r.Cmp(big.NewRat(2, 1)) > 0 {
				return bad()
			}
			product.Mul(product, r)
		}
		rate, _ := rat(u.PlaybackRate)
		if product.Cmp(rate) != 0 {
			return bad()
		}
		if a.Envelope != nil {
			f := &a.Envelope.AudioFades
			d := u.Program.EndTick - u.Program.StartTick
			if ValidateClipAudioFadesUse(f, "media", t.Kind, d, 1000, 1000) != nil {
				return bad()
			}
			samples, e := ResolveClipAudioFadesSamples(f, d)
			if e != nil || samples == nil || *samples != a.Envelope.Samples {
				return bad()
			}
		}
	}
	if len(seen) != len(usages) {
		return bad()
	}
	for _, x := range p.Exclusions {
		t, ok := tracks[x.TrackID]
		if !ValidID(x.UsageID) || !ok || t.Kind == "caption" || seen[x.UsageID] || x.Program.Timebase != 1000 || x.Program.StartTick < 0 || x.Program.EndTick <= x.Program.StartTick || x.Program.EndTick > o.ProgramDurationTick {
			return bad()
		}
		seen[x.UsageID] = true
		switch x.Reason {
		case "visual-placeholder":
			if x.AssetID != "" || (t.Kind != "image" && t.Kind != "video") {
				return bad()
			}
		case "no-audio-stream":
			src, ok := sources[x.AssetID]
			if !ok || strings.HasPrefix(src.MIMEType, "audio/") || (t.Kind != "image" && t.Kind != "video") {
				return bad()
			}
			referencedSources[x.AssetID] = true
			for _, st := range src.Streams {
				if st.Type == "audio" {
					return bad()
				}
			}
		default:
			return bad()
		}
		end = max(end, x.Program.EndTick)
	}
	if end != o.ProgramDurationTick || len(referencedSources) != len(sources) {
		return bad()
	}
	return nil
}
