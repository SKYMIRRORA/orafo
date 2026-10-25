package httpapi

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"orafo/internal/domain"
)

// Opt-in real PostgreSQL/session/configuration fixture for #developer/agents.
// No Gateway, Runtime worker or provider is configured; browser writes use the
// actual configuration routes. Only this fixture has private lifecycle controls.
func TestAgentManagementBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_AGENT_MANAGEMENT_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated agent-management browser fixture")
	}
	api, store := testAPI(t)
	ctx := context.Background()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ready, stop := filepath.Join(dir, "ready.json"), filepath.Join(dir, "stop")
	_ = os.Remove(ready)
	_ = os.Remove(stop)
	origin := os.Getenv("ORAFO_AGENT_MANAGEMENT_BROWSER_WEB_ORIGIN")
	if origin == "" {
		origin = "http://127.0.0.1:5297"
	}
	api.AllowedOrigins[origin] = true
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "系统智能体独立验收", "password": "isolated-agent-management-only"}, nil, "")
	session := asRow(t, setup, http.StatusCreated)
	cookies := setup.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("expected real isolated session cookie")
	}
	cookie := cookies[0]
	userID := domain.String(session["user"].(map[string]any), "id")
	api.developerUserIDs = map[string]bool{userID: true}
	session = asRow(t, request(api, "GET", "/api/v1/auth/session", nil, cookie, ""), http.StatusOK)
	// A second actual Server shares the isolated store and cookie but has no
	// developer grant. Swapping whole immutable handlers avoids racing a map.
	revoked := New(store, api.Assets)
	revoked.developerUserIDs = map[string]bool{}
	revoked.AllowedOrigins[origin] = true
	var active atomic.Pointer[Server]
	active.Store(api)
	controlToken := domain.ID()
	readCounts := func() (domain.Row, error) {
		var documents, revisions, commands, runs, attempts int64
		err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM creative_team_documents),(SELECT count(*) FROM creative_team_revisions),(SELECT count(*) FROM creative_team_commands),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts)`).Scan(&documents, &revisions, &commands, &runs, &attempts)
		return domain.Row{"documents": documents, "revisions": revisions, "commands": commands, "runs": runs, "attempts": attempts, "developer": active.Load() == api}, err
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/__agent-management-fixture/revoke" || r.URL.Path == "/__agent-management-fixture/state" {
			if r.Header.Get("X-Fixture-Control") != controlToken {
				http.Error(w, "fixture control denied", http.StatusForbidden)
				return
			}
			if r.URL.Path == "/__agent-management-fixture/revoke" {
				if r.Method != http.MethodPost {
					http.Error(w, "POST required", http.StatusMethodNotAllowed)
					return
				}
				active.Store(revoked)
			} else if r.Method != http.MethodGet {
				http.Error(w, "GET required", http.StatusMethodNotAllowed)
				return
			}
			counts, err := readCounts()
			if err != nil {
				http.Error(w, "isolated count read failed", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(counts)
			return
		}
		active.Load().ServeHTTP(w, r)
	})
	listener, err := net.Listen("tcp", "127.0.0.1:8887")
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: handler}
	go server.Serve(listener)
	defer server.Close()
	info := domain.Row{"api": "http://127.0.0.1:8887", "webOrigin": origin, "isolatedSchema": true, "schema": store.Pool.Config().ConnConfig.RuntimeParams["search_path"], "session": session, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value, "domain": "127.0.0.1", "path": "/", "httpOnly": true, "sameSite": "Lax"}, "controlToken": controlToken, "personaId": "episode_writer", "providerConfigured": false}
	for _, name := range []string{"fixture.json", "ready.json"} {
		raw, encodeErr := json.Marshal(info)
		if encodeErr != nil {
			t.Fatal(encodeErr)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	defer os.Remove(ready)
	t.Log("isolated agent-management browser fixture ready", ready)
	deadline := time.Now().Add(20 * time.Minute)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(stop); err == nil {
			counts, err := readCounts()
			if err != nil || counts["runs"] != int64(0) || counts["attempts"] != int64(0) {
				t.Fatal("configuration browser fixture dispatched Runtime", counts, err)
			}
			raw, _ := json.Marshal(counts)
			if err := os.WriteFile(filepath.Join(dir, "final-counts.json"), raw, 0600); err != nil {
				t.Fatal(err)
			}
			t.Log("browser fixture complete; real maintenance, zero Runs and attempts")
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("agent-management browser fixture timed out")
}
