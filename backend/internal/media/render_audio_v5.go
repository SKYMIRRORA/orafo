package media

import (
	"fmt"
	"strings"

	"orafo/internal/domain"
)

// The V4 envelope, pan, tempo, gain, trim/pad, mix and limiter expressions are
// retained exactly. V5 also permits the all-nil-envelope case without asking an
// older V4 validator to accept a new image-motion-only plan.
func buildAudioGraphV5(p domain.RenderPlanV5, inputs map[string]int) ([]string, error) {
	if e := domain.ValidateRenderAudioV5(p); e != nil {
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
			if r.Numerator != r.Denominator {
				tempo = append(tempo, "atempo="+renderFloat(float64(r.Numerator)/float64(r.Denominator)))
			}
		}
		if len(tempo) == 0 {
			tempo = append(tempo, "anull")
		}
		label := fmt.Sprintf("pa%d", i)
		graph = append(graph, fmt.Sprintf("[%d:%d]atrim=start=%s:end=%s,asetpts=PTS-STARTPTS,aresample=48000:async=0,%s,aformat=sample_fmts=dblp,%s,volume=%s:precision=double,apad,atrim=end_sample=%d,asetpts=N/SR/TB,%s,adelay=%dS:all=1[%s]", index, a.StreamIndex, sourceSeconds(u.Source.Start), sourceSeconds(u.Source.End), pan, strings.Join(tempo, ","), renderFloat(a.GainLinear), a.ProgramEndSampleExclusive-a.ProgramStartSample, envelopeExpressionV4(a.Envelope), a.ProgramStartSample, label))
		labels = append(labels, "["+label+"]")
	}
	graph = append(graph, fmt.Sprintf("%samix=inputs=%d:duration=longest:dropout_transition=0:normalize=0,alimiter=level_in=1:level_out=1:limit=0.95:attack=5:release=50:asc=false:asc_level=0.5:level=false:latency=true,apad,atrim=end_sample=%d,asetpts=PTS-STARTPTS[aout]", strings.Join(labels, ""), len(labels), p.Output.AudioSampleCount))
	return graph, nil
}
