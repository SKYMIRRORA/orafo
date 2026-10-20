package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"unicode"

	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/media"
)

type narrationRegenRealTransport struct {
	base     http.RoundTripper
	tts, asr atomic.Int32
}

func (t *narrationRegenRealTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == "POST" {
		switch {
		case r.URL.Hostname() == "dashscope.aliyuncs.com" && strings.HasSuffix(r.URL.Path, "/multimodal-generation/generation"):
			if t.tts.Add(1) > 1 {
				return nil, fmt.Errorf("real TTS repeat prohibited")
			}
		case r.URL.Hostname() == "api.minimaxi.com" && r.URL.Path == "/v1/speech_to_text":
			if t.asr.Add(1) > 1 {
				return nil, fmt.Errorf("real ASR repeat prohibited")
			}
		default:
			return nil, fmt.Errorf("unexpected real provider POST destination")
		}
	}
	return t.base.RoundTrip(r)
}

// This optional test sends exactly one real TTS request and one real ASR
// request. Its generation-1 baseline is explicitly synthetic. The real
// generation-2 candidate is NEVER adopted and has NO listening confirmation.
// It is separate from the synthetic complete-package regression.
func TestNarrationRegenerationRealProviderCandidateUnadoptedAndASR(t *testing.T) {
	if os.Getenv("ORAFO_REAL_NARRATION_REGEN") != "1" {
		t.Skip("explicit isolated real supplier run required")
	}
	if os.Getenv("ORAFO_NARRATION_REGEN_WIRE") == "" {
		t.Fatal("persistent original receipt evidence required")
	}
	realGateway := gateway.FromEnv()
	if realGateway.Speech.Model != "qwen3-tts-flash" || realGateway.SpeechVoice != "Cherry" || realGateway.SpeechProtocol != "dashscope" || realGateway.ASR.Model != "asr-1.0" || realGateway.Speech.APIKey == "" || realGateway.ASR.APIKey == "" {
		t.Fatal("expected authorized real audio channels unavailable")
	}
	transport := &narrationRegenRealTransport{base: http.DefaultTransport}
	realGateway.Client.Transport = transport
	x := newNarrationRegenFixture(t)
	var initial [3]harness.NarrationSoundResultV1
	var originalBytes [3][]byte
	for i := 0; i < 3; i++ {
		p, r := x.sound("sentence", i, 1, nil)
		x.adopt(i, p, r)
		initial[i] = r
		file, e := x.f.api.Assets.Resolve(x.ctx, x.f.actor, r.Candidate.AssetID)
		if e != nil {
			t.Fatal(e)
		}
		originalBytes[i], e = os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
	}
	before, _ := x.speech()
	parts := []domain.FilmSpeechSegmentEditV1{}
	for _, s := range before.Segments {
		parts = append(parts, domain.FilmSpeechSegmentEditV1{ID: s.ID, Text: s.Text, VoiceVersionID: s.VoiceVersionID, PauseAfterMS: s.PauseAfterMS})
	}
	parts[1].Text = narrationRegenTexts[3]
	x.save("real-provider-synthetic-baseline", domain.Row{"speech": before, "originalGeneration1": initial, "baseline": "explicit synthetic, not the user's previously approved audio"})
	x.step(domain.NarrationStepOperationV1{Kind: "speech-revise", Revise: &domain.NarrationSpeechRevisionV1{Segments: parts, Confirmed: true}})
	// Retain the original Service/Activities pointer so the actual generation-2
	// HTTP admission, config pin and Creative workflow all use the real adapter.
	x.w.Stop()
	x.w = nil
	*x.gateway = *realGateway
	x.startWorker()
	intent := filepath.Join(x.wireDir, "real-provider-dispatch-intent.json")
	f, e := os.OpenFile(intent, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		t.Fatal("existing dispatch intent must be reconciled; no automatic resend", e)
	}
	if e = json.NewEncoder(f).Encode(domain.Row{"invocationId": x.invocation, "sentenceId": parts[1].ID, "generation": 2, "text": parts[1].Text, "maxRealTTSPosts": 1, "maxRealASRPosts": 1, "baseline": "explicit synthetic three-sentence generation1", "realCandidateAdopted": false, "actualUserListening": false}); e != nil {
		f.Close()
		t.Fatal(e)
	}
	f.Close()
	p, candidate := x.sound("sentence", 1, 2, nil)
	if candidate.Candidate == nil || candidate.Candidate.Samples == initial[1].Candidate.Samples || candidate.Candidate.PCMSHA256 == initial[1].Candidate.PCMSHA256 || p.Selection.Request.Generation != 2 || transport.tts.Load() != 1 {
		t.Fatal("real generation2 candidate did not complete with a new actual duration")
	}
	after, _ := x.speech()
	for i := 0; i < 3; i++ {
		file, e := x.f.api.Assets.Resolve(x.ctx, x.f.actor, initial[i].Candidate.AssetID)
		if e != nil {
			t.Fatal(e)
		}
		b, e := os.ReadFile(file)
		if e != nil || !bytes.Equal(b, originalBytes[i]) {
			t.Fatal("original generation1 bytes changed")
		}
		if after.Segments[i].SelectedTakeID != before.Segments[i].SelectedTakeID {
			t.Fatal("new real candidate auto-adopted")
		}
		if i != 1 && !reflect.DeepEqual(before.Segments[i], after.Segments[i]) {
			t.Fatal("unrelated sentence changed")
		}
	}
	file, e := x.f.api.Assets.Resolve(x.ctx, x.f.actor, candidate.Candidate.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(x.wireDir, "real-middle-generation2.wav"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	padded, padding, e := media.PrepareNarrationMillisecondWAV(raw, *candidate.Candidate)
	if e != nil {
		t.Fatal(e)
	}
	paddedFile := filepath.Join(t.TempDir(), "source.wav")
	if e = os.WriteFile(paddedFile, padded, 0600); e != nil {
		t.Fatal(e)
	}
	normalizedFile := filepath.Join(t.TempDir(), "asr-source.wav")
	cmd := exec.CommandContext(x.ctx, "ffmpeg", "-nostdin", "-y", "-v", "error", "-i", paddedFile, "-map", "0:a:0", "-af", "atrim=start=0:end="+fmt.Sprintf("%.3f", float64(padding.DurationMS)/1000)+",asetpts=PTS-STARTPTS", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", normalizedFile)
	if e = cmd.Run(); e != nil {
		t.Fatal("actual ASR source normalization failed", e)
	}
	normalized, e := os.ReadFile(normalizedFile)
	if e != nil {
		t.Fatal(e)
	}
	asrInput := gateway.TranscriptionInput{OperationID: domain.ID(), FileName: "asr-source.wav", MIME: "audio/wav", Data: normalized, DurationMillis: padding.DurationMS, Language: "zh", Granularity: "sentence"}
	x.save("real-asr-dispatch-intent", domain.Row{"input": asrInput, "sourceCandidate": candidate.Candidate, "padding": padding, "normalizedSHA256": domain.ScriptHash(string(normalized)), "bytes": len(normalized), "adopted": false})
	result, e := realGateway.Transcribe(x.ctx, asrInput)
	if e != nil {
		x.save("real-asr-failure", domain.Row{"error": e.Error(), "noAutomaticResend": true})
		t.Fatal(e)
	}
	if transport.tts.Load() != 1 || transport.asr.Load() != 1 || result.ProviderRequestID == "" || len(result.Segments) == 0 {
		t.Fatal("real provider receipt or exact call count missing")
	}
	normalize := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) || unicode.IsPunct(r) {
				return -1
			}
			return r
		}, s)
	}
	textMatches := normalize(result.Text) == normalize(parts[1].Text)
	x.save("real-provider-result", domain.Row{"generation2": p, "candidate": candidate, "actualTranscript": result, "transcriptMatchesSentTextIgnoringWhitespaceAndPunctuation": textMatches, "submittedASR": asrInput, "normalizedSHA256": domain.ScriptHash(string(normalized)), "realTTSPosts": transport.tts.Load(), "realASRPosts": transport.asr.Load(), "syntheticBaselinePosts": x.posts.Load(), "originalBytesUnchanged": true, "unrelatedSentenceDocumentsUnchanged": true, "adopted": false, "actualUserListening": false, "packageCreated": false, "ASRScope": "technical candidate verification through the original Gateway adapter, no sentence-transcribe adoption"})
	if e = os.WriteFile(filepath.Join(x.wireDir, "real-asr-source.wav"), normalized, 0600); e != nil {
		t.Fatal(e)
	}
	current := x.read()
	if len(current.Packages) != 0 || len(current.CurrentAlignments) != 0 {
		t.Fatal("technical real candidate was presented as an adopted package/alignment")
	}
	x.save("real-candidate-waiting-review", current)
	if !textMatches {
		t.Fatal("actual ASR differs from submitted sentence; retain candidate for review")
	}
}
