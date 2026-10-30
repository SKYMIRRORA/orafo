package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

func TestHealthVersionStaysOutsideTheAPIAndLiveStaysAlive(t *testing.T) {
	server := New(nil, nil)
	live := httptest.NewRecorder()
	server.Router.ServeHTTP(live, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if live.Code != 200 {
		t.Fatal(live.Code, live.Body.String())
	}
	var alive map[string]any
	if err := json.Unmarshal(live.Body.Bytes(), &alive); err != nil || len(alive) != 1 || alive["status"] != "alive" {
		t.Fatal(alive, err)
	}
	rec := httptest.NewRecorder()
	server.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/version", nil))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(rec.Code, rec.Header().Get("Cache-Control"), rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["release"] != "0.4.0" || body["migration"] != "unavailable" || body["migrationHead"] != "" || body["commandSchema"] != float64(1) || body["apiPrefix"] != "/api/v1" || body["priceCatalog"] != pricelist.Version {
		t.Fatal(body)
	}
	display, _ := body["display"].(string)
	if display == "" || len(display) < len("0.4.0") || display[:len("0.4.0")] != "0.4.0" {
		t.Fatal(body)
	}
	if _, ok := body["dirty"]; !ok {
		t.Fatal(body)
	}
}

func TestHealthReadyReportsDecisionDiagnostics(t *testing.T) {
	api, _ := testAPI(t)
	// New() leaves Gateway unset: ready must still expose honest Decision diagnostics (G-02).
	rec := httptest.NewRecorder()
	api.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ready" {
		t.Fatal(body)
	}
	if body["decisionAvailable"] != false {
		t.Fatalf("expected decisionAvailable false without gateway, got %#v", body["decisionAvailable"])
	}
	missing, _ := body["decisionMissing"].([]any)
	if len(missing) == 0 {
		t.Fatalf("expected decisionMissing, got %#v", body["decisionMissing"])
	}
	reason, _ := body["decisionReason"].(string)
	if reason == "" {
		t.Fatalf("expected decisionReason, got %#v", body)
	}
	if _, ok := body["billingPaymentReady"]; !ok {
		t.Fatalf("billingPaymentReady missing: %#v", body)
	}
	for _, key := range []string{"sandboxConfigured", "objectStoreReady", "objectStoreOptional", "opsSummary"} {
		if _, ok := body[key]; !ok {
			t.Fatalf("%s missing from /health/ready: %#v", key, body)
		}
	}

	api.Gateway = &gateway.Gateway{}
	t.Setenv("ORAFO_DECISION_ENABLED", "false")
	rec2 := httptest.NewRecorder()
	api.Router.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/health/ready", nil))
	if rec2.Code != 200 {
		t.Fatal(rec2.Code, rec2.Body.String())
	}
	var body2 map[string]any
	if err := json.Unmarshal(rec2.Body.Bytes(), &body2); err != nil {
		t.Fatal(err)
	}
	if body2["decisionAvailable"] != false {
		t.Fatalf("gateway present but decision disabled should stay unavailable: %#v", body2)
	}
	reason2, _ := body2["decisionReason"].(string)
	if reason2 == "" {
		t.Fatalf("expected decisionReason from Gateway.DecisionDiagnostics: %#v", body2)
	}
}
