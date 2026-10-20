package media

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"time"
)

const PlanWorkflowNameV6 = "orafo.media.export.plan.v6"
const PlanTaskQueueV6 = "orafo-media-plan-v6"

func (c *PlanCompiler) ProfileV6(ctx context.Context) (domain.RenderExecutionProfileV6, error) {
	var zero domain.RenderExecutionProfileV6
	base, err := c.ProfileV5(ctx)
	if err != nil {
		return zero, err
	}
	_, canvas, err := graphicRendererV6(ctx)
	if err != nil {
		return zero, err
	}
	return renderExecutionProfileV6(base, canvas), nil
}

// Execution is selected by the accepted profile, independently of the default
// used for new compilation. Old V6 profiles keep their exact serialized digest.
func (c *PlanCompiler) acceptedProfileV6(ctx context.Context, expected domain.GraphicCanvasProfileV6) (domain.RenderExecutionProfileV6, error) {
	base, err := c.ProfileV5(ctx)
	if err != nil {
		return domain.RenderExecutionProfileV6{}, err
	}
	_, canvas, err := graphicRendererForAcceptedV6(ctx, expected)
	if err != nil {
		return domain.RenderExecutionProfileV6{}, err
	}
	return renderExecutionProfileV6(base, canvas), nil
}

func renderExecutionProfileV6(base domain.RenderExecutionProfileV5, canvas domain.GraphicCanvasProfileV6) domain.RenderExecutionProfileV6 {
	base.ID, base.RendererVersion, base.ProbeSchemaVersion = domain.RenderProfileIDV6, domain.RenderEngineVersionV6, 6
	p := domain.RenderExecutionProfileV6{RenderExecutionProfileV5: base, GraphicMotionModel: domain.GraphicMotionModelV1, GraphicPixelPolicy: domain.GraphicPixelPolicyV6, GraphicCanvas: canvas}
	p.Digest = domain.RenderProfileDigestV6(p)
	return p
}

func (c *PlanCompiler) CompileV6(ctx context.Context, snap domain.Snapshot, opt Options, resolve PlanResolver) (domain.RenderPlanV6, error) {
	ctx, done := context.WithTimeout(ctx, 120*time.Second)
	defer done()
	var zero domain.RenderPlanV6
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
	base, e := c.compileTimingBasis(ctx, snap, opt, strictResolve, true, true)
	if e != nil {
		return zero, e
	}
	p := domain.RenderPlanV6{SchemaVersion: 6, CompilerVersion: domain.RenderCompilerVersionV6, Scope: base.Scope, Output: base.Output, Tracks: base.Tracks, Sources: append([]domain.RenderSource{}, base.Sources...), Usages: base.Usages, Visuals: []domain.RenderVisualV5{}, Audio: domain.RenderAudioV4FromBasis(base.Audio), Captions: base.Captions, Fonts: base.Fonts, Placeholders: base.Placeholders, Capabilities: domain.RenderCapabilities{AudioPreview: "server-proxy", VisualPreview: "server-program-proxy", FullPreviewExportParity: true}}
	p.ExecutionProfile, e = c.ProfileV6(ctx)
	if e != nil {
		return zero, e
	}
	for i := range p.Sources {
		p.Sources[i].ProbeDigest = domain.RenderProbeDigestV6(p.Sources[i])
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
				in, err := domain.RenderMotionSampleInputV5(domain.RenderPlanCommonV6(p), out)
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
		audio := domain.RenderPlanAudioProjectionV6(p)
		if e = compileAudioFadesV4(snap, &audio); e != nil {
			return zero, e
		}
		p.Audio = audio.Audio
	}
	if e = c.compileGraphicsV6(ctx, snap, &p, strictResolve); e != nil {
		return zero, e
	}
	p.PlanDigest = domain.RenderPlanDigestV6(p)
	if e = domain.ValidateRenderPlanIdentityV6(p); e != nil {
		return zero, e
	}
	if e = domain.ValidateRenderSnapshotV6(snap, p); e != nil {
		return zero, e
	}
	// The complete graph is produced by the same pure builder used at execution.
	inputs := map[string]int{}
	for i, u := range p.Usages {
		inputs[u.UsageID] = i
	}
	for _, g := range p.Graphics {
		inputs[g.UsageID] = len(inputs)
	}
	if _, e = buildProgramGraphV6(ctx, p, inputs); e != nil {
		return zero, e
	}
	raw, e := json.Marshal(p)
	if e != nil || len(raw) > 2<<20 {
		return zero, domain.E("render_plan_limit", "完整v6计划超过2MiB")
	}
	return p, ctx.Err()
}
