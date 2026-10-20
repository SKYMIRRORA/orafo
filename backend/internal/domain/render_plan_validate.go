package domain

import (
	"math"
	"math/big"
)

// validateRenderRelationships does not trust an internally persisted JSON blob
// merely because its caller recomputed a digest. Every consumed relationship is
// part of the supported v2 contract.
func validateRenderRelationships(p RenderPlan) error {
	bad := func() error {
		return E("render_plan_unsupported", "渲染计划的固定使用关系或执行策略不一致")
	}
	o := p.Output
	if (o.Mode != "final" && o.Mode != "animatic") || o.Width < 160 || o.Height < 160 || o.Width > 3840 || o.Height > 2160 || o.Width%2 != 0 || o.Height%2 != 0 || o.PixelFormat != "yuv420p" || o.Container != "mp4" || o.VideoCodec != "h264" {
		return bad()
	}
	if p.Tracks == nil || p.Sources == nil || p.Usages == nil || p.Visuals == nil || p.Audio.Contributors == nil || p.Captions == nil || p.Fonts == nil || p.Placeholders == nil {
		return bad()
	}
	rat := func(r RenderRational) (*big.Rat, bool) {
		if r.Denominator <= 0 || !RenderSafeInteger(float64(r.Numerator)) || !RenderSafeInteger(float64(r.Denominator)) {
			return nil, false
		}
		return new(big.Rat).SetFrac(big.NewInt(r.Numerator), big.NewInt(r.Denominator)), true
	}
	tracks := map[string]RenderTrack{}
	for _, t := range p.Tracks {
		if !ValidID(t.ID) || t.Revision < 1 {
			return bad()
		}
		switch t.Kind {
		case "video", "image", "audio", "dialogue", "music", "sfx", "caption":
		default:
			return bad()
		}
		if _, ok := tracks[t.ID]; ok {
			return bad()
		}
		tracks[t.ID] = t
	}
	sources := map[string]RenderSource{}
	for _, s := range p.Sources {
		if s.Streams == nil || s.ProbeDigest != RenderDigest(struct {
			Streams []RenderStream
			Image   *RenderImage
		}{s.Streams, s.Image}) {
			return bad()
		}
		seen := map[int]bool{}
		for _, st := range s.Streams {
			tb, ok := rat(st.Timebase)
			if !ok || tb.Sign() <= 0 || st.Index < 0 || seen[st.Index] || st.StartPTS != 0 || (st.Type != "audio" && st.Type != "video") || st.Codec == "" {
				return bad()
			}
			seen[st.Index] = true
			if s.Image == nil && st.DurationPTS <= 0 {
				return bad()
			}
			if st.Type == "audio" && (st.SampleRate <= 0 || st.SampleRate > 192000 || (st.Channels != 1 && st.Channels != 2) || (st.Channels == 1 && st.ChannelLayout != "mono") || (st.Channels == 2 && st.ChannelLayout != "stereo") || s.Image != nil) {
				return bad()
			}
			if st.Type == "video" && (st.Width < 1 || st.Height < 1) {
				return bad()
			}
		}
		if s.Image != nil && (!s.Image.Static || s.Image.Orientation != 1 || (s.Image.Format != "png" && s.Image.Format != "jpeg") || s.Image.Width < 1 || s.Image.Height < 1) {
			return bad()
		}
		sources[s.AssetID] = s
	}
	usages := map[string]RenderUsage{}
	for _, u := range p.Usages {
		t, ok := tracks[u.TrackID]
		if !ok || t.Revision != u.TrackRevision || !ValidID(u.EntityID) || !ValidID(u.TakeID) || u.EntityRevision < 1 || u.TakeRevision < 1 || u.UsageRevision < 1 || math.IsInf(u.GainLinear, 0) {
			return bad()
		}
		if t.Kind == "caption" {
			return bad()
		}
		rate, ok := rat(u.PlaybackRate)
		if !ok || rate.Cmp(big.NewRat(1, 8)) < 0 || rate.Cmp(big.NewRat(8, 1)) > 0 {
			return bad()
		}
		start, ok := rat(u.Source.Start)
		if !ok || start.Sign() < 0 {
			return bad()
		}
		end, ok := rat(u.Source.End)
		if !ok || end.Cmp(start) <= 0 {
			return bad()
		}
		want := new(big.Rat).Add(start, new(big.Rat).Mul(big.NewRat(u.Program.EndTick-u.Program.StartTick, 1), rate))
		if want.Cmp(end) != 0 {
			return bad()
		}
		firstAudio, firstVideo := -1, -1
		for _, st := range sources[u.AssetID].Streams {
			if st.Type == "audio" && (firstAudio < 0 || st.Index < firstAudio) {
				firstAudio = st.Index
			}
			if st.Type == "video" && (firstVideo < 0 || st.Index < firstVideo) {
				firstVideo = st.Index
			}
		}
		for _, st := range sources[u.AssetID].Streams {
			if st.Index != firstAudio && st.Index != firstVideo {
				continue
			}
			if st.Type == "video" && t.Kind != "video" && t.Kind != "image" {
				continue
			}
			if sources[u.AssetID].Image == nil {
				tb, _ := rat(st.Timebase)
				bound := new(big.Rat).Mul(new(big.Rat).Mul(big.NewRat(st.DurationPTS, 1), big.NewRat(1000, 1)), tb)
				if end.Cmp(bound) > 0 {
					return bad()
				}
			}
		}
		usages[u.UsageID] = u
	}
	audio := map[string]RenderAudioContributor{}
	for _, a := range p.Audio.Contributors {
		u := usages[a.UsageID]
		t := tracks[u.TrackID]
		if a.SourceAssetID != u.AssetID || a.GainLinear != u.GainLinear || a.Muted != t.Muted || a.ProgramStartSample != u.Program.StartTick*48 || a.ProgramEndSampleExclusive != u.Program.EndTick*48 || a.Tempo.Engine != "ffmpeg-atempo-v1" || len(a.Tempo.Stages) == 0 || len(a.Tempo.Stages) > 4 {
			return bad()
		}
		product := big.NewRat(1, 1)
		for _, r := range a.Tempo.Stages {
			x, ok := rat(r)
			if !ok || x.Cmp(big.NewRat(1, 2)) < 0 || x.Cmp(big.NewRat(2, 1)) > 0 {
				return bad()
			}
			product.Mul(product, x)
		}
		rate, _ := rat(u.PlaybackRate)
		if product.Cmp(rate) != 0 {
			return bad()
		}
		audio[a.UsageID] = a
	}
	visuals := map[string]RenderVisual{}
	for i, v := range p.Visuals {
		u, ok := usages[v.UsageID]
		if !ok || v.StreamIndex == nil || v.ZOrder != i || v.FrameStart != (u.Program.StartTick+39)/40 || v.FrameEndExclusive != (u.Program.EndTick+39)/40 || v.Fit != "contain" || v.Pad != "#11151b" || v.SampleAspectRatio != (RenderRational{1, 1}) || v.Opacity != 1 || v.Transform != "identity" || v.Transition != "none" {
			return bad()
		}
		if _, ok := visuals[v.UsageID]; ok {
			return bad()
		}
		visuals[v.UsageID] = v
	}
	for _, u := range p.Usages {
		s := sources[u.AssetID]
		ai, vi := -1, -1
		var channels int
		for _, st := range s.Streams {
			if st.Type == "audio" && (ai < 0 || st.Index < ai) {
				ai = st.Index
				channels = st.Channels
			}
			if st.Type == "video" && (vi < 0 || st.Index < vi) {
				vi = st.Index
			}
		}
		a, has := audio[u.UsageID]
		if has != (ai >= 0) || (has && a.StreamIndex != ai) {
			return bad()
		}
		if has {
			matrix := [][]float64{{1, 0}, {0, 1}}
			if channels == 1 {
				matrix = [][]float64{{1}, {1}}
			}
			if RenderDigest(a.ChannelMatrix) != RenderDigest(matrix) {
				return bad()
			}
		}
		v, has := visuals[u.UsageID]
		kind := tracks[u.TrackID].Kind
		if has != (vi >= 0 && (kind == "video" || kind == "image")) || (has && *v.StreamIndex != vi) {
			return bad()
		}
	}
	for _, v := range p.Placeholders {
		if o.Mode != "animatic" || !ValidID(v.UsageID) || v.Program.Timebase != 1000 || v.Program.StartTick < 0 || v.Program.EndTick <= v.Program.StartTick || v.Program.EndTick > o.ProgramDurationTick {
			return bad()
		}
		if _, ok := usages[v.UsageID]; ok {
			return bad()
		}
	}
	captions := map[string]bool{}
	for _, v := range p.Captions {
		if !ValidID(v.ID) || captions[v.ID] || v.Revision < 1 || v.Timebase != 1000 || v.StartTick < 0 || v.EndTick <= v.StartTick || v.EndTick > o.OutputDurationTick || v.Style == nil || v.Style.Validate() != nil || ValidateStyledCaption(v.Text, v.StartTick, v.EndTick) != nil || v.SourceAnchor == nil {
			return bad()
		}
		captions[v.ID] = true
	}
	return nil
}
