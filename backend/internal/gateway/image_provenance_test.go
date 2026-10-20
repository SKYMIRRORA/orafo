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

type imageReceiptTransport struct {
	base  http.RoundTripper
	after func()
}

func (tr imageReceiptTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := tr.base.RoundTrip(request)
	tr.after()
	return response, err
}

func TestImageExecutionProvenanceUsesDispatchedRequestAndActualReceipt(t *testing.T) {
	for _, receipt := range []string{"provider-image-receipt", ""} {
		name := "with_receipt"
		if receipt == "" {
			name = "without_receipt"
		}
		t.Run(name, func(t *testing.T) {
			var raw bytes.Buffer
			if err := png.Encode(&raw, image.NewNRGBA(image.Rect(0, 0, 12, 19))); err != nil {
				t.Fatal(err)
			}
			const model = "mock-dispatched-image"
			const prompt = "MOCK 来源检查，保留中文与参数"
			const key = "fixture-image-secret"
			var calls int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				calls++
				var body map[string]any
				if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if len(body) != 5 || body["model"] != model || body["prompt"] != prompt || body["n"] != float64(1) || body["size"] != "1536x1024" || body["response_format"] != "b64_json" {
					t.Errorf("image controls changed: %v", body)
				}
				if request.Header.Get("Authorization") != "Bearer "+key || request.Header.Get("X-Client-Request-Id") != "mock-image-operation" {
					t.Error("request identity or authorization changed")
				}
				if receipt != "" {
					w.Header().Set("x-request-id", receipt)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"model": "untrusted-response-model", "data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(raw.Bytes())}}})
			}))
			defer server.Close()
			g := &Gateway{Image: Channel{Endpoint: server.URL, Model: model, APIKey: key, AllowHTTP: true}, ImageResponseFormat: "b64_json"}
			g.Client = &http.Client{Transport: imageReceiptTransport{base: http.DefaultTransport, after: func() {
				// Updating configuration after dispatch must not rewrite this receipt.
				g.Image.Model = "future-configured-image"
			}}}
			result, err := g.Generate(context.Background(), Request{OperationID: "mock-image-operation", Modality: "image", Messages: []Message{{Role: "user", Content: prompt}}, Count: 1, Size: "1536x1024", MaxOutputTokens: 50})
			if err != nil || calls != 1 || len(result.Artifacts) != 1 || result.Outcome != "confirmed_succeeded" {
				t.Fatalf("unexpected image result: calls=%d result=%+v err=%v", calls, result, err)
			}
			wantExecution := ExecutionSummary{SchemaVersion: 1, OperationID: "mock-image-operation", Modality: "image", ProviderModel: model, ProviderAdapter: imageGenerationsAdapter, DispatchState: "attempted"}
			if result.Execution == nil || *result.Execution != wantExecution {
				t.Fatalf("successful image lost original execution identity: %+v", result.Execution)
			}
			artifact := result.Artifacts[0]
			p := artifact.Provenance
			if p["providerModel"] != model || p["providerAdapter"] != imageGenerationsAdapter || p["prompt"] != prompt || p["size"] != "1536x1024" || p["decodedWidth"] != 12 || p["decodedHeight"] != 19 || p["dimensionEvidence"] != "decoded-image-bytes" {
				t.Fatalf("image provenance lost execution or original facts: %v", p)
			}
			if !bytes.Equal(artifact.Data, raw.Bytes()) || artifact.MIME != "image/png" || result.ProviderRequestID != receipt {
				t.Fatal("original PNG or provider receipt changed")
			}
			if got, exists := p["providerRequestId"]; (receipt == "" && exists) || (receipt != "" && got != receipt) {
				t.Fatalf("request ID must come from an actual receipt: got=%v present=%v", got, exists)
			}
			serialized, err := json.Marshal(p)
			if err != nil {
				t.Fatal(err)
			}
			for _, private := range []string{key, server.URL, "Authorization", "future-configured-image", "untrusted-response-model"} {
				if strings.Contains(string(serialized), private) {
					t.Fatalf("provenance included an unverified or private value: %q", private)
				}
			}
		})
	}
}
