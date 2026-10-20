package media

// Frozen pre-optimization V5 graph oracle from current564, SHA256 fc141f86c70f55b0b120c3ed2ab58d023ee8a6db9ac90399d81865b77511df1b.
// Keep this reference independent of shared-frame optimization. It retains each
// usage's original separate dynamic scale and writable opacity path.
import (
	"context"
	"fmt"
	"orafo/internal/domain"
)

func referenceProgramGraphBeforeScaleSharingV5(ctx context.Context, p domain.RenderPlanV5, inputs map[string]int) ([]string, error) {
	graph, e := buildAudioGraphV5(p, inputs)
	if e != nil {
		return nil, e
	}
	var totalBytes int64
	appendGraph := func(line string) error {
		additional := int64(len(line))
		if len(graph) > 0 {
			additional += 2
		}
		if err := domain.ValidatePictureMotionBudget(0, totalBytes+additional); err != nil {
			return err
		}
		graph = append(graph, line)
		totalBytes += additional
		return nil
	}
	for i, line := range graph {
		totalBytes += int64(len(line))
		if i > 0 {
			totalBytes += 2
		}
	}
	if e = domain.ValidatePictureMotionBudget(0, totalBytes); e != nil {
		return nil, e
	}
	if e = appendGraph(fmt.Sprintf("color=c=0x11151b:s=%dx%d:r=25:d=%s,format=rgba[base0]", p.Output.Width, p.Output.Height, renderFloat(float64(p.Output.OutputDurationTick)/1000))); e != nil {
		return nil, e
	}
	usages := map[string]domain.RenderUsage{}
	for _, u := range p.Usages {
		usages[u.UsageID] = u
	}
	for i, v := range p.Visuals {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		u, ok := usages[v.UsageID]
		index, has := inputs[v.UsageID]
		if !ok || !has || v.StreamIndex == nil {
			return nil, planError(v.UsageID, "v5画面输入关系无效")
		}
		if v.LayerMode == domain.RenderMotionLayerV5 {
			in, err := domain.RenderMotionSampleInputV5(p, v)
			if err != nil {
				return nil, err
			}
			rows := []motionFrameV5{}
			meta, err := domain.WalkClipPictureMotionSamples(in, func(s domain.ClipPictureMotionSample) error {
				if e := ctx.Err(); e != nil {
					return e
				}
				g := s.Geometry
				rows = append(rows, motionFrameV5{k: s.FrameIndex, width: g.ScaledPixels.Width, height: g.ScaledPixels.Height, x: g.OverlayPixels.X, y: g.OverlayPixels.Y})
				return nil
			})
			if err != nil {
				return nil, err
			}
			if v.MotionSampling == nil || meta != *v.MotionSampling {
				return nil, planError(v.UsageID, "v5运动采样摘要与接受计划不同")
			}
			if len(rows) == 0 {
				if e = appendGraph(fmt.Sprintf("[base%d]null[base%d]", i, i+1)); e != nil {
					return nil, e
				}
				continue
			}
			first, err := domain.ResolveClipPictureMotionSample(in, rows[0].k)
			if err != nil {
				return nil, err
			}
			g := first.Geometry
			w, err := motionLookupV5(ctx, rows, rows[0].k, func(r motionFrameV5) int { return r.width })
			if err != nil {
				return nil, err
			}
			h, err := motionLookupV5(ctx, rows, rows[0].k, func(r motionFrameV5) int { return r.height })
			if err != nil {
				return nil, err
			}
			x, err := motionLookupV5(ctx, rows, 0, func(r motionFrameV5) int { return r.x })
			if err != nil {
				return nil, err
			}
			y, err := motionLookupV5(ctx, rows, 0, func(r motionFrameV5) int { return r.y })
			if err != nil {
				return nil, err
			}
			prefix := fmt.Sprintf("[%d:%d]trim=end_frame=%d,setpts=N/(25*TB),format=rgba,crop=w=%d:h=%d:x=%d:y=%d:exact=1,scale=w='%s':h='%s':flags=lanczos:eval=frame,setsar=1,colorchannelmixer=aa=%s,setpts=PTS+%d/(25*TB)[pv%d]", index, *v.StreamIndex, len(rows), g.CropPixels.Width, g.CropPixels.Height, g.CropPixels.X, g.CropPixels.Y, w, h, renderFloat(float64(v.Visual.OpacityBP)/10000), v.FrameStart, i)
			if e = appendGraph(prefix); e != nil {
				return nil, e
			}
			if e = appendGraph(fmt.Sprintf("[base%d][pv%d]overlay=x='%s':y='%s':eval=frame:format=rgb:alpha=straight:eof_action=pass:repeatlast=0:enable='gte(t,%d/25)*lt(t,%d/25)'[base%d]", i, i, x, y, v.FrameStart, v.FrameEndExclusive, i+1)); e != nil {
				return nil, e
			}
			continue
		}
		prefix := fmt.Sprintf("[%d:%d]trim=start=%s:end=%s,setpts=(PTS-STARTPTS)/%s+%s/TB,", index, *v.StreamIndex, sourceSeconds(u.Source.Start), sourceSeconds(u.Source.End), renderFloat(float64(u.PlaybackRate.Numerator)/float64(u.PlaybackRate.Denominator)), renderFloat(float64(u.Program.StartTick)/1000))
		x, y := 0, 0
		if v.LayerMode == domain.RenderLegacyLayerV5 {
			prefix += fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=25,format=rgba", p.Output.Width, p.Output.Height, p.Output.Width, p.Output.Height)
		} else {
			if v.LayerMode != domain.RenderStaticLayerV5 || v.Visual == nil || v.Geometry == nil {
				return nil, planError(v.UsageID, "v5静态画面几何无效")
			}
			g := v.Geometry
			x, y = g.OverlayPixels.X, g.OverlayPixels.Y
			prefix += fmt.Sprintf("format=rgba,crop=w=%d:h=%d:x=%d:y=%d:exact=1,scale=%d:%d:flags=lanczos,setsar=1,colorchannelmixer=aa=%s,fps=25", g.CropPixels.Width, g.CropPixels.Height, g.CropPixels.X, g.CropPixels.Y, g.ScaledPixels.Width, g.ScaledPixels.Height, renderFloat(float64(v.Visual.OpacityBP)/10000))
		}
		if e = appendGraph(prefix + fmt.Sprintf("[pv%d]", i)); e != nil {
			return nil, e
		}
		if e = appendGraph(fmt.Sprintf("[base%d][pv%d]overlay=x=%d:y=%d:format=rgb:alpha=straight:eof_action=pass:repeatlast=0:enable='gte(t,%s)*lt(t,%s)'[base%d]", i, i, x, y, renderFloat(float64(u.Program.StartTick)/1000), renderFloat(float64(u.Program.EndTick)/1000), i+1)); e != nil {
			return nil, e
		}
	}
	tail := fmt.Sprintf("[base%d]trim=duration=%s,setpts=PTS-STARTPTS", len(p.Visuals), renderFloat(float64(p.Output.OutputDurationTick)/1000))
	if len(p.Captions) > 0 || len(p.Placeholders) > 0 {
		tail += ",subtitles=filename=captions.ass:charenc=UTF-8:fontsdir=fonts"
	}
	if e = appendGraph(tail + ",format=yuv420p[vout]"); e != nil {
		return nil, e
	}
	return graph, ctx.Err()
}
