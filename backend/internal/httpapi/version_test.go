package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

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
