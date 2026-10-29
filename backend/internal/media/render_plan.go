package media

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"orafo/internal/captionfonts"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

type PlanOutputProof struct {
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	Codec     string `json:"codec"`
	Container string `json:"container"`
}
type PlanAudioReport struct {
	PolicyVersion             string       `json:"policyVersion"`
	PolicyDigest              string       `json:"policyDigest"`
	SampleRate                int          `json:"sampleRate"`
	Channels                  int          `json:"channels"`
	IntendedSamples           int64        `json:"intendedSamples"`
	DecodedSamples            int64        `json:"decodedSamples"`
	EncoderDelaySamples       int64        `json:"encoderDelaySamples"`
	PaddingSamples            int64        `json:"paddingSamples"`
	ContributorUsageIDs       []string     `json:"contributorUsageIds"`
	SourceStreams             []domain.Row `json:"sourceStreams"`
	LimiterLatencyCompensated bool         `json:"limiterLatencyCompensated"`
}
type PlanReport struct {
	Report
	RenderPlan domain.AudioPreviewPlan       `json:"renderPlan"`
	Audio      PlanAudioReport               `json:"audio"`
	Output     PlanOutputProof               `json:"output"`
	Toolchain  domain.RenderExecutionProfile `json:"toolchain"`
}

func renderFloat(v float64) string { return strconv.FormatFloat(v, 'f', 12, 64) }
func sourceSeconds(v domain.RenderRational) string {
	return renderFloat(float64(v.Numerator) / float64(v.Denominator) / 1000)
}
func audioEncoding() []string {
	return []string{"-c:a", "aac", "-profile:a", "aac_low", "-b:a", "192k", "-ar", "48000", "-ac", "2"}
}

// buildAudioGraph is the sole v2 program bus. The final MP4 and transient M4A
// use these exact filters and audioEncoding; neither reconstructs contributors.
func buildAudioGraph(p domain.RenderPlan, inputs map[string]int) ([]string, error) {
	usages := map[string]domain.RenderUsage{}
	for _, u := range p.Usages {
		usages[u.UsageID] = u
	}
	graph := []string{fmt.Sprintf("anullsrc=r=48000:cl=stereo,atrim=end_sample=%d,asetpts=PTS-STARTPTS[abase]", p.Output.AudioSampleCount)}
	labels := []string{"[abase]"}
	for i, a := range p.Audio.Contributors {
		if a.Muted {
			continue
		}
		u, ok := usages[a.UsageID]
		index, exists := inputs[a.UsageID]
		if !ok || !exists {
			return nil, planError(a.UsageID, "声音贡献缺少输入")
		}
		if a.GainLinear != u.GainLinear || a.ProgramStartSample != u.Program.StartTick*48 || a.ProgramEndSampleExclusive != u.Program.EndTick*48 {
			return nil, planError(a.UsageID, "声音贡献与固定片段不一致")
		}
		pan := "pan=stereo|c0=c0|c1=c1"
		if len(a.ChannelMatrix) == 2 && len(a.ChannelMatrix[0]) == 1 {
			pan = "pan=stereo|c0=c0|c1=c0"
		}
		tempo := []string{}
		for _, r := range a.Tempo.Stages {
			// FFmpeg atempo=1 still performs WSOLA and moves sparse impulses.
			// An exact unity stage means sample-preserving identity in v2.
			if r.Numerator == r.Denominator {
				continue
			}
			tempo = append(tempo, "atempo="+renderFloat(float64(r.Numerator)/float64(r.Denominator)))
		}
		if len(tempo) == 0 {
			tempo = append(tempo, "anull")
		}
		label := fmt.Sprintf("pa%d", i)
		graph = append(graph, fmt.Sprintf("[%d:%d]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS,aresample=48000:async=0,%s,aformat=sample_fmts=dblp,%s,volume=%s:precision=double,apad,atrim=end_sample=%d,adelay=%dS:all=1[%s]", index, a.StreamIndex, sourceSeconds(u.Source.Start), sourceSeconds(u.Source.End), pan, strings.Join(tempo, ","), renderFloat(a.GainLinear), a.ProgramEndSampleExclusive-a.ProgramStartSample, a.ProgramStartSample, label))
		labels = append(labels, "["+label+"]")
	}
	graph = append(graph, fmt.Sprintf("%samix=inputs=%d:duration=longest:dropout_transition=0:normalize=0,alimiter=level_in=1:level_out=1:limit=0.95:attack=5:release=50:asc=false:asc_level=0.5:level=false:latency=true,apad,atrim=end_sample=%d,asetpts=PTS-STARTPTS[aout]", strings.Join(labels, ""), len(labels), p.Output.AudioSampleCount))
	return graph, nil
}

func validatePlanForExecution(ctx context.Context, p domain.RenderPlan, compiler *PlanCompiler) error {
	if e := domain.ValidateRenderPlanIdentity(p); e != nil {
		return e
	}
	profile, e := compiler.Profile(ctx)
	if e != nil {
		return e
	}
	if profile != p.ExecutionProfile {
		return planError("", "此执行器版本与固定计划不同，不能静默替换渲染算法")
	}
	expected := PlanAudioPolicy()
	expected.PolicyDigest = domain.RenderAudioDigest(expected)
	if expected.PolicyDigest != p.Audio.PolicyDigest {
		return planError("", "声音总线策略版本不受支持")
	}
	fonts := map[string]bool{}
	for _, font := range p.Fonts {
		actual, _, e := captionfonts.Resolve(font.ID)
		if e != nil || actual.SHA256 != font.SHA256 || font.RendererVersion != p.ExecutionProfile.CaptionEngineVersion || fonts[font.ID] {
			return planError("", "固定字体字节或版本不可用")
		}
		fonts[font.ID] = true
	}
	for _, caption := range p.Captions {
		if caption.Style == nil || !fonts[caption.Style.FontID] {
			return planError(caption.ID, "字幕没有固定字体依据")
		}
	}
	if len(p.Placeholders) > 0 && !fonts[domain.DefaultCaptionStyle().FontID] {
		return planError("", "占位文字没有固定字体依据")
	}
	return nil
}

func RenderAudioPlan(ctx context.Context, p domain.RenderPlan, resolve PlanResolver, output string, compiler *PlanCompiler) (PlanReport, error) {
	return renderPreviewPlan(ctx, p, resolve, output, compiler, true)
}
func RenderFromPlan(ctx context.Context, p domain.RenderPlan, resolve PlanResolver, output string, compiler *PlanCompiler) (PlanReport, error) {
	return renderV2(ctx, p, resolve, output, compiler, false, nil)
}

type previewRenderLimits struct{ outputBytes, workBytes int64 }

// This outer deadline includes profile validation, source integrity, encoding,
// probe, decoded PCM measurement, and hashing; no phase gets a fresh 90 seconds.
func renderPreviewPlan(ctx context.Context, p domain.RenderPlan, resolve PlanResolver, output string, compiler *PlanCompiler, audioOnly bool) (PlanReport, error) {
	ctx, done := context.WithTimeout(ctx, 90*time.Second)
	defer done()
	kind := domain.ProgramPreviewKind
	if audioOnly {
		kind = "audio"
	}
	return renderV2(ctx, p, resolve, output, compiler, audioOnly, &previewRenderLimits{previewOutputLimit, previewWorkAllowance(kind, p)})
}
func renderV2(ctx context.Context, p domain.RenderPlan, resolve PlanResolver, output string, compiler *PlanCompiler, audioOnly bool, limits *previewRenderLimits) (PlanReport, error) {
	report := PlanReport{Report: Report{Width: p.Output.Width, Height: p.Output.Height, DurationSeconds: float64(p.Output.OutputDurationTick) / 1000, SnapshotRevision: p.Scope.ProjectRevision, ClipIDs: []string{}, AssetIDs: []string{}, Format: "mp4/h264/aac"}, RenderPlan: domain.RenderPlanSummary(p), Toolchain: p.ExecutionProfile}
	if e := validatePlanForExecution(ctx, p, compiler); e != nil {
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
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-filter_complex_threads", "1", "-filter_threads", "1"}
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
		// Decoder options apply only to the next input, not all following ones.
		args = append(args, "-threads", "1", "-i", paths[u.AssetID])
	}
	graph, e := buildAudioGraph(p, inputs)
	if e != nil {
		return report, e
	}
	if !audioOnly {
		graph = append(graph, fmt.Sprintf("color=c=0x11151b:s=%dx%d:r=25:d=%s[base0]", p.Output.Width, p.Output.Height, renderFloat(float64(p.Output.OutputDurationTick)/1000)))
		usages := map[string]domain.RenderUsage{}
		for _, u := range p.Usages {
			usages[u.UsageID] = u
		}
		for i, v := range p.Visuals {
			u, ok := usages[v.UsageID]
			input, has := inputs[v.UsageID]
			if !ok || !has || v.StreamIndex == nil || v.Transform != "identity" || v.Transition != "none" || v.Opacity != 1 || v.Fit != "contain" {
				return report, planError(v.UsageID, "画面计划不受支持")
			}
			graph = append(graph, fmt.Sprintf("[%d:%d]trim=start=%s:end=%s,setpts=(PTS-STARTPTS)/%s+%s/TB,scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2,setsar=1,fps=25[pv%d]", input, *v.StreamIndex, sourceSeconds(u.Source.Start), sourceSeconds(u.Source.End), renderFloat(float64(u.PlaybackRate.Numerator)/float64(u.PlaybackRate.Denominator)), renderFloat(float64(u.Program.StartTick)/1000), p.Output.Width, p.Output.Height, p.Output.Width, p.Output.Height, i))
			graph = append(graph, fmt.Sprintf("[base%d][pv%d]overlay=eof_action=pass:repeatlast=0:enable='gte(t,%s)*lt(t,%s)'[base%d]", i, i, renderFloat(float64(u.Program.StartTick)/1000), renderFloat(float64(u.Program.EndTick)/1000), i+1))
		}
		placeholderEvents := []string{}
		for _, v := range p.Placeholders {
			report.ClipIDs = append(report.ClipIDs, v.UsageID)
			report.PlaceholderCount++
			placeholderEvents = append(placeholderEvents, fmt.Sprintf("Dialogue: 0,%s,%s,Placeholder,,0,0,0,,ANIMATIC / PLACEHOLDER\\N%s", assTime(float64(v.Program.StartTick)/1000), assTime(float64(v.Program.EndTick)/1000), assText(v.Title)))
		}
		tail := fmt.Sprintf("[base%d]trim=duration=%s,setpts=PTS-STARTPTS", len(p.Visuals), renderFloat(float64(p.Output.OutputDurationTick)/1000))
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
	args = append(args, "-threads", "1", target)
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...)
	cmd.Dir = tmp
	var stderr limitedBuffer
	cmd.Stderr = &stderr
	if e = cmd.Run(); e != nil {
		return report, fmt.Errorf("v2 render failed: %w: %s", e, stderr.String())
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
					return report, fmt.Errorf("v2 output dimensions differ")
				}
				report.Frames, _ = strconv.Atoi(s.NFrames)
			}
		}
		if int64(report.Frames) != p.Output.FrameCount {
			return report, fmt.Errorf("v2 output frames differ: %d versus %d", report.Frames, p.Output.FrameCount)
		}
	}
	return report, nil
}

type byteCounter struct{ n int64 }

func (w *byteCounter) Write(p []byte) (int, error) { w.n += int64(len(p)); return len(p), nil }
func measurePlanAudio(ctx context.Context, p domain.RenderPlan, file string) (PlanAudioReport, error) {
	r := PlanAudioReport{PolicyVersion: p.Audio.PolicyVersion, PolicyDigest: p.Audio.PolicyDigest, SampleRate: 48000, Channels: 2, IntendedSamples: p.Output.AudioSampleCount, ContributorUsageIDs: []string{}, SourceStreams: []domain.Row{}, LimiterLatencyCompensated: true}
	for _, a := range p.Audio.Contributors {
		if !a.Muted {
			r.ContributorUsageIDs = append(r.ContributorUsageIDs, a.UsageID)
			r.SourceStreams = append(r.SourceStreams, domain.Row{"usageId": a.UsageID, "assetId": a.SourceAssetID, "streamIndex": a.StreamIndex})
		}
	}
	// Count decoded PCM without retaining one hour of audio in memory. This
	// measures encoder padding instead of equating AAC packet duration with PCM.
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", file, "-map", "0:a:0", "-vn", "-ar", "48000", "-ac", "2", "-f", "f32le", "-")
	counter := &byteCounter{}
	cmd.Stdout = counter
	cmd.Stderr = io.Discard
	if e := cmd.Run(); e != nil {
		return r, e
	}
	if counter.n%8 != 0 {
		return r, fmt.Errorf("invalid decoded stereo PCM")
	}
	r.DecodedSamples = counter.n / 8
	if r.DecodedSamples < r.IntendedSamples || r.DecodedSamples-r.IntendedSamples > 2048 {
		return r, fmt.Errorf("decoded audio length does not match plan: %d/%d", r.DecodedSamples, r.IntendedSamples)
	}
	r.PaddingSamples = r.DecodedSamples - r.IntendedSamples
	raw, e := probeCommand(ctx, env("ORAFO_FFPROBE", "ffprobe"), "-v", "error", "-select_streams", "a:0", "-read_intervals", "%+0.1", "-show_packets", "-show_entries", "packet=pts,duration:packet_side_data=side_data_type,skip_samples,discard_padding", "-of", "json", file)
	if e != nil {
		return r, e
	}
	var packets struct {
		Packets []struct {
			Side []struct {
				Type string `json:"side_data_type"`
				Skip int64  `json:"skip_samples"`
			} `json:"side_data_list"`
		} `json:"packets"`
	}
	if e = json.Unmarshal(raw, &packets); e != nil {
		return r, e
	}
	found := false
	for _, packet := range packets.Packets {
		for _, side := range packet.Side {
			if side.Type == "Skip Samples" {
				r.EncoderDelaySamples = side.Skip
				found = true
			}
		}
	}
	if !found {
		return r, domain.E("render_plan_unsupported", "AAC 编码延迟无法从真实输出确定")
	}
	return r, nil
}
