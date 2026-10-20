package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"orafo/internal/domain"
	"os/exec"
	"testing"
)

func seriesAssemblyMediaFixture(t *testing.T) (domain.SeriesAssemblySourceV1, map[string][]byte, [][]byte) {
	t.Helper()
	id, key, branch := domain.ID(), domain.ID(), domain.ID()
	request := domain.SeriesAssemblyRequestV1{SchemaVersion: 1, InvocationID: id, OperationID: domain.ID(), BranchID: branch, ExpectedRevision: 12, VariantKey: key, ExpectedVariantRevision: 2, ExpectedPlanDigest: domain.ScriptHash("fixed full plan"), DocumentRevision: 4, Alignments: []domain.SeriesAssemblyAlignmentV1{}, PadToVariant: true}
	source := domain.SeriesAssemblySourceV1{SchemaVersion: 1, Scope: domain.SeriesScopeV1{WorkspaceID: domain.ID(), ProjectID: domain.ID(), BranchID: branch, ActorID: domain.ID()}, Request: request, MasterDigest: domain.ScriptHash("immutable master"), DocumentID: domain.SeriesSpeechDocumentIDV1(id, key), VariantDurationMS: 800, Parts: []domain.SeriesAssemblyPartV1{}}
	files, original := map[string][]byte{}, [][]byte{}
	for i, n := range []int{1000, 999} {
		pcm := make([]byte, n*2)
		for j := 0; j < n; j++ {
			binary.LittleEndian.PutUint16(pcm[j*2:], uint16(int16(j*41-20000+i*23)))
		}
		wav := make([]byte, 44+len(pcm))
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
		binary.LittleEndian.PutUint32(wav[40:44], uint32(len(pcm)))
		copy(wav[44:], pcm)
		c := domain.SeriesAudioCandidateV1{TakeID: domain.ID(), AssetID: domain.ID(), SHA256: narrationByteHash(wav), Bytes: int64(len(wav)), SampleRate: 24000, Samples: int64(n), PCMSHA256: narrationByteHash(pcm)}
		segment, job := domain.ID(), domain.ID()
		source.Request.Alignments = append(source.Request.Alignments, domain.SeriesAssemblyAlignmentV1{SegmentID: segment, JobID: job, TranscriptRevision: 2})
		source.Parts = append(source.Parts, domain.SeriesAssemblyPartV1{SegmentID: segment, ContentRevision: 1, AudioDigest: domain.ScriptHash("actual frozen sentence"), SoundOperationID: domain.ID(), Candidate: c, PauseAfterMS: 200, TranscriptID: job, TranscriptRevision: 2, Source: domain.TranscriptSource{EntityID: domain.SeriesSpeechEntityIDV1(id, key), EntityRevision: 1, TakeID: c.TakeID, TakeRevision: 1, AssetID: c.AssetID, SHA256: c.SHA256, MIME: "audio/wav", Timebase: 1000, DurationTick: 41, StartTick: 0, EndTick: 41}, Transcript: domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Speakers: []domain.TranscriptSpeaker{}, Segments: []domain.TranscriptSegment{{ID: domain.ID(), StartTick: 1, EndTick: 20, Text: "逐段原话", Alignment: "human_checked"}, {ID: domain.ID(), StartTick: 22, EndTick: 40, Text: "回听确认后的下一段", Alignment: "human_checked"}}}})
		files[c.AssetID] = wav
		original = append(original, pcm)
	}
	return source, files, original
}

func TestSeriesAssemblyPCMExactLocalPausesAndActualASROffsets(t *testing.T) {
	s, files, original := seriesAssemblyMediaFixture(t)
	before, _ := json.Marshal(files)
	calls := 0
	wav, p, e := CompileSeriesAssemblyV1(context.Background(), s, func(_ context.Context, id string) ([]byte, error) { calls++; return files[id], nil })
	if e != nil {
		t.Fatal(e)
	}
	after, _ := json.Marshal(files)
	if calls != 2 || !bytes.Equal(before, after) || p.OriginalSamples != 1999 || p.PaddingSamples != 17 || p.PauseSamples != 9600 || p.TailSamples != 7584 || p.OutputSamples != 19200 || len(p.Captions) != 4 || len(p.Placements) != 2 || p.Captions[2].StartMS != 243 || p.Captions[2].EndMS != 262 {
		t.Fatal("lost exact assembly or ASR offsets", p, calls)
	}
	for i, v := range p.Placements {
		start := 44 + int(v.StartSample)*2
		if !bytes.Equal(wav[start:start+len(original[i])], original[i]) {
			t.Fatal("changed original signed PCM", i)
		}
		paddingStart := start + len(original[i])
		end := 44 + int(v.EndSample+v.PauseSamples)*2
		if !bytes.Equal(wav[paddingStart:end], make([]byte, end-paddingStart)) {
			t.Fatal("nonzero added padding/pause", i)
		}
	}
	var decoded bytes.Buffer
	cmd := exec.CommandContext(context.Background(), env("ORAFO_FFMPEG", "ffmpeg"), "-v", "error", "-i", "pipe:0", "-f", "s16le", "-acodec", "pcm_s16le", "pipe:1")
	cmd.Stdin = bytes.NewReader(wav)
	cmd.Stdout = &decoded
	if e = cmd.Run(); e != nil || !bytes.Equal(decoded.Bytes(), wav[44:]) {
		t.Fatal("actual output WAV decode differs", e)
	}
	if narrationByteHash(wav) != p.SHA256 || narrationByteHash(decoded.Bytes()) != p.PCMSHA256 {
		t.Fatal("output proof mismatch")
	}
}

func TestSeriesAssemblyRejectsUnconfirmedIncompleteAndDamagedSources(t *testing.T) {
	for _, name := range []string{"unconfirmed", "changed-text", "wrong-take", "partial-range", "missing-sentence", "duplicate-part", "overlap", "too-long", "implicit-tail", "changed-bytes", "wrong-pcm", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			s, files, _ := seriesAssemblyMediaFixture(t)
			ctx := context.Background()
			switch name {
			case "unconfirmed":
				s.Parts[0].Transcript.Segments[1].Alignment = "provider"
			case "changed-text":
				s.Parts[0].Transcript.Segments[0].Alignment = "text_changed"
			case "wrong-take":
				s.Parts[0].Source.TakeID = domain.ID()
			case "partial-range":
				s.Parts[0].Source.StartTick = 1
			case "missing-sentence":
				s.Parts = s.Parts[:1]
			case "duplicate-part":
				s.Parts[0].Transcript.Segments[1].ID = s.Parts[0].Transcript.Segments[0].ID
			case "overlap":
				s.Parts[0].Transcript.Segments[1].StartTick = 19
			case "too-long":
				s.VariantDurationMS = 400
			case "implicit-tail":
				s.Request.PadToVariant = false
			case "changed-bytes":
				files[s.Parts[0].Candidate.AssetID][45] ^= 1
			case "wrong-pcm":
				s.Parts[0].Candidate.PCMSHA256 = domain.ScriptHash("other")
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			if _, _, e := CompileSeriesAssemblyV1(ctx, s, func(_ context.Context, id string) ([]byte, error) { return files[id], nil }); e == nil {
				t.Fatal("invalid assembly accepted")
			}
		})
	}
}
