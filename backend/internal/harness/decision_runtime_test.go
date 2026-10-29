package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

type decisionCallbackMeter struct {
	ProviderMeter
	afterReserve func()
}

func (m *decisionCallbackMeter) ReserveProvider(ctx context.Context, workspace, op string, q pricelist.Quote) error {
	if err := m.ProviderMeter.ReserveProvider(ctx, workspace, op, q); err != nil {
		return err
	}
	if m.afterReserve != nil {
		m.afterReserve()
	}
	return nil
}

func TestDecisionRuntimePGOriginalRunMeterAndRecovery(t *testing.T) {
	for _, scenario := range []string{"success", "unknown", "invalid-answer", "missing-meter", "paused-at-meter", "configuration-at-meter"} {
		t.Run(scenario, func(t *testing.T) {
			t.Setenv("ORAFO_DECISION_ENABLED", "true")
			a, store, p, project, _ := productionFixture(t)
			ctx := context.Background()
			var wires atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				wires.Add(1)
				if r.Header.Get("X-Client-Request-Id") == "" {
					t.Error("original operation missing")
				}
				if scenario == "unknown" {
					conn, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					conn.Close()
					return
				}
				answer := 0.75
				if scenario == "invalid-answer" {
					answer = 9
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"model": "decision-model-preview", "request_id": "decision-original-fixture", "answers": map[string]any{"q": map[string]any{"type": "noul", "noul": answer}}, "usage": map[string]any{"input_tokens": 2}})
			}))
			defer server.Close()
			a.Gateway = &gateway.Gateway{Decision: gateway.Channel{Endpoint: server.URL, Model: "decision-model-preview", APIKey: "decision-fixture-secret", AllowHTTP: true}, DecisionProvider: "bailian", Client: server.Client(), DecisionPriceVersion: "test-only-decision-tariff-v1", DecisionInputCreditsPerMillion: 1_000_000}
			a.Meter = store
			svc := NewService(store.Pool, nil, a.Gateway)
			svc.Repo = a.Repo
			svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
			svc.SetProjectAccess(a.Authorize)
			input := gateway.DecisionRuntimeInput{State: json.RawMessage(`{"candidate":"one"}`), Questions: map[string]gateway.DecisionQuestion{"q": {Type: "noul", Instructions: "Does the candidate meet the stated goal?"}}}
			quoteRec := httptest.NewRecorder()
			svc.Handler().ServeHTTP(quoteRec, httptest.NewRequest("POST", "/decision-quotes", bytes.NewReader(marshal(map[string]any{"projectId": project.ID, "branchId": project.BranchID, "input": input}))))
			var quote gateway.DecisionRuntimeQuote
			if quoteRec.Code != 200 || json.Unmarshal(quoteRec.Body.Bytes(), &quote) != nil || quote.Credits < 2 || strings.Contains(quoteRec.Body.String(), "fixture-secret") || strings.Contains(quoteRec.Body.String(), server.URL) {
				t.Fatal(quoteRec.Code, quoteRec.Body.String())
			}
			input.ConfigurationID, input.QuoteCredits = quote.ConfigurationID, quote.Credits
			request := CreateRunRequest{ID: uuid.NewString(), SessionID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, Goal: "Evaluate this explicit candidate", Modality: "decision", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 128, MaxDurationSeconds: 600}, Decision: &input}
			post := func() *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(request))))
				return rec
			}
			if rec := post(); rec.Code != 202 {
				t.Fatal(rec.Code, rec.Body.String())
			}
			if _, err := a.Repo.Transition(ctx, request.ID, Running, ""); err != nil {
				t.Fatal(err)
			}
			if scenario == "missing-meter" {
				a.Meter = nil
			}
			if scenario == "paused-at-meter" || scenario == "configuration-at-meter" {
				a.Meter = &decisionCallbackMeter{ProviderMeter: store, afterReserve: func() {
					if scenario == "configuration-at-meter" {
						a.Gateway.Decision.APIKey = "changed-fixture-secret"
						return
					}
					if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET control='pause' WHERE id=$1`, request.ID); err != nil {
						t.Error(err)
					}
				}}
			}
			result, err := a.ExecuteStep(ctx, StepInput{RunID: request.ID, Step: 1})
			if err != nil {
				t.Fatal(err)
			}
			attempt, err := a.Repo.Attempt(ctx, request.ID+"-step-0001")
			if err != nil || attempt.OperationID != request.ID+"-step-0001" || attempt.Request.Decision == nil {
				t.Fatal(attempt, err)
			}
			switch scenario {
			case "success":
				if result.Outcome != "completed" || attempt.Result.Decision == nil || attempt.Result.Decision.Answers["q"].Noul != 0.75 || attempt.Status != "succeeded" || wires.Load() != 1 {
					t.Fatal(result, attempt, wires.Load())
				}
			case "unknown", "invalid-answer":
				if result.Outcome != "unknown_outcome" || attempt.Status != "unknown_outcome" || wires.Load() != 1 {
					t.Fatal(result, attempt, wires.Load())
				}
			default:
				if wires.Load() != 0 || result.Outcome != "failed" {
					t.Fatal(result, attempt, wires.Load())
				}
			}
			if scenario != "missing-meter" {
				var status, version string
				var reserved, settled int64
				if err := store.Pool.QueryRow(ctx, `SELECT status,price_version,reserved_credits,COALESCE(settled_credits,0) FROM billing_holds WHERE operation_id=$1`, attempt.OperationID).Scan(&status, &version, &reserved, &settled); err != nil {
					t.Fatal(err)
				}
				if version != quote.Version || reserved != quote.Credits {
					t.Fatal(status, version, reserved, settled)
				}
				if scenario == "success" && (status != "settled" || settled != 2) {
					t.Fatal(status, settled)
				}
				if (scenario == "unknown" || scenario == "invalid-answer") && status != "held" {
					t.Fatal(status)
				}
				if (scenario == "paused-at-meter" || scenario == "configuration-at-meter") && status != "released" {
					t.Fatal(status)
				}
			}
			before := wires.Load()
			if _, err = a.ExecuteStep(ctx, StepInput{RunID: request.ID, Step: 1}); err != nil {
				t.Fatal(err)
			}
			if wires.Load() != before {
				t.Fatal("recovery resent the original request")
			}
			if scenario == "success" || scenario == "unknown" || scenario == "invalid-answer" {
				a.Gateway.DecisionPriceVersion = "changed-after-original-request"
				if rec := post(); rec.Code != 202 {
					t.Fatal("original POST recovery depended on changed tariff", rec.Code, rec.Body.String())
				}
				request.Decision = &gateway.DecisionRuntimeInput{State: json.RawMessage(`{"candidate":"different"}`), Questions: input.Questions, ConfigurationID: input.ConfigurationID, QuoteCredits: input.QuoteCredits}
				if rec := post(); rec.Code != 409 {
					t.Fatal("same Run accepted changed decision input", rec.Code, rec.Body.String())
				}
			}
			var takes int
			if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM takes WHERE project_id=$1`, project.ID).Scan(&takes); err != nil {
				t.Fatal(err)
			}
			if takes != 0 {
				t.Fatal("decision silently published/adopted as creative artifact", takes)
			}
		})
	}
}
