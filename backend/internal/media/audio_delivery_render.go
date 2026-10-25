package media

import (
	"context"
	"fmt"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const AudioDeliveryMaxOutputBytesV1 int64 = 1 << 30

func audioDeliveryGraphV1(p domain.AudioRenderPlanV1, inputs map[string]int) ([]string, error) {
	if e := domain.ValidateAudioRenderPlanV1(p); e != nil {
		return nil, e
	}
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
		u := usages[a.UsageID]
		input, ok := inputs[a.UsageID]
		if !ok {
			return nil, fmt.Errorf("missing fixed audio input")
		}
		pan := "pan=stereo|c0=c0|c1=c1"
		if len(a.ChannelMatrix[0]) == 1 {
			pan = "pan=stereo|c0=c0|c1=c0"
		}
		tempo := []string{}
		for _, r := range a.Tempo.Stages {
			if r.Numerator != r.Denominator {
				tempo = append(tempo, "atempo="+renderFloat(float64(r.Numerator)/float64(r.Denominator)))
			}
		}
		if len(tempo) == 0 {
			tempo = []string{"anull"}
		}
		label := fmt.Sprintf("aa%d", i)
		graph = append(graph, fmt.Sprintf("[%d:%d]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS,aresample=48000:async=0,%s,aformat=sample_fmts=dblp,%s,volume=%s:precision=double,apad,atrim=end_sample=%d,asetpts=N/SR/TB,%s,adelay=%dS:all=1[%s]", input, a.StreamIndex, sourceSeconds(u.Source.Start), sourceSeconds(u.Source.End), pan, strings.Join(tempo, ","), renderFloat(a.GainLinear), a.ProgramEndSampleExclusive-a.ProgramStartSample, envelopeExpressionV4(a.Envelope), a.ProgramStartSample, label))
		labels = append(labels, "["+label+"]")
	}
	graph = append(graph, fmt.Sprintf("%samix=inputs=%d:duration=longest:dropout_transition=0:normalize=0,alimiter=level_in=1:level_out=1:limit=0.95:attack=5:release=50:asc=false:asc_level=0.5:level=false:latency=true,apad,atrim=end_sample=%d,asetpts=PTS-STARTPTS,aresample=48000:osf=s32:dither_method=none[aout]", strings.Join(labels, ""), len(labels), p.Output.AudioSampleCount))
	return graph, nil
}

// RenderAudioDeliveryV1 publishes an output pathname only after byte, stream,
// sample and loudness checks complete. The caller owns domain publication.
func RenderAudioDeliveryV1(ctx context.Context, p domain.AudioRenderPlanV1, resolve PlanResolver, output string) (AudioDeliveryReportV1, error) {
	var report AudioDeliveryReportV1
	if e := domain.ValidateAudioRenderPlanV1(p); e != nil {
		return report, e
	}
	profile, e := AudioDeliveryProfileV1(ctx)
	if e != nil {
		return report, e
	}
	if profile.Digest != p.ExecutionProfile.Digest {
		return report, domain.E("audio_render_unavailable", "固定音频工具环境已变化")
	}
	if resolve == nil {
		return report, fmt.Errorf("audio source resolver required")
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Minute)
	defer cancel()
	paths := map[string]string{}
	verify := func() error {
		for _, s := range p.Sources {
			file, e := resolve(ctx, s)
			if e != nil {
				return e
			}
			sum, size, e := objectstore.HashFileContext(ctx, file)
			if e != nil {
				return e
			}
			if sum != s.SHA256 || size != s.Size {
				return domain.E("source_changed", "音频原件字节已变化")
			}
			paths[s.AssetID] = file
		}
		return nil
	}
	if e = verify(); e != nil {
		return report, e
	}
	for _, source := range p.Sources {
		if strings.HasPrefix(source.MIMEType, "image/") {
			continue
		}
		actual, err := ProbeAudioDeliverySourceV1(ctx, source, paths[source.AssetID])
		if err != nil {
			return report, err
		}
		if actual.ProbeDigest != source.ProbeDigest {
			return report, domain.E("source_changed", "音频探测事实与固定计划不同")
		}
	}
	output, e = filepath.Abs(output)
	if e != nil {
		return report, e
	}
	if _, e = os.Lstat(output); e == nil {
		return report, fmt.Errorf("audio output already exists")
	}
	if !os.IsNotExist(e) {
		return report, e
	}
	if e = os.MkdirAll(filepath.Dir(output), 0700); e != nil {
		return report, e
	}
	tmp, e := os.MkdirTemp(filepath.Dir(output), "audio-delivery-v1-")
	if e != nil {
		return report, e
	}
	defer os.RemoveAll(tmp)
	args := []string{"-nostdin", "-hide_banner", "-loglevel", "error", "-y", "-filter_complex_threads", "1", "-threads", "2"}
	active := map[string]bool{}
	for _, a := range p.Audio.Contributors {
		active[a.UsageID] = !a.Muted
	}
	inputs := map[string]int{}
	for _, u := range p.Usages {
		if !active[u.UsageID] {
			continue
		}
		inputs[u.UsageID] = len(inputs)
		args = append(args, "-i", paths[u.AssetID])
	}
	graph, e := audioDeliveryGraphV1(p, inputs)
	if e != nil {
		return report, e
	}
	if e = os.WriteFile(filepath.Join(tmp, "filter.txt"), []byte(strings.Join(graph, ";\n")), 0600); e != nil {
		return report, e
	}
	target := filepath.Join(tmp, "complete.wav")
	filterFileArgs, filterFileErr := ffmpegFilterFileArgs(ctx, "filter.txt")
	if filterFileErr != nil {
		return report, filterFileErr
	}
	args = append(args, filterFileArgs...)
	args = append(args, "-map", "[aout]", "-vn", "-sn", "-dn", "-map_metadata", "-1", "-c:a", "pcm_s24le", "-ar", "48000", "-ac", "2", "-fflags", "+bitexact", "-flags:a", "+bitexact", "-rf64", "never", "-fs", "1073741824", "-f", "wav", target)
	cmd := exec.CommandContext(ctx, env("ORAFO_FFMPEG", "ffmpeg"), args...)
	cmd.Dir = tmp
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	stderr := &boundedOutput{limit: 256 << 10}
	cmd.Stderr = stderr
	if e = cmd.Run(); e != nil {
		return report, fmt.Errorf("audio render failed: %w: %s", e, stderr.String())
	}
	report, e = MeasureAudioDeliveryOutputV1(ctx, p, target)
	if e != nil {
		return report, e
	}
	if e = verify(); e != nil {
		return AudioDeliveryReportV1{}, e
	}
	if e = ctx.Err(); e != nil {
		return AudioDeliveryReportV1{}, e
	}
	// A hard link is an atomic no-replace operation on this same filesystem. A
	// raced existing target is never truncated, on Linux or Windows.
	if e = os.Link(target, output); e != nil {
		return AudioDeliveryReportV1{}, e
	}
	return report, nil
}
