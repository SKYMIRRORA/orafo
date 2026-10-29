package gateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHailuoOriginalTaskFileAndRestartRecovery(t *testing.T) {
	posts, queries, files := 0, 0, 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/video_generation":
			posts++
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if r.Method != "POST" || body["model"] != "MiniMax-Hailuo-2.3" || body["duration"] != float64(6) || body["prompt_optimizer"] != false || body["ratio"] != nil || r.Header.Get("X-Client-Request-Id") != "original-hailuo-operation" {
				t.Error("invalid Hailuo wire", body)
			}
			w.Write([]byte(`{"task_id":"original-task","base_resp":{"status_code":0}}`))
		case "/v1/query/video_generation":
			queries++
			if r.Method != "GET" || r.URL.Query().Get("task_id") != "original-task" {
				t.Error("wrong task query")
			}
			w.Write([]byte(`{"task_id":"original-task","status":"Success","file_id":"original-file","base_resp":{"status_code":0}}`))
		case "/v1/files/retrieve":
			files++
			if r.Method != "GET" || r.URL.Query().Get("file_id") != "original-file" {
				t.Error("wrong file query")
			}
			json.NewEncoder(w).Encode(map[string]any{"file": map[string]string{"file_id": "original-file", "download_url": server.URL + "/output.mp4"}, "base_resp": map[string]int{"status_code": 0}})
		case "/output.mp4":
			w.Write(fixtureMP4())
		default:
			t.Error("unexpected path", r.URL.Path)
		}
	}))
	defer server.Close()
	g := &Gateway{Video: Channel{Endpoint: server.URL, Model: "MiniMax-Hailuo-2.3", APIKey: "fixture-key", AllowHTTP: true}, VideoProtocol: "minimax-hailuo", Client: server.Client(), DownloadClient: server.Client()}
	var receipt ProviderJob
	r := Request{OperationID: "original-hailuo-operation", Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "A lamp"}}, Video: &VideoInput{DurationSeconds: 6, Resolution: "768P", Ratio: "adaptive"}, Checkpoint: func(_ context.Context, j ProviderJob) error { receipt = j; return nil }}
	out, err := g.Generate(context.Background(), r)
	if err != nil || posts != 1 || queries != 1 || files != 1 || len(out.Artifacts) != 1 || receipt.ID != "original-task" || receipt.Kind != "minimax-hailuo-video-v1" || out.ProviderJob.OutputSeconds != 0 {
		t.Fatalf("out=%+v receipt=%+v err=%v", out, receipt, err)
	}
	if !ready(t, g.ModelCatalog(), "minimax-hailuo-2.3") || ready(t, g.ModelCatalog(), "minimax-h3") {
		t.Fatal("wrong adapter bound")
	}
	if _, err = g.ResumeProvider(context.Background(), r, receipt); err != nil || posts != 1 || queries != 2 {
		t.Fatalf("recovery re-dispatched: %v posts=%d queries=%d", err, posts, queries)
	}
	g.Video.APIKey = "other-account"
	if _, err = g.ResumeProvider(context.Background(), r, receipt); err == nil || queries != 2 {
		t.Fatal("wrong account queried receipt", err)
	}
}

func TestHailuoUnsupportedControlsNeverDispatch(t *testing.T) {
	g := &Gateway{Video: Channel{Endpoint: "https://example.invalid", Model: "MiniMax-Hailuo-2.3", APIKey: "fixture"}, VideoProtocol: "minimax-hailuo"}
	for _, v := range []VideoInput{{DurationSeconds: 7, Resolution: "768P", Ratio: "adaptive"}, {DurationSeconds: 10, Resolution: "1080P", Ratio: "adaptive"}, {DurationSeconds: 6, Resolution: "768P", Ratio: "16:9"}} {
		if err := g.Validate(Request{Modality: "video", Count: 1, Video: &v, Messages: []Message{{Role: "user", Content: "lamp"}}, Checkpoint: func(context.Context, ProviderJob) error { return nil }}); err == nil {
			t.Fatal("unsupported control", v)
		}
	}
}
