package media

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestNarrationMixActualRendererFixedSourcesAndExactTailProof(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("exact audio measurement is covered by isolated Linux validation")
	}
	ctx := context.Background()
	dir := t.TempDir()
	samples := int64(48001)
	raw := make([]byte, 44+samples*2)
	copy(raw, "RIFF")
	binary.LittleEndian.PutUint32(raw[4:8], uint32(len(raw)-8))
	copy(raw[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(raw[16:20], 16)
	binary.LittleEndian.PutUint16(raw[20:22], 1)
	binary.LittleEndian.PutUint16(raw[22:24], 1)
	binary.LittleEndian.PutUint32(raw[24:28], 24000)
	binary.LittleEndian.PutUint32(raw[28:32], 48000)
	binary.LittleEndian.PutUint16(raw[32:34], 2)
	binary.LittleEndian.PutUint16(raw[34:36], 16)
	copy(raw[36:], "data")
	binary.LittleEndian.PutUint32(raw[40:44], uint32(samples*2))
	for i := int64(0); i < samples; i++ {
		value := int16(math.Round(.1 * 32768 * math.Sin(2*math.Pi*220*float64(i)/24000)))
		binary.LittleEndian.PutUint16(raw[44+i*2:], uint16(value))
	}
	proof := domain.NarrationAudioCandidateV1{TakeID: domain.ID(), AssetID: domain.ID(), SHA256: narrationByteHash(raw), Bytes: int64(len(raw)), SampleRate: 24000, Samples: samples, PCMSHA256: narrationByteHash(raw[44:])}
	padded, padding, e := PrepareNarrationMillisecondWAV(raw, proof)
	if e != nil {
		t.Fatal(e)
	}
	primaryPath := filepath.Join(dir, "aligned-local.wav")
	if e = os.WriteFile(primaryPath, padded, 0600); e != nil {
		t.Fatal(e)
	}
	musicPath := filepath.Join(dir, "music-original.wav")
	audioWriteWAV24V1(t, musicPath, 96000, 2, func(i int64, ch int) float64 { return .1 * math.Sin(2*math.Pi*440*float64(i)/48000) })
	project := domain.Project{ID: domain.ID(), WorkspaceID: domain.ID(), BranchID: domain.ID(), TimelineID: domain.ID(), Revision: 3, BranchHeadRevision: 17}
	mk := func(path string, duration int64) (domain.NarrationMethodMediaPinV1, domain.RenderSource) {
		sum, size, e := objectstore.HashFile(path)
		if e != nil {
			t.Fatal(e)
		}
		s := domain.NarrationMethodMediaPinV1{EntityID: domain.ID(), EntityRevision: 2, EntityTitle: "真实测试音频", TakeID: domain.ID(), TakeRevision: 1, AssetID: domain.ID(), SHA256: sum, Size: size, MIMEType: "audio/wav", Name: filepath.Base(path), DurationMS: duration, StartMS: 0, EndMS: duration}
		fact, e := ProbeAudioDeliverySourceV1(ctx, domain.RenderSource{AssetID: s.AssetID, ProjectID: project.ID, SHA256: s.SHA256, Size: s.Size, MIMEType: s.MIMEType}, path)
		if e != nil {
			t.Fatal(e)
		}
		return s, fact
	}
	primary, pf := mk(primaryPath, padding.DurationMS)
	music, mf := mk(musicPath, 2000)
	music.StartMS = 100
	music.EndMS = 1100
	choices := domain.NarrationMixChoicesV1{Mode: "dub", OriginalSound: "excluded", Layers: []domain.NarrationMixLayerV1{{Role: "primary", Source: primary, GainLinear: .5}, {Role: "music", Source: music, ProgramStartMS: 500, GainLinear: .2, FadeInMS: 100, FadeOutMS: 100}}}
	profile, e := AudioDeliveryProfileV1(ctx)
	if e != nil {
		t.Fatal(e)
	}
	before, _ := json.Marshal(choices)
	plan, e := CompileNarrationMixPlanV1(project, domain.ID(), 8, domain.ScriptHash("source"), domain.ScriptHash("current complete subtitles"), choices, &padding, profile, []domain.RenderSource{pf, mf})
	if e != nil {
		t.Fatal(e)
	}
	after, _ := json.Marshal(choices)
	if !bytes.Equal(before, after) || project.TimelineID == plan.Projection.Project.TimelineID || plan.Kind != "narration-method-local-audio-projection" || plan.Render.Scope.ProjectRevision != 3 || plan.Render.Output.ProgramDurationTick != 2001 {
		t.Fatal("projection changed real inputs or lost explicit identity")
	}
	resolver := func(ctx context.Context, s domain.RenderSource) (string, error) {
		if s.AssetID == pf.AssetID {
			return primaryPath, ctx.Err()
		}
		if s.AssetID == mf.AssetID {
			return musicPath, ctx.Err()
		}
		return "", domain.E("unknown_source", "unexpected file")
	}
	output := filepath.Join(dir, "complete-mix.wav")
	report, e := RenderAudioDeliveryV1(ctx, plan.Render, resolver, output)
	if e != nil {
		t.Fatal(e)
	}
	if report.DecodedSamples != 2001*48 || report.PlanDigest != plan.Render.PlanDigest || report.Channels != 2 || report.BitsPerSample != 24 || padding.PaddingSamples != 23 || report.Output.SHA256 == "" {
		t.Fatal(report, padding)
	}
	audio := audioReadWAV24V1(t, output)
	rms := func(a, b int) float64 {
		sum := 0.
		for i := a * 48; i < b*48; i++ {
			sum += audio[2*i] * audio[2*i]
			if math.Abs(audio[2*i]-audio[2*i+1]) > .000001 {
				t.Fatal("unexpected channel difference")
			}
		}
		return math.Sqrt(sum / float64((b-a)*48))
	}
	if math.Abs(rms(100, 400)-.05/math.Sqrt2) > .0001 || math.Abs(rms(700, 1200)-math.Sqrt(.05*.05+.02*.02)/math.Sqrt2) > .0001 {
		t.Fatal("actual gain/mix interval differs from chosen sources", rms(100, 400), rms(700, 1200))
	}
	for _, v := range []struct{ path, sha string }{{primaryPath, pf.SHA256}, {musicPath, mf.SHA256}} {
		sum, _, e := objectstore.HashFile(v.path)
		if e != nil || sum != v.sha {
			t.Fatal("mix changed original", e)
		}
	}
	bad := choices
	bad.OriginalSound = "included"
	if _, e = CompileNarrationMixPlanV1(project, domain.ID(), 8, domain.ScriptHash("source"), domain.ScriptHash("subtitles"), bad, &padding, profile, []domain.RenderSource{pf, mf}); e == nil {
		t.Fatal("declared original included without actual layer")
	}
	bad = choices
	bad.Layers = append([]domain.NarrationMixLayerV1{}, choices.Layers...)
	bad.Layers[1].ProgramStartMS = 1500
	if _, e = CompileNarrationMixPlanV1(project, domain.ID(), 8, domain.ScriptHash("source"), domain.ScriptHash("subtitles"), bad, &padding, profile, []domain.RenderSource{pf, mf}); e == nil {
		t.Fatal("music extended complete output duration")
	}
}
