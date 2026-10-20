package domain

func ValidateRenderAudioV5(p RenderPlanV5) error {
	a := p.Audio
	if a.PolicyVersion != RenderAudioPolicyVersionV4 || a.EnvelopeEngine != RenderAudioEnvelopeEngineV4 || a.PolicyDigest != RenderAudioDigestV4(a) || a.Contributors == nil {
		return E("render_plan_unsupported", "v5固定声音策略或包络版本无效")
	}
	for _, c := range a.Contributors {
		if c.Envelope != nil {
			return ValidateRenderAudioV4(RenderPlanAudioProjectionV5(p))
		}
	}
	// A V5 image motion need not have an audio envelope. The unchanged V2
	// relationship checker below still verifies the full common audio bus.
	return nil
}

func ValidateRenderPlanIdentityV5(p RenderPlanV5) error {
	return validateRenderVisualIdentityV5(p, true)
}

// Private V6 common visual validation; never an acceptance or execution entrypoint.
func validateRenderVisualIdentityV5(p RenderPlanV5, requireMotion bool) error {
	bad := func() error {
		return E("render_plan_unsupported", "v5图片运动计划的版本、固定采样或来源关系无效")
	}
	f := p.ExecutionProfile
	if p.SchemaVersion != 5 || p.CompilerVersion != RenderCompilerVersionV5 || f.ID != RenderProfileIDV5 || f.RendererVersion != RenderEngineVersionV5 || f.ProbeSchemaVersion != 5 || f.MotionSamplingPolicy != PictureMotionSamplingPolicy || f.MotionExecutor != PictureMotionExecutorV1 || f.MotionPixelPolicy != PictureMotionPixelPolicyV1 || f.MaxMotionSamples != MaxPictureMotionSamples || f.MaxMotionGraphBytes != MaxPictureMotionGraphBytes || f.Digest != RenderProfileDigestV5(f) || !ValidSHA256(p.PlanDigest) || p.PlanDigest != RenderPlanDigestV5(p) || p.Visuals == nil {
		return bad()
	}
	q := RenderPlanBasisV5(p)
	q.SchemaVersion, q.CompilerVersion = 2, RenderCompilerVersion
	q.ExecutionProfile.ID, q.ExecutionProfile.RendererVersion, q.ExecutionProfile.ProbeSchemaVersion = "ffmpeg-timeline-v2", RenderEngineVersion, 1
	q.ExecutionProfile.Digest = RenderProfileDigest(q.ExecutionProfile)
	q.Sources = append([]RenderSource{}, p.Sources...)
	for i, s := range p.Sources {
		if s.ProbeDigest != RenderProbeDigestV5(s) {
			return bad()
		}
		if s.Image != nil {
			if len(s.Streams) != 1 || s.Streams[0].Type != "video" || s.Streams[0].Width != s.Image.Width || s.Streams[0].Height != s.Image.Height || (s.MIMEType != "image/png" && s.MIMEType != "image/jpeg") || (s.MIMEType == "image/png" && (s.Image.Format != "png" || s.Streams[0].Codec != "png")) || (s.MIMEType == "image/jpeg" && (s.Image.Format != "jpeg" || s.Streams[0].Codec != "mjpeg")) {
				return bad()
			}
		}
		q.Sources[i].ProbeDigest = RenderDigest(struct {
			Streams []RenderStream
			Image   *RenderImage
		}{Streams: s.Streams, Image: s.Image})
	}
	var sampleCount int64
	motions := 0
	for _, v := range p.Visuals {
		q.Visuals = append(q.Visuals, RenderVisual{UsageID: v.UsageID, StreamIndex: v.StreamIndex, ZOrder: v.ZOrder, FrameStart: v.FrameStart, FrameEndExclusive: v.FrameEndExclusive, Fit: "contain", Pad: "#11151b", SampleAspectRatio: RenderRational{Numerator: 1, Denominator: 1}, Opacity: 1, Transform: "identity", Transition: "none"})
		if v.LayerMode == RenderMotionLayerV5 {
			if v.FrameStart < 0 || v.FrameEndExclusive < v.FrameStart || v.FrameEndExclusive > 90000 {
				return bad()
			}
			sampleCount += v.FrameEndExclusive - v.FrameStart
			if err := ValidatePictureMotionBudget(sampleCount, 0); err != nil {
				return err
			}
			motions++
		}
	}
	if requireMotion && motions == 0 {
		return E("render_plan_unsupported", "没有图片运动，请继续使用原v2/v3/v4计划")
	}
	if err := ValidateRenderAudioV5(p); err != nil {
		return err
	}
	q.Audio.PolicyVersion = RenderAudioPolicyVersion
	q.Audio.PolicyDigest = RenderAudioDigest(q.Audio)
	q.PlanDigest = RenderPlanDigest(q)
	if err := ValidateRenderPlanIdentity(q); err != nil {
		return err
	}
	usages, sources := map[string]RenderUsage{}, map[string]RenderSource{}
	for _, u := range p.Usages {
		usages[u.UsageID] = u
	}
	for _, s := range p.Sources {
		sources[s.AssetID] = s
	}
	var rasterPixels int64
	for _, v := range p.Visuals {
		u := usages[v.UsageID]
		source := sources[u.AssetID]
		width, height := 0, 0
		for _, st := range source.Streams {
			if v.StreamIndex != nil && st.Index == *v.StreamIndex && st.Type == "video" {
				width, height = st.Width, st.Height
			}
		}
		if width < 1 || height < 1 || width > 16384 || height > 16384 || int64(width)*int64(height) > 32<<20 {
			return E("render_plan_limit", "v5来源栅格超过执行预算")
		}
		switch v.LayerMode {
		case RenderLegacyLayerV5:
			if v.Visual != nil || v.Geometry != nil || v.PictureMotion != nil || v.MotionSampling != nil {
				return bad()
			}
			rasterPixels += int64(p.Output.Width) * int64(p.Output.Height)
		case RenderStaticLayerV5:
			if v.Visual == nil || v.Geometry == nil || v.PictureMotion != nil || v.MotionSampling != nil {
				return bad()
			}
			g, err := ResolveClipVisualGeometry(*v.Visual, width, height, p.Output.Width, p.Output.Height)
			if err != nil || g != *v.Geometry {
				return bad()
			}
			if g.ScaledPixels.Width > 16384 || g.ScaledPixels.Height > 16384 || int64(g.ScaledPixels.Width)*int64(g.ScaledPixels.Height) > 16<<20 {
				return E("render_plan_limit", "v5静态层栅格超过执行预算")
			}
			rasterPixels += int64(g.ScaledPixels.Width) * int64(g.ScaledPixels.Height)
		case RenderMotionLayerV5:
			if v.Visual == nil || v.Geometry != nil || v.PictureMotion == nil || v.MotionSampling == nil {
				return bad()
			}
			in, err := RenderMotionSampleInputV5(p, v)
			if err != nil {
				return err
			}
			var peak int64
			meta, err := WalkClipPictureMotionSamples(in, func(s ClipPictureMotionSample) error {
				pixels := int64(s.Geometry.ScaledPixels.Width) * int64(s.Geometry.ScaledPixels.Height)
				if pixels > peak {
					peak = pixels
				}
				return nil
			})
			if err != nil {
				return err
			}
			if meta != *v.MotionSampling || meta.SampleCount != v.FrameEndExclusive-v.FrameStart {
				return bad()
			}
			rasterPixels += peak
		default:
			return bad()
		}
		if rasterPixels > 64<<20 {
			return E("render_plan_limit", "v5图层峰值总栅格超过执行预算")
		}
	}
	return nil
}

// RenderMotionSampleInputV5 resolves immutable typed plan relationships. The
// complete plan must also pass ValidateRenderPlanIdentityV5 before execution.
func RenderMotionSampleInputV5(p RenderPlanV5, v RenderVisualV5) (ClipPictureMotionSampleInput, error) {
	var zero ClipPictureMotionSampleInput
	bad := func() (ClipPictureMotionSampleInput, error) {
		return zero, E("render_plan_unsupported", "v5运动来源或窗口不支持")
	}
	if v.LayerMode != RenderMotionLayerV5 || v.Visual == nil || v.PictureMotion == nil || v.StreamIndex == nil {
		return bad()
	}
	var u *RenderUsage
	for i := range p.Usages {
		if p.Usages[i].UsageID == v.UsageID {
			if u != nil {
				return bad()
			}
			u = &p.Usages[i]
		}
	}
	if u == nil || u.PlaybackRate != (RenderRational{Numerator: 1, Denominator: 1}) {
		return bad()
	}
	var source *RenderSource
	for i := range p.Sources {
		if p.Sources[i].AssetID == u.AssetID {
			if source != nil {
				return bad()
			}
			source = &p.Sources[i]
		}
	}
	if source == nil || source.Image == nil || (source.MIMEType != "image/png" && source.MIMEType != "image/jpeg") {
		return bad()
	}
	width, height := 0, 0
	for _, s := range source.Streams {
		if s.Index == *v.StreamIndex && s.Type == "video" {
			width, height = s.Width, s.Height
		}
	}
	f0, f1, err := ClipPictureMotionFrameRange(u.Program.StartTick, u.Program.EndTick-u.Program.StartTick, v.PictureMotion)
	if err != nil {
		return zero, err
	}
	if f0 != v.FrameStart || f1 != v.FrameEndExclusive {
		return bad()
	}
	return ClipPictureMotionSampleInput{Visual: *v.Visual, Motion: *v.PictureMotion, SourceWidth: width, SourceHeight: height, OutputWidth: p.Output.Width, OutputHeight: p.Output.Height, StartTick: u.Program.StartTick, DurationTick: u.Program.EndTick - u.Program.StartTick}, nil
}

func ValidateRenderSnapshotV5(snapshot Snapshot, p RenderPlanV5) error {
	bad := func() error { return E("render_plan_unsupported", "v5计划与接受的原始快照不一致") }
	digest, err := RenderSnapshotDigest(snapshot)
	if err != nil || digest != p.Scope.SnapshotDigest {
		return bad()
	}
	clips := map[string]Row{}
	for _, r := range snapshot.Clips {
		id := String(r, "id")
		if _, ok := clips[id]; ok {
			return bad()
		}
		clips[id] = r
	}
	matched := map[string]bool{}
	for _, v := range p.Visuals {
		row, ok := clips[v.UsageID]
		if !ok || matched[v.UsageID] {
			return bad()
		}
		visual, err := ClipVisualFrom(row["visual"])
		if err != nil {
			return err
		}
		motion, err := ClipPictureMotionFrom(row["pictureMotion"])
		if err != nil {
			return err
		}
		if motion != nil {
			if err = ValidateClipPictureMotionForClip(snapshot, row); err != nil {
				return err
			}
			if v.LayerMode != RenderMotionLayerV5 || v.Visual == nil || visual == nil || *v.Visual != *visual || v.PictureMotion == nil || *v.PictureMotion != *motion {
				return bad()
			}
		} else if visual != nil {
			if v.LayerMode != RenderStaticLayerV5 || v.Visual == nil || *v.Visual != *visual || v.PictureMotion != nil {
				return bad()
			}
		} else if v.LayerMode != RenderLegacyLayerV5 || v.Visual != nil || v.PictureMotion != nil {
			return bad()
		}
		matched[v.UsageID] = true
	}
	for id, row := range clips {
		if (row["visual"] != nil || row["pictureMotion"] != nil) && !matched[id] {
			return bad()
		}
	}
	// V4 snapshot validation starts with V4 visual modes. Use a private static
	// intent projection solely to reuse its unchanged audio envelope comparison.
	audio := RenderPlanAudioProjectionV5(p)
	for _, v := range p.Visuals {
		mode := RenderLegacyLayerV4
		if v.Visual != nil {
			mode = RenderStaticLayerV4
		}
		audio.Visuals = append(audio.Visuals, RenderVisualV4{UsageID: v.UsageID, StreamIndex: v.StreamIndex, ZOrder: v.ZOrder, FrameStart: v.FrameStart, FrameEndExclusive: v.FrameEndExclusive, LayerMode: mode, Visual: v.Visual, Geometry: v.Geometry})
	}
	return ValidateRenderSnapshotV4(snapshot, audio)
}
