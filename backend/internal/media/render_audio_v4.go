package media

import (
	"fmt"
	"orafo/internal/domain"
	"strings"
)

func PlanAudioPolicyV4() domain.RenderAudioV4 {
	return domain.RenderAudioV4FromBasis(PlanAudioPolicy())
}

func compileAudioFadesV4(snap domain.Snapshot, p *domain.RenderPlanV4) error {
	clips := map[string]domain.Row{}
	tracks := map[string]domain.Row{}
	for _, row := range snap.Tracks {
		tracks[domain.String(row, "id")] = row
	}
	for _, row := range snap.Clips {
		clips[domain.String(row, "id")] = row
	}
	matched := map[string]bool{}
	for i := range p.Audio.Contributors {
		c := &p.Audio.Contributors[i]
		row := clips[c.UsageID]
		if row == nil {
			return planError(c.UsageID, "音频包络缺少固定片段")
		}
		f, e := domain.ClipAudioFadesFrom(row["audioFades"])
		if e != nil {
			return e
		}
		if f == nil {
			continue
		}
		d, e := planInt(row, "durationTick")
		if e != nil {
			return e
		}
		track := tracks[domain.String(row, "trackId")]
		if e = domain.ValidateClipAudioFadesUse(f, domain.String(row, "kind"), domain.String(track, "kind"), d, int64(domain.Number(row, "timebase")), int64(domain.Number(row, "sourceTimebase"))); e != nil {
			return e
		}
		samples, e := domain.ResolveClipAudioFadesSamples(f, d)
		if e != nil {
			return e
		}
		c.Envelope = &domain.RenderAudioEnvelopeV4{AudioFades: *f, Samples: *samples}
		matched[c.UsageID] = true
	}
	for id, row := range clips {
		if row["audioFades"] != nil && !matched[id] {
			return planError(id, "淡入淡出必须属于真实音轨贡献，不能被计划忽略")
		}
	}
	return domain.ValidateRenderAudioV4(*p)
}

// envelopeExpressionV4 evaluates each local output sample after tempo and
// deterministic padding. All literals come from checked integer plan fields;
// no user expression or frame-rate volume evaluator is accepted.
func envelopeExpressionV4(e *domain.RenderAudioEnvelopeV4) string {
	if e == nil {
		return "anull"
	}
	s := e.Samples
	in, out := "1", "1"
	if s.FadeInSamples > 0 {
		in = fmt.Sprintf("clip((%d+n)/%d,0,1)", s.OffsetSamples, s.FadeInSamples-1)
	}
	if s.FadeOutSamples > 0 {
		out = fmt.Sprintf("clip((%d-%d-n)/%d,0,1)", s.BasisSamples-1, s.OffsetSamples, s.FadeOutSamples-1)
	}
	return fmt.Sprintf("aeval=exprs='val(0)*%s*%s|val(1)*%s*%s':channel_layout=stereo", in, out, in, out)
}

func buildAudioGraphV4(p domain.RenderPlanV4, inputs map[string]int) ([]string, error) {
	if e := domain.ValidateRenderAudioV4(p); e != nil {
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
