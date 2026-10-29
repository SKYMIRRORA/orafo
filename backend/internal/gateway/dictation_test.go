package gateway

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func pcmWAV(samples, rate int) []byte {
	dataBytes := samples * 2
	buf := make([]byte, 44+dataBytes)
	copy(buf[0:], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:], uint32(36+dataBytes))
	copy(buf[8:], "WAVE")
	copy(buf[12:], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:], 16)
	binary.LittleEndian.PutUint16(buf[20:], 1)
	binary.LittleEndian.PutUint16(buf[22:], 1)
	binary.LittleEndian.PutUint32(buf[24:], uint32(rate))
	binary.LittleEndian.PutUint32(buf[28:], uint32(rate*2))
	binary.LittleEndian.PutUint16(buf[32:], 2)
	binary.LittleEndian.PutUint16(buf[34:], 16)
	copy(buf[36:], "data")
	binary.LittleEndian.PutUint32(buf[40:], uint32(dataBytes))
	return buf
}

func TestDictateUsesQwenFlashWithoutLanguage(t *testing.T) {
	audio := pcmWAV(8000, 16000)
	wantModel := "qwen3-asr-flash"
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/api/v1/services/aigc/multimodal-generation/generation" || r.Header.Get("Authorization") != "Bearer test-only" || r.Header.Get("X-DashScope-SSE") != "disable" {
			t.Error("qwen request shape mismatch")
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != wantModel {
			t.Error("model mismatch")
			return
		}
		options := body["parameters"].(map[string]any)["asr_options"].(map[string]any)
		if _, sent := options["language"]; sent || options["enable_itn"] != false {
			t.Error("language or text normalization was sent")
		}
		messages := body["input"].(map[string]any)["messages"].([]any)
		content := messages[0].(map[string]any)["content"].([]any)
		dataURL := content[0].(map[string]any)["audio"].(string)
		encoded, ok := strings.CutPrefix(dataURL, "data:audio/wav;base64,")
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if !ok || err != nil || !bytesEqual(raw, audio) {
			t.Error("audio was not sent as the original wav")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"request_id": "req-1", "output": map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": []any{map[string]any{"text": "  夜色里的港口  "}}}}}}})
	}))
	defer server.Close()
	g := &Gateway{Dictation: Channel{server.URL, "qwen3-asr-flash", "test-only", true}, Client: server.Client()}
	text, err := g.Dictate(context.Background(), DictationInput{OperationID: "op-1", Data: audio})
	if err != nil || text != "夜色里的港口" || calls.Load() != 1 {
		t.Fatal(text, err)
	}
	wantModel = "qwen-audio-3.0-asr-flash"
	g.Dictation.Model = wantModel
	text, err = g.Dictate(context.Background(), DictationInput{OperationID: "op-2", Data: audio})
	if err != nil || text != "夜色里的港口" || calls.Load() != 2 {
		t.Fatal("explicit second model did not keep original channel", text, err)
	}
	raw, _ := json.Marshal(g.Capabilities())
	if strings.Contains(string(raw), "test-only") || strings.Contains(string(raw), server.URL) {
		t.Fatal("capability disclosed the dictation credential")
	}
	g.Dictation.Model = "asr-1.0"
	if _, err = g.Dictate(context.Background(), DictationInput{Data: audio}); err == nil || calls.Load() != 2 {
		t.Fatal("non-qwen model was dispatched", err)
	}
}

func TestDictateRejectsLocallyAndDoesNotRetry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(500)
	}))
	defer server.Close()
	g := &Gateway{Dictation: Channel{server.URL, "qwen3-asr-flash", "test-only", true}, Client: server.Client()}
	if _, err := g.Dictate(context.Background(), DictationInput{Data: []byte("not-wav")}); err == nil || calls.Load() != 0 {
		t.Fatal("invalid audio dispatched", err)
	}
	over := pcmWAV(8000*181, 8000)
	if _, err := g.Dictate(context.Background(), DictationInput{Data: over}); err == nil || calls.Load() != 0 {
		t.Fatal("overlong audio dispatched", err)
	}
	if _, err := g.Dictate(context.Background(), DictationInput{Data: pcmWAV(1600, 16000)}); err == nil || calls.Load() != 1 {
		t.Fatal("provider failure retried", err)
	}
	var ge *Error
	_, err := g.Dictate(context.Background(), DictationInput{Data: pcmWAV(1600, 16000)})
	if !errors.As(err, &ge) || ge.Certainty != "unknown_outcome" || calls.Load() != 2 {
		t.Fatal("uncertain outcome misclassified", err)
	}
}

func TestDictationChannelReusesQwenSpeechSettings(t *testing.T) {
	t.Setenv("ORAFO_DICTATION_ENDPOINT", "")
	t.Setenv("ORAFO_DICTATION_API_KEY", "")
	t.Setenv("ORAFO_DICTATION_MODEL", "")
	t.Setenv("ORAFO_TTS_ENDPOINT", "https://dashscope.example")
	t.Setenv("ORAFO_TTS_API_KEY", "test-tts-key")
	t.Setenv("ORAFO_TTS_MODEL", "qwen3-tts-flash")
	t.Setenv("ORAFO_TTS_PROVIDER", "dashscope")
	channel := dictationChannel()
	if channel.Endpoint != "https://dashscope.example" || channel.APIKey != "test-tts-key" || channel.Model != "qwen3-asr-flash" {
		t.Fatal("dictation did not reuse the qwen speech channel")
	}
	t.Setenv("ORAFO_DICTATION_ENDPOINT", "https://dictation.example")
	t.Setenv("ORAFO_DICTATION_API_KEY", "dictation-key")
	t.Setenv("ORAFO_DICTATION_MODEL", "qwen3-asr-flash-2025-11-01")
	channel = dictationChannel()
	if channel.Endpoint != "https://dictation.example" || channel.APIKey != "dictation-key" || channel.Model != "qwen3-asr-flash-2025-11-01" || !qwenDictationModel(channel.Model) {
		t.Fatal("explicit dictation channel was ignored")
	}
	if qwenDictationModel("qwen3-asr-flash-filetrans") || qwenDictationModel("fun-asr") {
		t.Fatal("file transcription model accepted for live dictation")
	}
}

func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestDictateReadsTheBodyOnce(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_ = json.NewEncoder(w).Encode(map[string]any{"request_id": "req-empty", "output": map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": []any{map[string]any{"text": " "}}}}}}})
	}))
	defer server.Close()
	g := &Gateway{Dictation: Channel{server.URL, "qwen3-asr-flash", "test-only", true}, Client: server.Client()}
	text, err := g.Dictate(context.Background(), DictationInput{Data: pcmWAV(800, 16000)})
	if err != nil || text != "" {
		t.Fatal(text, err)
	}
}
