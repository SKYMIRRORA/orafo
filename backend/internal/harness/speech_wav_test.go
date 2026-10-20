package harness

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

type speechWAVFixture struct {
	File           string `json:"file"`
	SHA256         string `json:"sha256"`
	Bytes          int    `json:"bytes"`
	PCMHash        string `json:"pcmSHA256"`
	NormalizedHash string `json:"normalizedSHA256"`
	Frames         int    `json:"frames"`
}

func speechWAVFixtures(t *testing.T) []speechWAVFixture {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "speech-wav-stream-v1", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Files []speechWAVFixture `json:"files"`
	}
	if err = json.Unmarshal(b, &manifest); err != nil || len(manifest.Files) != 3 {
		t.Fatal("three pinned real fixtures required", err)
	}
	return manifest.Files
}
func readSpeechWAVFixture(t *testing.T, f speechWAVFixture) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "speech-wav-stream-v1", f.File))
	if err != nil || len(b) != f.Bytes || speechBytesSHA256(b) != f.SHA256 {
		t.Fatal("real fixture pin mismatch", f.File, err)
	}
	return b
}
func decodeSpeechWAV(t *testing.T, b []byte, strict bool) ([]byte, error) {
	t.Helper()
	ffmpeg := os.Getenv("ORAFO_FFMPEG")
	if ffmpeg == "" {
		ffmpeg = "ffmpeg"
	}
	if _, err := exec.LookPath(ffmpeg); err != nil {
		t.Fatal("real FFmpeg required", err)
	}
	args := []string{"-v", "error"}
	if strict {
		args = append(args, "-xerror")
	}
	args = append(args, "-nostdin", "-i", "pipe:0", "-map", "0:a:0", "-c:a", "pcm_s16le", "-f", "s16le", "pipe:1")
	cmd := exec.Command(ffmpeg, args...)
	cmd.Stdin = bytes.NewReader(b)
	return cmd.Output()
}

func TestSpeechWAVRealFixturesPreserveAllPCMAndSpoolBytes(t *testing.T) {
	for _, fixture := range speechWAVFixtures(t) {
		t.Run(fixture.File, func(t *testing.T) {
			raw := readSpeechWAVFixture(t, fixture)
			before := bytes.Clone(raw)
			if _, err := decodeSpeechWAV(t, raw, true); err == nil {
				t.Fatal("unfixed real streaming header unexpectedly passed strict decode")
			}
			fixed, proof, err := normalizeSpeechWAV(raw)
			if err != nil || proof == nil || proof.Recipe != speechWAVRecipe || proof.ReceivedSHA256 != fixture.SHA256 || proof.NormalizedSHA256 != fixture.NormalizedHash || proof.PCMHash != fixture.PCMHash || proof.Frames != fixture.Frames || proof.ReceivedBytes != fixture.Bytes || proof.NormalizedBytes != fixture.Bytes {
				t.Fatal("normalization proof differs", proof, err)
			}
			if !bytes.Equal(raw, before) || !bytes.Equal(raw[44:], fixed[44:]) {
				t.Fatal("provider/spool payload changed")
			}
			pcm, err := decodeSpeechWAV(t, fixed, true)
			if err != nil || !bytes.Equal(pcm, raw[44:]) {
				t.Fatal("normalized strict decode lost PCM", err)
			}
			tolerant, err := decodeSpeechWAV(t, raw, false)
			if err != nil || !bytes.Equal(tolerant, pcm) {
				t.Fatal("normalization changed audible samples", err)
			}
			again, second, err := normalizeSpeechWAV(fixed)
			if err != nil || second != nil || !bytes.Equal(again, fixed) {
				t.Fatal("normalization not idempotent", err)
			}
		})
	}
}

func TestSpeechWAVBoundariesNeverGuessTruncatedOrUnknownContainers(t *testing.T) {
	good := mediaTestWAV()
	out, proof, err := normalizeSpeechWAV(good)
	if err != nil || proof != nil || !bytes.Equal(out, good) {
		t.Fatal("normal WAV changed", err)
	}
	stream := bytes.Clone(good)
	binary.LittleEndian.PutUint32(stream[4:8], speechWAVStreamRIFF)
	binary.LittleEndian.PutUint32(stream[40:44], speechWAVStreamData)
	cases := map[string]func([]byte) []byte{
		"odd truncated PCM":     func(b []byte) []byte { return b[:len(b)-1] },
		"empty PCM":             func(b []byte) []byte { return b[:44] },
		"truncated header":      func(b []byte) []byte { return b[:28] },
		"non PCM sentinel":      func(b []byte) []byte { binary.LittleEndian.PutUint16(b[20:22], 3); return b },
		"unknown chunk":         func(b []byte) []byte { copy(b[36:40], "JUNK"); return b },
		"unknown fmt extension": func(b []byte) []byte { binary.LittleEndian.PutUint32(b[16:20], 18); return b },
		"unknown sentinel": func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[4:8], 0xffffffff)
			binary.LittleEndian.PutUint32(b[40:44], 0xffffffff)
			return b
		},
		"finite truncation": func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)+12))
			binary.LittleEndian.PutUint32(b[40:44], uint32(len(b)-24))
			return b
		},
		"data length mismatch": func(b []byte) []byte {
			binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8))
			binary.LittleEndian.PutUint32(b[40:44], uint32(len(b)-42))
			return b
		},
		"wrong rate":      func(b []byte) []byte { binary.LittleEndian.PutUint32(b[24:28], 22050); return b },
		"wrong byte rate": func(b []byte) []byte { binary.LittleEndian.PutUint32(b[28:32], 24000); return b },
		"wrong channels":  func(b []byte) []byte { binary.LittleEndian.PutUint16(b[22:24], 2); return b },
		"wrong alignment": func(b []byte) []byte { binary.LittleEndian.PutUint16(b[32:34], 4); return b },
		"wrong depth":     func(b []byte) []byte { binary.LittleEndian.PutUint16(b[34:36], 24); return b },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			b := mutate(bytes.Clone(stream))
			before := bytes.Clone(b)
			if output, proof, err := normalizeSpeechWAV(b); err == nil || output != nil || proof != nil {
				t.Fatal("invalid stream guessed", err)
			}
			if !bytes.Equal(b, before) {
				t.Fatal("rejected input mutated")
			}
		})
	}
	other := []byte("ID3 untouched non-WAV input")
	out, proof, err = normalizeSpeechWAV(other)
	if err != nil || proof != nil || !bytes.Equal(out, other) {
		t.Fatal("non-WAV transcoded")
	}
}

func TestSpeechWAVOrdinaryChunksAndPaddingUnchanged(t *testing.T) {
	withChunk := append(mediaTestWAV(), []byte{'J', 'U', 'N', 'K', 4, 0, 0, 0, 0, 0, 0, 0}...)
	binary.LittleEndian.PutUint32(withChunk[4:8], uint32(len(withChunk)-8))
	padded := append(bytes.Clone(mediaTestWAV()[:44]), 128, 0)
	binary.LittleEndian.PutUint32(padded[4:8], uint32(len(padded)-8))
	binary.LittleEndian.PutUint32(padded[28:32], 24000)
	binary.LittleEndian.PutUint16(padded[32:34], 1)
	binary.LittleEndian.PutUint16(padded[34:36], 8)
	binary.LittleEndian.PutUint32(padded[40:44], 1)
	for name, raw := range map[string][]byte{"data followed by JUNK": withChunk, "odd 8bit data with pad": padded} {
		t.Run(name, func(t *testing.T) {
			original := bytes.Clone(raw)
			out, proof, err := normalizeSpeechWAV(raw)
			if err != nil || proof != nil || !bytes.Equal(out, original) || !bytes.Equal(raw, original) {
				t.Fatal("valid ordinary WAV changed", err)
			}
			if _, err = decodeSpeechWAV(t, out, true); err != nil {
				t.Fatal("ordinary fixture is not a valid WAV", err)
			}
		})
	}
}

func TestSpeechWAVProviderRecoveryNormalizesOnlyNewCandidate(t *testing.T) {
	f := newSpeechFixture(t)
	ctx := context.Background()
	raw := readSpeechWAVFixture(t, speechWAVFixtures(t)[0])
	var posts, gets atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			json.NewEncoder(w).Encode(domain.Row{"request_id": "wav-original-provider-receipt", "output": domain.Row{"audio": domain.Row{"url": server.URL + "/line.wav"}}})
			return
		}
		gets.Add(1)
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(raw)
	}))
	defer server.Close()
	g := &gateway.Gateway{Speech: gateway.Channel{Endpoint: server.URL, Model: "qwen3-tts-flash", APIKey: "mock-only", AllowHTTP: true}, SpeechProtocol: "dashscope", Client: server.Client(), DownloadClient: server.Client()}
	f.a.Gateway = g
	in := f.request(0)
	rec := speechPOST(f.service(g), in)
	if rec.Code != 202 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if err := f.a.Repo.TransitionForTest(ctx, in.ID); err != nil {
		t.Fatal(err)
	}
	sink := f.a.Sink
	failed := false
	f.a.Sink = func(c context.Context, r Run, op string, file gateway.Artifact) (string, error) {
		if !failed {
			failed = true
			return "", errors.New("explicit interrupted registration fixture")
		}
		return sink(c, r, op, file)
	}
	first, err := f.a.ExecuteStep(ctx, StepInput{in.ID, 1})
	if err != nil || first.Outcome != "requires_input" || !strings.Contains(first.Reason, "FINALIZATION_FAILED") {
		t.Fatal(first, err)
	}
	op := in.ID + "-step-0001"
	spool, err := f.a.loadSpool(op)
	if err != nil || len(spool.Artifacts) != 1 || !bytes.Equal(spool.Artifacts[0].Data, raw) {
		t.Fatal("original receipt spool changed", err)
	}
	fresh := *f.a
	fresh.Repo = NewRepository(f.s.Pool)
	done, err := fresh.ExecuteStep(ctx, StepInput{in.ID, 1})
	if err != nil || done.Outcome != "completed" || len(done.Result.ArtifactRefs) != 1 || posts.Load() != 1 || gets.Load() != 1 {
		t.Fatal("recovery replayed provider or failed", done, err, posts.Load(), gets.Load())
	}
	var assetID string
	var selected bool
	var provenance []byte
	if err = f.s.Pool.QueryRow(ctx, `SELECT asset_id,selected,provenance FROM takes WHERE id=$1`, strings.TrimPrefix(done.Result.ArtifactRefs[0], "take:")).Scan(&assetID, &selected, &provenance); err != nil {
		t.Fatal(err)
	}
	var prov struct {
		Kind          string          `json:"kind"`
		Normalization *speechWAVProof `json:"wavNormalization"`
	}
	if err = json.Unmarshal(provenance, &prov); err != nil || selected || prov.Kind != "speech_segment" || prov.Normalization == nil || prov.Normalization.ReceivedSHA256 != speechBytesSHA256(raw) {
		t.Fatal("source proof or candidate semantics lost", string(provenance), err)
	}
	stored, err := f.a.LoadAsset(ctx, Scope{}, assetID)
	if err != nil || speechBytesSHA256(stored) != prov.Normalization.NormalizedSHA256 {
		t.Fatal("wrong archived byte identity", err)
	}
	pcm, err := decodeSpeechWAV(t, stored, true)
	if err != nil || !bytes.Equal(pcm, raw[44:]) {
		t.Fatal("published media PCM differs", err)
	}
	spool, err = fresh.loadSpool(op)
	if err != nil || !bytes.Equal(spool.Artifacts[0].Data, raw) {
		t.Fatal("recovery changed original spool", err)
	}
	again, err := fresh.ExecuteStep(ctx, StepInput{in.ID, 1})
	if err != nil || again.Result.ArtifactRefs[0] != done.Result.ArtifactRefs[0] || posts.Load() != 1 || gets.Load() != 1 {
		t.Fatal("repeat created work", again, err)
	}
	var attempts, takes int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, in.ID).Scan(&attempts)
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1`, f.project.ID).Scan(&takes)
	if attempts != 1 || takes != 1 {
		t.Fatal("duplicate durable identity", attempts, takes)
	}
}

func TestSpeechWAVLegacyAssemblyProducesNewCandidatePreservingThreeOriginals(t *testing.T) {
	f := newSpeechFixture(t)
	ctx := context.Background()
	fixtures := speechWAVFixtures(t)
	f.segments = append(f.segments, domain.SpeechSegment{ID: domain.ID(), Text: "第三句测试。", VoiceVersionID: f.voice.ID, ContentRevision: 1})
	f.save(t, 3)
	revision := int64(4)
	scope := Scope{WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.p.UserID, ObjectIDs: []string{f.entity}, AllowGeneration: true}
	originals := map[string][]byte{}
	expectedPCM := []byte{}
	for i, line := range f.segments {
		raw := readSpeechWAVFixture(t, fixtures[i])
		ref, err := f.a.Sink(ctx, Run{Scope: scope}, "legacy-wav-source-"+line.ID, gateway.Artifact{Name: "original.wav", MIME: "audio/wav", Data: raw, Provenance: map[string]any{"kind": "speech_segment", "speechDocumentId": f.id, "speechSegmentId": line.ID, "speechDigest": domain.SpeechSegmentDigest(line, f.voice)}})
		if err != nil {
			t.Fatal(err)
		}
		takeID := strings.TrimPrefix(ref, "take:")
		f.command(t, "speech.adopt", domain.Row{"id": f.id, "segmentId": line.ID, "takeId": takeID}, map[string]int64{f.id: revision, takeID: 1})
		revision++
		var assetID string
		if err = f.s.Pool.QueryRow(ctx, `SELECT asset_id FROM takes WHERE id=$1`, takeID).Scan(&assetID); err != nil {
			t.Fatal(err)
		}
		originals[assetID] = raw
		expectedPCM = append(expectedPCM, raw[44:]...)
	}
	frozen, err := f.a.Repo.pinSpeechAssembly(ctx, scope, f.id, revision)
	if err != nil {
		t.Fatal(err)
	}
	run := Run{ID: domain.ID(), SessionID: domain.ID(), Scope: scope, Goal: "local repair-derived assembly fixture", Modality: "audio_assembly", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 3600}, SpeechAssembly: frozen, State: Queued, Revision: 1, PlanRevision: 1}
	if err = f.a.Repo.Create(ctx, run); err != nil {
		t.Fatal(err)
	}
	if err = f.a.Repo.TransitionForTest(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	f.a.Gateway = &gateway.Gateway{} // no provider capability: this is local-only work.
	done, err := f.a.ExecuteStep(ctx, StepInput{run.ID, 1})
	if err != nil || done.Outcome != "completed" || len(done.Result.ArtifactRefs) != 1 {
		t.Fatal(done, err)
	}
	var assetID string
	var selected bool
	var provenance []byte
	if err = f.s.Pool.QueryRow(ctx, `SELECT asset_id,selected,provenance FROM takes WHERE id=$1`, strings.TrimPrefix(done.Result.ArtifactRefs[0], "take:")).Scan(&assetID, &selected, &provenance); err != nil {
		t.Fatal(err)
	}
	var proof struct {
		Normalizations []speechAssemblyWAVProof `json:"sourceWAVNormalizations"`
	}
	if err = json.Unmarshal(provenance, &proof); err != nil || len(proof.Normalizations) != 3 || selected {
		t.Fatal("new candidate missing exact source corrections", err)
	}
	for _, p := range proof.Normalizations {
		raw, ok := originals[p.SourceAssetID]
		if !ok || p.Normalization.ReceivedSHA256 != speechBytesSHA256(raw) || p.Normalization.PCMHash != speechBytesSHA256(raw[44:]) {
			t.Fatal("incorrect legacy proof")
		}
	}
	wav, err := f.a.LoadAsset(ctx, scope, assetID)
	if err != nil {
		t.Fatal(err)
	}
	pcm, err := decodeSpeechWAV(t, wav, true)
	if err != nil || !bytes.Equal(pcm, expectedPCM) {
		t.Fatal("assembly not bit-exact", err)
	}
	for id, raw := range originals {
		after, err := f.a.LoadAsset(ctx, scope, id)
		if err != nil || !bytes.Equal(after, raw) {
			t.Fatal("old original changed", id, err)
		}
	}
	again, err := f.a.ExecuteStep(ctx, StepInput{run.ID, 1})
	if err != nil || again.Result.ArtifactRefs[0] != done.Result.ArtifactRefs[0] {
		t.Fatal("duplicate assembly", again, err)
	}
	var count int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1`, f.project.ID).Scan(&count)
	if count != 4 {
		t.Fatal("old sources replaced or duplicated", count)
	}
}

func TestSpeechWAVInvalidProviderOutputRemainsHeldWithoutRedispatch(t *testing.T) {
	f := newSpeechFixture(t)
	ctx := context.Background()
	raw := readSpeechWAVFixture(t, speechWAVFixtures(t)[0])
	raw = raw[:len(raw)-1] // An incomplete PCM frame must not be padded or guessed.
	var posts, gets atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			json.NewEncoder(w).Encode(domain.Row{"request_id": "invalid-wav-held", "output": domain.Row{"audio": domain.Row{"url": server.URL + "/audio.wav"}}})
			return
		}
		gets.Add(1)
		w.Write(raw)
	}))
	defer server.Close()
	g := &gateway.Gateway{Speech: gateway.Channel{Endpoint: server.URL, Model: "qwen3-tts-flash", APIKey: "mock-only", AllowHTTP: true}, SpeechProtocol: "dashscope", Client: server.Client(), DownloadClient: server.Client()}
	f.a.Gateway = g
	in := f.request(0)
	if response := speechPOST(f.service(g), in); response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	if err := f.a.Repo.TransitionForTest(ctx, in.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		fresh := *f.a
		fresh.Repo = NewRepository(f.s.Pool)
		result, err := fresh.ExecuteStep(ctx, StepInput{in.ID, 1})
		if err != nil || result.Outcome != "requires_input" || !strings.Contains(result.Reason, "SPEECH_MEDIA_HELD") {
			t.Fatal(result, err)
		}
		spool, err := fresh.loadSpool(in.ID + "-step-0001")
		if err != nil || len(spool.Artifacts) != 1 || !bytes.Equal(spool.Artifacts[0].Data, raw) {
			t.Fatal("held original was changed or lost", err)
		}
	}
	var count int
	f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1`, f.project.ID).Scan(&count)
	if count != 0 || posts.Load() != 1 || gets.Load() != 1 {
		t.Fatal("invalid output published or regenerated", count, posts.Load(), gets.Load())
	}
}

func TestSpeechWAVAssemblyRejectsChangedOriginalBeforeRepair(t *testing.T) {
	raw := readSpeechWAVFixture(t, speechWAVFixtures(t)[0])
	original := bytes.Clone(raw)
	a := &Activities{LoadAsset: func(context.Context, Scope, string) ([]byte, error) { return raw, nil }}
	run := Run{SpeechAssembly: &FrozenSpeechAssembly{Recipe: speechAssemblyRecipe, Segments: []SpeechAssemblySegment{{ID: domain.ID(), AssetID: domain.ID(), Size: int64(len(raw)), SHA256: strings.Repeat("0", 64)}}}}
	output, proof, err := a.renderSpeechAssembly(context.Background(), run)
	if err == nil || !strings.Contains(err.Error(), "size/hash") || output != nil || proof != nil || !bytes.Equal(raw, original) {
		t.Fatal("changed original entered repair", err)
	}
}
