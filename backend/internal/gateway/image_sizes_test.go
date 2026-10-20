package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMiniMaxAcceptsEveryProjectRatio(t *testing.T) {
	for _, size := range []string{"1536x864", "864x1536", "1024x1024", "1152x864", "864x1152", "1024x1280", "1536x656", "1536x1024", "1024x1536", ""} {
		if !ImageSizeAllowed("minimax", size) {
			t.Errorf("minimax rejected %q", size)
		}
	}
	if ImageSizeAllowed("minimax", "999x999") {
		t.Error("minimax accepted a size outside the ratio table")
	}
	for _, protocol := range []string{"", SeedreamEditAdapter} {
		for _, size := range []string{"1024x1024", "1536x1024", "1024x1536", ""} {
			if !ImageSizeAllowed(protocol, size) {
				t.Errorf("protocol %q rejected %q", protocol, size)
			}
		}
		if ImageSizeAllowed(protocol, "864x1536") {
			t.Errorf("protocol %q gained 864x1536", protocol)
		}
	}
}

func TestImageProvenanceRecordsPromptAndSize(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(pngBytes.Bytes())
	t.Run("minimax", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["width"] != float64(864) || body["height"] != float64(1536) {
				t.Errorf("9:16 size was not sent as width/height: %v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "provenance-receipt", "data": map[string]any{"image_base64": []string{encoded}}, "base_resp": map[string]any{"status_code": 0}})
		}))
		defer server.Close()
		g := &Gateway{Image: Channel{server.URL + "/v1/image_generation", "image-01", "fixture-only-key", true}, ImageProtocol: "minimax", Client: server.Client()}
		result, err := g.Generate(context.Background(), Request{OperationID: "provenance", Modality: "image", Count: 1, Size: "864x1536", MaxOutputTokens: 32, Messages: []Message{{Role: "user", Content: "雨夜街角"}}})
		if err != nil || len(result.Artifacts) != 1 {
			t.Fatal(err, len(result.Artifacts))
		}
		provenance := result.Artifacts[0].Provenance
		if prompt, _ := provenance["prompt"].(string); !strings.Contains(prompt, "雨夜街角") || provenance["size"] != "864x1536" {
			t.Fatalf("provenance does not record what was sent: %v", provenance)
		}
	})
	t.Run("long prompt keeps the first 4000 characters", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"b64_json": encoded}}})
		}))
		defer server.Close()
		g := &Gateway{Image: Channel{server.URL, "image-model", "fixture-only-key", true}, ImageResponseFormat: "b64_json", Client: server.Client()}
		result, err := g.Generate(context.Background(), Request{OperationID: "provenance-long", Modality: "image", Count: 1, Size: "1024x1536", MaxOutputTokens: 32, Messages: []Message{{Role: "user", Content: strings.Repeat("雨", 4001)}}})
		if err != nil || len(result.Artifacts) != 1 {
			t.Fatal(err, len(result.Artifacts))
		}
		if result.Artifacts[0].Provenance["prompt"] != strings.Repeat("雨", 4000) {
			t.Fatal("prompt provenance was not cut to the first 4000 characters")
		}
	})
}
