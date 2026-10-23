package harness

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"image/color"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

type referenceDispatchMeterCall struct {
	workspace, operation, action, outcome string
	actual                                int64
}

type referenceDispatchMeter struct {
	wait                             func(context.Context, string, string) error
	admits, reserves, finishes, ends []referenceDispatchMeterCall
}

func (m *referenceDispatchMeter) AdmitProvider(_ context.Context, workspace, action, operation string) error {
	m.admits = append(m.admits, referenceDispatchMeterCall{workspace: workspace, operation: operation, action: action})
	return nil
}
func (m *referenceDispatchMeter) ReserveProvider(ctx context.Context, workspace, operation string, _ pricelist.Quote) error {
	m.reserves = append(m.reserves, referenceDispatchMeterCall{workspace: workspace, operation: operation})
	if m.wait != nil {
		return m.wait(ctx, workspace, operation)
	}
	return nil
}
func (m *referenceDispatchMeter) FinishProvider(_ context.Context, workspace, operation, outcome string, actual int64) error {
	m.finishes = append(m.finishes, referenceDispatchMeterCall{workspace: workspace, operation: operation, outcome: outcome, actual: actual})
	return nil
}
func (m *referenceDispatchMeter) EndProvider(_ context.Context, workspace, action, operation string) error {
	m.ends = append(m.ends, referenceDispatchMeterCall{workspace: workspace, operation: operation, action: action})
	return nil
}

func referenceDispatchFixture(t *testing.T, handler http.HandlerFunc) referenceFenceFixture {
	t.Helper()
	f := newReferenceFenceFixture(t)
	provider := httptest.NewServer(handler)
	t.Cleanup(provider.Close)
	g := seedreamLoopbackGateway(provider)
	f.a.Gateway, f.svc.Gateway = g, g
	return f
}

func referenceDispatchRun(t *testing.T, f referenceFenceFixture) Run {
	t.Helper()
	w := f.postRun(t, f.body)
	var run Run
	if w.Code != http.StatusAccepted || json.Unmarshal(w.Body.Bytes(), &run) != nil {
		t.Fatalf("admit original: %d %s", w.Code, w.Body.String())
	}
	run, err := f.a.Repo.Transition(context.Background(), run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	return run
}

func referenceDispatchMeterReceipt(t *testing.T, m *referenceDispatchMeter, run Run, outcome string) {
	t.Helper()
	op := run.ID + "-step-0001"
	for name, calls := range map[string][]referenceDispatchMeterCall{"admit": m.admits, "reserve": m.reserves, "finish": m.finishes, "end": m.ends} {
		if len(calls) != 1 || calls[0].workspace != run.Scope.WorkspaceID || calls[0].operation != op {
			t.Fatalf("%s must use the original workspace/operation exactly once: %+v", name, calls)
		}
	}
	if m.admits[0].action != "generation" || m.ends[0].action != "generation" || m.finishes[0].outcome != outcome || (outcome == "released" || outcome == "held") && m.finishes[0].actual != 0 {
		t.Fatal("wrong original provider settlement", m)
	}
}

func referenceDispatchOriginal(t *testing.T, f referenceFenceFixture, original Run, status, budget string) Attempt {
	t.Helper()
	ctx := context.Background()
	op := original.ID + "-step-0001"
	attempt, err := f.a.Repo.Attempt(ctx, op)
	if err != nil || attempt.OperationID != op || attempt.RunID != original.ID || attempt.Step != 1 || attempt.Status != status {
		t.Fatal("original attempt changed", attempt, err)
	}
	stored, err := f.a.Repo.Get(ctx, original.ID)
	if err != nil || !reflect.DeepEqual(stored.ReferenceFence, original.ReferenceFence) || !reflect.DeepEqual(stored.ReferenceAssetIDs, original.ReferenceAssetIDs) {
		t.Fatal("original reference identity changed", stored.ReferenceFence, err)
	}
	var runs, attempts, budgets int
	var state string
	if err = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_budget),(SELECT status FROM runtime_budget WHERE operation_id=$1)`, op).Scan(&runs, &attempts, &budgets, &state); err != nil || runs != 1 || attempts != 1 || budgets != 1 || state != budget {
		t.Fatal("new work or wrong original budget", runs, attempts, budgets, state, err)
	}
	return attempt
}

func TestReferenceFenceDispatchGateRejectsChangesDuringMeterReserve(t *testing.T) {
	for _, kind := range []string{"unbind", "revoke", "take-revision", "selected-drift"} {
		t.Run(kind, func(t *testing.T) {
			var providerCalls atomic.Int32
			f := referenceDispatchFixture(t, func(w http.ResponseWriter, _ *http.Request) {
				providerCalls.Add(1)
				w.WriteHeader(http.StatusInternalServerError)
			})
			ctx := context.Background()
			if kind == "selected-drift" {
				fenceCommand(t, f.assetReferenceFixture, "take.select", domain.Row{"id": f.take}, map[string]int64{f.target: 1, f.take: 1})
				v := &f.fence.References[0].SourceVersion
				v.BindingID, v.BindingRevision = "", 0
				if err := f.store.Pool.QueryRow(ctx, `SELECT e.revision,t.revision FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE t.id=$1`, f.take).Scan(&v.EntityRevision, &v.TakeRevision); err != nil {
					t.Fatal(err)
				}
			}
			run := referenceDispatchRun(t, f)
			meter := &referenceDispatchMeter{wait: func(ctx context.Context, workspace, operation string) error {
				// This mutation is deliberately after the first dispatch transaction,
				// while the same operation is waiting for its provider reservation.
				var status, budget string
				if err := f.store.Pool.QueryRow(ctx, `SELECT a.status,b.status FROM runtime_attempts a JOIN runtime_budget b ON b.operation_id=a.operation_id WHERE a.operation_id=$1 AND a.run_id=$2`, operation, run.ID).Scan(&status, &budget); err != nil || status != "dispatching" || budget != "reserved" || workspace != run.Scope.WorkspaceID {
					t.Fatalf("meter wait must follow committed PrepareAttempt: %s %s %v", status, budget, err)
				}
				switch kind {
				case "unbind":
					fenceCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1})
				case "revoke":
					_, err := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
					return err
				case "take-revision":
					_, err := f.store.Pool.Exec(ctx, `UPDATE takes SET revision=revision+1 WHERE id=$1`, f.take)
					return err
				case "selected-drift":
					_, err := f.store.Pool.Exec(ctx, `UPDATE takes SET selected=false,revision=revision+1 WHERE id=$1`, f.take)
					return err
				}
				return nil
			}}
			f.a.Meter = meter
			step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
			if err != nil || step.Outcome != "failed" || providerCalls.Load() != 0 {
				t.Fatal("stale reference crossed the post-meter gate", step, err, providerCalls.Load())
			}
			attempt := referenceDispatchOriginal(t, f, run, "failed", "settled")
			if attempt.Error == nil || attempt.Error.Certainty != "not_dispatched" || attempt.Result.Outcome != "not_dispatched" || attempt.Result.UsageCertainty != "not_dispatched" {
				t.Fatal("known no-send outcome was lost", attempt)
			}
			if kind == "revoke" && attempt.Error.Code != "AUTH_REVOKED" || kind != "revoke" && attempt.Error.Code != "REFERENCE_FENCE_CONFLICT" {
				t.Fatal("wrong pre-send rejection", attempt.Error)
			}
			referenceDispatchMeterReceipt(t, meter, run, "released")
		})
	}
}

func TestReferenceFenceDispatchGateKeepsOrderedOriginalBytes(t *testing.T) {
	output := coloredPNG(t, 1536, 656, color.NRGBA{R: 1, G: 2, B: 3, A: 255})
	var providerCalls atomic.Int32
	var images []string
	var requestID string
	f := referenceDispatchFixture(t, func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		var body struct {
			Image []string `json:"image"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		images, requestID = body.Image, r.Header.Get("X-Client-Request-Id")
		_ = json.NewEncoder(w).Encode(map[string]any{"model": gateway.SeedreamEditModel, "data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(output)}}})
	})
	ctx := context.Background()
	second := f.upload(t, f.project, f.target, "second-fixed.png", coloredPNG(t, 36, 48, color.NRGBA{R: 190, G: 15, A: 255}))
	var take, sha string
	var entityRevision, takeRevision int64
	if err := f.store.Pool.QueryRow(ctx, `SELECT t.id::text,e.revision,t.revision,a.sha256 FROM takes t JOIN creative_entities e ON e.id=t.entity_id JOIN assets a ON a.id=t.asset_id WHERE t.entity_id=$1 AND t.asset_id=$2`, f.target, second).Scan(&take, &entityRevision, &takeRevision, &sha); err != nil {
		t.Fatal(err)
	}
	binding := uuid.NewString()
	spec := domain.ReferenceSpec{SourceEntityID: f.target, TakeID: take, SourceRevision: entityRevision, Name: "项目参考 · 第二固定原件", Role: "object", VersionPolicy: "fixed", Status: "confirmed", Origin: "manual", Polarity: "include", Priority: 50, Range: domain.ReferenceRange{Kind: "whole"}}
	fenceCommand(t, f.assetReferenceFixture, "reference.bind", domain.Row{"id": binding, "spec": spec}, map[string]int64{f.target: entityRevision})
	first := f.fence.References[0]
	first.SourceVersion.EntityRevision = entityRevision
	f.fence.References = []ProjectReferenceFence{{EntityID: f.target, TakeID: take, AssetID: second, SourceVersion: ReferenceSourceVersion{EntityRevision: entityRevision, TakeRevision: takeRevision, SHA256: sha, BindingID: binding, BindingRevision: 1}}, first}
	f.body["referenceAssetIds"] = []string{second, f.asset}
	run := referenceDispatchRun(t, f)
	meter := &referenceDispatchMeter{}
	f.a.Meter = meter
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "completed" || providerCalls.Load() != 1 || requestID != run.ID+"-step-0001" || len(images) != 2 {
		t.Fatal("unchanged original did not dispatch once", step, err, providerCalls.Load(), requestID, len(images))
	}
	for i, uri := range images {
		_, encoded, ok := strings.Cut(uri, ";base64,")
		raw, err := base64.StdEncoding.DecodeString(encoded)
		sum := sha256.Sum256(raw)
		if !ok || err != nil || hex.EncodeToString(sum[:]) != run.ReferenceFence.References[i].SourceVersion.SHA256 {
			t.Fatal("provider reordered or replaced original reference bytes", i, err)
		}
	}
	referenceDispatchOriginal(t, f, run, "succeeded", "settled")
	referenceDispatchMeterReceipt(t, meter, run, "settled")
}

func TestReferenceFenceDispatchGateUnknownRecoveryDoesNotResend(t *testing.T) {
	var providerCalls atomic.Int32
	f := referenceDispatchFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		providerCalls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	ctx := context.Background()
	run := referenceDispatchRun(t, f)
	meter := &referenceDispatchMeter{}
	f.a.Meter = meter
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "unknown_outcome" || providerCalls.Load() != 1 {
		t.Fatal("fixture must send once and retain unknown", step, err, providerCalls.Load())
	}
	original := referenceDispatchOriginal(t, f, run, "unknown_outcome", "pending_reconciliation")
	fenceCommand(t, f.assetReferenceFixture, "reference.delete", domain.Row{"id": f.binding}, map[string]int64{f.binding: 1})
	for i := 0; i < 2; i++ {
		step, err = f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || step.Outcome != "unknown_outcome" || providerCalls.Load() != 1 {
			t.Fatal("source change replaced the original unknown or sent again", step, err, providerCalls.Load())
		}
	}
	stored := referenceDispatchOriginal(t, f, run, "unknown_outcome", "pending_reconciliation")
	if string(marshal(stored)) != string(marshal(original)) {
		t.Fatal("unknown recovery rewrote the original attempt")
	}
	referenceDispatchMeterReceipt(t, meter, run, "held")
}
