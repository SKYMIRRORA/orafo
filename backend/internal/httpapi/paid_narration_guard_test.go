package httpapi

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"orafo/internal/domain"
)

const paidNarrationTTSEndpoint = "https://dashscope.aliyuncs.com/api/v1/services/aigc/multimodal-generation/generation"
const paidNarrationASREndpoint = "https://api.minimaxi.com/v1/speech_to_text"
const paidNarrationText = "把桌上的旧书仔细整理好。"

type narrationRegenRealTransport struct {
	base          http.RoundTripper
	directory     string
	tts, asr      atomic.Int32
	mu            sync.Mutex
	asrSHA256     string
	asrDurationMS int64
}

func newPaidNarrationGuard(directory string, base http.RoundTripper) (*narrationRegenRealTransport, error) {
	if !filepath.IsAbs(directory) {
		return nil, fmt.Errorf("paid narration evidence directory must be an absolute new path")
	}
	if err := os.MkdirAll(filepath.Dir(directory), 0700); err != nil {
		return nil, err
	}
	if err := os.Mkdir(directory, 0700); err != nil {
		return nil, fmt.Errorf("paid narration evidence directory must not exist; reconcile original receipts: %w", err)
	}
	if base == nil {
		base = http.DefaultTransport
	}
	return &narrationRegenRealTransport{base: base, directory: directory}, nil
}

func validatePaidNarrationDuration(p domain.NarrationMillisecondPaddingV1) error {
	// PrepareNarrationMillisecondWAV has already verified the actual original
	// WAV/hash/sample proof. Bound both original samples and padded ASR duration.
	if p.SampleRate != 24000 || p.OriginalSamples < 1 || p.OriginalSamples > 24000*60 || p.DurationMS < 1 || p.DurationMS > 60000 {
		return fmt.Errorf("paid ASR requires the verified original candidate and padded source to be at most sixty seconds")
	}
	return nil
}

func (t *narrationRegenRealTransport) bindASR(durationMS int64, normalized []byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.tts.Load() != 1 || t.asrSHA256 != "" || durationMS < 1 || durationMS > 60000 || len(normalized) == 0 || len(normalized) > 2<<20 {
		return fmt.Errorf("paid ASR source cannot be bound before TTS, rebound or exceed sixty seconds")
	}
	t.asrSHA256 = fmt.Sprintf("%x", sha256.Sum256(normalized))
	t.asrDurationMS = durationMS
	return nil
}

func (t *narrationRegenRealTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return t.base.RoundTrip(r)
	}
	if r.Method != http.MethodPost || r.URL == nil || r.Body == nil {
		return nil, fmt.Errorf("unexpected paid narration request")
	}
	var name string
	switch r.URL.String() {
	case paidNarrationTTSEndpoint:
		name = "tts"
	case paidNarrationASREndpoint:
		name = "asr"
	default:
		return nil, fmt.Errorf("unexpected paid narration POST destination")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, (2<<20)+1))
	_ = r.Body.Close()
	if err != nil || len(raw) > 2<<20 {
		return nil, fmt.Errorf("paid narration request exceeds the reviewed body limit")
	}
	r.Body = io.NopCloser(bytes.NewReader(raw))
	intent := map[string]any{"schemaVersion": 1, "recordedAt": time.Now().UTC(), "test": "TestNarrationRegenerationRealProviderCandidateUnadoptedAndASR", "kind": name, "bodySHA256": fmt.Sprintf("%x", sha256.Sum256(raw)), "outcome": "dispatch_intent_only_reconcile_without_resend"}
	if name == "tts" {
		var body map[string]any
		if json.Unmarshal(raw, &body) != nil || len(body) != 2 || body["model"] != "qwen3-tts-flash" {
			return nil, fmt.Errorf("paid narration TTS model differs from reviewed scope")
		}
		input, ok := body["input"].(map[string]any)
		if !ok || len(input) != 3 || input["voice"] != "Cherry" || input["language_type"] != "Chinese" || input["text"] != paidNarrationText {
			return nil, fmt.Errorf("paid narration TTS voice, text or language differs from reviewed scope")
		}
		intent["model"], intent["voice"], intent["characters"] = "qwen3-tts-flash", "Cherry", len([]rune(paidNarrationText))
	} else {
		mediaType, parameters, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || mediaType != "multipart/form-data" || parameters["boundary"] == "" {
			return nil, fmt.Errorf("paid narration ASR multipart source is invalid")
		}
		reader := multipart.NewReader(bytes.NewReader(raw), parameters["boundary"])
		fields := map[string]string{}
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("paid narration ASR source is incomplete")
			}
			key := part.FormName()
			if _, duplicate := fields[key]; duplicate || !strings.Contains("|model|response_format|timestamp_level|stream|file|", "|"+key+"|") || key == "" {
				return nil, fmt.Errorf("paid narration ASR fields differ from reviewed scope")
			}
			content, err := io.ReadAll(part)
			if err != nil {
				return nil, fmt.Errorf("paid narration ASR part is incomplete")
			}
			if key == "file" {
				if part.FileName() != "asr-source.wav" {
					return nil, fmt.Errorf("paid narration ASR filename differs from reviewed scope")
				}
				fields[key] = fmt.Sprintf("%x", sha256.Sum256(content))
			} else {
				fields[key] = string(content)
			}
		}
		t.mu.Lock()
		matchesSource := t.asrSHA256 != "" && t.asrDurationMS > 0 && t.asrDurationMS <= 60000 && fields["file"] == t.asrSHA256
		intent["sourceSHA256"], intent["durationMillis"] = t.asrSHA256, t.asrDurationMS
		t.mu.Unlock()
		if len(fields) != 5 || fields["model"] != "asr-1.0" || fields["response_format"] != "verbose_json" || fields["timestamp_level"] != "sentence" || fields["stream"] != "false" || !matchesSource {
			return nil, fmt.Errorf("paid narration ASR model, controls or bounded candidate source differ from reviewed scope")
		}
		intent["model"] = "asr-1.0"
	}
	file, err := os.OpenFile(filepath.Join(t.directory, "paid-"+name+"-dispatch-intent.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf("paid narration intent already exists or cannot be created; no resend: %w", err)
	}
	writeErr := json.NewEncoder(file).Encode(intent)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		return nil, fmt.Errorf("paid narration intent was not durably recorded; no dispatch")
	}
	if name == "tts" {
		t.tts.Add(1)
	} else {
		t.asr.Add(1)
	}
	return t.base.RoundTrip(r)
}

type paidNarrationRoundTripFunc func(*http.Request) (*http.Response, error)

func (f paidNarrationRoundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func paidNarrationTTSRequest(t *testing.T, change func(map[string]any)) *http.Request {
	t.Helper()
	body := map[string]any{"model": "qwen3-tts-flash", "input": map[string]any{"text": paidNarrationText, "voice": "Cherry", "language_type": "Chinese"}}
	if change != nil {
		change(body)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r, err := http.NewRequest(http.MethodPost, paidNarrationTTSEndpoint, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Authorization", "Bearer synthetic-guard-sentinel")
	return r
}

func paidNarrationASRRequest(t *testing.T, data []byte, model string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, pair := range [][2]string{{"model", model}, {"response_format", "verbose_json"}, {"timestamp_level", "sentence"}, {"stream", "false"}} {
		if err := form.WriteField(pair[0], pair[1]); err != nil {
			t.Fatal(err)
		}
	}
	file, err := form.CreateFormFile("file", "asr-source.wav")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.Write(data); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := http.NewRequest(http.MethodPost, paidNarrationASREndpoint, &body)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", form.FormDataContentType())
	return r
}

func TestPaidNarrationGuardPersistsBeforeDispatchAndNeverResends(t *testing.T) {
	for _, uncertain := range []bool{false, true} {
		t.Run(fmt.Sprint(uncertain), func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "paid-run")
			calls := 0
			guard, err := newPaidNarrationGuard(directory, paidNarrationRoundTripFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				kind := "tts"
				if r.URL.String() == paidNarrationASREndpoint {
					kind = "asr"
				}
				raw, err := os.ReadFile(filepath.Join(directory, "paid-"+kind+"-dispatch-intent.json"))
				if err != nil || bytes.Contains(raw, []byte("synthetic-guard-sentinel")) {
					t.Fatal("intent absent before POST or contains authorization", err)
				}
				if uncertain {
					return nil, fmt.Errorf("synthetic response lost")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = guard.RoundTrip(paidNarrationTTSRequest(t, nil)); (err != nil) != uncertain {
				t.Fatal(err)
			}
			if _, err = guard.RoundTrip(paidNarrationTTSRequest(t, nil)); err == nil {
				t.Fatal("TTS resent")
			}
			data := []byte("synthetic-bounded-normalized-source")
			if err = guard.bindASR(2560, data); err != nil {
				t.Fatal(err)
			}
			if _, err = guard.RoundTrip(paidNarrationASRRequest(t, data, "asr-1.0")); (err != nil) != uncertain {
				t.Fatal(err)
			}
			if _, err = guard.RoundTrip(paidNarrationASRRequest(t, data, "asr-1.0")); err == nil {
				t.Fatal("ASR resent")
			}
			if calls != 2 || guard.tts.Load() != 1 || guard.asr.Load() != 1 {
				t.Fatal("real POST limits changed", calls, guard.tts.Load(), guard.asr.Load())
			}
			if _, err = newPaidNarrationGuard(directory, nil); err == nil {
				t.Fatal("a later process could reopen the paid evidence directory")
			}
		})
	}
}

func TestPaidNarrationGuardRejectsScopeBeforeIntent(t *testing.T) {
	for _, name := range []string{"model", "voice", "text", "destination", "asr-model", "asr-source"} {
		t.Run(name, func(t *testing.T) {
			directory := filepath.Join(t.TempDir(), "paid-run")
			calls := 0
			guard, err := newPaidNarrationGuard(directory, paidNarrationRoundTripFunc(func(*http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			request := paidNarrationTTSRequest(t, nil)
			wantCalls := 0
			switch name {
			case "model":
				request = paidNarrationTTSRequest(t, func(b map[string]any) { b["model"] = "other-model" })
			case "voice", "text":
				request = paidNarrationTTSRequest(t, func(b map[string]any) { b["input"].(map[string]any)[name] = "changed" })
			case "destination":
				request.URL.Host = "different.invalid"
			default:
				if _, err = guard.RoundTrip(request); err != nil {
					t.Fatal(err)
				}
				wantCalls = 1
				data := []byte("synthetic-source")
				if err = guard.bindASR(60000, data); err != nil {
					t.Fatal(err)
				}
				model := "asr-1.0"
				if name == "asr-model" {
					model = "other-model"
				} else {
					data = []byte("different-source")
				}
				request = paidNarrationASRRequest(t, data, model)
			}
			if _, err = guard.RoundTrip(request); err == nil || calls != wantCalls {
				t.Fatal("changed paid scope reached transport", err, calls)
			}
			entries, err := os.ReadDir(directory)
			if err != nil || len(entries) != wantCalls {
				t.Fatal("invalid request created an intent", entries, err)
			}
		})
	}
}

func TestPaidNarrationGuardBoundsActualCandidateDuration(t *testing.T) {
	for _, milliseconds := range []int64{-1, 0, 1, 60000, 60001} {
		proof := domain.NarrationMillisecondPaddingV1{SampleRate: 24000, OriginalSamples: milliseconds * 24, DurationMS: milliseconds}
		err := validatePaidNarrationDuration(proof)
		if (err == nil) != (milliseconds > 0 && milliseconds <= 60000) {
			t.Fatal(milliseconds, err)
		}
	}
	if err := validatePaidNarrationDuration(domain.NarrationMillisecondPaddingV1{SampleRate: 24000, OriginalSamples: 24000*60 + 1, DurationMS: 60000}); err == nil {
		t.Fatal("a long original candidate hidden behind a short duration accepted")
	}
	if _, err := newPaidNarrationGuard("relative-evidence", nil); err == nil {
		t.Fatal("relative evidence path accepted")
	}
	guard, err := newPaidNarrationGuard(filepath.Join(t.TempDir(), "paid-run"), paidNarrationRoundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err = guard.bindASR(1000, []byte("synthetic-source")); err == nil {
		t.Fatal("ASR source bound before TTS")
	}
	if _, err = guard.RoundTrip(paidNarrationTTSRequest(t, nil)); err != nil {
		t.Fatal(err)
	}
	for _, milliseconds := range []int64{-1, 0, 60001} {
		if err = guard.bindASR(milliseconds, []byte("synthetic-source")); err == nil {
			t.Fatal("unbounded ASR source accepted", milliseconds)
		}
	}
	if err = guard.bindASR(60000, []byte("synthetic-source")); err != nil {
		t.Fatal(err)
	}
	if err = guard.bindASR(1000, []byte("replacement")); err == nil {
		t.Fatal("ASR source rebound")
	}
}
