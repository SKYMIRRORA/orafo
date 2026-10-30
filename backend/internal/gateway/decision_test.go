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
			t.Error("request shape mismatch", r.Method, r.URL.Path)
		}
		if r.Header.Get("X-Client-Request-Id") != "op-1" {
			t.Error("operation identity missing")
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
	if cap.Available || cap.Modality != "decision" || cap.ID != "decision.systemone" || cap.Reason == "" {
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
	if !errors.As(err, &ge) || ge.Certainty != "unknown_outcome" || ge.Retryable || calls.Load() != 1 {
		t.Fatal(err, calls.Load())
	}
}

func TestDecisionConfigurationRequiresExplicitEnableAndEndpoint(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	t.Setenv("ORAFO_DECISION_ENDPOINT", "https://ws.cn-beijing.maas.aliyuncs.com")
	t.Setenv("ORAFO_DECISION_API_KEY", "")
	t.Setenv("ORAFO_DECISION_MODEL", "")
	t.Setenv("ORAFO_DECISION_PROVIDER", "")
	t.Setenv("ORAFO_TTS_API_KEY", "tts-fallback-key")
	t.Setenv("ORAFO_TTS_ENDPOINT", "")
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "")
	channel, provider := decisionFromEnv()
	if provider != "bailian" || channel.APIKey != "tts-fallback-key" || channel.Model != "decision-model-preview" || !strings.HasSuffix(channel.Endpoint, "/compatible-mode/v1/systemone") {
		t.Fatal(channel, provider)
	}
	t.Setenv("ORAFO_DECISION_ENDPOINT", "")
	channel, provider = decisionFromEnv()
	if provider != "bailian" || channel != (Channel{}) {
		t.Fatal("missing explicit decision endpoint must remain unconfigured")
	}
	t.Setenv("ORAFO_TTS_ENDPOINT", "https://tts.example.test")
	channel, _ = decisionFromEnv()
	if channel != (Channel{}) {
		t.Fatal("TTS endpoint must not select a decision region")
	}
	t.Setenv("ORAFO_DECISION_PROVIDER", "jev")
	t.Setenv("ORAFO_DECISION_ENDPOINT", "https://example.com")
	channel, _ = decisionFromEnv()
	if channel != (Channel{}) {
		t.Fatal("Jev must not inherit a Bailian TTS key")
	}
	t.Setenv("ORAFO_DECISION_API_KEY", "jev-key")
	t.Setenv("ORAFO_DECISION_MODEL", "jev-custom")
	t.Setenv("ORAFO_DECISION_ENDPOINT", "https://example.com")
	channel, provider = decisionFromEnv()
	if provider != "jev" || channel.APIKey != "jev-key" || channel.Model != "jev-custom" || !strings.HasSuffix(channel.Endpoint, "/v1/systemone") {
		t.Fatal(channel, provider)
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
	for _, value := range []string{"", "false", "0", "no", "off", "unknown", "enabled", "2"} {
		t.Setenv("ORAFO_DECISION_ENABLED", value)
		channel, _ := decisionFromEnv()
		if DecisionEnabled() || channel != (Channel{}) {
			t.Fatalf("flag %q must not load a decision channel", value)
		}
	}
	for _, value := range []string{"true", "1", "yes", "on", " TRUE "} {
		t.Setenv("ORAFO_DECISION_ENABLED", value)
		channel, _ := decisionFromEnv()
		if !(&Gateway{Decision: channel, DecisionProvider: "bailian"}).DecisionAvailable() {
			t.Fatalf("explicit flag %q should permit the configured SDK", value)
		}
	}
}

func TestDecisionDefaultOffAndTTSKeyOnlyNeverDispatch(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	t.Setenv("ORAFO_DECISION_PROVIDER", "bailian")
	t.Setenv("ORAFO_DECISION_API_KEY", "")
	t.Setenv("ORAFO_TTS_API_KEY", "fixture-tts-key")
	t.Setenv("ORAFO_TTS_ENDPOINT", server.URL)
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	for _, tc := range []struct{ name, flag, endpoint string }{
		{"unset", "", server.URL}, {"unknown", "enabled", server.URL},
		{"tts-key-only", "true", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ORAFO_DECISION_ENABLED", tc.flag)
			t.Setenv("ORAFO_DECISION_ENDPOINT", tc.endpoint)
			channel, provider := decisionFromEnv()
			g := &Gateway{Decision: channel, DecisionProvider: provider, Client: server.Client()}
			_, err := g.SystemOne(context.Background(), DecisionRequest{Questions: map[string]DecisionQuestion{"q": {Type: "noul"}}})
			var ge *Error
			if !errors.As(err, &ge) || ge.Certainty != "not_dispatched" || calls.Load() != 0 {
				t.Fatal("disabled/unconfigured SDK dispatched", err, calls.Load())
			}
		})
	}
}

func TestDecisionDisabledMetadataAndRuntimeCapabilitiesNeverDispatch(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENABLED", "true")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer server.Close()
	g := &Gateway{Decision: Channel{server.URL, decisionDefaultModel, "fixture-key", true}, DecisionProvider: "bailian", Client: server.Client()}
	_, runtimeErr := g.Generate(context.Background(), Request{Modality: "decision", Count: 1, MaxOutputTokens: 128})
	var runtimeGE *Error
	if !errors.As(runtimeErr, &runtimeGE) || runtimeGE.Code != "DECISION_INPUT_INVALID" || runtimeGE.Certainty != "not_dispatched" || calls.Load() != 0 {
		t.Fatal("SDK enabled an unsupported Runtime modality", runtimeErr, calls.Load())
	}
	row, ok := OfficialModelMetadata("decision-model-preview")
	if !ok {
		t.Fatal("registered decision model missing")
	}
	row.Status = 0
	stopped := g.WithModelMetadata([]ModelMetadata{row})
	_, err := stopped.SystemOne(context.Background(), DecisionRequest{Questions: map[string]DecisionQuestion{"q": {Type: "noul"}}})
	var ge *Error
	if !errors.As(err, &ge) || ge.Code != "MODEL_DISABLED" || ge.Certainty != "not_dispatched" || calls.Load() != 0 {
		t.Fatal("stopped model dispatched", err, calls.Load())
	}
	decisionCaps, decisionModels := 0, 0
	for _, cap := range g.Capabilities() {
		if cap.Modality == "decision" {
			decisionCaps++
			if cap.Available || cap.Verification != "runtime_requires_explicit_quote" || cap.Reason == "" {
				t.Fatal("SDK advertised as Runtime ready", cap)
			}
		}
	}
	for _, model := range g.ModelDesk().Models {
		if model.Modality == "decision" {
			decisionModels++
			if model.Ready || len(model.BoundChannels) != 0 {
				t.Fatal("decision model advertised as bound", model)
			}
		}
	}
	if decisionCaps != 3 || decisionModels != 2 || calls.Load() != 0 {
		t.Fatal(decisionCaps, decisionModels, calls.Load())
	}
}

func TestDecisionDiagnosticsListsMissing(t *testing.T) {
	t.Setenv("ORAFO_DECISION_ENABLED", "false")
	t.Setenv("ORAFO_DECISION_ENDPOINT", "")
	t.Setenv("ORAFO_DECISION_API_KEY", "")
	t.Setenv("ORAFO_DECISION_PRICE_VERSION", "")
	g := &Gateway{}
	d := g.DecisionDiagnostics()
	if d.Available || d.Enabled || len(d.Missing) == 0 {
		t.Fatalf("expected unavailable diagnostics, got %+v", d)
	}
	joined := strings.Join(d.Missing, ",")
	for _, need := range []string{"ORAFO_DECISION_ENABLED", "ORAFO_DECISION_ENDPOINT", "ORAFO_DECISION_PRICE_VERSION"} {
		if !strings.Contains(joined, need) {
			t.Fatalf("missing %s in %v", need, d.Missing)
		}
	}
	cap := g.decisionCapability()
	if cap.Available || !strings.Contains(cap.Reason, "ORAFO_DECISION_ENABLED") {
		t.Fatalf("capability should surface missing config: %+v", cap)
	}
}
