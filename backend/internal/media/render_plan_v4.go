package media

import (
	"context"
	"fmt"
	"orafo/internal/captionfonts"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func validatePlanV4ForExecution(ctx context.Context, p domain.RenderPlanV4, c *PlanCompiler) error {
	if e := domain.ValidateRenderPlanIdentityV4(p); e != nil {
		return e
	}
	profile, e := c.ProfileV4(ctx)
	if e != nil {
		return e
	}
	if profile != p.ExecutionProfile {
		return planError("", "v4 固定执行器版本不可替换")
	}
	expected := PlanAudioPolicyV4()
	if domain.RenderAudioDigestV4(expected) != p.Audio.PolicyDigest {
		return planError("", "固定声音策略不受支持")
	}
	fonts := map[string]bool{}
	for _, f := range p.Fonts {
		actual, _, er := captionfonts.Resolve(f.ID)
		if er != nil || actual.SHA256 != f.SHA256 || f.RendererVersion != p.ExecutionProfile.CaptionEngineVersion || fonts[f.ID] {
			return planError("", "固定字体字节或版本不可用")
		}
		fonts[f.ID] = true
	}
	for _, v := range p.Captions {
		if v.Style == nil || !fonts[v.Style.FontID] {
			return planError(v.ID, "字幕字体依据缺失")
		}
	}
	if len(p.Placeholders) > 0 && !fonts[domain.DefaultCaptionStyle().FontID] {
		return planError("", "占位字体依据缺失")
	}
	return nil
}
func RenderFromPlanV4(ctx context.Context, p domain.RenderPlanV4, resolve PlanResolver, output string, c *PlanCompiler) (PlanReport, error) {
	return renderV4(ctx, p, resolve, output, c, false, nil)
}
func renderPreviewPlanV4(ctx context.Context, p domain.RenderPlanV4, resolve PlanResolver, output string, c *PlanCompiler) (PlanReport, error) {
	ctx, done := context.WithTimeout(ctx, 90*time.Second)
	defer done()
	return renderV4(ctx, p, resolve, output, c, false, &previewRenderLimits{previewOutputLimit, previewWorkAllowanceV4(p)})
}
func renderV4(ctx context.Context, plan domain.RenderPlanV4, resolve PlanResolver, output string, compiler *PlanCompiler, audioOnly bool, limits *previewRenderLimits) (PlanReport, error) {
	p := domain.RenderPlanBasisV4(plan)
	report := PlanReport{Report: Report{Width: p.Output.Width, Height: p.Output.Height, DurationSeconds: float64(p.Output.OutputDurationTick) / 1000, SnapshotRevision: p.Scope.ProjectRevision, ClipIDs: []string{}, AssetIDs: []string{}, Format: "mp4/h264/aac"}, RenderPlan: domain.RenderPlanSummaryV4(plan), Toolchain: p.ExecutionProfile}
	if e := validatePlanV4ForExecution(ctx, plan, compiler); e != nil {
		return report, e
	}
	deadline := 45 * time.Minute
	if audioOnly {
		deadline = 90 * time.Second
	}
	ctx, done := context.WithTimeout(ctx, deadline)
	defer done()
	paths := map[string]string{}
	sources := map[string]domain.RenderSource{}
	// Every source is re-authorized and integrity checked, including a muted or
	// visually covered source. Missing sources never become a partial success.
	for _, s := range p.Sources {
		file, e := resolve(ctx, s)
		if e != nil {
			return report, e
		}
		if e = probeIdentityV3(ctx, file, s.MIMEType); e != nil {
			return report, e
		}
		streams, image, er := compiler.ProbeSource(ctx, "v4-execute:"+p.Scope.WorkspaceID+":"+s.SHA256+fmt.Sprint(":", s.Size)+":"+p.ExecutionProfile.FFprobeBuildDigest, file, s.MIMEType)
		if er != nil {
			return report, er
		}
		actual := s
		actual.Streams = streams
		actual.Image = image
		if domain.RenderProbeDigestV4(actual) != s.ProbeDigest {
			return report, planError("", "v4 实际源探测与固定计划不同")
		}
		paths[s.AssetID] = file
		sources[s.AssetID] = s
	}
	if e := os.MkdirAll(filepath.Dir(output), 0700); e != nil {
		return report, e
	}
	tmp, e := os.MkdirTemp(filepath.Dir(output), "plan-render-")
	if e != nil {
		return report, e
	}
	defer os.RemoveAll(tmp)
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-filter_complex_threads", "1", "-threads", "2"}
	inputs := map[string]int{}
	audioUsages := map[string]bool{}
	for _, a := range p.Audio.Contributors {
		if !a.Muted {
			audioUsages[a.UsageID] = true
		}
	}
	for _, u := range p.Usages {
		report.ClipIDs = append(report.ClipIDs, u.UsageID)
		report.AssetIDs = append(report.AssetIDs, u.AssetID)
		if audioOnly && !audioUsages[u.UsageID] {
			continue
		}
		inputs[u.UsageID] = len(inputs)
		s := sources[u.AssetID]
		if s.Image != nil {
			args = append(args, "-loop", "1", "-framerate", "25", "-t", renderFloat(float64(p.Output.OutputDurationTick)/1000+float64(u.Source.End.Numerator)/float64(u.Source.End.Denominator)/1000))
		}
		args = append(args, "-noautorotate", "-i", paths[u.AssetID])
	}
	graph, e := buildAudioGraphV4(plan, inputs)
	if e != nil {
		return report, e
	}
	if !audioOnly {
		graph = append(graph, fmt.Sprintf("color=c=0x11151b:s=%dx%d:r=25:d=%s,format=rgba[base0]", p.Output.Width, p.Output.Height, renderFloat(float64(p.Output.OutputDurationTick)/1000)))
		usages := map[string]domain.RenderUsage{}
		for _, u := range p.Usages {
			usages[u.UsageID] = u
		}
		for i, v := range plan.Visuals {
			u, ok := usages[v.UsageID]
			input, has := inputs[v.UsageID]
			if !ok || !has || v.StreamIndex == nil {
				return report, planError(v.UsageID, "v4 画面输入关系无效")
			}
			prefix := fmt.Sprintf("[%d:%d]trim=start=%s:end=%s,setpts=(PTS-STARTPTS)/%s+%s/TB,", input, *v.StreamIndex, sourceSeconds(u.Source.Start), sourceSeconds(u.Source.End), renderFloat(float64(u.PlaybackRate.Numerator)/float64(u.PlaybackRate.Denominator)), renderFloat(float64(u.Program.StartTick)/1000))
			x, y := 0, 0
			if v.LayerMode == domain.RenderLegacyLayerV4 {
				// Same opaque padding operation as V2, explicitly retained in mixed plans.
				prefix += fmt.Sprintf("scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=25,format=rgba", p.Output.Width, p.Output.Height, p.Output.Width, p.Output.Height)
			} else {
				if v.Visual == nil || v.Geometry == nil {
					return report, planError(v.UsageID, "v4 固定画面几何缺失")
				}
				g := v.Geometry
				x, y = g.OverlayPixels.X, g.OverlayPixels.Y
				// Straight RGBA before exact crop preserves odd raster boundaries and alpha;
				// contain/scale dimensions and overlay positions are fixed integers, not an
				// FFmpeg aspect-ratio approximation. Opacity multiplies the source alpha.
				prefix += fmt.Sprintf("format=rgba,crop=w=%d:h=%d:x=%d:y=%d:exact=1,scale=%d:%d:flags=lanczos,setsar=1,colorchannelmixer=aa=%s,fps=25", g.CropPixels.Width, g.CropPixels.Height, g.CropPixels.X, g.CropPixels.Y, g.ScaledPixels.Width, g.ScaledPixels.Height, renderFloat(float64(v.Visual.OpacityBP)/10000))
			}
			graph = append(graph, prefix+fmt.Sprintf("[pv%d]", i))
			graph = append(graph, fmt.Sprintf("[base%d][pv%d]overlay=x=%d:y=%d:format=rgb:alpha=straight:eof_action=pass:repeatlast=0:enable='gte(t,%s)*lt(t,%s)'[base%d]", i, i, x, y, renderFloat(float64(u.Program.StartTick)/1000), renderFloat(float64(u.Program.EndTick)/1000), i+1))
		}
		placeholderEvents := []string{}
		for _, v := range p.Placeholders {
			report.ClipIDs = append(report.ClipIDs, v.UsageID)
			report.PlaceholderCount++
			placeholderEvents = append(placeholderEvents, fmt.Sprintf("Dialogue: 0,%s,%s,Placeholder,,0,0,0,,ANIMATIC / PLACEHOLDER\\N%s", assTime(float64(v.Program.StartTick)/1000), assTime(float64(v.Program.EndTick)/1000), assText(v.Title)))
		}
		tail := fmt.Sprintf("[base%d]trim=duration=%s,setpts=PTS-STARTPTS", len(plan.Visuals), renderFloat(float64(p.Output.OutputDurationTick)/1000))
		if len(p.Captions) > 0 || len(placeholderEvents) > 0 {
			ass, ids, er := CaptionASS(p.Output.Width, p.Output.Height, PlanCaptionRows(p), placeholderEvents)
			if er != nil {
				return report, er
			}
			if len(placeholderEvents) > 0 {
				fontID := domain.DefaultCaptionStyle().FontID
				font, er := captionfonts.Lookup(fontID)
				if er != nil {
					return report, er
				}
				ass = strings.Replace(ass, "Style: Placeholder,Microsoft YaHei,", "Style: Placeholder,"+font.Family+",", 1)
				found := false
				for _, id := range ids {
					if id == fontID {
						found = true
					}
				}
				if !found {
					ids = append(ids, fontID)
				}
			}
			if er = copyCaptionFonts(filepath.Join(tmp, "fonts"), ids); er != nil {
				return report, er
			}
			if er = os.WriteFile(filepath.Join(tmp, "captions.ass"), []byte(ass), 0600); er != nil {
				return report, er
			}
			tail += ",subtitles=filename=captions.ass:charenc=UTF-8:fontsdir=fonts"
		}
		graph = append(graph, tail+",format=yuv420p[vout]")
	}
	if e = os.WriteFile(filepath.Join(tmp, "filter.txt"), []byte(strings.Join(graph, ";\n")), 0600); e != nil {
		return report, e
	}
	if limits != nil {
		workBytes, er := previewWorkSize(tmp)
		if er != nil {
			return report, er
		}
		if workBytes > limits.workBytes {
			return report, domain.E("render_preview_budget", "预览字体和临时文件超过预留预算")
		}
	}
	filterFileArgs, filterFileErr := ffmpegFilterFileArgs(ctx, "filter.txt")
	if filterFileErr != nil {
		return report, filterFileErr
	}
	args = append(args, filterFileArgs...)
	if !audioOnly {
		args = append(args, "-map", "[vout]", "-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p", "-r", "25")
	}
	args = append(args, "-map", "[aout]")
	args = append(args, audioEncoding()...)
	args = append(args, "-t", renderFloat(float64(p.Output.OutputDurationTick)/1000), "-movflags", "+faststart")
	target, e := filepath.Abs(output)
	if e != nil {
		return report, e
	}
	if limits != nil {
		// FFmpeg -fs can overshoot slightly. This limits encoder growth; only a
		// completed, fully validated <=128 MiB file may be published, never truncation.
		args = append(args, "-fs", strconv.FormatInt(limits.outputBytes, 10))
	}
	args = append(args, target)
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...)
	cmd.Dir = tmp
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	if e = cmd.Run(); e != nil {
		return report, fmt.Errorf("v4 render failed: %w: %s", e, stderr.String())
	}
	if e = ctx.Err(); e != nil {
		return report, e
	}
	sum, size, e := objectstore.HashFileContext(ctx, target)
	if e != nil {
		return report, e
	}
	if limits != nil && size > limits.outputBytes {
		return report, domain.E("render_preview_budget", "预览代理超过 128 MiB 上限")
	}
	container := "mp4"
	codec := "h264/aac"
	if audioOnly {
		container = "m4a"
		codec = "aac-lc"
		report.Format = "m4a/aac-lc"
		if size > 128<<20 {
			return report, domain.E("render_preview_budget", "声音代理超过 128 MiB 上限")
		}
	}
	report.Output = PlanOutputProof{SHA256: sum, Size: size, Codec: codec, Container: container}
	report.Audio, e = measurePlanAudio(ctx, p, target)
	if e != nil {
		return report, e
	}
	if !audioOnly {
		info, er := Probe(ctx, target)
		if er != nil {
			return report, er
		}
		for _, s := range info.Streams {
			if s.CodecType == "video" {
				if s.Width != p.Output.Width || s.Height != p.Output.Height {
					return report, fmt.Errorf("v4 output dimensions differ")
				}
				report.Frames, _ = strconv.Atoi(s.NFrames)
			}
		}
		if int64(report.Frames) != p.Output.FrameCount {
			return report, fmt.Errorf("v4 output frames differ: %d versus %d", report.Frames, p.Output.FrameCount)
		}
	}
	return report, nil
}
