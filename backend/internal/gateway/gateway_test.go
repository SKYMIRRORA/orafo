package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestRealProtocolAdapterWithExplicitMockServer(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Authorization") != "Bearer test-only-key" {
			t.Error("authorization missing")
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			t.Error("invalid json")
		}
		if body["model"] != "test-model" {
			t.Error("model not bound")
		}
		w.Header().Set("x-request-id", "mock-receipt-1")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "MOCK TEST RESULT"}}}, "usage": map[string]any{"prompt_tokens": 11, "completion_tokens": 4}})
	}))
	defer server.Close()
	g := &Gateway{Text: Channel{server.URL, "test-model", "test-only-key", true}, Client: server.Client()}
	result, e := g.Generate(context.Background(), Request{OperationID: "test-op", Modality: "text", Count: 1, MaxOutputTokens: 50, Messages: []Message{{Role: "user", Content: "test"}}})
	if e != nil {
		t.Fatal(e)
	}
	if result.Text != "MOCK TEST RESULT" || result.ProviderRequestID != "mock-receipt-1" || result.InputTokens != 11 || requests.Load() != 1 {
		t.Fatalf("bad result: %+v", result)
	}
	b, _ := json.Marshal(g.Capabilities())
	if strings.Contains(string(b), "test-only-key") || strings.Contains(string(b), server.URL) {
		t.Fatal("capability response disclosed credentials or endpoint")
	}
}
func TestUnknownOutcomeNeverRetries(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		h := w.(http.Hijacker)
		conn, _, _ := h.Hijack()
		conn.Close()
	}))
	defer server.Close()
	g := &Gateway{Text: Channel{server.URL, "test", "test-key", true}, Client: server.Client()}
	_, e := g.Generate(context.Background(), Request{OperationID: "test", Modality: "text", Count: 1, MaxOutputTokens: 20})
	var pe *Error
	if !errors.As(e, &pe) || pe.Certainty != "unknown_outcome" || pe.Retryable {
		t.Fatalf("unsafe failure classification: %v", e)
	}
	if requests.Load() != 1 {
		t.Fatal("provider request retried")
	}
}
func TestImageDecodesBeforeSuccess(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{255, 0, 255, 255})
		}
	}
	var pngBytes bytes.Buffer
	_ = png.Encode(&pngBytes, img)
	payload := pngBytes.Bytes()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(payload)}}})
	}))
	defer server.Close()
	g := &Gateway{Image: Channel{server.URL, "test-image", "test-key", true}, Client: server.Client()}
	req := Request{Modality: "image", Count: 1, MaxOutputTokens: 20}
	result, e := g.Generate(context.Background(), req)
	if e != nil || len(result.Artifacts) != 1 {
		t.Fatalf("valid mock png failed: %v", e)
	}
	payload = payload[:30]
	if _, e = g.Generate(context.Background(), req); e == nil {
		t.Fatal("truncated image was accepted")
	}
}
func TestUnsupportedCapabilitiesFailBeforeRequest(t *testing.T) {
	g := &Gateway{}
	if e := g.Validate(Request{Modality: "video", Count: 1, MaxOutputTokens: 5}); e == nil {
		t.Fatal("unsupported video accepted")
	}
	if e := g.Validate(Request{Modality: "text", Count: 1, MaxOutputTokens: 5}); e == nil {
		t.Fatal("unconfigured provider accepted")
	}
}
