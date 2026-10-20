package media

import (
	"context"
	"orafo/internal/domain"
	"sort"
)

func (c *PlanCompiler) compileGraphicsV6(ctx context.Context, snap domain.Snapshot, p *domain.RenderPlanV6, resolve PlanResolver) error {
	tracks := map[string]domain.RenderTrack{}
	for _, t := range p.Tracks {
		tracks[t.ID] = t
	}
	assets, err := planRows(snap.Assets, snap.Project, true)
	if err != nil {
		return err
	}
	sources := map[string]bool{}
	for _, s := range p.Sources {
		sources[s.AssetID] = true
	}
	p.Graphics = []domain.RenderGraphicV6{}
	p.Layers = []domain.RenderLayerV6{}
	for _, row := range snap.Clips {
		if domain.String(row, "kind") != "graphic" {
			continue
		}
		g, err := domain.GraphicClipFrom(row["graphic"])
		if err != nil {
			return err
		}
		if g == nil {
			return planError(domain.String(row, "id"), "包装文档缺失")
		}
		if len(p.Graphics) >= 32 {
			return domain.E("render_plan_limit", "本次节目最多包含32个独立包装")
		}
		if g.Design.Document.Width*p.Output.Height != g.Design.Document.Height*p.Output.Width {
			return planError(domain.String(row, "id"), "包装画板与节目画幅不同，请在原图层编辑器明确调整，不能静默拉伸")
		}
		for _, l := range g.Design.Document.Elements {
			if l.AssetID != nil && !sources[*l.AssetID] {
				a, ok := assets[*l.AssetID]
				if !ok {
					return planError(domain.String(row, "id"), "包装原图片已不可用")
				}
				size, e := planInt(a, "size")
				if e != nil {
					return e
				}
				s := domain.RenderSource{AssetID: *l.AssetID, ProjectID: p.Scope.ProjectID, SHA256: domain.String(a, "sha256"), Size: size, MIMEType: domain.String(a, "mimeType")}
				if !domain.ValidSHA256(s.SHA256) || size <= 0 || size > 100<<20 {
					return planError(domain.String(row, "id"), "包装图片原件字节依据无效")
				}
				file, e := resolve(ctx, s)
				if e != nil {
					return e
				}
				streams, image, e := c.ProbeSource(ctx, "graphic-v6:"+p.Scope.WorkspaceID+":"+s.SHA256+":"+p.ExecutionProfile.FFprobeBuildDigest, file, s.MIMEType)
				if e != nil {
					return e
				}
				s.Streams, s.Image = streams, image
				s.ProbeDigest = domain.RenderProbeDigestV6(s)
				p.Sources = append(p.Sources, s)
				sources[s.AssetID] = true
			}
		}
		track := tracks[domain.String(row, "trackId")]
		next := domain.RenderGraphicV6{UsageID: domain.String(row, "id"), UsageRevision: int64(domain.Number(row, "revision")), TrackID: track.ID, TrackRevision: track.Revision, Program: domain.RenderTickRange{StartTick: g.Resolution.StartTick, EndTick: g.Resolution.StartTick + g.Timing.DurationTick, Timebase: 1000}, FrameStart: (g.Resolution.StartTick + 39) / 40, FrameEndExclusive: (g.Resolution.StartTick + g.Timing.DurationTick + 39) / 40, Graphic: *g}
		result, e := renderGraphicCanvasV6(ctx, next, p.ExecutionProfile, p.Sources, resolve)
		if e != nil {
			return e
		}
		next.Raster = domain.GraphicRasterProofV6{InputDigest: result.InputDigest, SHA256: result.SHA256, Bytes: result.Bytes, Width: result.Width, Height: result.Height}
		p.Graphics = append(p.Graphics, next)
	}
	if len(p.Graphics) == 0 {
		return planError("", "没有动态包装，请使用原v2至v5计划")
	}
	if len(p.Sources) > PlanLimits.MaxProbeCount {
		return domain.E("render_plan_limit", "包装和媒体原件总数超过探测预算")
	}
	var total int64
	for _, s := range p.Sources {
		total += s.Size
	}
	if total > PlanLimits.MaxSourceBytes {
		return domain.E("render_plan_limit", "包装和媒体原件超过总字节预算")
	}
	sort.Slice(p.Sources, func(i, j int) bool { return p.Sources[i].AssetID < p.Sources[j].AssetID })
	type ordered struct {
		layer domain.RenderLayerV6
		order int64
		track string
		start int64
	}
	all := []ordered{}
	usages := map[string]domain.RenderUsage{}
	for _, u := range p.Usages {
		usages[u.UsageID] = u
	}
	for _, v := range p.Visuals {
		u := usages[v.UsageID]
		all = append(all, ordered{domain.RenderLayerV6{Kind: "media", UsageID: v.UsageID}, tracks[u.TrackID].Order, u.TrackID, u.Program.StartTick})
	}
	for _, g := range p.Graphics {
		all = append(all, ordered{domain.RenderLayerV6{Kind: "graphic", UsageID: g.UsageID}, tracks[g.TrackID].Order, g.TrackID, g.Program.StartTick})
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.order != b.order {
			return a.order < b.order
		}
		if a.track != b.track {
			return a.track < b.track
		}
		// Packaging belongs above the footage on its own track even when a
		// later shot starts under an already-visible title. Track order still
		// takes precedence, so an explicitly higher track remains above it.
		if a.layer.Kind != b.layer.Kind {
			return a.layer.Kind == "media"
		}
		if a.start != b.start {
			return a.start < b.start
		}
		return a.layer.UsageID < b.layer.UsageID
	})
	for _, v := range all {
		p.Layers = append(p.Layers, v.layer)
	}
	return nil
}
