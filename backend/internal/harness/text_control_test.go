package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestTextControlHTTPPersistenceIdempotencyAndActualM3Wire(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	var bodies []domain.Row
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body domain.Row
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}
		bodies = append(bodies, body)
		json.NewEncoder(w).Encode(domain.Row{"id": "explicit-M3-fixture", "choices": []any{domain.Row{"message": domain.Row{"content": "MOCK film plan completed"}, "finish_reason": "stop"}}})
	}))
	defer server.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-M3", APIKey: "fixture-only", AllowHTTP: true}, TextThinking: "adaptive", Client: server.Client()}
	a.Gateway = g
	svc := NewService(store.Pool, nil, g)
	svc.Repo = a.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return principal.WorkspaceID, principal.UserID, nil })
	svc.SetProjectAccess(a.Authorize)
	send := func(value any) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(value))))
		return rec
	}
	request := CreateRunRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: create("film plan"), Goal: "Generate the explicit film plan", Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 16384}, Text: &gateway.TextInput{Thinking: "disabled"}}
	if response := send(request); response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	if response := send(request); response.Code != 202 {
		t.Fatal("identical request rejected", response.Code, response.Body.String())
	}
	stored, err := svc.Repo.Get(ctx, request.ID)
	if err != nil || stored.Text == nil || stored.Text.Thinking != "disabled" {
		t.Fatal("stored control lost in Run projection", err)
	}
	var raw []byte
	if err := store.Pool.QueryRow(ctx, `SELECT data FROM runtime_runs WHERE id=$1`, request.ID).Scan(&raw); err != nil {
		t.Fatal("Run JSON did not freeze text control", err)
	}
	var persisted Run
	if err := json.Unmarshal(raw, &persisted); err != nil || persisted.Text == nil || persisted.Text.Thinking != "disabled" {
		t.Fatal("raw Run JSON lost control", err)
	}
	changed := request
	changed.Text = nil
	if response := send(changed); response.Code != 409 {
		t.Fatal("same id changed text control", response.Code, response.Body.String())
	}
	if _, err = a.Repo.Transition(ctx, request.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	result, err := a.ExecuteStep(ctx, StepInput{RunID: request.ID, Step: 1})
	if err != nil || result.Outcome != "completed" || len(bodies) != 1 || domain.DecodeRow(bodies[0]["thinking"])["type"] != "disabled" || bodies[0]["max_completion_tokens"] != float64(16384) {
		t.Fatal("explicit wire mismatch", result, err, bodies)
	}
	attempt, err := a.Repo.Attempt(ctx, request.ID+"-step-0001")
	if err != nil || attempt.Request.Text == nil || attempt.Request.Text.Thinking != "disabled" {
		t.Fatal("attempt request lost frozen control", err)
	}
	if _, err := a.ExecuteStep(ctx, StepInput{RunID: request.ID, Step: 1}); err != nil || len(bodies) != 1 {
		t.Fatal("settled replay sent again", err)
	}
	legacy := request
	legacy.ID, legacy.Text = uuid.NewString(), nil
	if response := send(legacy); response.Code != 202 {
		t.Fatal("legacy omitted request blocked", response.Code, response.Body.String())
	}
	if _, err = a.Repo.Transition(ctx, legacy.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	if result, err = a.ExecuteStep(ctx, StepInput{RunID: legacy.ID, Step: 1}); err != nil || result.Outcome != "completed" || len(bodies) != 2 || domain.DecodeRow(bodies[1]["thinking"])["type"] != "adaptive" {
		t.Fatal("legacy default changed", result, err)
	}
	for _, row := range []struct {
		name string
		edit func(domain.Row)
	}{
		{"unknown_text_field", func(v domain.Row) { v["text"] = domain.Row{"thinking": "disabled", "temperature": 0} }},
		{"empty_text", func(v domain.Row) { v["text"] = domain.Row{} }},
		{"adaptive_override", func(v domain.Row) { v["text"] = domain.Row{"thinking": "adaptive"} }},
		{"wrong_modality", func(v domain.Row) { v["modality"] = "image" }},
		{"frozen_method", func(v domain.Row) { v["skillRef"] = "unrelated-method" }},
	} {
		t.Run(row.name, func(t *testing.T) {
			v := domain.DecodeRow(request)
			v["id"] = uuid.NewString()
			row.edit(v)
			if response := send(v); response.Code != 400 {
				t.Fatal("invalid control accepted", response.Code, response.Body.String())
			}
		})
	}
	g.Text.Model = "MiniMax-M3-fast"
	request.ID = uuid.NewString()
	if response := send(request); response.Code != 400 {
		t.Fatal("nonexact M3 model accepted", response.Code, response.Body.String())
	}
	if len(bodies) != 2 {
		t.Fatal("rejected controls dispatched")
	}
}
