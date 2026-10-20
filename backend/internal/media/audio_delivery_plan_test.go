package media

import (
	"encoding/json"
	"math"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func audioDeliveryFixtureV1() (domain.Snapshot, domain.AudioRenderProfile, []domain.RenderSource) {
	src := paritySource{ID: parityID(900), Entity: parityID(901), Take: parityID(902), MIME: "audio/wav", SHA: strings.Repeat("a", 64), Size: 48000 * 10 * 6, Name: "immutable audio"}
	snap := paritySnapshot(map[string]paritySource{"a": src}, []parityClip{{Source: "a", Duration: 1001, Rate: integerRat(1), Gain: 1}})
	snap.Tracks[0]["kind"] = "audio"
	// Audio compilation has no frame grid dependency or implicit 25fps conversion.
	delete(snap.Timeline, "frameRate")
	profile := domain.AudioRenderProfile{ID: domain.AudioRenderProfileV1, RendererVersion: domain.AudioRenderEngineV1, ProbeSchemaVersion: 1, FFmpegBuildDigest: strings.Repeat("b", 64), FFprobeBuildDigest: strings.Repeat("c", 64)}
	profile.Digest = domain.AudioRenderProfileDigestV1(profile)
	profile.MeasurementVersion = "orafo-ebur128-measure-v1"
	profile.EncodingPolicy = "pcm-s24le-no-dither-v1"
	profile.Digest = domain.AudioRenderProfileDigestV1(profile)
	fact := domain.RenderSource{AssetID: src.ID, ProjectID: snap.Project.ID, SHA256: src.SHA, Size: src.Size, MIMEType: src.MIME, Streams: []domain.RenderStream{{Index: 0, Type: "audio", Codec: "pcm_s24le", Timebase: domain.RenderRational{Numerator: 1, Denominator: 48000}, DurationPTS: 480000, SampleRate: 48000, Channels: 2, ChannelLayout: "stereo"}}}
	fact.ProbeDigest = domain.AudioRenderProbeDigestV1(fact)
	return snap, profile, []domain.RenderSource{fact}
}
func mustAudioDeliveryV1(t *testing.T, s domain.Snapshot, p domain.AudioRenderProfile, f []domain.RenderSource) domain.AudioRenderPlanV1 {
	t.Helper()
	v, e := CompileAudioRenderPlanV1(s, p, f)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func cloneAudioDeliveryV1(t *testing.T, p domain.AudioRenderPlanV1) domain.AudioRenderPlanV1 {
	t.Helper()
	b, e := json.Marshal(p)
	if e != nil {
		t.Fatal(e)
	}
	var q domain.AudioRenderPlanV1
	if e = json.Unmarshal(b, &q); e != nil {
		t.Fatal(e)
	}
	return q
}
func TestAudioDeliveryV1NoPictureExactSamplesAndNoMutation(t *testing.T) {
	snap, profile, facts := audioDeliveryFixtureV1()
	before, _ := json.Marshal(snap)
	factBefore, _ := json.Marshal(facts)
	p := mustAudioDeliveryV1(t, snap, profile, facts)
	if p.Output.ProgramDurationTick != 1001 || p.Output.AudioSampleCount != 48048 || p.Output.Container != "wav" || p.Output.Codec != "pcm_s24le" || p.Output.BitsPerSample != 24 {
		t.Fatal(p.Output)
	}
	if e := ValidateAudioRenderSnapshotV1(snap, p); e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(p)
	for _, field := range []string{"\"width\"", "\"height\"", "\"frameCount\"", "\"frameRate\"", "\"captions\"", "\"fonts\"", "\"videoCodec\""} {
		if strings.Contains(string(raw), field) {
			t.Fatalf("video-only field %s", field)
		}
	}
	after, _ := json.Marshal(snap)
	factAfter, _ := json.Marshal(facts)
	if string(before) != string(after) || string(factBefore) != string(factAfter) {
		t.Fatal("compiler mutated input")
	}
	// Persistent JSON roundtrip preserves exact canonical identity.
	if q := cloneAudioDeliveryV1(t, p); domain.ValidateAudioRenderPlanV1(q) != nil || ValidateAudioRenderSnapshotV1(snap, q) != nil {
		t.Fatal("stored plan does not roundtrip")
	}
}
func TestAudioDeliveryV1TwoUsagesMuteGainRateAndEnvelope(t *testing.T) {
	s, pr, f := audioDeliveryFixtureV1()
	raw, _ := json.Marshal(s.Clips[0])
	var second domain.Row
	json.Unmarshal(raw, &second)
	second["id"] = parityID(903)
	second["startTick"] = int64(1007)
	second["sourceInTick"] = int64(125)
	second["durationTick"] = int64(500)
	second["volume"] = .25
	second["playbackRate"] = domain.RenderRational{Numerator: 2, Denominator: 1}
	second["audioFades"] = domain.ClipAudioFades{SchemaVersion: 1, Curve: "linear-amplitude", BasisDurationTick: 1000, OffsetTick: 200, FadeInTick: 450, FadeOutTick: 550}
	s.Clips = append(s.Clips, second)
	s.Tracks[0]["muted"] = true
	s.Clips[0]["volume"] = 0
	p := mustAudioDeliveryV1(t, s, pr, f)
	if len(p.Sources) != 1 || len(p.Usages) != 2 || len(p.Audio.Contributors) != 2 || p.Output.AudioSampleCount != 1507*48 {
		t.Fatal("usage/source accounting", p)
	}
	a, b := p.Audio.Contributors[0], p.Audio.Contributors[1]
	if !a.Muted || a.GainLinear != 0 || a.Envelope != nil || !b.Muted || b.GainLinear != .25 || b.ProgramStartSample != 1007*48 || b.ProgramEndSampleExclusive != 1507*48 || b.Envelope == nil || b.Envelope.Samples.OffsetSamples != 200*48 || b.Envelope.Samples.DurationSamples != 500*48 {
		t.Fatal("sound policy lost", a, b)
	}
	if p.Usages[1].Source.End != (domain.RenderRational{Numerator: 1125, Denominator: 1}) {
		t.Fatal(p.Usages[1].Source)
	}
	if e := ValidateAudioRenderSnapshotV1(s, p); e != nil {
		t.Fatal(e)
	}
	// The second usage owns its envelope; the shared Asset and first usage do not.
	second["audioFades"] = nil
	if e := ValidateAudioRenderSnapshotV1(s, p); e == nil {
		t.Fatal("changed intent accepted")
	}
}
func TestAudioDeliveryV1MonoAndSourceBounds(t *testing.T) {
	s, p, f := audioDeliveryFixtureV1()
	f[0].Streams[0].Channels = 1
	f[0].Streams[0].ChannelLayout = "mono"
	f[0].ProbeDigest = domain.AudioRenderProbeDigestV1(f[0])
	v := mustAudioDeliveryV1(t, s, p, f)
	if !reflect.DeepEqual(v.Audio.Contributors[0].ChannelMatrix, [][]float64{{1}, {1}}) {
		t.Fatal(v.Audio.Contributors)
	}
	for _, rate := range []domain.RenderRational{{Numerator: 1, Denominator: 8}, {Numerator: 8, Denominator: 1}, {Numerator: 3, Denominator: 2}} {
		s.Clips[0]["playbackRate"] = rate
		s.Clips[0]["durationTick"] = int64(500)
		v = mustAudioDeliveryV1(t, s, p, f)
		if e := domain.ValidateAudioRenderPlanV1(v); e != nil {
			t.Fatal(e)
		}
	}
	s.Clips[0]["sourceInTick"] = int64(9900)
	if _, e := CompileAudioRenderPlanV1(s, p, f); e == nil {
		t.Fatal("source overflow accepted")
	}
}
func TestAudioDeliveryV1VisualTailAndCaptionIndependence(t *testing.T) {
	s, p, f := audioDeliveryFixtureV1()
	r := domain.Row{}
	for k, v := range s.Clips[0] {
		r[k] = v
	}
	r["id"] = parityID(904)
	r["kind"] = "placeholder"
	r["durationTick"] = int64(1237)
	r["takeId"] = ""
	s.Clips = append(s.Clips, r)
	s.Tracks[0]["kind"] = "video"
	// A stale/unsupported caption presentation is not an audio generation input.
	s.Captions = []domain.Row{{"text": "unavailable-font", "style": domain.Row{"fontId": "missing"}, "sourceAnchor": domain.Row{"reviewRequired": true}}}
	v := mustAudioDeliveryV1(t, s, p, f)
	if v.Output.AudioSampleCount != 1237*48 || len(v.Exclusions) != 1 || v.Exclusions[0].Reason != "visual-placeholder" {
		t.Fatal(v)
	}
	s.Tracks[0]["kind"] = "audio"
	if _, e := CompileAudioRenderPlanV1(s, p, f); e == nil {
		t.Fatal("audio placeholder silently omitted")
	}
}
func TestAudioDeliveryV1RejectsInvalidInputs(t *testing.T) {
	cases := map[string]func(*domain.Snapshot, *domain.AudioRenderProfile, *[]domain.RenderSource){
		"missing-probe": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) { *f = nil },
		"missing-asset": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) { s.Assets = nil },
		"wrong-take-owner": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			s.Takes[0]["entityId"] = parityID(999)
		},
		"wrong-source-hash": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			(*f)[0].SHA256 = strings.Repeat("d", 64)
		},
		"wrong-source-scope": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			(*f)[0].ProjectID = parityID(999)
		},
		"source-fact-duplicate": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			*f = append(*f, (*f)[0])
		},
		"duration-too-long": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			s.Clips[0]["durationTick"] = int64(3600001)
		},
		"negative-start": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			s.Clips[0]["startTick"] = -1
		},
		"fractional-duration": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			s.Clips[0]["durationTick"] = 1000.5
		},
		"gain-negative": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			s.Clips[0]["volume"] = -.1
		},
		"gain-too-high": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			s.Clips[0]["volume"] = 4.01
		},
		"gain-infinite": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			s.Clips[0]["volume"] = math.Inf(1)
		},
		"rate-zero": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			s.Clips[0]["playbackRate"] = domain.RenderRational{Numerator: 0, Denominator: 1}
		},
		"bad-profile": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			p.RendererVersion = domain.RenderEngineVersionV4
			p.Digest = domain.AudioRenderProfileDigestV1(*p)
		},
		"unsupported-curve": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			s.Clips[0]["automation"] = []domain.Row{{"gain": 1}}
		},
		"fade-window-overrun": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			s.Clips[0]["audioFades"] = domain.ClipAudioFades{SchemaVersion: 1, Curve: "linear-amplitude", BasisDurationTick: 1001, OffsetTick: 1, FadeInTick: 500}
		},
		"audio-with-no-stream": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			(*f)[0].Streams = []domain.RenderStream{}
			(*f)[0].ProbeDigest = domain.AudioRenderProbeDigestV1((*f)[0])
		},
		"unsupported-channel-layout": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			(*f)[0].Streams[0].ChannelLayout = "5.1"
			(*f)[0].ProbeDigest = domain.AudioRenderProbeDigestV1((*f)[0])
		},
		"audio-clock-offset": func(s *domain.Snapshot, p *domain.AudioRenderProfile, f *[]domain.RenderSource) {
			(*f)[0].Streams[0].StartPTS = 1
			(*f)[0].ProbeDigest = domain.AudioRenderProbeDigestV1((*f)[0])
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s, p, f := audioDeliveryFixtureV1()
			change(&s, &p, &f)
			if _, e := CompileAudioRenderPlanV1(s, p, f); e == nil {
				t.Fatal("invalid input accepted")
			}
		})
	}
}
func TestAudioDeliveryV1RehashedTamperingRejected(t *testing.T) {
	s, pr, f := audioDeliveryFixtureV1()
	p := mustAudioDeliveryV1(t, s, pr, f)
	cases := map[string]func(*domain.AudioRenderPlanV1){
		"frame-rounded-samples": func(p *domain.AudioRenderPlanV1) { p.Output.AudioSampleCount = 49920 },
		"source-length":         func(p *domain.AudioRenderPlanV1) { p.Usages[0].Source.End.Numerator++ },
		"gain":                  func(p *domain.AudioRenderPlanV1) { p.Audio.Contributors[0].GainLinear = .5 },
		"mute":                  func(p *domain.AudioRenderPlanV1) { p.Audio.Contributors[0].Muted = true },
		"matrix":                func(p *domain.AudioRenderPlanV1) { p.Audio.Contributors[0].ChannelMatrix = [][]float64{{1}, {1}} },
		"stream":                func(p *domain.AudioRenderPlanV1) { p.Audio.Contributors[0].StreamIndex++ },
		"limiter": func(p *domain.AudioRenderPlanV1) {
			p.Audio.Limiter.Limit = .5
			p.Audio.PolicyDigest = domain.RenderAudioDigestV4(p.Audio)
		},
		"drop-contributor": func(p *domain.AudioRenderPlanV1) { p.Audio.Contributors = []domain.RenderAudioContributorV4{} },
		"wrong-kind":       func(p *domain.AudioRenderPlanV1) { p.Kind = "video-render" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			q := cloneAudioDeliveryV1(t, p)
			change(&q)
			q.PlanDigest = domain.AudioRenderPlanDigestV1(q)
			if e := domain.ValidateAudioRenderPlanV1(q); e == nil {
				t.Fatal("rehashed forgery accepted")
			}
		})
	}
	// A self-consistent gain edit passes structural checks but must fail saved intent.
	q := cloneAudioDeliveryV1(t, p)
	q.Usages[0].GainLinear = .5
	q.Audio.Contributors[0].GainLinear = .5
	q.PlanDigest = domain.AudioRenderPlanDigestV1(q)
	if domain.ValidateAudioRenderPlanV1(q) != nil {
		t.Fatal("fixture is not structurally valid")
	}
	if ValidateAudioRenderSnapshotV1(s, q) == nil {
		t.Fatal("snapshot intent forgery accepted")
	}
}
func TestAudioDeliveryV1KeepsOldVersionBoundaries(t *testing.T) {
	s, pr, f := audioDeliveryFixtureV1()
	p := mustAudioDeliveryV1(t, s, pr, f)
	raw, _ := json.Marshal(p)
	var old domain.RenderPlanV4
	json.Unmarshal(raw, &old)
	if domain.ValidateRenderPlanIdentityV4(old) == nil {
		t.Fatal("audio plan accepted as V4")
	}
	if _, _, e := ExportRoute([]byte(`{"kind":"audio-render","schemaVersion":1}`)); e == nil {
		t.Fatal("pure compiler unit accidentally added dispatch")
	}
	oldAudio := PlanAudioPolicyV4()
	if oldAudio.PolicyVersion != domain.RenderAudioPolicyVersionV4 || oldAudio.PolicyDigest == p.Audio.PolicyDigest {
		t.Fatal("old policy changed")
	}
	if domain.ValidateRenderAudioV4(domain.RenderPlanV4{Audio: oldAudio}) == nil {
		t.Fatal("old V4 must still require fades")
	}
	s.Clips[0]["audioFades"] = domain.ClipAudioFades{SchemaVersion: 1, Curve: "linear-amplitude", BasisDurationTick: 1001, FadeInTick: 100}
	if domain.ValidateLegacyRenderAudioSnapshot(s) == nil {
		t.Fatal("old V2/V3 ignored saved fade")
	}
	mustAudioDeliveryV1(t, s, pr, f)
}

func TestAudioDeliveryV1OneHourAndVisualMediaExclusion(t *testing.T) {
	s, pr, f := audioDeliveryFixtureV1()
	s.Clips[0]["durationTick"] = int64(3600000)
	f[0].Streams[0].DurationPTS = 3600 * 48000
	f[0].ProbeDigest = domain.AudioRenderProbeDigestV1(f[0])
	p := mustAudioDeliveryV1(t, s, pr, f)
	if p.Output.AudioSampleCount != 172800000 || p.Output.AudioSampleCount*6 != 1036800000 {
		t.Fatal("one hour WAV size/sample contract", p.Output)
	}
	// An image on a visual track retains the programme tail without inventing audio.
	s, pr, f = audioDeliveryFixtureV1()
	src := paritySource{ID: parityID(920), Entity: parityID(921), Take: parityID(922), MIME: "image/png", SHA: strings.Repeat("e", 64), Size: 999, Name: "visual"}
	visual := paritySnapshot(map[string]paritySource{"v": src}, []parityClip{{Source: "v", Start: 0, Duration: 1349, Rate: integerRat(1), Gain: 1}})
	visual.Tracks[0]["id"] = parityID(923)
	visual.Clips[0]["id"] = parityID(924)
	visual.Clips[0]["trackId"] = parityID(923)
	s.Tracks = append(s.Tracks, visual.Tracks...)
	s.Clips = append(s.Clips, visual.Clips...)
	s.Entities = append(s.Entities, visual.Entities...)
	s.Takes = append(s.Takes, visual.Takes...)
	s.Assets = append(s.Assets, visual.Assets...)
	p = mustAudioDeliveryV1(t, s, pr, f)
	if len(p.Sources) != 2 || len(p.Usages) != 1 || len(p.Exclusions) != 1 || p.Output.AudioSampleCount != 1349*48 {
		t.Fatal("visual exclusion lost fixed programme", p)
	}
	if e := ValidateAudioRenderSnapshotV1(s, p); e != nil {
		t.Fatal(e)
	}
	// No audio use at all must not produce an apparently successful silent export.
	s.Clips = s.Clips[1:]
	if _, e := CompileAudioRenderPlanV1(s, pr, nil); e == nil {
		t.Fatal("no-audio export accepted")
	}
}
