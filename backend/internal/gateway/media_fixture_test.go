package gateway

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func fixtureMP4() []byte {
	data := make([]byte, 64)
	binary.BigEndian.PutUint32(data[:4], 24)
	copy(data[4:], "ftypisom")
	copy(data[16:], "isommp42")
	return data
}

func setFixtureMediaEnv(t *testing.T, origin string) {
	t.Helper()
	t.Setenv("ORAFO_PROFILE", "test")
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	t.Setenv("ORAFO_FIXTURE_MEDIA_DOWNLOAD_ORIGIN", origin)
	t.Setenv("ORAFO_VIDEO_ENDPOINT", origin+"/v1")
	t.Setenv("ORAFO_VIDEO_MODEL", "MiniMax-H3")
	t.Setenv("ORAFO_VIDEO_PROVIDER", "minimax")
	t.Setenv("ORAFO_VIDEO_API_KEY", "fixture-only-key")
}

func TestFromEnvFixtureVideoArchivesOriginalReceipt(t *testing.T) {
	var posts, queries, downloads atomic.Int32
	stored := false
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "POST" && r.URL.Path == "/v2/video_generation":
			posts.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"task_id": "original-ticket"})
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/v2/query/"):
			if !stored {
				t.Error("query before durable receipt")
			}
			queries.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"task": map[string]any{"id": "original-ticket", "status": "succeeded", "content": map[string]any{"url": server.URL + "/fixtures/video.mp4"}, "usage": map[string]any{"output_seconds": 5}}})
		case r.Method == "GET" && r.URL.Path == "/fixtures/video.mp4":
			downloads.Add(1)
			if !stored || r.Header.Get("Authorization") != "" {
				t.Error("unsafe download before receipt or with provider credential")
			}
			w.Write(fixtureMP4())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	setFixtureMediaEnv(t, server.URL)
	g := FromEnv()
	g.PollInterval = time.Millisecond
	var receipt ProviderJob
	request := Request{OperationID: "original-operation", Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "fixture scene"}}, Video: &VideoInput{5, "768P", "16:9", ""}, Checkpoint: func(_ context.Context, job ProviderJob) error { receipt = job; stored = true; return nil }}
	result, err := g.Generate(context.Background(), request)
	if err != nil || len(result.Artifacts) != 1 || posts.Load() != 1 || queries.Load() != 1 || downloads.Load() != 1 {
		t.Fatalf("FromEnv failed to archive fixture: %v posts=%d queries=%d downloads=%d", err, posts.Load(), queries.Load(), downloads.Load())
	}
	result, err = g.ResumeProvider(context.Background(), request, receipt)
	if err != nil || len(result.Artifacts) != 1 || posts.Load() != 1 || queries.Load() != 2 || downloads.Load() != 2 {
		t.Fatalf("retrieval did not preserve original ticket: %v posts=%d queries=%d downloads=%d", err, posts.Load(), queries.Load(), downloads.Load())
	}
}

func TestFixtureMediaDownloadRejectsProductionPrivateAndOtherOrigins(t *testing.T) {
	var downloads atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { downloads.Add(1); w.Write(fixtureMP4()) }))
	defer server.Close()
	cases := []struct{ name, profile, allow, origin, endpoint, target, modality string }{
		{"production", "production", "true", server.URL, server.URL, server.URL + "/video.mp4", "video"},
		{"http_disabled", "test", "false", server.URL, server.URL, server.URL + "/video.mp4", "video"},
		{"missing_opt_in", "test", "true", "", server.URL, server.URL + "/video.mp4", "video"},
		{"private_address", "test", "true", "http://10.0.0.1:8809", "http://10.0.0.1:8809", "http://10.0.0.1:8809/video.mp4", "video"},
		{"dns_loopback", "test", "true", "http://localhost:8809", "http://localhost:8809", "http://localhost:8809/video.mp4", "video"},
		{"missing_port", "test", "true", "http://127.0.0.1", "http://127.0.0.1", "http://127.0.0.1/video.mp4", "video"},
		{"origin_path", "test", "true", server.URL + "/fixtures", server.URL, server.URL + "/video.mp4", "video"},
		{"provider_mismatch", "test", "true", server.URL, "http://127.0.0.1:1", server.URL + "/video.mp4", "video"},
		{"target_mismatch", "test", "true", server.URL, server.URL, "http://127.0.0.1:1/video.mp4", "video"},
		{"modality_mismatch", "test", "true", server.URL, server.URL, server.URL + "/audio.wav", "speech"},
	}
	for _, row := range cases {
		t.Run(row.name, func(t *testing.T) {
			setFixtureMediaEnv(t, row.origin)
			t.Setenv("ORAFO_PROFILE", row.profile)
			t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", row.allow)
			t.Setenv("ORAFO_VIDEO_ENDPOINT", row.endpoint)
			t.Setenv("ORAFO_TTS_ENDPOINT", "https://example.invalid/tts")
			if _, _, err := FromEnv().downloadMedia(context.Background(), row.target, row.modality); err == nil {
				t.Fatal("unsafe fixture download accepted")
			}
		})
	}
	if downloads.Load() != 0 {
		t.Fatal("rejected configuration reached fixture host")
	}
}

func TestFixtureMediaDownloadDoesNotFollowRedirect(t *testing.T) {
	var redirected atomic.Int32
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Add(1); w.Write(fixtureMP4()) }))
	defer destination.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL+"/video.mp4", http.StatusFound)
	}))
	defer server.Close()
	setFixtureMediaEnv(t, server.URL)
	if _, _, err := FromEnv().downloadMedia(context.Background(), server.URL+"/redirect", "video"); err == nil {
		t.Fatal("redirect accepted")
	}
	if redirected.Load() != 0 {
		t.Fatal("download escaped pinned fixture origin")
	}
}

func TestVideoRetrievalTimeoutPreservesOuterContextAndOriginalReceipt(t *testing.T) {
	for _, phase := range []string{"query", "download"} {
		t.Run(phase, func(t *testing.T) {
			var posts atomic.Int32
			var ready atomic.Bool
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "POST" {
					posts.Add(1)
					json.NewEncoder(w).Encode(map[string]any{"task_id": "slow-original"})
					return
				}
				if strings.HasPrefix(r.URL.Path, "/v2/query/") {
					status := "succeeded"
					if phase == "query" && !ready.Load() {
						status = "running"
					}
					json.NewEncoder(w).Encode(map[string]any{"task": map[string]any{"id": "slow-original", "status": status, "content": map[string]any{"url": server.URL + "/video.mp4"}}})
					return
				}
				if !ready.Load() {
					<-r.Context().Done()
					return
				}
				w.Write(fixtureMP4())
			}))
			defer server.Close()
			setFixtureMediaEnv(t, server.URL)
			g := FromEnv()
			g.PollInterval, g.VideoRetrievalTimeout = time.Millisecond, 40*time.Millisecond
			outer, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			request := Request{Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "slow fixture"}}, Video: &VideoInput{5, "768P", "16:9", ""}, Checkpoint: func(context.Context, ProviderJob) error { return nil }}
			result, err := g.Generate(outer, request)
			var providerError *Error
			if !errors.As(err, &providerError) || providerError.Certainty != "accepted_pending" || result.ProviderJob == nil || result.ProviderJob.ID != "slow-original" || outer.Err() != nil {
				t.Fatalf("retrieval timeout consumed parent or lost receipt: %v outer=%v", err, outer.Err())
			}
			ready.Store(true)
			g.VideoRetrievalTimeout = time.Second
			result, err = g.ResumeProvider(outer, request, *result.ProviderJob)
			if err != nil || len(result.Artifacts) != 1 || posts.Load() != 1 {
				t.Fatalf("same-ticket recovery failed: %v posts=%d", err, posts.Load())
			}
		})
	}
}

func TestVideoRetrievalReservesThirtySecondsBeforeParentDeadline(t *testing.T) {
	parent, cancel := context.WithTimeout(context.Background(), 31*time.Second)
	defer cancel()
	child, finish := (&Gateway{}).videoRetrievalContext(parent)
	defer finish()
	parentDeadline, _ := parent.Deadline()
	childDeadline, _ := child.Deadline()
	if parentDeadline.Sub(childDeadline) != 30*time.Second {
		t.Fatal("activity persistence window was not reserved")
	}
}
