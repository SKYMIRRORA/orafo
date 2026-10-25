package harness

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestModelMetadataPGStopDuringMeterAdmissionDoesNotSendOrReprice(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(500) }))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "MiniMax-M3", APIKey: "fixture-only", AllowHTTP: true}, Client: provider.Client()}
	row := domain.ModelMetadata{ID: gateway.CustomModelID("text.generate", "MiniMax-M3"), Modality: "text", Name: "文字测试模型", Summary: "资料不能改报价", Vendor: "custom", Endpoint: "text.generate", Upstream: "MiniMax-M3", Status: 1}
	first, err := store.SaveModelMetadata(ctx, p, data.SaveModelMetadataInput{CommandID: domain.ID(), Metadata: row}, row)
	if err != nil {
		t.Fatal(err)
	}
	meter := &referenceDispatchMeter{wait: func(ctx context.Context, workspace, operation string) error {
		stopped := first
		stopped.Status = 0
		_, err := store.SaveModelMetadata(ctx, p, data.SaveModelMetadataInput{CommandID: domain.ID(), ExpectedRevision: first.Revision, StatusOnly: true, Metadata: stopped}, stopped)
		return err
	}}
	a.Meter = meter
	svc := NewService(store.Pool, nil, a.Gateway)
	svc.Repo = a.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(a.Authorize)
	request := CreateRunRequest{ID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: create("冻结原稿"), Goal: "只做原计划", Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 128, MaxDurationSeconds: 600}}
	rec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(request))))
	if rec.Code != 202 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if _, err = a.Repo.Transition(ctx, request.ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	before, err := a.Repo.Get(ctx, request.ID)
	if err != nil {
		t.Fatal(err)
	}
	step, err := a.ExecuteStep(ctx, StepInput{RunID: request.ID, Step: 1})
	if err != nil || step.Outcome != "failed" || !strings.Contains(step.Reason, "MODEL_DISABLED") || calls.Load() != 0 {
		t.Fatal("stopped model crossed final send gate", step, err, calls.Load())
	}
	attempt, err := a.Repo.Attempt(ctx, request.ID+"-step-0001")
	if err != nil || attempt.Status != "failed" || attempt.Error == nil || attempt.Error.Code != "MODEL_DISABLED" || attempt.Error.Certainty != "not_dispatched" {
		t.Fatal(attempt, err)
	}
	if len(meter.reserves) != 1 || len(meter.finishes) != 1 || meter.finishes[0].outcome != "released" || len(meter.ends) != 1 {
		t.Fatal("original reservation was not released", meter)
	}
	after, err := a.Repo.Get(ctx, request.ID)
	if err != nil || before.ID != after.ID || before.Goal != after.Goal || before.Modality != after.Modality || !reflect.DeepEqual(before.Scope, after.Scope) || !reflect.DeepEqual(before.Budget, after.Budget) {
		t.Fatal("metadata stop rewrote original identity, inputs or budget", err)
	}
	recovered, err := a.ExecuteStep(ctx, StepInput{RunID: request.ID, Step: 1})
	if err != nil || recovered.Outcome != "failed" || calls.Load() != 0 || len(meter.reserves) != 1 {
		t.Fatal("original failed attempt was redispatched", recovered, err)
	}
}

func TestModelMetadataPGOriginalUnknownIsReadBeforeNewDispatchAdmission(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: "http://127.0.0.1:1", Model: "MiniMax-M3", APIKey: "fixture-only", AllowHTTP: true}}
	svc := NewService(store.Pool, nil, a.Gateway)
	svc.Repo = a.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(a.Authorize)
	request := CreateRunRequest{ID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: create("原未知任务"), Goal: "原文保持", Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 128, MaxDurationSeconds: 600}}
	rec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(request))))
	if rec.Code != 202 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	run, err := a.Repo.Transition(ctx, request.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	original := Attempt{OperationID: request.ID + "-step-0001", RunID: request.ID, Step: 1, Status: "dispatching", Request: gateway.Request{Modality: "text"}}
	owned, err := a.Repo.PrepareAttempt(ctx, run, original)
	if err != nil || !owned {
		t.Fatal(owned, err)
	}
	original.Status = "unknown_outcome"
	original.Error = &gateway.Error{Code: "PROVIDER_HTTP_529", Message: "原供应商待核对", Certainty: "unknown_outcome"}
	if err = a.Repo.Settle(ctx, original); err != nil {
		t.Fatal(err)
	}
	row := domain.ModelMetadata{ID: gateway.CustomModelID("text.generate", "MiniMax-M3"), Modality: "text", Name: "已停用文字模型", Vendor: "custom", Endpoint: "text.generate", Upstream: "MiniMax-M3", Status: 0}
	if _, err = store.SaveModelMetadata(ctx, p, data.SaveModelMetadataInput{CommandID: domain.ID(), Metadata: row}, row); err != nil {
		t.Fatal(err)
	}
	step, err := a.ExecuteStep(ctx, StepInput{RunID: request.ID, Step: 1})
	if err != nil || step.Outcome != "unknown_outcome" || !strings.Contains(step.Reason, "PROVIDER_HTTP_529") {
		t.Fatal("unknown attempt was changed by current model status", step, err)
	}
	var attempts int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, request.ID).Scan(&attempts); err != nil || attempts != 1 {
		t.Fatal(attempts, err)
	}
}
