package media

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"orafo/internal/assets"
	"orafo/internal/captionfonts"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

// The V6 report retains the complete execution profile. It is never decoded as
// a legacy PlanReport when proving a persisted export or resuming a spool.
type PlanReportV6 struct {
	Report
	RenderPlan domain.AudioPreviewPlan         `json:"renderPlan"`
	Audio      PlanAudioReport                 `json:"audio"`
	Output     PlanOutputProof                 `json:"output"`
	Toolchain  domain.RenderExecutionProfileV6 `json:"toolchain"`
}

func validatePlanV6ForExecution(ctx context.Context, p domain.RenderPlanV6, c *PlanCompiler) error {
	if e := domain.ValidateRenderPlanIdentityV6(p); e != nil {
		return e
	}
	profile, e := c.acceptedProfileV6(ctx, p.ExecutionProfile.GraphicCanvas)
	if e != nil {
		return e
	}
	if domain.RenderDigest(profile) != domain.RenderDigest(p.ExecutionProfile) {
		return planError("", "v6固定执行器版本不可替换")
	}
	if domain.RenderAudioDigestV4(PlanAudioPolicyV4()) != p.Audio.PolicyDigest {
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
	return ctx.Err()
}

func verifyPlanSourceV6(ctx context.Context, s domain.RenderSource, path string) error {
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Size() != s.Size {
		return domain.E("source_changed", "v6固定原件文件或大小已变化")
	}
	sum, size, e := objectstore.HashFileContext(ctx, path)
	if e != nil {
		return e
	}
	if sum != s.SHA256 || size != s.Size {
		return domain.E("source_changed", "v6固定原件字节已变化")
	}
	return nil
}

func RenderFromPlanV6(ctx context.Context, p domain.RenderPlanV6, resolve PlanResolver, output string, c *PlanCompiler) (PlanReportV6, error) {
	return renderV6(ctx, p, resolve, output, c, nil)
}

func renderPreviewPlanV6(ctx context.Context, p domain.RenderPlanV6, resolve PlanResolver, output string, c *PlanCompiler) (PlanReportV6, error) {
	ctx, done := context.WithTimeout(ctx, 90*time.Second)
	defer done()
	return renderV6(ctx, p, resolve, output, c, &previewRenderLimits{previewOutputLimit, previewWorkAllowanceV6(p)})
}

func renderV6(ctx context.Context, plan domain.RenderPlanV6, resolve PlanResolver, output string, compiler *PlanCompiler, limits *previewRenderLimits) (PlanReportV6, error) {
	p := domain.RenderPlanBasisV6(plan)
	report := PlanReportV6{Report: Report{Width: p.Output.Width, Height: p.Output.Height, DurationSeconds: float64(p.Output.OutputDurationTick) / 1000, SnapshotRevision: p.Scope.ProjectRevision, ClipIDs: []string{}, AssetIDs: []string{}, Format: "mp4/h264/aac"}, RenderPlan: domain.RenderPlanSummaryV6(plan), Toolchain: plan.ExecutionProfile}
	ctx, done := context.WithTimeout(ctx, 45*time.Minute)
	defer done()
	if e := validatePlanV6ForExecution(ctx, plan, compiler); e != nil {
		return report, e
	}
	paths, sources := map[string]string{}, map[string]domain.RenderSource{}
	// Verify every original, even a muted, covered or zero-frame usage. Resolver
	// authorization and byte/probe identity are independent requirements.
	for _, s := range p.Sources {
		file, e := resolve(ctx, s)
		if e != nil {
			return report, e
		}
		if e = verifyPlanSourceV6(ctx, s, file); e != nil {
			return report, e
		}
		if e = probeIdentityV3(ctx, file, s.MIMEType); e != nil {
			return report, e
		}
		streams, image, er := compiler.ProbeSource(ctx, "v6-execute:"+p.Scope.WorkspaceID+":"+s.SHA256+fmt.Sprint(":", s.Size)+":"+p.ExecutionProfile.FFprobeBuildDigest, file, s.MIMEType)
		if er != nil {
			return report, er
		}
		actual := s
		actual.Streams, actual.Image = streams, image
		if domain.RenderProbeDigestV6(actual) != s.ProbeDigest {
			return report, planError("", "v6实际源探测与固定计划不同")
		}
		paths[s.AssetID], sources[s.AssetID] = file, s
	}
	if e := os.MkdirAll(filepath.Dir(output), 0700); e != nil {
		return report, e
	}
	tmp, e := os.MkdirTemp(filepath.Dir(output), "plan-render-")
	if e != nil {
		return report, e
	}
	defer os.RemoveAll(tmp)
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-filter_complex_threads", "1"}
	inputs := map[string]int{}
	motionImages := motionImageUsagesV5(domain.RenderPlanCommonV6(plan))
	for _, u := range p.Usages {
		report.ClipIDs, report.AssetIDs = append(report.ClipIDs, u.UsageID), append(report.AssetIDs, u.AssetID)
		inputs[u.UsageID] = len(inputs)
		if sources[u.AssetID].Image != nil {
			if motionImages[u.UsageID] {
				// One decoded immutable frame; the motion graph owns exact 25fps
				// repetition. Reopening the image each frame adds needless decoding.
				args = append(args, "-framerate", "25")
			} else {
				args = append(args, "-loop", "1", "-framerate", "25", "-t", renderFloat(float64(p.Output.OutputDurationTick)/1000+float64(u.Source.End.Numerator)/float64(u.Source.End.Denominator)/1000))
			}
		}
		// Decoder thread options apply only to the following input. Bound every
		// source independently; one global option leaves later inputs automatic.
		args = append(args, "-threads", "1", "-noautorotate", "-i", paths[u.AssetID])
	}

	for _, g := range plan.Graphics {
		canvas, err := renderGraphicCanvasV6(ctx, g, plan.ExecutionProfile, plan.Sources, resolve)
		if err != nil {
			return report, err
		}
		proof := domain.GraphicRasterProofV6{InputDigest: canvas.InputDigest, SHA256: canvas.SHA256, Bytes: canvas.Bytes, Width: canvas.Width, Height: canvas.Height}
		if proof != g.Raster {
			return report, domain.E("source_changed", "包装实际Canvas像素与接受计划不同")
		}
		file := filepath.Join(tmp, "graphic-"+g.UsageID+".png")
		if err = os.WriteFile(file, canvas.PNG, 0600); err != nil {
			return report, err
		}
		report.ClipIDs = append(report.ClipIDs, g.UsageID)
		report.AssetIDs = append(report.AssetIDs, domain.GraphicImageAssetIDsV1(g.Graphic)...)
		inputs[g.UsageID] = len(inputs)
		args = append(args, "-loop", "1", "-framerate", "25", "-t", renderFloat(float64(p.Output.OutputDurationTick)/1000), "-threads", "1", "-noautorotate", "-i", file)
	}
	graph, e := buildProgramGraphV6(ctx, plan, inputs)
	if e != nil {
		return report, e
	}
	placeholderEvents := []string{}
	for _, v := range p.Placeholders {
		report.ClipIDs = append(report.ClipIDs, v.UsageID)
		report.PlaceholderCount++
		placeholderEvents = append(placeholderEvents, fmt.Sprintf("Dialogue: 0,%s,%s,Placeholder,,0,0,0,,ANIMATIC / PLACEHOLDER\\N%s", assTime(float64(v.Program.StartTick)/1000), assTime(float64(v.Program.EndTick)/1000), assText(v.Title)))
	}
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
	}
	if e = os.WriteFile(filepath.Join(tmp, "filter.txt"), []byte(strings.Join(graph, ";\n")), 0600); e != nil {
		return report, e
	}
	if limits != nil {
		n, er := previewWorkSize(tmp)
		if er != nil {
			return report, er
		}
		if n > limits.workBytes {
			return report, domain.E("render_preview_budget", "预览字体和临时文件超过预留预算")
		}
	}
	filterFileArgs, filterFileErr := ffmpegFilterFileArgs(ctx, "filter.txt")
	if filterFileErr != nil {
		return report, filterFileErr
	}
	args = append(args, filterFileArgs...)
	args = append(args, "-map", "[vout]", "-c:v", "libx264", "-preset", "veryfast", "-crf", "20", "-pix_fmt", "yuv420p", "-r", "25", "-map", "[aout]")
	args = append(args, audioEncoding()...)
	args = append(args, "-t", renderFloat(float64(p.Output.OutputDurationTick)/1000), "-movflags", "+faststart")
	target, e := filepath.Abs(output)
	if e != nil {
		return report, e
	}
	outputLimit := assets.MaxUpload
	if limits != nil {
		outputLimit = limits.outputBytes
	}
	// A stopped encoder is not a valid short success: full decode/duration
	// checks below must still match the accepted plan before publication.
	args = append(args, "-fs", strconv.FormatInt(outputLimit, 10))
	args = append(args, target)
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...)
	cmd.Dir = tmp
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	if e = cmd.Run(); e != nil {
		return report, fmt.Errorf("v6 render failed: %w: %s", e, stderr.String())
	}
	if e = ctx.Err(); e != nil {
		return report, e
	}
	report.Audio, e = measurePlanAudio(ctx, p, target)
	if e != nil {
		return report, e
	}
	if e = validateVideoOutputV5(ctx, domain.RenderPlanCommonV6(plan), target); e != nil {
		return report, e
	}
	report.Frames = int(p.Output.FrameCount)
	// Re-authorize and hash after processing. A changed original is never
	// published merely because FFmpeg managed to encode a decodable file.
	for _, s := range p.Sources {
		file, er := resolve(ctx, s)
		if er != nil {
			return report, er
		}
		if er = verifyPlanSourceV6(ctx, s, paths[s.AssetID]); er != nil {
			return report, er
		}
		if file != paths[s.AssetID] {
			if er = verifyPlanSourceV6(ctx, s, file); er != nil {
				return report, er
			}
		}
	}
	sum, size, e := objectstore.HashFileContext(ctx, target)
	if e != nil {
		return report, e
	}
	if size > outputLimit {
		if limits != nil {
			return report, domain.E("render_preview_budget", "预览代理超过128MiB上限")
		}
		return report, domain.E("render_plan_limit", "v6最终视频超过通用资产100MiB上限")
	}
	report.Output = PlanOutputProof{SHA256: sum, Size: size, Codec: "h264/aac", Container: "mp4"}
	return report, ctx.Err()
}

func previewWorkAllowanceV6(p domain.RenderPlanV6) int64 {
	total := previewWorkAllowanceV5(domain.RenderPlanCommonV6(p))
	for _, g := range p.Graphics {
		total += int64(g.Raster.Bytes)
	}
	return total
}
