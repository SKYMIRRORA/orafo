package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestExecutionSummaryPreservesResponseAndFailureCertainty(t *testing.T) {
	for _, tc := range []struct {
		name, modality, body, receipt, code, certainty string
		status                                         int
		disconnect                                     bool
	}{
		{name: "image_rejected", modality: "image", status: 400, receipt: "rejected-image", code: "PROVIDER_HTTP_400", certainty: "confirmed_failed"},
		{name: "image_server_unknown", modality: "image", status: 503, receipt: "server-image", code: "PROVIDER_HTTP_503", certainty: "unknown_outcome"},
		{name: "connection_unknown", modality: "image", disconnect: true, code: "PROVIDER_OUTCOME_UNKNOWN", certainty: "unknown_outcome"},
		{name: "image_invalid_output", modality: "image", status: 200, body: `{"data":[{"b64_json":"corrupt-image"}]}`, receipt: "invalid-image", code: "OUTPUT_DECODE_FAILED", certainty: "confirmed_failed"},
		{name: "text_rejected", modality: "text", status: 401, code: "PROVIDER_HTTP_401", certainty: "confirmed_failed"},
		{name: "text_incomplete", modality: "text", status: 200, body: `{"id":"body-text-receipt","choices":[{"message":{"role":"assistant","content":"partial"},"finish_reason":"length"}]}`, receipt: "header-text-receipt", code: "OUTPUT_INCOMPLETE", certainty: "confirmed_failed"},
		{name: "text_success", modality: "text", status: 200, body: `{"choices":[{"message":{"role":"assistant","content":"MOCK successful text"}}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const model = "actual-dispatched-model"
			const secret = "execution-fixture-secret"
			const privatePrompt = "private-input-is-not-execution-metadata"
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				if body["model"] != model || r.Header.Get("Authorization") != "Bearer "+secret || r.Header.Get("X-Client-Request-Id") != "original-operation" {
					t.Error("actual dispatch did not match the original selected request")
				}
				if tc.disconnect {
					connection, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					_ = connection.Close()
					return
				}
				if tc.receipt != "" {
					w.Header().Set("x-request-id", tc.receipt)
				}
				w.Header().Set("x-private-response", "private-response-header")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			channel := Channel{Endpoint: server.URL, Model: model, APIKey: secret, AllowHTTP: true}
			g := &Gateway{Text: channel, Image: channel}
			g.Client = &http.Client{Transport: imageReceiptTransport{base: http.DefaultTransport, after: func() {
				g.Image.Model, g.Text.Model = "later-model", "later-model"
			}}}
			result, err := g.Generate(context.Background(), Request{OperationID: "original-operation", Modality: tc.modality, Messages: []Message{{Role: "user", Content: privatePrompt}}, Count: 1, MaxOutputTokens: 50})
			if tc.code == "" {
				if err != nil || result.Text != "MOCK successful text" {
					t.Fatalf("text success changed: result=%+v err=%v", result, err)
				}
			} else {
				var failure *Error
				if !errors.As(err, &failure) || failure.Code != tc.code || failure.Certainty != tc.certainty || failure.Retryable {
					t.Fatalf("failure classification changed: %v", err)
				}
			}
			if calls.Load() != 1 || result.ProviderRequestID != tc.receipt {
				t.Fatalf("provider was resent or receipt invented: calls=%d receipt=%q", calls.Load(), result.ProviderRequestID)
			}
			adapter := chatCompletionsAdapter
			if tc.modality == "image" {
				adapter = imageGenerationsAdapter
			}
			want := ExecutionSummary{SchemaVersion: 1, OperationID: "original-operation", Modality: tc.modality, ProviderModel: model, ProviderAdapter: adapter, DispatchState: "attempted"}
			if result.Execution == nil || *result.Execution != want {
				t.Fatalf("missing original execution identity: %+v", result.Execution)
			}
			serialized, err := json.Marshal(result.Execution)
			if err != nil {
				t.Fatal(err)
			}
			for _, private := range []string{secret, server.URL, privatePrompt, "Authorization", "x-private-response", "private-response-header", "later-model"} {
				if strings.Contains(string(serialized), private) {
					t.Fatalf("execution summary disclosed an unrelated or private value: %q", private)
				}
			}
		})
	}
}

func TestExecutionSummaryAbsentBeforeDispatchAndForLegacyResults(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	g := &Gateway{Image: Channel{Endpoint: server.URL, Model: "configured-image", APIKey: "fixture-key", AllowHTTP: true}, Client: server.Client()}
	for _, request := range []Request{
		{Modality: "image", Count: 2, MaxOutputTokens: 50},
		{Modality: "image", Count: 1, Size: "unsupported", MaxOutputTokens: 50},
		{Modality: "text", Count: 1, MaxOutputTokens: 50},
	} {
		result, err := g.Generate(context.Background(), request)
		var failure *Error
		if !errors.As(err, &failure) || failure.Certainty != "not_dispatched" || result.Execution != nil || calls.Load() != 0 {
			t.Fatalf("preflight was attributed to a provider call: result=%+v err=%v calls=%d", result, err, calls.Load())
		}
	}
	var legacy Result
	if err := json.Unmarshal([]byte(`{"outcome":"unknown_outcome","providerRequestId":"old-receipt"}`), &legacy); err != nil || legacy.Execution != nil {
		t.Fatalf("legacy result gained an inferred execution: %+v err=%v", legacy, err)
	}
	serialized, err := json.Marshal(legacy)
	if err != nil || strings.Contains(string(serialized), "execution") {
		t.Fatalf("legacy result did not preserve its missing summary: %s err=%v", serialized, err)
	}
}
