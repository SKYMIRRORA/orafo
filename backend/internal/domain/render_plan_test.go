package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func identityPlan() RenderPlan {
	project, branch, workspace, timeline, asset, track, usage := ID(), ID(), ID(), ID(), ID(), ID(), ID()
	source := RenderSource{AssetID: asset, ProjectID: project, SHA256: strings.Repeat("a", 64), Size: 96000, MIMEType: "audio/wav", Streams: []RenderStream{{Index: 0, Type: "audio", Codec: "pcm_s16le", Timebase: RenderRational{1, 48000}, DurationPTS: 48000, SampleRate: 48000, Channels: 1, ChannelLayout: "mono"}}}
	source.ProbeDigest = RenderDigest(struct {
		Streams []RenderStream
		Image   *RenderImage
	}{source.Streams, nil})
	profile := RenderExecutionProfile{ID: "fixed-profile", RendererVersion: RenderEngineVersion, FFmpegBuildDigest: strings.Repeat("b", 64), FFprobeBuildDigest: strings.Repeat("c", 64), ProbeSchemaVersion: 1}
	profile.Digest = RenderProfileDigest(profile)
	p := RenderPlan{SchemaVersion: 2, CompilerVersion: RenderCompilerVersion, Scope: RenderScope{WorkspaceID: workspace, ProjectID: project, BranchID: branch, TimelineID: timeline, ProjectRevision: 2, BranchHeadRevision: 2, TimelineRevision: 1, SnapshotDigest: strings.Repeat("d", 64)}, ExecutionProfile: profile, Output: RenderOutput{Mode: "final", Width: 160, Height: 160, FrameRate: RenderRational{25, 1}, PixelFormat: "yuv420p", Container: "mp4", VideoCodec: "h264", ProgramDurationTick: 1000, Timebase: 1000, FrameCount: 25, OutputDurationTick: 1000, AudioSampleCount: 48000}, Tracks: []RenderTrack{{ID: track, Revision: 1, Kind: "audio", Order: 0}}, Sources: []RenderSource{source}, Usages: []RenderUsage{{UsageID: usage, UsageRevision: 1, EntityID: ID(), EntityRevision: 1, TakeID: ID(), TakeRevision: 1, AssetID: asset, TrackID: track, TrackRevision: 1, Program: RenderTickRange{0, 1000, 1000}, Source: RenderSourceRange{RenderRational{0, 1}, RenderRational{1000, 1}, 1000}, PlaybackRate: RenderRational{1, 1}, GainLinear: 1}}, Visuals: []RenderVisual{}, Captions: []RenderCaption{}, Fonts: []RenderFont{}, Placeholders: []RenderPlaceholder{}, Audio: RenderAudio{SampleRate: 48000, Channels: 2, Limiter: RenderLimiter{LatencyCompensation: true}, Contributors: []RenderAudioContributor{{UsageID: usage, SourceAssetID: asset, StreamIndex: 0, ProgramStartSample: 0, ProgramEndSampleExclusive: 48000, GainLinear: 1, ChannelMatrix: [][]float64{{1}, {1}}, Tempo: RenderTempo{Engine: "ffmpeg-atempo-v1", Stages: []RenderRational{{1, 1}}}}}}}
	p.Audio.PolicyDigest = RenderAudioDigest(p.Audio)
	p.PlanDigest = RenderPlanDigest(p)
	return p
}
func TestRenderPlanRejectsRehashedRelationshipTampering(t *testing.T) {
	valid := identityPlan()
	if e := ValidateRenderPlanIdentity(valid); e != nil {
		t.Fatal(e)
	}
	cases := map[string]func(*RenderPlan){
		"different-source":           func(p *RenderPlan) { p.Audio.Contributors[0].SourceAssetID = ID() },
		"wrong-stream":               func(p *RenderPlan) { p.Audio.Contributors[0].StreamIndex = 1 },
		"different-gain":             func(p *RenderPlan) { p.Audio.Contributors[0].GainLinear = 2 },
		"hidden-mute":                func(p *RenderPlan) { p.Audio.Contributors[0].Muted = true },
		"different-timing":           func(p *RenderPlan) { p.Audio.Contributors[0].ProgramStartSample = 1 },
		"wrong-source-trim":          func(p *RenderPlan) { p.Usages[0].Source.End.Numerator = 999 },
		"wrong-rate":                 func(p *RenderPlan) { p.Audio.Contributors[0].Tempo.Stages[0] = RenderRational{2, 1} },
		"wrong-channel-matrix":       func(p *RenderPlan) { p.Audio.Contributors[0].ChannelMatrix = [][]float64{{.5}, {.5}} },
		"missing-audio-contribution": func(p *RenderPlan) { p.Audio.Contributors = []RenderAudioContributor{} },
		"duplicate-audio":            func(p *RenderPlan) { p.Audio.Contributors = append(p.Audio.Contributors, p.Audio.Contributors[0]) },
		"wrong-track-revision":       func(p *RenderPlan) { p.Usages[0].TrackRevision++ },
		"source-probe-rewrite":       func(p *RenderPlan) { p.Sources[0].Streams[0].SampleRate = 44100 },
		"frame-tail":                 func(p *RenderPlan) { p.Output.FrameCount++ },
		"unbounded-rate":             func(p *RenderPlan) { p.Usages[0].PlaybackRate = RenderRational{9, 1} },
		"null-collection":            func(p *RenderPlan) { p.Visuals = nil },
		"unsupported-track":          func(p *RenderPlan) { p.Tracks[0].Kind = "unknown" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			b, _ := json.Marshal(valid)
			var p RenderPlan
			json.Unmarshal(b, &p)
			change(&p)
			p.PlanDigest = RenderPlanDigest(p)
			if ValidateRenderPlanIdentity(p) == nil {
				t.Fatal("invalid fixed plan accepted with recomputed digest")
			}
		})
	}
}
func TestRenderPlanMicroUsageMayHaveNoVisualFrameButKeepsAudio(t *testing.T) {
	p := identityPlan()
	u := &p.Usages[0]
	u.Program = RenderTickRange{1, 2, 1000}
	u.Source.End = RenderRational{1, 1}
	p.Audio.Contributors[0].ProgramStartSample = 48
	p.Audio.Contributors[0].ProgramEndSampleExclusive = 96
	p.Output.ProgramDurationTick = 2
	p.Output.FrameCount = 1
	p.Output.OutputDurationTick = 40
	p.Output.AudioSampleCount = 1920
	p.PlanDigest = RenderPlanDigest(p)
	if e := ValidateRenderPlanIdentity(p); e != nil {
		t.Fatal(e)
	}
}
