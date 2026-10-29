package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func diagnosticsPGFixture(t *testing.T) (*Activities, *data.Store, data.Principal, Run, Attempt) {
	t.Helper()
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("PRIVATE ENTITY BODY")
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: Scope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: project.ID, BranchID: project.BranchID, ObjectIDs: []string{target}, AllowGeneration: true}, Goal: "PRIVATE ORIGINAL GOAL", Modality: "image", Mode: "delegate", State: Queued, Budget: Budget{MaxSteps: 2, MaxImages: 1, MaxOutputTokens: 64, MaxDurationSeconds: 300}, Size: "small"}
	if err := a.Repo.Create(ctx, run); err != nil {
		t.Fatal(err)
	}
	run, err := a.Repo.Transition(ctx, run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	attempt := Attempt{RunID: run.ID, OperationID: run.ID + "-step-0001", Step: 1, Request: gateway.Request{OperationID: run.ID + "-step-0001", Modality: "image", Count: 1, Size: "small", MaxOutputTokens: 64, Messages: []gateway.Message{{Role: "user", Content: "PRIVATE FROZEN REQUEST"}}}}
	owned, err := a.Repo.PrepareAttempt(ctx, run, attempt)
	if err != nil || !owned {
		t.Fatal("original intent", owned, err)
	}
	attempt.Status = "unknown_outcome"
	attempt.Result = gateway.Result{Text: "PRIVATE RESULT BODY", Outcome: "unknown", Execution: &gateway.ExecutionSummary{SchemaVersion: 1, OperationID: attempt.OperationID, Modality: "image", ProviderModel: "original-model", ProviderAdapter: "original-adapter", DispatchState: "request_sent"}}
	attempt.Error = &gateway.Error{Code: "PROVIDER_OUTCOME_UNKNOWN", Message: "PRIVATE PROVIDER ERROR", Certainty: "unknown"}
	if err = a.Repo.Settle(ctx, attempt); err != nil {
		t.Fatal(err)
	}
	// This owned fixture inserts an original ledger record, never a vendor call
	// or a commercial charge. The read must use these values, not today's price.
	if _, err = store.Pool.Exec(ctx, `INSERT INTO billing_holds(id,workspace_id,operation_id,price_version,sku,reserved_credits,status)VALUES($1,$2,$3,'original-price-v1','original-image-sku',10,'held')`, uuid.NewString(), p.WorkspaceID, attempt.OperationID); err != nil {
		t.Fatal(err)
	}
	run, err = a.Repo.Get(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	return a, store, p, run, attempt
}

func diagnosticsFingerprint(t *testing.T, store *data.Store) string {
	t.Helper()
	var out string
	err := store.Pool.QueryRow(context.Background(), `SELECT md5(concat(
 (SELECT string_agg(to_jsonb(t)::text,'' ORDER BY id) FROM runtime_runs t),
 (SELECT string_agg(to_jsonb(t)::text,'' ORDER BY operation_id) FROM runtime_attempts t),
 (SELECT string_agg(to_jsonb(t)::text,'' ORDER BY event_id) FROM runtime_events t),
 (SELECT string_agg(to_jsonb(t)::text,'' ORDER BY operation_id) FROM runtime_budget t),
 (SELECT string_agg(to_jsonb(t)::text,'' ORDER BY id) FROM billing_holds t),
 (SELECT string_agg(to_jsonb(t)::text,'' ORDER BY id) FROM billing_grants t)))`).Scan(&out)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRunDiagnosticsPGOriginalAttemptsAndLedgerReadOnly(t *testing.T) {
	a, store, _, run, attempt := diagnosticsPGFixture(t)
	ctx := context.Background()
	before := diagnosticsFingerprint(t, store)
	out, err := a.Repo.RunDiagnostics(ctx, run)
	if err != nil || len(out.Attempts) != 1 {
		t.Fatal("actual original attempt", len(out.Attempts), err)
	}
	v := out.Attempts[0]
	if v.OperationID != attempt.OperationID || v.Status != "unknown_outcome" || v.Certainty != "unknown" || v.ProviderModel != "original-model" || v.Fee == nil || v.Fee.Status != "held" || v.Fee.ReservedCredits != "10" || v.Fee.SettledCredits != nil || v.Fee.ReleasedCredits != nil {
		t.Fatalf("unknown or ledger inferred: %+v", v)
	}
	if v.Fee.PriceVersion != "original-price-v1" || v.Fee.SKU != "original-image-sku" || len(v.Parameters) != 3 || v.Parameters[0].Source != "attempt_request" {
		t.Fatal("original price/request provenance lost", v)
	}
	raw, _ := json.Marshal(out)
	for _, bad := range []string{"PRIVATE", "messages", "prompt", "request_sent_at", "https://", "quoteToken", "providerJob", "storageKey"} {
		if strings.Contains(string(raw), bad) {
			t.Fatal("uncollected/private field leaked", bad)
		}
	}
	if len(out.Events) < 3 || len(out.Omissions) < 3 {
		t.Fatal("original lifecycle or omissions absent", len(out.Events), out.Omissions)
	}
	if after := diagnosticsFingerprint(t, store); before != after {
		t.Fatal("diagnostic read mutated original execution or ledger", before, after)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE runtime_attempts SET result=jsonb_set(result,'{execution,operationId}',to_jsonb('foreign-operation'::text)) WHERE operation_id=$1`, attempt.OperationID); err != nil {
		t.Fatal(err)
	}
	out, err = a.Repo.RunDiagnostics(ctx, run)
	if err != nil || out.Attempts[0].ProviderModel != "" || out.Attempts[0].ProviderAdapter != "" {
		t.Fatal("foreign execution summary became dispatch evidence", err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE runtime_attempts SET result=$2 WHERE operation_id=$1`, attempt.OperationID, marshal(attempt.Result)); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE runtime_attempts SET result=jsonb_set(result,'{execution,schemaVersion}',to_jsonb('1'::text)) WHERE operation_id=$1`, attempt.OperationID); err != nil {
		t.Fatal(err)
	}
	out, err = a.Repo.RunDiagnostics(ctx, run)
	if err != nil || out.Attempts[0].ProviderModel != "" {
		t.Fatal("string schema version became valid execution evidence", err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE runtime_attempts SET result=$2 WHERE operation_id=$1`, attempt.OperationID, marshal(attempt.Result)); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE billing_holds SET reserved_credits=9007199254740993 WHERE operation_id=$1`, attempt.OperationID); err != nil {
		t.Fatal(err)
	}
	out, err = a.Repo.RunDiagnostics(ctx, run)
	if err != nil || out.Attempts[0].Fee.ReservedCredits != "9007199254740993" {
		t.Fatal("int64 quote rounded", err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE billing_holds SET reserved_credits=10 WHERE operation_id=$1`, attempt.OperationID); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE billing_holds SET status='settled',settled_credits=3,updated_at=now() WHERE operation_id=$1`, attempt.OperationID); err != nil {
		t.Fatal(err)
	}
	out, err = a.Repo.RunDiagnostics(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	fee := out.Attempts[0].Fee
	if fee.SettledCredits == nil || *fee.SettledCredits != "3" || fee.ReleasedCredits == nil || *fee.ReleasedCredits != "7" {
		t.Fatal("original actual settlement not read", fee)
	}
	if _, err = store.Pool.Exec(ctx, `DELETE FROM billing_holds WHERE operation_id=$1`, attempt.OperationID); err != nil {
		t.Fatal(err)
	}
	out, err = a.Repo.RunDiagnostics(ctx, run)
	if err != nil || out.Attempts[0].Fee != nil {
		t.Fatal("missing ledger became zero or estimated", err)
	}
	cfg := store.Pool.Config().Copy()
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	repo := *a.Repo
	repo.Pool = pool
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if _, err = repo.RunDiagnostics(bounded, run); err != nil {
		t.Fatal("single connection deadlock", err)
	}
}

func TestRunDiagnosticsPGBoundedLegacyRows(t *testing.T) {
	a, store, _, run, _ := diagnosticsPGFixture(t)
	ctx := context.Background()
	var originalData []byte
	if err := store.Pool.QueryRow(ctx, `SELECT data FROM runtime_runs WHERE id=$1`, run.ID).Scan(&originalData); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=data-'budget' WHERE id=$1`, run.ID); err != nil {
		t.Fatal(err)
	}
	legacy, err := a.Repo.RunDiagnostics(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range legacy.Parameters {
		if strings.HasPrefix(p.Key, "budget.") {
			t.Fatal("missing budget became recorded zero", p)
		}
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{budget}','{"maxImages":0}'::jsonb) WHERE id=$1`, run.ID); err != nil {
		t.Fatal(err)
	}
	legacy, err = a.Repo.RunDiagnostics(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	foundZero := false
	for _, p := range legacy.Parameters {
		if p.Key == "budget.maxImages" && p.Value == "0" {
			foundZero = true
		}
		if p.Key == "budget.maxAudio" || p.Key == "budget.maxSteps" {
			t.Fatal("wrong type or missing key became a budget", p)
		}
	}
	if !foundZero {
		t.Fatal("explicit original zero was lost")
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{budget,maxAudio}','"0"'::jsonb) WHERE id=$1`, run.ID); err != nil {
		t.Fatal(err)
	}
	malformedBefore := diagnosticsFingerprint(t, store)
	if _, err = a.Repo.RunDiagnostics(ctx, run); err == nil {
		t.Fatal("malformed original Run was coerced or partly accepted")
	}
	if malformedAfter := diagnosticsFingerprint(t, store); malformedAfter != malformedBefore {
		t.Fatal("malformed original Run was rewritten")
	}
	if _, err = store.Pool.Exec(ctx, `UPDATE runtime_runs SET data=$2 WHERE id=$1`, run.ID, originalData); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) SELECT $1||'-legacy-'||n,$1,n+10,'prepared','{}','{}' FROM generate_series(1,33)n`, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO runtime_events(event_id,run_id,seq,event_type,payload) SELECT md5($1||'-event-'||n),$1,10000+n,'attempt.unknown_outcome',jsonb_build_object('operationId','unrelated-operation','text','PRIVATE EVENT BODY') FROM generate_series(1,201)n`, run.ID); err != nil {
		t.Fatal(err)
	}
	before := diagnosticsFingerprint(t, store)
	out, err := a.Repo.RunDiagnostics(ctx, run)
	if err != nil || len(out.Attempts) != 32 || len(out.Events) != 200 || len(out.Omissions) != 5 {
		t.Fatal("bounded legacy sample", len(out.Attempts), len(out.Events), out.Omissions, err)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), "unrelated-operation") {
		t.Fatal("event payload became evidence")
	}
	if after := diagnosticsFingerprint(t, store); before != after {
		t.Fatal("bounded sample changed source")
	}
}

func TestRunDiagnosticsPGPrivateScopeAndReplyFence(t *testing.T) {
	// This Service-only fixture covers the scoped reply fence with a stubbed
	// authority. Actual cookie revocation is covered by cmd/api HTTP+PG tests.
	a, store, p, run, _ := diagnosticsPGFixture(t)
	ctx := context.Background()
	s := personalTestService(t, a, p)
	path := "/runs/" + run.ID + "/diagnostics?" + url.Values{"projectId": {run.Scope.ProjectID}, "branchId": {run.Scope.BranchID}}.Encode()
	get := func(path, actor string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.Header.Set("X-Test-Actor", actor)
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w
	}
	s.SetRunDiagnosticsAuthorize(func(*http.Request) error { return nil })
	if w := get(path, p.UserID); w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(w.Code, w.Body.String())
	}
	other := uuid.NewString()
	if _, err := store.Pool.Exec(ctx, `INSERT INTO users(id,name,password_hash)VALUES($1,'other developer','unused')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role)VALUES($1,$2,$3,'editor')`, uuid.NewString(), p.WorkspaceID, other); err != nil {
		t.Fatal(err)
	}
	if w := get(path, other); w.Code != 404 || strings.Contains(w.Body.String(), "original-price") {
		t.Fatal("foreign author", w.Code, w.Body.String())
	}
	if w := get(strings.Replace(path, run.Scope.BranchID, uuid.NewString(), 1), p.UserID); w.Code != 404 {
		t.Fatal("cross branch", w.Code)
	}
	seed := run
	seed.Scope.WorkspaceID = uuid.NewString()
	if _, err := a.Repo.RunDiagnostics(ctx, seed); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("foreign workspace", err)
	}
	calls := 0
	s.SetRunDiagnosticsAuthorize(func(*http.Request) error {
		calls++
		if calls == 2 {
			return &RuntimeError{"AUTH_REVOKED", "developer revoked"}
		}
		return nil
	})
	if w := get(path, p.UserID); w.Code != 403 || strings.Contains(w.Body.String(), "original-price") {
		t.Fatal("late developer revoke", w.Code, w.Body.String())
	}
	calls = 0
	s.SetRunDiagnosticsAuthorize(func(*http.Request) error {
		calls++
		if calls == 2 {
			_, err := store.Pool.Exec(ctx, `UPDATE runtime_runs SET revision=revision+1 WHERE id=$1`, run.ID)
			return err
		}
		return nil
	})
	if w := get(path, p.UserID); w.Code != 409 || strings.Contains(w.Body.String(), "original-price") {
		t.Fatal("late run changed", w.Code, w.Body.String())
	}
}
