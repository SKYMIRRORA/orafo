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

func TestDecisionRuntimeQuoteAndDispatchBoundaries(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write([]byte(`{"model":"decision-model-preview","answers":{"q":{"type":"noul","noul":0.8}},"usage":{"input_tokens":2}}`))
	}))
	defer server.Close()
	g := &Gateway{Decision: Channel{Endpoint: server.URL, Model: "decision-model-preview", APIKey: "private-decision-fixture", AllowHTTP: true}, DecisionProvider: "bailian", Client: server.Client()}
	in := DecisionRuntimeInput{State: json.RawMessage(`{"candidate":"a"}`), Questions: map[string]DecisionQuestion{"q": {Type: "noul"}}}
	t.Setenv("ORAFO_DECISION_ENABLED", "false")
	if _, err := g.DecisionQuote(in); err == nil {
		t.Fatal("default off quoted")
	}
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	if _, err := g.DecisionQuote(in); err == nil {
		t.Fatal("missing explicit tariff quoted")
	}
	g.DecisionPriceVersion = "fixture-only-v1"
	g.DecisionInputCreditsPerMillion = 10000
	quote, err := g.DecisionQuote(in)
	if err != nil || quote.Credits < 1 || len(quote.ConfigurationID) != 64 || quote.InputTokenBound < 1 {
		t.Fatal(quote, err)
	}
	raw, _ := json.Marshal(quote)
	if strings.Contains(string(raw), g.Decision.APIKey) || strings.Contains(string(raw), server.URL) {
		t.Fatal("quote disclosed credential or endpoint")
	}
	in.ConfigurationID, in.QuoteCredits = quote.ConfigurationID, quote.Credits
	req := Request{OperationID: "explicit-decision-operation", Modality: "decision", Count: 1, Decision: &in}
	result, err := g.Generate(context.Background(), req)
	if err != nil || result.Decision == nil || result.InputTokens != 2 || result.UsageCertainty != "reported" || calls.Load() != 1 {
		t.Fatal(result, err, calls.Load())
	}
	for _, mutate := range []func(*Request){func(r *Request) { r.Modality = "text" }, func(r *Request) { r.OperationID = "" }, func(r *Request) { r.Messages = []Message{{Role: "user", Content: "hidden extra input"}} }, func(r *Request) { r.Tools = []any{map[string]string{"name": "unexpected"}} }, func(r *Request) { r.Count = 2 }} {
		bad := req
		mutate(&bad)
		if _, err := g.Generate(context.Background(), bad); err == nil {
			t.Fatal("mixed or unauthorised request accepted", bad)
		}
	}
	g.Decision.APIKey = "rotated"
	_, err = g.Generate(context.Background(), req)
	var conflict *Error
	if !errors.As(err, &conflict) || conflict.Code != "DECISION_QUOTE_CONFLICT" || calls.Load() != 1 {
		t.Fatal(err, calls.Load())
	}
}

func TestDecisionRuntimeAcknowledgedInvalidOutputKeepsUnknown(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	for _, body := range []string{
		`{"answers":{"q":{"type":"noul","noul":2}}}`,
		`{"answers":{"q":{"type":"choice","choice":"invented"}}}`,
		`{"answers":{"q":{"type":"noul","noul":0.1},"extra":{"type":"noul","noul":0.2}}}`,
		`{"model":"different-model","answers":{"q":{"type":"noul","noul":0.1}}}`,
		`{"answers":{"q":{"type":"noul","noul":0.1}},"usage":{"input_tokens":-1}}`,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
		g := &Gateway{Decision: Channel{server.URL, "decision-model-preview", "fixture-only", true}, DecisionProvider: "bailian", Client: server.Client(), DecisionPriceVersion: "test-only-v1", DecisionInputCreditsPerMillion: 10000}
		in := DecisionRuntimeInput{State: json.RawMessage(`{}`), Questions: map[string]DecisionQuestion{"q": {Type: "noul"}}}
		q, err := g.DecisionQuote(in)
		if err != nil {
			t.Fatal(err)
		}
		in.ConfigurationID, in.QuoteCredits = q.ConfigurationID, q.Credits
		_, err = g.Generate(context.Background(), Request{OperationID: "original-operation", Modality: "decision", Count: 1, Decision: &in})
		server.Close()
		var failure *Error
		if !errors.As(err, &failure) || failure.Certainty != "unknown_outcome" || failure.Retryable {
			t.Fatal(body, err)
		}
	}
}
