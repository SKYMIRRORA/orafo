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
	"testing"
)

func TestNamedImageProvidersDecodeOnePNG(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	encoded := base64.StdEncoding.EncodeToString(pngBytes.Bytes())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Fatal("body")
		}
		switch body["model"] {
		case "image-01-live":
			if body["aspect_ratio"] != "16:9" || body["width"] != nil || body["subject_reference"] == nil {
				t.Fatalf("live body %v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "live-1", "data": map[string]any{"image_base64": []string{encoded}}, "base_resp": map[string]any{"status_code": 0}})
		case "qwen-image-3.0-pro":
			if body["prompt_extend"] != false || body["watermark"] != false || body["size"] != "1024x1024" {
				t.Fatalf("qwen body %v", body)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"b64_json": encoded}}})
		default:
			t.Fatalf("model %v", body["model"])
		}
	}))
	defer server.Close()
	pngRef := pngBytes.Bytes()
	g := &Gateway{
		Image:         Channel{server.URL, "image-01", "fixture-key", true},
		ImageProtocol: "minimax",
		QwenImage:     Channel{server.URL, "qwen-image-3.0-pro", "fixture-key", true},
		Client:        server.Client(),
	}
	live, err := g.Generate(context.Background(), Request{OperationID: "live", Modality: "image", ImageProvider: "image-01-live", Count: 1, Size: "1536x864", MaxOutputTokens: 32, Messages: []Message{{Role: "user", Content: "夜色港口"}}, ImageReferences: &ImageReferenceInputV1{Images: []ImageReferenceBytesV1{{MIME: "image/png", Data: pngRef}}}})
	if err != nil || len(live.Artifacts) != 1 || live.Execution.ProviderModel != "image-01-live" {
		t.Fatal(err, live.Execution)
	}
	qwen, err := g.Generate(context.Background(), Request{OperationID: "qwen", Modality: "image", ImageProvider: "qwen-image-3.0-pro", Count: 1, Size: "1024x1024", MaxOutputTokens: 32, Messages: []Message{{Role: "user", Content: "雨后的街"}}})
	if err != nil || len(qwen.Artifacts) != 1 || !bytes.Equal(qwen.Artifacts[0].Data, pngBytes.Bytes()) || qwen.Execution.ProviderAdapter != qwenImageAdapter {
		t.Fatal(err, qwen.Execution)
	}
	if _, err = g.Generate(context.Background(), Request{OperationID: "wide", Modality: "image", ImageProvider: "image-01-live", Count: 1, Size: "1536x656", MaxOutputTokens: 32, Messages: []Message{{Role: "user", Content: "超宽"}}, ImageReferences: &ImageReferenceInputV1{Images: []ImageReferenceBytesV1{{MIME: "image/png", Data: pngRef}}}}); err == nil {
		t.Fatal("21:9 is not an image-01-live ratio")
	}
}

func TestLocalImageStaysOnLoopback(t *testing.T) {
	t.Setenv("ORAFO_LOCAL_IMAGE_ENDPOINT", "http://example.com/v1/images/generations")
	t.Setenv("ORAFO_LOCAL_IMAGE_MODEL", "qwen-image-2.1")
	t.Setenv("ORAFO_LOCAL_IMAGE_API_KEY", "local-dev")
	if channelValid(localImageFromEnv()) {
		t.Fatal("non-loopback local image endpoint must stay closed")
	}
	t.Setenv("ORAFO_LOCAL_IMAGE_ENDPOINT", "http://127.0.0.1:8795/v1/images/generations")
	if !channelValid(localImageFromEnv()) {
		t.Fatal("loopback local image endpoint should be usable")
	}
}
