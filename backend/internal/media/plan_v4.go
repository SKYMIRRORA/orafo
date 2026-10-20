package media

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"time"
)

func (c *PlanCompiler) ProfileV4(ctx context.Context) (domain.RenderExecutionProfile, error) {
	c.mu.Lock()
	cached := c.profileV4
	c.mu.Unlock()
	if cached.Digest != "" {
		return cached, nil
	}
	p, e := c.Profile(ctx)
	if e != nil {
		return p, e
	}
	checkCtx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	help, e := probeCommand(checkCtx, env("ORAFO_FFMPEG", "ffmpeg"), "-hide_banner", "-h", "filter=aeval")
	if e != nil || !strings.Contains(string(help), "channel_layout") || !strings.Contains(string(help), "exprs") {
		return p, domain.E("render_plan_unavailable", "固定逐采样包络执行器不可用")
	}
	p.ID = domain.RenderProfileIDV4
	p.RendererVersion = domain.RenderEngineVersionV4
	p.ProbeSchemaVersion = 4
	p.Digest = domain.RenderProfileDigest(p)
	c.mu.Lock()
	c.profileV4 = p
	c.mu.Unlock()
	return p, nil
}
func (c *PlanCompiler) CompileV4(ctx context.Context, snap domain.Snapshot, opt Options, resolve PlanResolver) (domain.RenderPlanV4, error) {
	if err := domain.ValidateLegacyRenderPictureMotionSnapshot(snap); err != nil {
		return domain.RenderPlanV4{}, err
	}
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	var zero domain.RenderPlanV4
	settings := map[string]*domain.ClipVisual{}
	for _, clip := range snap.Clips {
		if clip["visual"] == nil {
			continue
		}
		v, e := domain.ClipVisualFrom(clip["visual"])
		if e != nil || v == nil {
			return zero, planError(domain.String(clip, "id"), "静态画面设置无效")
		}
		settings[domain.String(clip, "id")] = v
	}
	// Probe v4 identity facts before the shared compiler is permitted to consume
	// a source; the private resolver sees exactly the same immutable bytes.
	checked := map[string]bool{}
	strictResolve := func(ctx context.Context, s domain.RenderSource) (string, error) {
		file, e := resolve(ctx, s)
		if e != nil {
			return "", e
		}
		if !checked[s.AssetID] {
			if e = probeIdentityV3(ctx, file, s.MIMEType); e != nil {
				return "", e
			}
			checked[s.AssetID] = true
		}
		return file, nil
	}
	base, e := c.compileBasisWithAudioFades(ctx, snap, opt, strictResolve, true)
	if e != nil {
		return zero, e
	}
	p := domain.RenderPlanV4FromBasis(base)
	p.ExecutionProfile, e = c.ProfileV4(ctx)
	if e != nil {
		return zero, e
	}
	p.Sources = append([]domain.RenderSource{}, base.Sources...)
	for i := range p.Sources {
		p.Sources[i].ProbeDigest = domain.RenderProbeDigestV4(p.Sources[i])
	}
	sources := map[string]domain.RenderSource{}
	usages := map[string]domain.RenderUsage{}
	for _, s := range p.Sources {
		sources[s.AssetID] = s
	}
	for _, u := range p.Usages {
		usages[u.UsageID] = u
	}
	found := 0
	for _, v := range base.Visuals {
		out := domain.RenderVisualV4{UsageID: v.UsageID, StreamIndex: v.StreamIndex, ZOrder: v.ZOrder, FrameStart: v.FrameStart, FrameEndExclusive: v.FrameEndExclusive, LayerMode: domain.RenderLegacyLayerV4}
		if visual := settings[v.UsageID]; visual != nil {
			found++
			out.LayerMode = domain.RenderStaticLayerV4
			out.Visual = visual
			source := sources[usages[v.UsageID].AssetID]
			width, height := 0, 0
			for _, st := range source.Streams {
				if v.StreamIndex != nil && st.Index == *v.StreamIndex {
					width, height = st.Width, st.Height
				}
			}
			g, er := domain.ResolveClipVisualGeometry(*visual, width, height, p.Output.Width, p.Output.Height)
			if er != nil {
				return zero, er
			}
			out.Geometry = &g
		}
		p.Visuals = append(p.Visuals, out)
	}
	if found != len(settings) {
		return zero, planError("", "静态画面只能属于有真实图片/视频的画面轨片段")
	}
	if e = compileAudioFadesV4(snap, &p); e != nil {
		return zero, e
	}
	p.Capabilities = domain.RenderCapabilities{AudioPreview: "server-proxy", VisualPreview: "server-program-proxy", FullPreviewExportParity: true}
	p.PlanDigest = domain.RenderPlanDigestV4(p)
	if e = domain.ValidateRenderPlanIdentityV4(p); e != nil {
		return zero, e
	}
	raw, e := json.Marshal(p)
	if e != nil || len(raw) > 2<<20 {
		return zero, domain.E("render_plan_limit", "完整 v4 计划超过 2 MiB")
	}
	return p, ctx.Err()
}
