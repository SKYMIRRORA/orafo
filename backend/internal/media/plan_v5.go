package media

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"orafo/internal/domain"
)

const PlanWorkflowNameV5 = "orafo.media.export.plan.v5"
const PlanTaskQueueV5 = "orafo-media-plan-v5"

func (c *PlanCompiler) ProfileV5(ctx context.Context) (domain.RenderExecutionProfileV5, error) {
	c.mu.Lock()
	cached := c.profileV5
	c.mu.Unlock()
	if cached.Digest != "" {
		return cached, nil
	}
	base, err := c.ProfileV4(ctx)
	if err != nil {
		return cached, err
	}
	check, done := context.WithTimeout(ctx, 5*time.Second)
	defer done()
	for filter, required := range map[string][]string{"scale": {"eval", "frame", "lanczos"}, "overlay": {"eval", "frame", "straight", "repeatlast"}} {
		b, e := probeCommand(check, env("ORAFO_FFMPEG", "ffmpeg"), "-hide_banner", "-h", "filter="+filter)
		if e != nil {
			return cached, domain.E("render_plan_unavailable", "固定图片运动执行器不可用")
		}
		for _, word := range required {
			if !strings.Contains(string(b), word) {
				return cached, domain.E("render_plan_unavailable", "执行器不支持固定图片运动策略")
			}
		}
	}
	base.ID, base.RendererVersion, base.ProbeSchemaVersion = domain.RenderProfileIDV5, domain.RenderEngineVersionV5, 5
	p := domain.RenderExecutionProfileV5{RenderExecutionProfile: base, MotionSamplingPolicy: domain.PictureMotionSamplingPolicy, MotionExecutor: domain.PictureMotionExecutorV1, MotionPixelPolicy: domain.PictureMotionPixelPolicyV1, MaxMotionSamples: domain.MaxPictureMotionSamples, MaxMotionGraphBytes: domain.MaxPictureMotionGraphBytes}
	p.Digest = domain.RenderProfileDigestV5(p)
	c.mu.Lock()
	c.profileV5 = p
	c.mu.Unlock()
	return p, nil
}

func (c *PlanCompiler) CompileV5(ctx context.Context, snap domain.Snapshot, opt Options, resolve PlanResolver) (domain.RenderPlanV5, error) {
	ctx, done := context.WithTimeout(ctx, 20*time.Second)
	defer done()
	var zero domain.RenderPlanV5
	visuals, motions := map[string]*domain.ClipVisual{}, map[string]*domain.ClipPictureMotion{}
	var sampleCount int64
	for _, row := range snap.Clips {
		id := domain.String(row, "id")
		if row["visual"] != nil {
			v, e := domain.ClipVisualFrom(row["visual"])
			if e != nil {
				return zero, e
			}
			visuals[id] = v
		}
		m, e := domain.ClipPictureMotionFrom(row["pictureMotion"])
		if e != nil {
			return zero, e
		}
		if m == nil {
			continue
		}
		if e = domain.ValidateClipPictureMotionForClip(snap, row); e != nil {
			return zero, e
		}
		f0, f1, e := domain.ClipPictureMotionFrameRange(int64(domain.Number(row, "startTick")), int64(domain.Number(row, "durationTick")), m)
		if e != nil {
			return zero, e
		}
		sampleCount += f1 - f0
		if e = domain.ValidatePictureMotionBudget(sampleCount, 0); e != nil {
			return zero, e
		}
		motions[id] = m
	}
	if len(motions) == 0 {
		return zero, planError("", "没有图片运动，请继续使用原v2/v3/v4计划")
	}
	checked := map[string]bool{}
	strictResolve := func(ctx context.Context, s domain.RenderSource) (string, error) {
		file, e := resolve(ctx, s)
		if e != nil {
			return "", e
		}
		if !checked[s.AssetID] {
			if e = verifyPlanSourceV5(ctx, s, file); e != nil {
				return "", e
			}
			if e = probeIdentityV3(ctx, file, s.MIMEType); e != nil {
				return "", e
			}
			checked[s.AssetID] = true
		}
		return file, nil
	}
	// The unchanged private timing/audio basis consumes the original full
	// snapshot: its digest includes pictureMotion, never a stripped projection.
	base, e := c.compileBasisWithAudioFades(ctx, snap, opt, strictResolve, true)
	if e != nil {
		return zero, e
	}
	p := domain.RenderPlanV5{SchemaVersion: 5, CompilerVersion: domain.RenderCompilerVersionV5, Scope: base.Scope, Output: base.Output, Tracks: base.Tracks, Sources: append([]domain.RenderSource{}, base.Sources...), Usages: base.Usages, Visuals: []domain.RenderVisualV5{}, Audio: domain.RenderAudioV4FromBasis(base.Audio), Captions: base.Captions, Fonts: base.Fonts, Placeholders: base.Placeholders, Capabilities: domain.RenderCapabilities{AudioPreview: "server-proxy", VisualPreview: "server-program-proxy", FullPreviewExportParity: true}}
	p.ExecutionProfile, e = c.ProfileV5(ctx)
	if e != nil {
		return zero, e
	}
	for i := range p.Sources {
		p.Sources[i].ProbeDigest = domain.RenderProbeDigestV5(p.Sources[i])
	}
	sources, usages := map[string]domain.RenderSource{}, map[string]domain.RenderUsage{}
	for _, s := range p.Sources {
		sources[s.AssetID] = s
	}
	for _, u := range p.Usages {
		usages[u.UsageID] = u
	}
	foundVisual, foundMotion := 0, 0
	for _, v := range base.Visuals {
		out := domain.RenderVisualV5{UsageID: v.UsageID, StreamIndex: v.StreamIndex, ZOrder: v.ZOrder, FrameStart: v.FrameStart, FrameEndExclusive: v.FrameEndExclusive, LayerMode: domain.RenderLegacyLayerV5}
		if visual := visuals[v.UsageID]; visual != nil {
			foundVisual++
			out.Visual = visual
			if motion := motions[v.UsageID]; motion != nil {
				foundMotion++
				out.LayerMode = domain.RenderMotionLayerV5
				out.PictureMotion = motion
				in, err := domain.RenderMotionSampleInputV5(p, out)
				if err != nil {
					return zero, err
				}
				meta, err := domain.WalkClipPictureMotionSamples(in, func(domain.ClipPictureMotionSample) error { return ctx.Err() })
				if err != nil {
					return zero, err
				}
				out.MotionSampling = &meta
			} else {
				out.LayerMode = domain.RenderStaticLayerV5
				s := sources[usages[v.UsageID].AssetID]
				width, height := 0, 0
				for _, st := range s.Streams {
					if v.StreamIndex != nil && st.Index == *v.StreamIndex {
						width, height = st.Width, st.Height
					}
				}
				g, err := domain.ResolveClipVisualGeometry(*visual, width, height, p.Output.Width, p.Output.Height)
				if err != nil {
					return zero, err
				}
				out.Geometry = &g
			}
		}
		p.Visuals = append(p.Visuals, out)
	}
	if foundVisual != len(visuals) || foundMotion != len(motions) {
		return zero, planError("", "计划不得遗漏显式画面或图片运动使用位置")
	}
	hasFades := false
	for _, r := range snap.Clips {
		if r["audioFades"] != nil {
			hasFades = true
			break
		}
	}
	if hasFades {
		audio := domain.RenderPlanAudioProjectionV5(p)
		if e = compileAudioFadesV4(snap, &audio); e != nil {
			return zero, e
		}
		p.Audio = audio.Audio
	}
	p.PlanDigest = domain.RenderPlanDigestV5(p)
	if e = domain.ValidateRenderPlanIdentityV5(p); e != nil {
		return zero, e
	}
	if e = domain.ValidateRenderSnapshotV5(snap, p); e != nil {
		return zero, e
	}
	// The complete graph is produced by the same pure builder used at execution.
	inputs := map[string]int{}
	for i, u := range p.Usages {
		inputs[u.UsageID] = i
	}
	if _, e = buildProgramGraphV5(ctx, p, inputs); e != nil {
		return zero, e
	}
	raw, e := json.Marshal(p)
	if e != nil || len(raw) > 2<<20 {
		return zero, domain.E("render_plan_limit", "完整v5计划超过2MiB")
	}
	return p, ctx.Err()
}
