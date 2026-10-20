package gateway

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// HTTP 200 body returned by scripts/mock-providers.mjs for [[fail-once]] and [[fail]].
const mockConfirmedRejection = `{"id":"mock-rejected","base_resp":{"status_code":1004,"status_msg":"invalid params"}}`

func TestMockRejectionStatus1004IsConfirmedFailed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(mockConfirmedRejection))
	}))
	defer server.Close()
	g := &Gateway{Image: Channel{server.URL, "image-01", "mock-key", true}, ImageProtocol: "minimax", Client: server.Client()}
	result, err := g.Generate(context.Background(), Request{OperationID: "mock-fail-once", Modality: "image", Count: 1, Size: "1536x864", MaxOutputTokens: 32, Messages: []Message{{Role: "user", Content: "scene [[fail-once]]"}}})
	var problem *Error
	if !errors.As(err, &problem) || problem.Code != "MINIMAX_STATUS_1004" || problem.Certainty != "confirmed_failed" || problem.Retryable || result.Outcome != "confirmed_failed" || result.ProviderRequestID != "mock-rejected" || len(result.Artifacts) != 0 {
		t.Fatalf("adapter result=%+v err=%v", result, err)
	}
}
