package media

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"orafo/internal/domain"
)

type motionFrameV5 struct {
	k                   int64
	width, height, x, y int
}
type motionValueV5 struct {
	k     int64
	value int
}

func motionLookupV5(ctx context.Context, rows []motionFrameV5, origin int64, field func(motionFrameV5) int) (string, error) {
	if len(rows) == 0 {
		return "", planError("", "空运动窗口不应生成图像执行输入")
	}
	compact := make([]motionValueV5, 0, len(rows))
	for _, r := range rows {
		v := field(r)
		if len(compact) == 0 || compact[len(compact)-1].value != v {
			compact = append(compact, motionValueV5{k: r.k, value: v})
		}
	}
	var b strings.Builder
	var emit func([]motionValueV5) error
	put := func(s string) error {
		if e := domain.ValidatePictureMotionBudget(0, int64(b.Len())+int64(len(s))); e != nil {
			return e
		}
		b.WriteString(s)
		return nil
	}
	emit = func(values []motionValueV5) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		if len(values) == 1 {
			return put(strconv.Itoa(values[0].value))
		}
		mid := len(values) / 2
		milliseconds := 40*(values[mid].k-origin) - 20
		if milliseconds < 0 {
			return planError("", "图片运动查找时基无效")
		}
		// Branch boundaries sit halfway between output frames. Geometry itself
		// is already integer: no float interpolation, ties or mutable sendcmd.
		if e := put(fmt.Sprintf("if(lt(t,%d.%03d),", milliseconds/1000, milliseconds%1000)); e != nil {
			return e
		}
		if e := emit(values[:mid]); e != nil {
			return e
		}
		if e := put(","); e != nil {
			return e
		}
		if e := emit(values[mid:]); e != nil {
			return e
		}
		return put(")")
	}
	if e := emit(compact); e != nil {
		return "", e
	}
	return b.String(), nil
}

// This pure builder is shared by acceptance-size checks and real execution.
// Caption/font artifact names are fixed relative names in each private spool.
func buildProgramGraphV5(ctx context.Context, p domain.RenderPlanV5, inputs map[string]int) ([]string, error) {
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
	sources := map[string]domain.RenderSource{}
	for _, s := range p.Sources {
		sources[s.AssetID] = s
	}
	scaleNodes := []motionScaleNodeV5{}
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
			input := fmt.Sprintf("[%d:%d]", index, *v.StreamIndex)
			dynamicSize := false
			for _, row := range rows[1:] {
				if row.width != rows[0].width || row.height != rows[0].height {
					dynamicSize = true
					break
				}
			}
			scale := fmt.Sprintf("trim=end_frame=%d,setpts=N/(25*TB),format=rgba,crop=w=%d:h=%d:x=%d:y=%d:exact=1,scale=w='%s':h='%s':flags=lanczos:eval=frame,setsar=1", len(rows), g.CropPixels.Width, g.CropPixels.Height, g.CropPixels.X, g.CropPixels.Y, w, h)
			tail := fmt.Sprintf("colorchannelmixer=aa=%s,setpts=PTS+%d/(25*TB)[pv%d]", renderFloat(float64(v.Visual.OpacityBP)/10000), v.FrameStart, i)
			scaleNodes = append(scaleNodes, motionScaleNodeV5{line: len(graph), usage: v.UsageID, input: input, scale: scale, tail: tail, stream: *v.StreamIndex, frameStart: v.FrameStart, dynamicSize: dynamicSize})
			prefix := input + scale + "," + tail
			if e = appendGraph(prefix); e != nil {
				return nil, e
			}
			if e = appendGraph(fmt.Sprintf("[base%d][pv%d]overlay=x='%s':y='%s':eval=frame:format=rgb:alpha=straight:eof_action=pass:repeatlast=0:enable='gte(t,%d/25)*lt(t,%d/25)'[base%d]", i, i, x, y, v.FrameStart, v.FrameEndExclusive, i+1)); e != nil {
				return nil, e
			}
			continue
		}
		source := sources[u.AssetID]
		still := source.Image != nil && source.Image.Static && (source.MIMEType == "image/png" || source.MIMEType == "image/jpeg")
		if still && v.FrameEndExclusive == v.FrameStart {
			if e = appendGraph(fmt.Sprintf("[base%d]null[base%d]", i, i+1)); e != nil {
				return nil, e
			}
			continue
		}
		prefix := fmt.Sprintf("[%d:%d]trim=start=%s:end=%s,setpts=(PTS-STARTPTS)/%s+%s/TB,", index, *v.StreamIndex, sourceSeconds(u.Source.Start), sourceSeconds(u.Source.End), renderFloat(float64(u.PlaybackRate.Numerator)/float64(u.PlaybackRate.Denominator)), renderFloat(float64(u.Program.StartTick)/1000))
		if still {
			// A certified still has identical pixels at every source time. Sample
			// its accepted global frame window directly: millisecond setpts on a
			// 1/25 input timebase truncates starts and can lose the last legal frame.
			// Source/rate/hash/probe validation remains part of plan execution.
			prefix = fmt.Sprintf("[%d:%d]trim=end_frame=%d,setpts=N/(25*TB)+%d/(25*TB),", index, *v.StreamIndex, v.FrameEndExclusive-v.FrameStart, v.FrameStart)
		}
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
	return shareMotionScaleV5(ctx, p, graph, scaleNodes)
}
