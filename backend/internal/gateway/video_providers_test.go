package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestWanAndSeedanceAndViduCreateThenQueryWithoutResend(t *testing.T) {
	var posts atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			switch r.URL.Path {
			case "/api/v1/services/aigc/video-generation/video-synthesis":
				if r.Header.Get("X-DashScope-Async") != "enable" || body["model"] != "wan3.0-video" {
					t.Error("wan create", r.Header.Get("X-DashScope-Async"), body["model"])
				}
				json.NewEncoder(w).Encode(map[string]any{"output": map[string]any{"task_id": "wan-task", "task_status": "PENDING"}})
			case "/api/v3/contents/generations/tasks":
				if body["draft"] != true || body["resolution"] != "480p" || body["model"] != "doubao-seedance-2-5-260628" {
					t.Error("seedance draft", body)
				}
				json.NewEncoder(w).Encode(map[string]any{"id": "seed-task"})
			case "/ent/v2/img2video":
				if r.Header.Get("Authorization") != "Token vidu-key" || body["model"] != "viduq4-preview" {
					t.Error("vidu create", r.Header.Get("Authorization"), body["model"])
				}
				json.NewEncoder(w).Encode(map[string]any{"task_id": "vidu-task"})
			default:
				t.Error("unexpected post", r.URL.Path)
			}
			return
		}
		switch r.URL.Path {
		case "/api/v1/tasks/wan-task":
			json.NewEncoder(w).Encode(map[string]any{"output": map[string]any{"task_id": "wan-task", "task_status": "SUCCEEDED", "video_url": server.URL + "/wan.mp4"}, "usage": map[string]any{"output_video_duration": 5}})
		case "/api/v3/contents/generations/tasks/seed-task":
			json.NewEncoder(w).Encode(map[string]any{"id": "seed-task", "status": "succeeded", "content": map[string]any{"video_url": server.URL + "/seed.mp4"}, "duration": 4})
		case "/ent/v2/tasks/vidu-task/creations":
			if r.Header.Get("Authorization") != "Token vidu-key" {
				t.Error("vidu query auth")
			}
			json.NewEncoder(w).Encode(map[string]any{"id": "vidu-task", "state": "success", "creations": []any{map[string]any{"url": server.URL + "/vidu.mp4"}}})
		default:
			w.Write(fixtureMP4())
		}
	}))
	defer server.Close()
	checkpoint := func(context.Context, ProviderJob) error { return nil }
	wan := &Gateway{Video: Channel{server.URL, "wan3.0-video", "wan-key", true}, VideoProtocol: "wan", Client: server.Client(), DownloadClient: server.Client(), PollInterval: time.Millisecond}
	if _, err := wan.Generate(context.Background(), Request{OperationID: "wan-op", Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "海边奔跑"}}, Video: &VideoInput{DurationSeconds: 5, Resolution: "720P", Ratio: "16:9"}, Checkpoint: checkpoint}); err != nil || posts.Load() != 1 {
		t.Fatal("wan", err)
	}
	seed := &Gateway{Video: Channel{server.URL + "/api/v3", "doubao-seedance-2-5-260628", "seed-key", true}, VideoProtocol: "seedance", VideoDraft: true, Client: server.Client(), DownloadClient: server.Client(), PollInterval: time.Millisecond}
	if _, err := seed.Generate(context.Background(), Request{OperationID: "seed-op", Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "样片"}}, Video: &VideoInput{DurationSeconds: 4, Resolution: "480p", Ratio: "16:9"}, Checkpoint: checkpoint}); err != nil || posts.Load() != 2 {
		t.Fatal("seedance", err)
	}
	frame := referencePNG(t)
	vidu := &Gateway{Video: Channel{server.URL, "viduq4-preview", "vidu-key", true}, VideoProtocol: "vidu", Client: server.Client(), DownloadClient: server.Client(), PollInterval: time.Millisecond}
	if _, err := vidu.Generate(context.Background(), Request{OperationID: "vidu-op", Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "人物走动"}}, Video: &VideoInput{DurationSeconds: 5, Resolution: "720p", Ratio: "16:9"}, Reference: &ReferenceImage{Role: "firstFrame", MIME: "image/png", Data: frame}, Checkpoint: checkpoint}); err != nil || posts.Load() != 3 {
		t.Fatal("vidu", err)
	}
	if _, err := vidu.Generate(context.Background(), Request{OperationID: "vidu-text", Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "没有首帧"}}, Video: &VideoInput{DurationSeconds: 5, Resolution: "720p", Ratio: "16:9"}, Checkpoint: checkpoint}); err == nil || posts.Load() != 3 {
		t.Fatal("vidu text-only was dispatched", err)
	}
}

func TestVideoCatalogReadyFollowsTheConfiguredModel(t *testing.T) {
	wan := (&Gateway{Video: Channel{Endpoint: "https://example.test", Model: "wan3.0-video", APIKey: "k"}, VideoProtocol: "wan"}).ModelCatalog()
	if !ready(t, wan, "wan-3.0") || !ready(t, wan, "wan-3.0-prime") || ready(t, wan, "minimax-h3") || findCatalog(t, wan, "wan-3.0-prime").ConfiguredModel != "wan3.0-video-prime" {
		t.Fatal(wan)
	}
	full := (&Gateway{Video: Channel{Endpoint: "https://example.test/api/v3", Model: "doubao-seedance-2-5-260628", APIKey: "k"}, VideoProtocol: "seedance"}).ModelCatalog()
	if !ready(t, full, "seedance-2.5") || !ready(t, full, "seedance-2.0") || ready(t, full, "seedance-2.5-sample") {
		t.Fatal(full)
	}
	draft := (&Gateway{Video: Channel{Endpoint: "https://example.test/api/v3", Model: "doubao-seedance-2-5-260628", APIKey: "k"}, VideoProtocol: "seedance", VideoDraft: true}).ModelCatalog()
	if ready(t, draft, "seedance-2.5") || !ready(t, draft, "seedance-2.5-sample") || !ready(t, draft, "seedance-2.0") {
		t.Fatal(draft)
	}
}

func TestVideoChannelServesEveryModelTheAdapterKnows(t *testing.T) {
	wan := &Gateway{Video: Channel{Endpoint: "https://example.test", Model: "wan3.0-video", APIKey: "k"}, VideoProtocol: "wan"}
	request := Request{Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "雨"}}, Video: &VideoInput{DurationSeconds: 6, Resolution: "720P", Ratio: "16:9", Model: "wan3.0-video-prime"}, Checkpoint: func(context.Context, ProviderJob) error { return nil }}
	if err := wan.Validate(request); err != nil {
		t.Fatal(err)
	}
	model, err := wan.selectedVideoModel(request)
	if err != nil || model != "wan3.0-video-prime" {
		t.Fatal(model, err)
	}
	request.Video.Model = "viduq4-preview"
	if err := wan.Validate(request); err == nil {
		t.Fatal("foreign video model was accepted")
	}
	minimax := &Gateway{Video: Channel{Endpoint: "https://example.test", Model: "MiniMax-H3", APIKey: "k"}, VideoProtocol: "minimax"}
	for _, tc := range []struct {
		model              string
		accepted, rejected string
	}{{"MiniMax-H3-Highspeed", "768P", "480P"}, {"MiniMax-H3-Lite", "480P", "2K"}} {
		request.Video.Model, request.Video.Resolution = tc.model, tc.accepted
		if err := minimax.Validate(request); err != nil {
			t.Fatal("new exact model not on original channel", tc.model, err)
		}
		model, err := minimax.SelectedVideoModel(request)
		if err != nil || model != tc.model {
			t.Fatal(model, err)
		}
		request.Video.Resolution = tc.rejected
		if err := minimax.Validate(request); err == nil {
			t.Fatal("unsupported resolution accepted", tc.model, tc.rejected)
		}
	}
}
