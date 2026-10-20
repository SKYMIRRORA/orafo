package media

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/domain"
	"time"
)

func (c *PlanCompiler) ProfileV3(ctx context.Context) (domain.RenderExecutionProfile, error) {
	p, e := c.Profile(ctx)
	if e != nil {
		return p, e
	}
	p.ID = domain.RenderProfileIDV3
	p.RendererVersion = domain.RenderEngineVersionV3
	p.ProbeSchemaVersion = 3
	p.Digest = domain.RenderProfileDigest(p)
	return p, nil
}
func (c *PlanCompiler) CompileV3(ctx context.Context, snap domain.Snapshot, opt Options, resolve PlanResolver) (domain.RenderPlanV3, error) {
	if err := domain.ValidateLegacyRenderPictureMotionSnapshot(snap); err != nil {
		return domain.RenderPlanV3{}, err
	}
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	var zero domain.RenderPlanV3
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
	if len(settings) == 0 {
		return zero, planError("", "没有显式静态画面设置，请使用 v2 计划")
	}
	// Probe v3 identity facts before the shared compiler is permitted to consume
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
	base, e := c.compileBasis(ctx, snap, opt, strictResolve)
	if e != nil {
		return zero, e
	}
	p := domain.RenderPlanV3FromBasis(base)
	p.ExecutionProfile, e = c.ProfileV3(ctx)
	if e != nil {
		return zero, e
	}
	p.Sources = append([]domain.RenderSource{}, base.Sources...)
	for i := range p.Sources {
		p.Sources[i].ProbeDigest = domain.RenderProbeDigestV3(p.Sources[i])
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
		out := domain.RenderVisualV3{UsageID: v.UsageID, StreamIndex: v.StreamIndex, ZOrder: v.ZOrder, FrameStart: v.FrameStart, FrameEndExclusive: v.FrameEndExclusive, LayerMode: domain.RenderLegacyLayerV3}
		if visual := settings[v.UsageID]; visual != nil {
			found++
			out.LayerMode = domain.RenderStaticLayerV3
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
	p.Capabilities = domain.RenderCapabilities{AudioPreview: "server-proxy", VisualPreview: "server-program-proxy", FullPreviewExportParity: true}
	p.PlanDigest = domain.RenderPlanDigestV3(p)
	if e = domain.ValidateRenderPlanIdentityV3(p); e != nil {
		return zero, e
	}
	raw, e := json.Marshal(p)
	if e != nil || len(raw) > 2<<20 {
		return zero, domain.E("render_plan_limit", "完整 v3 计划超过 2 MiB")
	}
	return p, ctx.Err()
}

// V3 has an explicit, fail-closed direction policy. Do not rely on FFmpeg's
// implicit autorotation, incomplete display-matrix numbers or guessed SAR.
func probeIdentityV3(ctx context.Context, file, mime string) error {
	if e := imageDirectionV3(file, mime); e != nil {
		return e
	}
	ctx, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	raw, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), "-v", "error", "-show_streams", "-of", "json", file)
	if e != nil {
		return domain.E("render_plan_unavailable", "v3 原件方向探测未完成")
	}
	var result struct {
		Streams []struct {
			Type string            `json:"codec_type"`
			SAR  string            `json:"sample_aspect_ratio"`
			Side []json.RawMessage `json:"side_data_list"`
			Tags map[string]string `json:"tags"`
		} `json:"streams"`
	}
	if json.Unmarshal(raw, &result) != nil {
		return domain.E("render_plan_unavailable", "v3 原件方向结果无效")
	}
	for _, st := range result.Streams {
		if st.Type != "video" {
			continue
		}
		if st.SAR != "" && st.SAR != "N/A" && st.SAR != "0:1" && st.SAR != "1:1" {
			return planError("", "v3 暂不支持非方形采样像素")
		}
		for _, side := range st.Side {
			var v map[string]any
			if json.Unmarshal(side, &v) != nil {
				return planError("", "原件方向信息无法核验")
			}
			if fmt.Sprint(v["side_data_type"]) == "Display Matrix" || v["rotation"] != nil {
				return planError("", "v3 仅支持已确认的原始方向，不支持 Display Matrix")
			}
		}
		for key, value := range st.Tags {
			if (key == "rotate" || key == "orientation" || key == "Orientation") && value != "0" && value != "1" {
				return planError("", "v3 原件方向暂不支持")
			}
		}
	}
	return nil
}
