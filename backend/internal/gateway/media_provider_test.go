package gateway

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func mockWAV() []byte {
	b := make([]byte, 2044)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:8], uint32(len(b)-8))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:20], 16)
	binary.LittleEndian.PutUint16(b[20:22], 1)
	binary.LittleEndian.PutUint16(b[22:24], 1)
	binary.LittleEndian.PutUint32(b[24:28], 24000)
	binary.LittleEndian.PutUint32(b[28:32], 48000)
	binary.LittleEndian.PutUint16(b[32:34], 2)
	binary.LittleEndian.PutUint16(b[34:36], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:44], 2000)
	return b
}
func TestSpeechCheckpointBeforeDownloadAndRecoveryIsReadOnly(t *testing.T) {
	var posts, downloads atomic.Int32
	var server *httptest.Server
	checkpointed := false
	failDownload := true
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			in := b["input"].(map[string]any)
			if in["text"] != "这是原文。" || in["voice"] != "Cherry" || in["language_type"] != "Chinese" {
				t.Error("speech input changed")
			}
			json.NewEncoder(w).Encode(map[string]any{"request_id": "tts-receipt", "output": map[string]any{"audio": map[string]any{"url": server.URL + "/audio.wav"}}, "usage": map[string]any{"characters": 6}})
			return
		}
		downloads.Add(1)
		if !checkpointed {
			t.Error("download started before durable receipt")
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("provider credential forwarded to asset host")
		}
		if failDownload {
			w.WriteHeader(503)
			return
		}
		w.Write(mockWAV())
	}))
	defer server.Close()
	g := &Gateway{Speech: Channel{server.URL, "qwen3-tts-flash", "test-only", true}, SpeechProtocol: "dashscope", Client: server.Client(), DownloadClient: server.Client()}
	var ticket ProviderJob
	req := Request{OperationID: "test-op", Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "这是原文。", Voice: "Cherry", Language: "Chinese"}, Checkpoint: func(_ context.Context, j ProviderJob) error { ticket = j; checkpointed = true; return nil }}
	r, err := g.Generate(context.Background(), req)
	var ge *Error
	if !errors.As(err, &ge) || ge.Certainty != "accepted_pending" || r.ProviderJob == nil {
		t.Fatal("receipt not retained", err)
	}
	failDownload = false
	r, err = g.ResumeProvider(context.Background(), req, ticket)
	if err != nil || len(r.Artifacts) != 1 || r.Outcome != "confirmed_succeeded" || posts.Load() != 1 || downloads.Load() != 2 {
		t.Fatal("resume regenerated speech or failed archival", err)
	}
	if r.ProviderJob.DownloadURL != "" {
		t.Fatal("settled result retained signed URL")
	}
	g.Speech.APIKey = "other-account"
	if _, err = g.ResumeProvider(context.Background(), req, ticket); err == nil || downloads.Load() != 2 {
		t.Fatal("receipt crossed provider configuration")
	}
}
func TestVideoTaskCheckpointAndReadOnlyPolling(t *testing.T) {
	var posts, gets atomic.Int32
	var server *httptest.Server
	stored := false
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			if r.URL.Path != "/v2/video_generation" {
				t.Error("wrong video endpoint")
			}
			var b map[string]any
			json.NewDecoder(r.Body).Decode(&b)
			if b["duration"] != float64(4) || b["resolution"] != "768P" || b["ratio"] != "16:9" || b["generate_audio"] != nil {
				t.Error("unsupported or changed controls")
			}
			json.NewEncoder(w).Encode(map[string]any{"task_id": "12345"})
			return
		}
		if !stored {
			t.Error("query before durable task id")
		}
		gets.Add(1)
		if strings.HasPrefix(r.URL.Path, "/v2/query/") {
			json.NewEncoder(w).Encode(map[string]any{"task": map[string]any{"id": "12345", "status": "succeeded", "content": map[string]any{"url": server.URL + "/result.mp4"}, "usage": map[string]any{"output_seconds": 4}}})
			return
		}
		// Explicit parser fixture, media service independently ffprobes before registration.
		b := make([]byte, 64)
		binary.BigEndian.PutUint32(b[:4], 24)
		copy(b[4:], "ftypisom")
		copy(b[16:], "isommp42")
		w.Write(b)
	}))
	defer server.Close()
	g := &Gateway{Video: Channel{server.URL + "/v1", "MiniMax-H3", "test-only", true}, VideoProtocol: "minimax", Client: server.Client(), DownloadClient: server.Client(), PollInterval: time.Millisecond}
	var ticket ProviderJob
	req := Request{Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "An explicit test scene."}}, Video: &VideoInput{4, "768P", "16:9", ""}, Checkpoint: func(_ context.Context, j ProviderJob) error { stored = true; ticket = j; return nil }}
	r, err := g.Generate(context.Background(), req)
	if err != nil || len(r.Artifacts) != 1 || posts.Load() != 1 {
		t.Fatal("video failed", err)
	}
	_, err = g.ResumeProvider(context.Background(), req, ticket)
	if err != nil || posts.Load() != 1 || gets.Load() != 4 {
		t.Fatal("video retrieval repeated generation", err)
	}
	req.Video.DurationSeconds = 3
	if _, err = g.Generate(context.Background(), req); err == nil || posts.Load() != 1 {
		t.Fatal("invalid duration dispatched")
	}
}
func TestMediaRequiresDurableReceiptAndNeverResendsUnknownCreate(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		c, _, _ := w.(http.Hijacker).Hijack()
		c.Close()
	}))
	defer server.Close()
	g := &Gateway{Speech: Channel{server.URL, "qwen3-tts-flash", "test", true}, SpeechProtocol: "dashscope", Client: server.Client()}
	req := Request{Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "text", Voice: "Cherry", Language: "English"}}
	if _, err := g.Generate(context.Background(), req); err == nil || calls.Load() != 0 {
		t.Fatal("dispatched without durable callback")
	}
	req.Checkpoint = func(context.Context, ProviderJob) error { return nil }
	_, err := g.Generate(context.Background(), req)
	var ge *Error
	if !errors.As(err, &ge) || ge.Certainty != "unknown_outcome" || calls.Load() != 1 {
		t.Fatal("unknown create was resent", err)
	}
}
func TestGeneratedMediaRejectsLocalDestinations(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "169.254.169.254", "::1", "fc00::1", "0.0.0.0", "224.0.0.1", "0.0.0.1", "100.100.100.200", "198.18.0.1", "192.0.2.1", "::ffff:100.100.100.200", "64:ff9b::a9fe:a9fe", "64:ff9b:1::a9fe:a9fe", "2002:7f00:1::", "2001::7f00:1"} {
		if publicIP(net.ParseIP(s)) {
			t.Error("unsafe address", s)
		}
	}
	g := &Gateway{}
	for _, s := range []string{"file:///tmp/audio.wav", "http://localhost/a", "https://user:password@example.com/a"} {
		if _, _, err := g.downloadMedia(context.Background(), s, "speech"); err == nil {
			t.Error("unsafe URL", s)
		}
	}
}

func TestGeneratedMediaTransportRejectsReservedLiteralDNSAnswers(t *testing.T) {
	client := guardedDownloadClient()
	transport := client.Transport.(*http.Transport)
	if transport.Proxy != nil || client.CheckRedirect(nil, nil) == nil {
		t.Fatal("download proxy or redirects became enabled")
	}
	for _, raw := range []string{"100.100.100.200", "::ffff:100.100.100.200", "198.18.0.1", "64:ff9b::a9fe:a9fe", "64:ff9b:1::a9fe:a9fe", "2002:7f00:1::"} {
		t.Run(raw, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_, err := transport.DialContext(ctx, "tcp", net.JoinHostPort(raw, "443"))
			if err == nil || err.Error() != "non-public download address" {
				t.Fatalf("reserved DNS answer reached the dialer: %v", err)
			}
		})
	}
}
