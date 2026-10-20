package gateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// Local transport contract only: no claim that the configured paid account has
// generated a ten-second clip, nor that a returned source has enough frames.
func TestTenSecondFirstFrameVideoUsesExactProviderDuration(t *testing.T) {
	for _, model := range []string{"MiniMax-H3", "MiniMax-H3-Max"} {
		t.Run(model, func(t *testing.T) {
			firstFrame := referencePNG(t)
			var posts, queries, checkpoints atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" {
					queries.Add(1)
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				}
				posts.Add(1)
				var body map[string]any
				if json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != model || body["duration"] != float64(10) || body["ratio"] != "adaptive" || body["resolution"] != "768P" {
					t.Error("reviewed ten-second controls changed on actual outbound JSON")
				}
				content, ok := body["content"].([]any)
				if !ok || len(content) != 2 {
					t.Error("first-frame input shape changed")
				} else {
					frame := content[1].(map[string]any)
					if frame["role"] != "first_frame" || frame["image_url"].(map[string]any)["url"] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(firstFrame) {
						t.Error("first-frame bytes changed")
					}
				}
				json.NewEncoder(w).Encode(map[string]any{"task_id": "ten-second-original-ticket"})
			}))
			defer server.Close()
			gateway := &Gateway{Video: Channel{server.URL, model, "fixture-only", true}, VideoProtocol: "minimax", Client: server.Client()}
			var ticket ProviderJob
			request := Request{OperationID: "local-ten-second-fixture", Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "只执行已审阅动作。"}}, Video: &VideoInput{DurationSeconds: 10, Resolution: "768P", Ratio: "adaptive"}, Reference: &ReferenceImage{Role: "firstFrame", MIME: "image/png", Data: firstFrame}, Checkpoint: func(_ context.Context, job ProviderJob) error { checkpoints.Add(1); ticket = job; return nil }}
			result, err := gateway.Generate(context.Background(), request)
			var providerError *Error
			if !errors.As(err, &providerError) || providerError.Certainty != "accepted_pending" || result.ProviderJob == nil || posts.Load() != 1 || checkpoints.Load() != 1 {
				t.Fatal("original accepted ticket was lost", err)
			}
			if _, err := gateway.ResumeProvider(context.Background(), request, ticket); err == nil || posts.Load() != 1 || queries.Load() != 2 {
				t.Fatal("original-ticket lookup redispatched a ten-second request", err)
			}
			for _, invalid := range []int{3, 16} {
				request.Video.DurationSeconds = invalid
				if _, err := gateway.Generate(context.Background(), request); err == nil || posts.Load() != 1 {
					t.Fatal("out-of-range duration was clamped or dispatched", invalid)
				}
			}
		})
	}
}
