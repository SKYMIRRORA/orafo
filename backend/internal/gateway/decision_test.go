package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSystemOneChoiceNoulScore(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/compatible-mode/v1/systemone" || r.Header.Get("Authorization") != "Bearer test-decision-key" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("request shape mismatch", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		var body map[string]any
		if json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "decision-model-preview" {
			t.Error("body mismatch")
			return
		}
		questions := body["questions"].(map[string]any)
		if questions["department"].(map[string]any)["type"] != "choice" || questions["escalate"].(map[string]any)["type"] != "noul" {
			t.Error("question types mismatch")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":      "decision-model-preview",
			"request_id": "req-decision-1",
			"answers": map[string]any{
				"department": map[string]any{"type": "choice", "choice": "billing", "confidence": 0.88, "probabilities": map[string]any{"billing": 0.94, "technical": 0.06}},
				"escalate":   map[string]any{"type": "noul", "noul": 0.99},
				"severity":   map[string]any{"type": "score", "score": 2.25, "confidence": 0.91, "probabilities": map[string]any{"0": 0.0, "1": 0.01, "2": 0.73, "3": 0.26}},
			},
			"usage":      map[string]any{"input_tokens": 125},
			"latency_ms": 52.9,
		})
	}))
	defer server.Close()
	g := &Gateway{
		Decision:         Channel{server.URL + "/compatible-mode/v1/systemone", "decision-model-preview", "test-decision-key", true},
		DecisionProvider: "bailian",
		Client:           server.Client(),
	}
	result, err := g.SystemOne(context.Background(), DecisionRequest{
		OperationID: "op-1",
		State:       map[string]any{"ticket_id": "T-1001", "content": "payment delay"},
		Questions: map[string]DecisionQuestion{
			"department": {Type: "choice", Instructions: "team?", Criteria: map[string]string{"billing": "pay", "technical": "bug"}},
			"escalate":   {Type: "noul", Instructions: "page oncall?"},
			"severity":   {Type: "score", Instructions: "how bad?", Criteria: []string{"low", "mid", "high", "critical"}},
		},
	})
	if err != nil || result.Answers["department"].Choice != "billing" || result.Answers["escalate"].Noul < 0.9 || result.Answers["severity"].Score < 2 || result.RequestID != "req-decision-1" || calls.Load() != 1 {
		t.Fatal(result, err, calls.Load())
	}
	raw, _ := json.Marshal(g.Capabilities())
	if strings.Contains(string(raw), "test-decision-key") || strings.Contains(string(raw), server.URL) {
		t.Fatal("capability disclosed decision credential")
	}
	cap := g.decisionCapability()
	if !cap.Available || cap.Modality != "decision" || cap.ID != "decision.systemone" {
		t.Fatal(cap)
	}
}

func TestSystemOneRejectsLocallyAndJevPath(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/systemone" {
			t.Error("jev path mismatch", r.URL.Path)
		}
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(500)
	}))
	defer server.Close()
	g := &Gateway{
		Decision:         Channel{resolveDecisionEndpoint(server.URL, "jev"), "decision-model-preview", "jev-key", true},
		DecisionProvider: "jev",
		Client:           server.Client(),
	}
	if !strings.HasSuffix(g.Decision.Endpoint, "/v1/systemone") {
		t.Fatal(g.Decision.Endpoint)
	}
	_, err := g.SystemOne(context.Background(), DecisionRequest{State: "x", Questions: map[string]DecisionQuestion{}})
	if err == nil || calls.Load() != 0 {
		t.Fatal("empty questions dispatched", err)
	}
	_, err = g.SystemOne(context.Background(), DecisionRequest{State: "x", Questions: map[string]DecisionQuestion{"a": {Type: "noul"}}})
	var ge *Error
	if !errors.As(err, &ge) || ge.Certainty != "unknown_outcome" || calls.Load() != 1 {
		t.Fatal(err, calls.Load())
	}
}

func TestDecisionChannelRequiresIndependentCompleteConfiguration(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	t.Setenv("ORAFO_DECISION_PROVIDER", "")
	t.Setenv("ORAFO_TTS_API_KEY", "must-not-inherit")
	t.Setenv("ORAFO_TTS_ENDPOINT", "https://tts-only.example.test")
	t.Setenv("ORAFO_DECISION_ENDPOINT", "")
	t.Setenv("ORAFO_DECISION_MODEL", "")
	t.Setenv("ORAFO_DECISION_API_KEY", "")
	channel, provider := decisionFromEnv()
	if channel != (Channel{}) || provider != "bailian" {
		t.Fatal("TTS unexpectedly enabled decision", channel, provider)
	}
	for _, missing := range []string{"ORAFO_DECISION_ENDPOINT", "ORAFO_DECISION_API_KEY", "ORAFO_DECISION_MODEL"} {
		t.Run(missing, func(t *testing.T) {
			t.Setenv("ORAFO_DECISION_ENDPOINT", "https://decision.example.test")
			t.Setenv("ORAFO_DECISION_API_KEY", "independent-decision-key")
			t.Setenv("ORAFO_DECISION_MODEL", "explicit-decision-model")
			t.Setenv(missing, "")
			channel, _ := decisionFromEnv()
			if channel != (Channel{}) {
				t.Fatal("incomplete decision configuration accepted", missing, channel)
			}
		})
	}
	t.Setenv("ORAFO_DECISION_PROVIDER", "jev")
	t.Setenv("ORAFO_DECISION_API_KEY", "jev-key")
	t.Setenv("ORAFO_DECISION_MODEL", "jev-explicit")
	t.Setenv("ORAFO_DECISION_ENDPOINT", "https://decision.example.test")
	channel, provider = decisionFromEnv()
	if provider != "jev" || channel.APIKey != "jev-key" || channel.Model != "jev-explicit" || channel.Endpoint != "https://decision.example.test/v1/systemone" {
		t.Fatal(channel, provider)
	}
}

func TestDecisionDefaultAndTTSOnlyNeverDispatch(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		t.Error("unapproved decision dispatch")
		w.WriteHeader(500)
	}))
	defer server.Close()
	for _, scenario := range []string{"unset-enabled", "unrecognized-enabled", "disabled", "tts-only-enabled"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
			t.Setenv("ORAFO_DECISION_PROVIDER", "bailian")
			t.Setenv("ORAFO_DECISION_ENDPOINT", server.URL)
			t.Setenv("ORAFO_DECISION_API_KEY", "decision-key")
			t.Setenv("ORAFO_DECISION_MODEL", "decision-model-preview")
			t.Setenv("ORAFO_DECISION_ENABLED", "")
			t.Setenv("ORAFO_TTS_ENDPOINT", server.URL)
			t.Setenv("ORAFO_TTS_API_KEY", "tts-secret")
			switch scenario {
			case "unrecognized-enabled":
				t.Setenv("ORAFO_DECISION_ENABLED", "maybe")
			case "disabled":
				t.Setenv("ORAFO_DECISION_ENABLED", "false")
			case "tts-only-enabled":
				t.Setenv("ORAFO_DECISION_ENABLED", "true")
				t.Setenv("ORAFO_DECISION_ENDPOINT", "")
				t.Setenv("ORAFO_DECISION_API_KEY", "")
				t.Setenv("ORAFO_DECISION_MODEL", "")
			}
			channel, provider := decisionFromEnv()
			g := &Gateway{Decision: channel, DecisionProvider: provider, Client: server.Client()}
			_, err := g.SystemOne(context.Background(), DecisionRequest{State: "private goal", Questions: map[string]DecisionQuestion{"allow": {Type: "noul"}}})
			var ge *Error
			if !errors.As(err, &ge) || ge.Certainty != "not_dispatched" || calls.Load() != 0 {
				t.Fatal(scenario, err, calls.Load())
			}
		})
	}
}

func TestChooseHelper(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "decision-model-preview", "request_id": "c1",
			"answers": map[string]any{"next": map[string]any{"type": "choice", "choice": "discuss", "confidence": 0.7, "probabilities": map[string]any{"discuss": 0.7, "propose": 0.3}}},
			"usage":   map[string]any{"input_tokens": 10},
		})
	}))
	defer server.Close()
	g := &Gateway{Decision: Channel{server.URL + "/compatible-mode/v1/systemone", "decision-model-preview", "k", true}, DecisionProvider: "bailian", Client: server.Client()}
	ans, err := g.Choose(context.Background(), "goal", "next", "what next?", map[string]string{"discuss": "talk", "propose": "edit"})
	if err != nil || ans.Choice != "discuss" {
		t.Fatal(ans, err)
	}
}

func TestDecisionEnabledFlag(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENDPOINT", "https://example.com")
	t.Setenv("ORAFO_DECISION_API_KEY", "k")
	t.Setenv("ORAFO_DECISION_MODEL", "decision-model-preview")
	t.Setenv("ORAFO_DECISION_PROVIDER", "bailian")
	t.Setenv("ORAFO_DECISION_ENABLED", "false")
	channel, _ := decisionFromEnv()
	g := &Gateway{Decision: channel, DecisionProvider: "bailian"}
	if g.DecisionAvailable() {
		t.Fatal("enabled=false must disable")
	}
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	channel, _ = decisionFromEnv()
	g.Decision = channel
	if !g.DecisionAvailable() {
		t.Fatal("enabled=true should allow configured channel")
	}
}
