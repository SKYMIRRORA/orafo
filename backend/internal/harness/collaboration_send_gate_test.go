package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

type collaborationSendMeter struct {
	mutate                                       func()
	admitted, reserved, released, settled, ended int
}

func (m *collaborationSendMeter) AdmitProvider(context.Context, string, string, string) error {
	m.admitted++
	return nil
}
func (m *collaborationSendMeter) ReserveProvider(_ context.Context, _, _ string, q pricelist.Quote) error {
	if q.Version != pricelist.Version || q.Model != "MiniMax-M3" || q.Credits <= 0 {
		return fmt.Errorf("unexpected actual frozen text quote: %+v", q)
	}
	m.reserved++
	if m.mutate != nil {
		m.mutate()
	}
	return nil
}
func (m *collaborationSendMeter) FinishProvider(_ context.Context, _, _, outcome string, _ int64) error {
	if outcome == "released" {
		m.released++
	}
	if outcome == "settled" {
		m.settled++
	}
	return nil
}
func (m *collaborationSendMeter) EndProvider(context.Context, string, string, string) error {
	m.ended++
	return nil
}

func collaborationSendFixture(t *testing.T) (*Activities, Scope, ProductionPlan, Run, *atomic.Int32) {
	t.Helper()
	a, _, media, scope := sandboxDBFixture(t)
	ctx := context.Background()
	target := uuid.NewString()
	if _, err := a.Repo.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,content) VALUES($1,$2,$3,$4,'note','send gate fixture','frozen source before Meter')`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID); err != nil {
		t.Fatal(err)
	}
	calls := new(atomic.Int32)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "local-send-gate-reply", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "", "tool_calls": []any{map[string]any{"id": "original-source-read", "type": "function", "function": map[string]any{"name": "collaboration_context_read", "arguments": "{}"}}}}, "finish_reason": "tool_calls"}}, "usage": map[string]int{"prompt_tokens": 150, "completion_tokens": 10}})
	}))
	t.Cleanup(provider.Close)
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "MiniMax-M3", APIKey: "loopback-only-no-real-cost", AllowHTTP: true}, Client: provider.Client()}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	in := collaborationTestRequest()
	in.ProjectID, in.BranchID, in.TargetObjectID = scope.ProjectID, scope.BranchID, target
	in.Python.AssetIDs = media.AssetIDs
	prepared, err := a.Repo.PrepareCollaboration(ctx, scope, in, "MiniMax-M3", configuration, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := a.Repo.AdmitCollaboration(ctx, scope, CollaborationAdmission{CommandID: uuid.NewString(), PrepareCommandID: prepared.CommandID, ExpectedInputDigest: prepared.InputDigest, ExpectedQuoteDigest: prepared.Quote.Digest, ApproveMaxCredits: prepared.Quote.MaxCredits}, "MiniMax-M3", configuration)
	if err != nil {
		t.Fatal(err)
	}
	return a, scope, plan, collaborationActivate(t, a, plan), calls
}

func TestCollaborationPGMeterFinalSendGate(t *testing.T) {
	for _, scenario := range []string{"unchanged", "pause", "cancel", "runtime-control-only", "source-changed", "source-withdrawn", "membership-revoked", "task-generation-changed", "binding-changed", "configuration-changed"} {
		t.Run(scenario, func(t *testing.T) {
			a, scope, plan, run, calls := collaborationSendFixture(t)
			ctx := context.Background()
			binding, err := a.Repo.CollaborationContext(ctx, run)
			if err != nil {
				t.Fatal(err)
			}
			meter := &collaborationSendMeter{mutate: func() {
				var err error
				switch scenario {
				case "pause", "cancel":
					_, err = a.Repo.AcceptCollaborationInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: scope.ActorID, Kind: scenario, ExpectedPlanRevision: plan.Revision})
				case "runtime-control-only":
					_, err = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET control='pause' WHERE id=$1`, run.ID)
				case "source-changed":
					_, err = a.Repo.Pool.Exec(ctx, `UPDATE creative_entities SET content='changed during Meter',revision=revision+1 WHERE id=$1`, binding.Prepared.Source.ObjectID)
				case "source-withdrawn":
					_, err = a.Repo.Pool.Exec(ctx, `UPDATE sandbox_source_generations SET deleted=true,generation=generation+1 WHERE asset_id=$1`, binding.Prepared.Request.Python.AssetIDs[0])
				case "membership-revoked":
					_, err = a.Repo.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID)
				case "task-generation-changed":
					_, err = a.Repo.Pool.Exec(ctx, `UPDATE production_tasks SET generation=generation+1 WHERE id=$1`, run.ProductionTaskID)
				case "binding-changed":
					_, err = a.Repo.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{productionDomain,sourceDigest}','"tampered-after-meter"'::jsonb) WHERE id=$1`, run.ID)
				case "configuration-changed":
					a.Gateway.Text.Endpoint += "/changed-after-meter"
				}
				if err != nil {
					t.Fatal(err)
				}
			}}
			a.Meter = meter
			result, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil {
				t.Fatal(result, err)
			}
			attempt, err := a.Repo.Attempt(ctx, run.ID+"-step-0001")
			if err != nil {
				t.Fatal(err)
			}
			if meter.admitted != 1 || meter.reserved != 1 || meter.ended != 1 {
				t.Fatal("actual post-Meter window not exercised", meter)
			}
			if scenario == "unchanged" {
				if calls.Load() != 1 || attempt.Status != "succeeded" || meter.settled != 1 || meter.released != 0 {
					t.Fatal("unchanged frozen request rejected", result, attempt.Status, calls.Load(), meter)
				}
				return
			}
			if calls.Load() != 0 || result.Outcome != "failed" || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" || meter.released != 1 || meter.settled != 0 {
				t.Fatal("changed collaboration reached provider or lost original unsent receipt", result, attempt.Error, calls.Load(), meter)
			}
			expected := map[string]string{"pause": "COLLABORATION_CONTROL_PENDING", "cancel": "COLLABORATION_CONTROL_PENDING", "runtime-control-only": "COLLABORATION_CONTROL_PENDING", "source-changed": "COLLABORATION_SOURCE_CONFLICT", "source-withdrawn": "SANDBOX_SOURCE_UNAVAILABLE", "membership-revoked": "AUTH_REVOKED", "task-generation-changed": "COLLABORATION_CONTROL_PENDING", "binding-changed": "COLLABORATION_BINDING_INVALID", "configuration-changed": "COLLABORATION_CONFIGURATION_CONFLICT"}[scenario]
			if expected != "" && attempt.Error.Code != expected {
				t.Fatalf("wrong gate %s want %s: %+v", scenario, expected, attempt.Error)
			}
			var attempts, reservations int
			if err = a.Repo.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_attempts WHERE run_id=$1),(SELECT count(*) FROM collaboration_call_reservations WHERE run_id=$1)`, run.ID).Scan(&attempts, &reservations); err != nil || attempts != 1 || reservations != 1 {
				t.Fatal("original admission identity replaced", attempts, reservations, err)
			}
		})
	}
}

func TestCollaborationPGUnknownAttemptRecoverySkipsFreshSendGate(t *testing.T) {
	for _, scenario := range []string{"source-changed", "pause"} {
		t.Run(scenario, func(t *testing.T) {
			a, scope, plan, run, calls := collaborationSendFixture(t)
			ctx := context.Background()
			binding, err := a.Repo.CollaborationContext(ctx, run)
			if err != nil {
				t.Fatal(err)
			}
			render, err := a.compileCollaboration(ctx, run, 1)
			if err != nil {
				t.Fatal(err)
			}
			op := run.ID + "-step-0001"
			original := Attempt{RunID: run.ID, OperationID: op, Step: 1, MethodConfigurationID: binding.Prepared.ConfigurationID, Render: render, Request: gateway.Request{OperationID: op, Modality: "text", Count: 1, MaxOutputTokens: run.Budget.MaxOutputTokens, Messages: render.Messages, Tools: collaborationSchemas(run.Scope)}}
			if owned, err := a.Repo.PrepareAttempt(ctx, run, original); err != nil || !owned {
				t.Fatal(owned, err)
			}
			original.Status = "unknown_outcome"
			original.Result = gateway.Result{Outcome: "unknown_outcome", UsageCertainty: "unknown_outcome"}
			original.Error = &gateway.Error{Code: "ORIGINAL_PROVIDER_UNKNOWN", Message: "retained original unknown effect", Certainty: "unknown_outcome"}
			if err = a.Repo.Settle(ctx, original); err != nil {
				t.Fatal(err)
			}
			before, err := a.Repo.Attempt(ctx, op)
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "pause" {
				_, err = a.Repo.AcceptCollaborationInput(ctx, ProductionInput{MessageID: uuid.NewString(), PlanID: plan.ID, ActorID: scope.ActorID, Kind: "pause", ExpectedPlanRevision: plan.Revision})
			} else {
				_, err = a.Repo.Pool.Exec(ctx, `UPDATE creative_entities SET content='changed after unknown dispatch',revision=revision+1 WHERE id=$1`, binding.Prepared.Source.ObjectID)
			}
			if err != nil {
				t.Fatal(err)
			}
			meter := &collaborationSendMeter{}
			a.Meter = meter
			result, err := a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil {
				t.Fatal(result, err)
			}
			after, err := a.Repo.Attempt(ctx, op)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(before, after) || after.Status != "unknown_outcome" || after.Error.Certainty != "unknown_outcome" || calls.Load() != 0 || meter.admitted != 0 || meter.reserved != 0 || meter.released != 0 || meter.ended != 0 {
				t.Fatal("unknown original rewritten, released or redispatched", before, after, calls.Load(), meter)
			}
			if scenario == "source-changed" && !strings.Contains(result.Outcome, "unknown") {
				t.Fatal("source change hid original unknown receipt", result)
			}
		})
	}
}
