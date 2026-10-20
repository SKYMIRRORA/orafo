package harness

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

type refusingMeter struct {
	admits, reserves, finishes, ends int
}

func (m *refusingMeter) AdmitProvider(context.Context, string, string, string) error {
	m.admits++
	return domain.E("rate_limited", "这一档同时最多 1 项生成，请等当前这几项完成")
}

func (m *refusingMeter) EndProvider(context.Context, string, string, string) error {
	m.ends++
	return nil
}

func (m *refusingMeter) ReserveProvider(context.Context, string, string, pricelist.Quote) error {
	m.reserves++
	return domain.E("credits_insufficient", "积分不够冻结这次生成")
}

func (m *refusingMeter) FinishProvider(context.Context, string, string, string, int64) error {
	m.finishes++
	return nil
}

func TestProviderGateRefusalSettlesAttemptWithoutDispatch(t *testing.T) {
	a, store, principal, project, create := productionFixture(t)
	ctx := context.Background()
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		calls++
	}))
	defer server.Close()
	meter := &refusingMeter{}
	a.Meter = meter
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: server.URL, Model: "MiniMax-M3", APIKey: "fixture-only", AllowHTTP: true}, Client: server.Client()}
	svc := NewService(store.Pool, nil, a.Gateway)
	svc.Repo = a.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return principal.WorkspaceID, principal.UserID, nil })
	svc.SetProjectAccess(a.Authorize)
	request := CreateRunRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: create("被拒绝的生成"), Goal: "写一句说明", Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 128, MaxDurationSeconds: 600}}
	rec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(request))))
	if rec.Code != 202 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if _, err := a.Repo.Transition(ctx, request.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	result, err := a.ExecuteStep(ctx, StepInput{RunID: request.ID, Step: 1})
	if err != nil || result.Outcome != "failed" || result.Reason == "" {
		t.Fatal(result, err)
	}
	attempt, err := a.Repo.Attempt(ctx, request.ID+"-step-0001")
	if err != nil || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Code != "rate_limited" || attempt.Error.Certainty != "not_dispatched" {
		t.Fatal(attempt, err)
	}
	var budget string
	if err = store.Pool.QueryRow(ctx, `SELECT status FROM runtime_budget WHERE operation_id=$1`, attempt.OperationID).Scan(&budget); err != nil || budget == "reserved" {
		t.Fatal(budget, err)
	}
	if calls != 0 || meter.admits != 1 || meter.reserves != 0 {
		t.Fatal("refusal dispatched or reserved", calls, meter)
	}
}
