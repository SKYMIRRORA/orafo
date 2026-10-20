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

func TestMiniMaxNativeProtocolReturnsDecodedImmutableImage(t *testing.T) {
	var pngBytes bytes.Buffer
	if err := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if r.URL.Path != "/v1/image_generation" || body["response_format"] != "base64" || body["prompt_optimizer"] != false || body["width"] != float64(1536) || body["height"] != float64(1024) || body["size"] != nil {
			t.Errorf("native request did not preserve controls: %v", body)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "minimax-explicit-mock-receipt", "data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(pngBytes.Bytes())}}, "base_resp": map[string]any{"status_code": 0}})
	}))
	defer server.Close()
	g := &Gateway{Image: Channel{server.URL + "/v1/image_generation", "image-01", "fixture-only-key", true}, ImageProtocol: "minimax", Client: server.Client()}
	result, err := g.Generate(context.Background(), Request{OperationID: "explicit-mock", Modality: "image", Count: 1, Size: "1536x1024", MaxOutputTokens: 32, Messages: []Message{{Role: "user", Content: "test native protocol"}}})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || result.ProviderRequestID != "minimax-explicit-mock-receipt" || len(result.Artifacts) != 1 || !bytes.Equal(result.Artifacts[0].Data, pngBytes.Bytes()) {
		t.Fatal("output bytes or receipt were lost")
	}
	wantExecution := ExecutionSummary{SchemaVersion: 1, OperationID: "explicit-mock", Modality: "image", ProviderModel: "image-01", ProviderAdapter: miniMaxImageGenerationsAdapter, DispatchState: "attempted"}
	if result.Execution == nil || *result.Execution != wantExecution {
		t.Fatalf("native execution summary missing: %+v", result.Execution)
	}
	provenance := result.Artifacts[0].Provenance
	if provenance["providerModel"] != "image-01" || provenance["providerAdapter"] != miniMaxImageGenerationsAdapter || provenance["providerRequestId"] != "minimax-explicit-mock-receipt" || provenance["prompt"] != "test native protocol" || provenance["size"] != "1536x1024" || provenance["decodedWidth"] != 16 || provenance["decodedHeight"] != 16 {
		t.Fatalf("native request/receipt provenance missing: %v", provenance)
	}
	for _, capability := range g.Capabilities() {
		if capability.ID == "image.edit" && capability.Available {
			t.Fatal("native text-to-image must not invent mask edit support")
		}
	}
}

func TestMiniMaxBodyFailureAndTruncatedImageNeverResubmit(t *testing.T) {
	for _, payload := range []string{`{"base_resp":{"status_code":1004},"id":"failed"}`, `{"id":"paid-but-corrupt","data":{"image_base64":["not-base64"]},"base_resp":{"status_code":0}}`} {
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); _, _ = w.Write([]byte(payload)) }))
		g := &Gateway{Image: Channel{server.URL, "image-01", "fixture-only-key", true}, ImageProtocol: "minimax", Client: server.Client()}
		_, err := g.Generate(context.Background(), Request{OperationID: "test", Modality: "image", Count: 1, MaxOutputTokens: 32})
		var problem *Error
		if !errors.As(err, &problem) || problem.Retryable || calls.Load() != 1 {
			t.Fatalf("unsafe outcome: %v", err)
		}
		server.Close()
	}
}
