package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func referencePNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if e := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 256, 256))); e != nil {
		t.Fatal(e)
	}
	return buf.Bytes()
}
func TestReferenceVideoHTTPExactFirstFrameAndResumeOnlyGET(t *testing.T) {
	raw := referencePNG(t)
	var posts, gets, checkpoints atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			gets.Add(1)
			w.WriteHeader(503)
			return
		}
		posts.Add(1)
		var body map[string]any
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if body["ratio"] != "adaptive" || body["duration"] != float64(4) || body["resolution"] != "768P" || body["generate_audio"] != nil {
			t.Error("provider controls differ from reviewed input")
		}
		items, ok := body["content"].([]any)
		if !ok || len(items) != 2 {
			t.Error("need one text and one first frame")
		} else {
			ref := items[1].(map[string]any)
			if ref["type"] != "image_url" || ref["role"] != "first_frame" || ref["image_url"].(map[string]any)["url"] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(raw) {
				t.Error("first frame original bytes differ")
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"task_id": "original-first-frame-ticket"})
	}))
	defer server.Close()
	g := &Gateway{Video: Channel{server.URL, "MiniMax-H3", "fixture-key", true}, VideoProtocol: "minimax", Client: server.Client()}
	var job ProviderJob
	req := Request{Modality: "video", Count: 1, Messages: []Message{{Role: "user", Content: "缓慢推进"}}, Video: &VideoInput{DurationSeconds: 4, Resolution: "768P", Ratio: "adaptive"}, Reference: &ReferenceImage{Role: "firstFrame", MIME: "image/png", Data: raw}, Checkpoint: func(_ context.Context, v ProviderJob) error { job = v; checkpoints.Add(1); return nil }}
	result, err := g.Generate(context.Background(), req)
	var ge *Error
	if !errors.As(err, &ge) || ge.Certainty != "accepted_pending" || result.ProviderJob == nil || checkpoints.Load() != 1 {
		t.Fatal("accepted receipt lost", err)
	}
	// Serialized request intentionally has no binary references. Ticket recovery
	// must not need to re-read, re-transform or re-POST original generation inputs.
	var restored Request
	encoded, _ := json.Marshal(req)
	json.Unmarshal(encoded, &restored)
	if restored.Reference != nil || bytes.Contains(encoded, []byte("data:image")) {
		t.Fatal("private reference serialized")
	}
	_, err = g.ResumeProvider(context.Background(), restored, job)
	if !errors.As(err, &ge) || ge.Certainty != "accepted_pending" || posts.Load() != 1 || gets.Load() != 2 {
		t.Fatal("resume generated again", err, posts.Load(), gets.Load())
	}
	for _, cap := range g.Capabilities() {
		if cap.ID == "video.first_frame" && (len(cap.Parameters["ratio"].Options) != 1 || cap.Parameters["ratio"].Options[0] != "adaptive") {
			t.Fatal("first frame advertised fixed aspect")
		}
	}
}
func TestReferenceUnsupportedRoleAndFixedRatioNeverPOST(t *testing.T) {
	raw := referencePNG(t)
	var posts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { posts.Add(1); w.WriteHeader(500) }))
	defer server.Close()
	g := &Gateway{Image: Channel{server.URL, "image-01", "fixture-key", true}, ImageProtocol: "minimax", Video: Channel{server.URL, "MiniMax-H3", "fixture-key", true}, VideoProtocol: "minimax", Client: server.Client()}
	for _, req := range []Request{
		{Modality: "image", Count: 1, MaxOutputTokens: 1, Reference: &ReferenceImage{Role: "product", MIME: "image/png", Data: raw}},
		{Modality: "image", Count: 1, MaxOutputTokens: 1, Reference: &ReferenceImage{Role: "style", MIME: "image/png", Data: raw}},
		{Modality: "video", Count: 1, Video: &VideoInput{DurationSeconds: 4, Resolution: "768P", Ratio: "16:9"}, Reference: &ReferenceImage{Role: "firstFrame", MIME: "image/png", Data: raw}},
	} {
		_, err := g.Generate(context.Background(), req)
		var ge *Error
		if !errors.As(err, &ge) || ge.Certainty != "not_dispatched" {
			t.Fatal("unsupported reference not rejected", err)
		}
	}
	if posts.Load() != 0 {
		t.Fatal("invalid reference reached network")
	}
}
