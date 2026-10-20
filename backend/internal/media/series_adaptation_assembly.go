package media

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"orafo/internal/domain"
	"strings"
)

// This local compilation copies the verified source PCM exactly. It reuses the
// existing strict WAV padding primitive, not a provider or another scheduler.
// Approval/authorization and publication remain the parent's responsibility.
func CompileSeriesAssemblyV1(ctx context.Context, source domain.SeriesAssemblySourceV1, load func(context.Context, string) ([]byte, error)) ([]byte, domain.SeriesAssemblyPlanV1, error) {
	out := domain.SeriesAssemblyPlanV1{SchemaVersion: 1, Recipe: "ordered-original-pcm24k-mono-millisecond-padding-explicit-pauses-v1", Source: source, Placements: []domain.SeriesAssemblyPlacementV1{}, Captions: []domain.SeriesAssemblyCaptionV1{}}
	bad := func(message string) ([]byte, domain.SeriesAssemblyPlanV1, error) {
		return nil, domain.SeriesAssemblyPlanV1{}, domain.E("series_assembly_invalid", message)
	}
	digest, e := source.Digest()
	if e != nil {
		return nil, out, e
	}
	if load == nil {
		return bad("未配置实际声音原件读取")
	}
	out.SourceDigest = digest
	// Bounded by the admitted variant, including explicitly chosen silent tail.
	wav := make([]byte, 44, 44+int(source.VariantDurationMS)*48)
	position := int64(0)
	for _, part := range source.Parts {
		if e = ctx.Err(); e != nil {
			return nil, out, e
		}
		raw, e := load(ctx, part.Candidate.AssetID)
		if e != nil {
			return nil, out, e
		}
		c := part.Candidate
		aligned, padding, e := PrepareNarrationMillisecondWAV(raw, domain.NarrationAudioCandidateV1{TakeID: c.TakeID, AssetID: c.AssetID, SHA256: c.SHA256, Bytes: c.Bytes, SampleRate: c.SampleRate, Samples: c.Samples, PCMSHA256: c.PCMSHA256})
		if e != nil {
			return nil, out, e
		}
		pause := int64(part.PauseAfterMS) * 24
		if position+padding.OutputSamples+pause > source.VariantDurationMS*24 {
			return bad("实际配音和停顿超过本版时长，请修改文稿或时长；未截尾或自动加速")
		}
		out.Placements = append(out.Placements, domain.SeriesAssemblyPlacementV1{SegmentID: part.SegmentID, StartSample: position, EndSample: position + padding.OutputSamples, PauseSamples: pause, Padding: padding})
		for _, seg := range part.Transcript.Segments {
			if strings.TrimSpace(seg.Text) == "" {
				continue
			}
			out.Captions = append(out.Captions, domain.SeriesAssemblyCaptionV1{SegmentID: part.SegmentID, TranscriptID: part.TranscriptID, TranscriptRevision: part.TranscriptRevision, PartID: seg.ID, Text: seg.Text, SourceStartMS: seg.StartTick, SourceEndMS: seg.EndTick, StartMS: position/24 + seg.StartTick, EndMS: position/24 + seg.EndTick})
		}
		wav = append(wav, aligned[44:]...)
		wav = append(wav, make([]byte, int(pause)*2)...)
		position += padding.OutputSamples + pause
		out.OriginalSamples += c.Samples
		out.PaddingSamples += padding.PaddingSamples
		out.PauseSamples += pause
	}
	out.TailSamples = source.VariantDurationMS*24 - position
	if out.TailSamples > 0 && !source.Request.PadToVariant {
		return bad("配音短于本版时长，请明确是否在尾部保留静音；未自动补齐")
	}
	wav = append(wav, make([]byte, int(out.TailSamples)*2)...)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)
	binary.LittleEndian.PutUint16(wav[20:22], 1)
	binary.LittleEndian.PutUint16(wav[22:24], 1)
	binary.LittleEndian.PutUint32(wav[24:28], 24000)
	binary.LittleEndian.PutUint32(wav[28:32], 48000)
	binary.LittleEndian.PutUint16(wav[32:34], 2)
	binary.LittleEndian.PutUint16(wav[34:36], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(wav)-44))
	out.OutputSamples = int64(len(wav)-44) / 2
	out.Bytes, out.DurationMS, out.SHA256, out.PCMSHA256 = int64(len(wav)), source.VariantDurationMS, narrationByteHash(wav), narrationByteHash(wav[44:])
	raw, e := json.Marshal(out)
	if e != nil {
		return nil, out, e
	}
	out.Digest = domain.ScriptHash(string(raw))
	return wav, out, nil
}
