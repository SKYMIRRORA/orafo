package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestTextResponseRetainsFailureReceiptAndUsage(t *testing.T) {
	for _, tc := range []struct {
		name, body, header, model, code, outcome, certainty, finish, receipt string
		input, output                                                        int
	}{
		{"empty reported", `{"id":"body-id","choices":[{"message":{"content":""},"finish_reason":"stop"}],"usage":{"prompt_tokens":19,"completion_tokens":32}}`, "header-id", "test", "OUTPUT_EMPTY", "confirmed_failed", "reported", "stop", "header-id", 19, 32},
		{"empty length", `{"id":"body-id","choices":[{"message":{"content":""},"finish_reason":"length"}],"usage":{"prompt_tokens":19,"completion_tokens":32}}`, "", "MiniMax-M3", "OUTPUT_INCOMPLETE", "confirmed_incomplete", "reported", "length", "body-id", 19, 32},
		{"empty filtered", `{"id":"body-id","choices":[{"message":{"content":""},"finish_reason":"content_filter"}],"usage":{"prompt_tokens":19,"completion_tokens":0}}`, "", "test", "OUTPUT_INCOMPLETE", "confirmed_incomplete", "reported", "content_filter", "body-id", 19, 0},
		{"truncated reasoning", `{"id":"body-id","choices":[{"message":{"content":"<think>EXPLICIT MOCK PLANNING"},"finish_reason":"stop"}],"usage":{"prompt_tokens":19,"completion_tokens":32}}`, "", "MiniMax-M3", "OUTPUT_INCOMPLETE", "confirmed_incomplete", "reported", "stop", "body-id", 19, 32},
		{"reasoning only", `{"id":"body-id","choices":[{"message":{"content":"<think>EXPLICIT MOCK PLANNING</think>"},"finish_reason":"stop"}],"usage":{"prompt_tokens":19,"completion_tokens":32}}`, "", "MiniMax-M3", "OUTPUT_EMPTY", "confirmed_failed", "reported", "stop", "body-id", 19, 32},
		{"no choices", `{"id":"body-id","choices":[],"usage":{"prompt_tokens":19,"completion_tokens":32}}`, "", "test", "OUTPUT_INVALID", "confirmed_failed", "reported", "", "body-id", 19, 32},
		{"malformed choices", `{"id":"body-id","choices":{},"usage":{"prompt_tokens":19,"completion_tokens":32}}`, "", "test", "OUTPUT_INVALID", "confirmed_failed", "reported", "", "body-id", 19, 32},
		{"invalid content length", `{"id":"body-id","choices":[{"message":{"content":[]},"finish_reason":"length"}],"usage":{"prompt_tokens":19,"completion_tokens":32}}`, "", "MiniMax-M3", "OUTPUT_INCOMPLETE", "confirmed_incomplete", "reported", "length", "body-id", 19, 32},
		{"invalid content", `{"id":"body-id","choices":[{"message":{"content":{}},"finish_reason":"stop"}],"usage":{"prompt_tokens":19,"completion_tokens":32}}`, "", "test", "OUTPUT_INVALID", "confirmed_failed", "reported", "stop", "body-id", 19, 32},
		{"invalid tool call", `{"id":"body-id","choices":[{"message":{"content":"MOCK invalid call","tool_calls":{}},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":19,"completion_tokens":32}}`, "", "test", "OUTPUT_INVALID", "confirmed_failed", "reported", "tool_calls", "body-id", 19, 32},
		{"malformed JSON", `{"id":`, "header-id", "test", "OUTPUT_INVALID", "confirmed_failed", "unreported", "", "header-id", 0, 0},
		{"missing usage", `{"id":"body-id","choices":[{"message":{"content":"MOCK answer"},"finish_reason":"stop"}]}`, "", "test", "", "confirmed_succeeded", "unreported", "stop", "body-id", 0, 0},
		{"null usage", `{"id":"body-id","choices":[{"message":{"content":"MOCK answer"},"finish_reason":"stop"}],"usage":null}`, "", "test", "", "confirmed_succeeded", "unreported", "stop", "body-id", 0, 0},
		{"reported zero", `{"id":"body-id","choices":[{"message":{"content":"MOCK answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":0,"completion_tokens":0}}`, "", "test", "", "confirmed_succeeded", "reported", "stop", "body-id", 0, 0},
		{"partial usage", `{"id":"body-id","choices":[{"message":{"content":"MOCK answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":19}}`, "", "test", "", "confirmed_succeeded", "partially_reported", "stop", "body-id", 19, 0},
		{"invalid usage", `{"id":"body-id","choices":[{"message":{"content":"MOCK answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":-1,"completion_tokens":3}}`, "", "test", "", "confirmed_succeeded", "invalid", "stop", "body-id", 0, 0},
		{"malformed usage", `{"id":"body-id","choices":[{"message":{"content":"MOCK answer"},"finish_reason":"stop"}],"usage":{"prompt_tokens":"bad","completion_tokens":3}}`, "", "test", "", "confirmed_succeeded", "invalid", "stop", "body-id", 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("x-request-id", tc.header)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			g := &Gateway{Text: Channel{server.URL, tc.model, "test-only", true}, Client: server.Client()}
			result, err := g.Generate(context.Background(), Request{OperationID: "mock-receipt-test", Modality: "text", Count: 1, MaxOutputTokens: 32})
			var failure *Error
			if tc.code == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if !errors.As(err, &failure) || failure.Code != tc.code || failure.Retryable || failure.Certainty != "confirmed_failed" {
				t.Fatalf("unexpected error: %v", err)
			}
			if calls.Load() != 1 || result.ProviderRequestID != tc.receipt || result.FinishReason != tc.finish || result.Outcome != tc.outcome || result.UsageCertainty != tc.certainty || result.InputTokens != tc.input || result.OutputTokens != tc.output {
				t.Fatalf("receipt lost or misclassified: %+v; calls=%d", result, calls.Load())
			}
			if tc.code != "" && result.Continuation != nil {
				t.Fatal("failed response retained unnecessary reasoning continuation")
			}
		})
	}
}
