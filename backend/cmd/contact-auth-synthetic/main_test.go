package main

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSyntheticDatabaseGuardRejectsUnownedTargets(t *testing.T) {
	const runID = "0123456789abcdef01234567"
	const safe = "postgres://orafo_auth_synthetic:fixture@127.0.0.1:5432/orafo_auth_synthetic?sslmode=disable"
	if _, err := validateDatabase(safe, runID); err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{
		strings.Replace(safe, "127.0.0.1", "db.example.com", 1), strings.Replace(safe, "/orafo_auth_synthetic?", "/production?", 1),
		strings.Replace(safe, "5432", "55432", 1), safe + "&search_path=public", safe + "&sslmode=require", strings.Replace(safe, "orafo_auth_synthetic:", "postgres:", 1),
	} {
		if _, err := validateDatabase(address, runID); err == nil {
			t.Fatal("unsafe database accepted")
		}
	}
	if _, err := validateDatabase(safe, "../other"); err == nil {
		t.Fatal("unsafe schema scope accepted")
	}
}

func TestSyntheticPublicURLAndMailboxScope(t *testing.T) {
	if !loopbackURL("http://127.0.0.1:8849") {
		t.Fatal("loopback rejected")
	}
	for _, value := range []string{"http://external.example:8849", "http://127.0.0.1:65536", "http://127.0.0.1:8849?", "http://127.0.0.1:8849#", "http://user:secret@127.0.0.1:8849", "http://127.0.0.1:8849/production"} {
		if loopbackURL(value) {
			t.Fatal("nonfixture URL accepted")
		}
	}
	for _, value := range []string{"person@example.com", "person@real.invalid"} {
		if _, err := canonicalMailboxAddress("email", value); err == nil {
			t.Fatal("nonsynthetic mail accepted")
		}
	}
	if value, err := canonicalMailboxAddress("phone", "13800138000"); err != nil || value != "+8613800138000" {
		t.Fatal(value, err)
	}
}

func TestSyntheticControlRequiresExactProofAndTransportPeer(t *testing.T) {
	f := &fixture{private: privateConfig{ControlProof: "fixture-proof-only"}, controlPeers: map[string]bool{"127.0.0.1": true}}
	for _, tc := range []struct{ peer, proof, origin, site string }{
		{"127.0.0.1:1234", "", "", ""}, {"198.51.100.1:1234", "fixture-proof-only", "", ""},
		{"127.0.0.1:1234", "fixture-proof-only", "http://malicious.invalid", ""}, {"127.0.0.1:1234", "fixture-proof-only", "", "cross-site"},
	} {
		request := httptest.NewRequest("GET", "http://127.0.0.1/__synthetic/state", nil)
		request.RemoteAddr = tc.peer
		request.Header.Set(proofHeader, tc.proof)
		request.Header.Set("Origin", tc.origin)
		request.Header.Set("Sec-Fetch-Site", tc.site)
		response := httptest.NewRecorder()
		f.control(response, request)
		if response.Code != 403 || response.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(response.Code, response.Header())
		}
	}
}

func TestSyntheticReportCannotSerializeMailboxOrAccountSecrets(t *testing.T) {
	encoded, err := json.Marshal(report{Version: 1, RunID: "0123456789abcdef01234567", Status: "passed", Checks: []check{{Name: "native-delivery", Passed: true}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"code":`, `"password":`, `"controlProof":`, `"secret":`, `"accounts":`, `"databaseURL":`} {
		if strings.Contains(string(encoded), field) {
			t.Fatal("private field in report")
		}
	}
}
