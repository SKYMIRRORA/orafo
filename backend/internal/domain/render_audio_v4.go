package domain

// New legacy requests must not silently discard an audio envelope. Stored
// plans without this field retain their original version and fixed identity.
func ValidateLegacyRenderAudioSnapshot(s Snapshot) error {
	for _, row := range s.Clips {
		if row["audioFades"] != nil {
			return E("render_plan_unsupported", "此作品含淡入淡出，必须明确使用 v4 计划")
		}
	}
	return nil
}

const RenderAudioPolicyVersionV4 = "ffmpeg-audio-bus-v4"
const RenderAudioEnvelopeEngineV4 = "linear-amplitude-window-v1"

type RenderAudioEnvelopeV4 struct {
	AudioFades ClipAudioFades        `json:"audioFades"`
	Samples    ClipAudioFadesSamples `json:"samples"`
}
type RenderAudioContributorV4 struct {
	RenderAudioContributor
	Envelope *RenderAudioEnvelopeV4 `json:"envelope"`
}
type RenderAudioV4 struct {
	PolicyVersion  string                     `json:"policyVersion"`
	PolicyDigest   string                     `json:"policyDigest"`
	EnvelopeEngine string                     `json:"envelopeEngine"`
	SampleRate     int                        `json:"sampleRate"`
	Channels       int                        `json:"channels"`
	ChannelLayout  string                     `json:"channelLayout"`
	SampleFormat   string                     `json:"sampleFormat"`
	Mix            string                     `json:"mix"`
	Normalize      bool                       `json:"normalize"`
	Gap            string                     `json:"gap"`
	GainRange      [2]int                     `json:"gainRange"`
	Contributors   []RenderAudioContributorV4 `json:"contributors"`
	Limiter        RenderLimiter              `json:"limiter"`
	Tail           string                     `json:"tail"`
}

func RenderAudioV4FromBasis(a RenderAudio) RenderAudioV4 {
	out := RenderAudioV4{PolicyVersion: RenderAudioPolicyVersionV4, EnvelopeEngine: RenderAudioEnvelopeEngineV4, SampleRate: a.SampleRate, Channels: a.Channels, ChannelLayout: a.ChannelLayout, SampleFormat: a.SampleFormat, Mix: a.Mix, Normalize: a.Normalize, Gap: a.Gap, GainRange: a.GainRange, Contributors: []RenderAudioContributorV4{}, Limiter: a.Limiter, Tail: a.Tail}
	for _, c := range a.Contributors {
		out.Contributors = append(out.Contributors, RenderAudioContributorV4{RenderAudioContributor: c})
	}
	out.PolicyDigest = RenderAudioDigestV4(out)
	return out
}
func RenderAudioBasisV4(a RenderAudioV4) RenderAudio {
	out := RenderAudio{PolicyVersion: a.PolicyVersion, PolicyDigest: a.PolicyDigest, SampleRate: a.SampleRate, Channels: a.Channels, ChannelLayout: a.ChannelLayout, SampleFormat: a.SampleFormat, Mix: a.Mix, Normalize: a.Normalize, Gap: a.Gap, GainRange: a.GainRange, Contributors: []RenderAudioContributor{}, Limiter: a.Limiter, Tail: a.Tail}
	for _, c := range a.Contributors {
		out.Contributors = append(out.Contributors, c.RenderAudioContributor)
	}
	return out
}
func RenderAudioDigestV4(a RenderAudioV4) string {
	a.PolicyDigest = ""
	a.Contributors = []RenderAudioContributorV4{}
	return RenderDigest(a)
}
func ValidateRenderAudioV4(p RenderPlanV4) error {
	bad := func() error { return E("render_plan_unsupported", "v4 固定音频包络或来源关系无效") }
	if p.Audio.PolicyVersion != RenderAudioPolicyVersionV4 || p.Audio.EnvelopeEngine != RenderAudioEnvelopeEngineV4 || p.Audio.PolicyDigest != RenderAudioDigestV4(p.Audio) || p.Audio.Contributors == nil {
		return bad()
	}
	usages := map[string]RenderUsage{}
	tracks := map[string]RenderTrack{}
	for _, u := range p.Usages {
		usages[u.UsageID] = u
	}
	for _, t := range p.Tracks {
		tracks[t.ID] = t
	}
	explicit := false
	for _, a := range p.Audio.Contributors {
		if a.Envelope == nil {
			continue
		}
		explicit = true
		u, ok := usages[a.UsageID]
		if !ok {
			return bad()
		}
		t, ok := tracks[u.TrackID]
		if !ok || t.Kind != "audio" {
			return bad()
		}
		duration := u.Program.EndTick - u.Program.StartTick
		if ValidateClipAudioFadesUse(&a.Envelope.AudioFades, "media", t.Kind, duration, 1000, 1000) != nil {
			return bad()
		}
		canonical, e := ClipAudioFadesFrom(a.Envelope.AudioFades)
		if e != nil || canonical == nil {
			return bad()
		}
		s, e := ResolveClipAudioFadesSamples(canonical, duration)
		if e != nil || s == nil || *s != a.Envelope.Samples {
			return bad()
		}
	}
	if !explicit {
		return E("render_plan_unsupported", "没有非空音频包络，请使用原 v2/v3 计划")
	}
	return nil
}
func ValidateRenderSnapshotV4(snapshot Snapshot, p RenderPlanV4) error {
	if e := ValidateRenderVisualSnapshotV4(snapshot, p); e != nil {
		return e
	}
	clips := map[string]Row{}
	for _, r := range snapshot.Clips {
		clips[String(r, "id")] = r
	}
	tracks := map[string]Row{}
	for _, r := range snapshot.Tracks {
		tracks[String(r, "id")] = r
	}
	usages := map[string]RenderUsage{}
	for _, u := range p.Usages {
		usages[u.UsageID] = u
	}
	matched := map[string]bool{}
	for _, a := range p.Audio.Contributors {
		row, ok := clips[a.UsageID]
		if !ok {
			return E("render_plan_unsupported", "声音贡献不属于固定快照")
		}
		f, e := ClipAudioFadesFrom(row["audioFades"])
		if e != nil {
			return e
		}
		if f == nil {
			if a.Envelope != nil {
				return E("render_plan_unsupported", "固定快照没有该音频包络")
			}
			continue
		}
		if a.Envelope == nil || *f != a.Envelope.AudioFades {
			return E("render_plan_unsupported", "固定音频包络与保存快照不同")
		}
		u, ok := usages[a.UsageID]
		duration := Number(row, "durationTick")
		start := Number(row, "startTick")
		track := tracks[String(row, "trackId")]
		if !ok || !RenderSafeInteger(duration) || !RenderSafeInteger(start) || duration <= 0 || u.TrackID != String(row, "trackId") || u.Program.StartTick != int64(start) || u.Program.EndTick-u.Program.StartTick != int64(duration) {
			return E("render_plan_unsupported", "音频包络窗口与保存片段时间不同")
		}
		if e = ValidateClipAudioFadesUse(f, String(row, "kind"), String(track, "kind"), int64(duration), int64(Number(row, "timebase")), int64(Number(row, "sourceTimebase"))); e != nil {
			return e
		}
		matched[a.UsageID] = true
	}
	for id, row := range clips {
		if row["audioFades"] != nil && !matched[id] {
			return E("render_plan_unsupported", "计划遗漏固定片段音频包络")
		}
	}
	return nil
}
