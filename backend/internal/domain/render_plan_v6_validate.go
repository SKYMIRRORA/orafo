package domain

import "sort"

func ValidateRenderPlanIdentityV6(p RenderPlanV6) error {
	bad := func() error {
		return E("render_plan_unsupported", "v6包装计划、原图层或固定Canvas依据不一致")
	}
	f, c := p.ExecutionProfile, p.ExecutionProfile.GraphicCanvas
	if p.SchemaVersion != 6 || p.CompilerVersion != RenderCompilerVersionV6 || f.ID != RenderProfileIDV6 || f.RendererVersion != RenderEngineVersionV6 || f.ProbeSchemaVersion != 6 || f.Digest != RenderProfileDigestV6(f) || f.GraphicMotionModel != GraphicMotionModelV1 || f.GraphicPixelPolicy != GraphicPixelPolicyV6 || !ValidSHA256(p.PlanDigest) || p.PlanDigest != RenderPlanDigestV6(p) || c.SchemaVersion != 1 || !SupportedGraphicCanvasRendererV6(c.RendererVersion) || !ValidSHA256(c.Digest) || !ValidSHA256(c.BaseProfileDigest) || !ValidSHA256(c.ModuleSHA256) || c.NodeVersion == "" || c.BrowserVersion == "" || len(c.Fonts) != 2 || len(p.Graphics) == 0 || len(p.Graphics) > 32 || p.Layers == nil || len(p.Usages)+len(p.Graphics)+len(p.Placeholders) > 150 {
		return bad()
	}
	fonts := map[string]bool{}
	for _, font := range c.Fonts {
		if (font.ID != "noto-sans-sc-v1" && font.ID != "noto-serif-sc-v1") || fonts[font.ID] || !ValidSHA256(font.SHA256) {
			return bad()
		}
		fonts[font.ID] = true
	}
	// Validate the unchanged media/audio relationships using a private projection.
	// This normalized value never leaves this function or enters an old executor.
	q := RenderPlanCommonV6(p)
	q.SchemaVersion, q.CompilerVersion = 5, RenderCompilerVersionV5
	q.ExecutionProfile.ID, q.ExecutionProfile.RendererVersion, q.ExecutionProfile.ProbeSchemaVersion = RenderProfileIDV5, RenderEngineVersionV5, 5
	q.ExecutionProfile.Digest = RenderProfileDigestV5(q.ExecutionProfile)
	q.Sources = append([]RenderSource{}, p.Sources...)
	for i, s := range p.Sources {
		if s.ProbeDigest != RenderProbeDigestV6(s) {
			return bad()
		}
		q.Sources[i].ProbeDigest = RenderProbeDigestV5(s)
	}
	q.PlanDigest = RenderPlanDigestV5(q)
	if err := validateRenderVisualIdentityV5(q, false); err != nil {
		return err
	}
	tracks := map[string]RenderTrack{}
	for _, t := range p.Tracks {
		tracks[t.ID] = t
	}
	sources := map[string]RenderSource{}
	for _, s := range p.Sources {
		sources[s.AssetID] = s
	}
	seen := map[string]bool{}
	type layerOrder struct {
		ref   RenderLayerV6
		order int64
		track string
		start int64
	}
	order := []layerOrder{}
	usages := map[string]RenderUsage{}
	for _, u := range p.Usages {
		usages[u.UsageID] = u
		seen[u.UsageID] = true
	}
	for _, v := range p.Visuals {
		u := usages[v.UsageID]
		order = append(order, layerOrder{RenderLayerV6{"media", v.UsageID}, tracks[u.TrackID].Order, u.TrackID, u.Program.StartTick})
	}
	var pixels int64
	for _, g := range p.Graphics {
		t, ok := tracks[g.TrackID]
		if !ok || (t.Kind != "video" && t.Kind != "image") || g.TrackRevision != t.Revision || !ValidProjectRecipeID(g.UsageID) || g.UsageRevision < 1 || seen[g.UsageID] || g.Graphic.Validate() != nil || g.Graphic.Resolution.State != "resolved" || g.Program.Timebase != 1000 || g.Program.StartTick != g.Graphic.Resolution.StartTick || g.Program.EndTick-g.Program.StartTick != g.Graphic.Timing.DurationTick || g.Program.EndTick > p.Output.ProgramDurationTick || g.FrameStart != (g.Program.StartTick+39)/40 || g.FrameEndExclusive != (g.Program.EndTick+39)/40 {
			return bad()
		}
		seen[g.UsageID] = true
		r := g.Raster
		board := g.Graphic.Design.Document
		if !ValidSHA256(r.InputDigest) || !ValidSHA256(r.SHA256) || r.Bytes <= 0 || r.Bytes > 100<<20 || r.Width != board.Width || r.Height != board.Height || r.Width*p.Output.Height != r.Height*p.Output.Width {
			return bad()
		}
		pixels += int64(r.Width) * int64(r.Height)
		if pixels > 64<<20 {
			return E("render_plan_limit", "包装图层总栅格超过执行预算")
		}
		for _, l := range board.Elements {
			if l.AssetID != nil {
				s, ok := sources[*l.AssetID]
				if !ok || s.Image == nil || !s.Image.Static || (s.MIMEType != "image/png" && s.MIMEType != "image/jpeg") {
					return bad()
				}
			}
		}
		order = append(order, layerOrder{RenderLayerV6{"graphic", g.UsageID}, t.Order, g.TrackID, g.Program.StartTick})
	}
	sort.Slice(order, func(i, j int) bool {
		a, b := order[i], order[j]
		if a.order != b.order {
			return a.order < b.order
		}
		if a.track != b.track {
			return a.track < b.track
		}
		if a.ref.Kind != b.ref.Kind {
			return a.ref.Kind == "media"
		}
		if a.start != b.start {
			return a.start < b.start
		}
		return a.ref.UsageID < b.ref.UsageID
	})
	if len(order) != len(p.Layers) {
		return bad()
	}
	for i, l := range order {
		if l.ref != p.Layers[i] {
			return bad()
		}
	}
	return nil
}

func ValidateRenderSnapshotV6(snapshot Snapshot, p RenderPlanV6) error {
	bad := func() error {
		return E("render_plan_unsupported", "v6包装计划与接受快照的完整图层版本不同")
	}
	if err := ValidateRenderSnapshotV5(snapshot, RenderPlanCommonV6(p)); err != nil {
		return err
	}
	clips := map[string]Row{}
	for _, row := range snapshot.Clips {
		clips[String(row, "id")] = row
	}
	seen := map[string]bool{}
	for _, g := range p.Graphics {
		row, ok := clips[g.UsageID]
		if !ok || String(row, "kind") != "graphic" || Number(row, "revision") != float64(g.UsageRevision) || String(row, "trackId") != g.TrackID || String(row, "entityId") != g.Graphic.Design.EntityID || String(row, "timelineId") != p.Scope.TimelineID || Number(row, "startTick") != float64(g.Program.StartTick) || Number(row, "durationTick") != float64(g.Graphic.Timing.DurationTick) || Number(row, "timebase") != 1000 || Number(row, "sourceTimebase") != 1000 || Number(row, "sourceInTick") != 0 || Number(row, "volume") != 0 || String(row, "takeId") != "" || row["visual"] != nil || row["pictureMotion"] != nil || row["audioFades"] != nil {
			return bad()
		}
		graphic, err := GraphicClipFrom(row["graphic"])
		if err != nil || graphic == nil || RenderDigest(*graphic) != RenderDigest(g.Graphic) {
			return bad()
		}
		rate := DecodeRow(row["playbackRate"])
		if Number(rate, "numerator") != 1 || Number(rate, "denominator") != 1 || len(rate) != 2 {
			return bad()
		}
		seen[g.UsageID] = true
	}
	for _, row := range snapshot.Clips {
		if String(row, "kind") == "graphic" && !seen[String(row, "id")] {
			return bad()
		}
	}
	return nil
}
