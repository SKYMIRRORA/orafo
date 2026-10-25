package httpapi

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestConsoleObservationsPGHTTPAuthorityQueuesOriginalFeesAndHeartbeat(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "console-observation-owner", "password": "console-isolated-fixture"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	actor := domain.String(domain.DecodeRow(ss["user"]), "id")
	workspace := domain.String(domain.DecodeRow(ss["workspace"]), "id")
	const path = "/api/v1/developer/console/observations"
	asRow(t, request(api, "GET", path, nil, nil, ""), 401)
	asRow(t, request(api, "GET", path, nil, cookie, ""), 403)
	api.developerUserIDs = map[string]bool{actor: true}
	// An authenticated token still does not grant a developer browser identity.
	if _, err := store.Pool.Exec(ctx, `INSERT INTO access_tokens(id,user_id,workspace_id,name,token_hash,scope,expires_at) VALUES($1,$2,$3,'console-fixture',$4,'read',now()+interval '1 hour')`, domain.ID(), actor, workspace, data.Hash("console-test-token")); err != nil {
		t.Fatal(err)
	}
	bearer := httptest.NewRequest("GET", path, nil)
	bearer.Header.Set("Authorization", "Bearer console-test-token")
	bw := httptest.NewRecorder()
	api.ServeHTTP(bw, bearer)
	asRow(t, bw, 403)
	base := time.Now().UTC().Add(-2 * time.Minute).Truncate(time.Millisecond)
	ids := []string{domain.ID(), domain.ID(), domain.ID()}
	foreign := domain.ID()
	for i, state := range []string{"waiting_external", "queued", "running"} {
		if _, err := store.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,actor_id,project_id,session_id,state,data,created_at,updated_at) VALUES($1,$2,$3,'private-project',$1,$4,'{"goal":"PRIVATE_PROMPT","snapshot":"PRIVATE_SNAPSHOT"}',$5,$5)`, ids[i], workspace, actor, state, base); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,actor_id,project_id,session_id,state,data) VALUES($1,$2,$3,'foreign-private',$1,'running','{}')`, foreign, workspace, domain.ID()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Pool.Exec(ctx, `INSERT INTO runtime_events(event_id,run_id,seq,event_type,payload,occurred_at) VALUES($1,$2,1,'run.state_changed','{"to":"running"}',$3)`, domain.ID(), ids[0], base.Add(5*time.Second)); err != nil {
		t.Fatal(err)
	}
	for i, status := range []string{"unknown_outcome", "succeeded", "failed", "dispatching"} {
		op := ids[0] + "-step-" + string(rune('1'+i))
		if _, err := store.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render,error) VALUES($1,$2,$3,$4,'{"apiKey":"PRIVATE_KEY"}','{"messages":"PRIVATE_RENDER"}','{"message":"PRIVATE_ERROR"}')`, op, ids[0], i+1, status); err != nil {
			t.Fatal(err)
		}
		if i < 3 {
			fee := []string{"held", "settled", "released"}[i]
			var settled any
			if i == 1 {
				settled = int64(7)
			} else if i == 2 {
				settled = int64(0)
			}
			if _, err := store.Pool.Exec(ctx, `INSERT INTO billing_holds(id,workspace_id,operation_id,price_version,sku,reserved_credits,settled_credits,status) VALUES($1,$2,$3,'frozen-price','original-sku',9007199254740993,$4,$5)`, domain.ID(), workspace, op, settled, fee); err != nil {
				t.Fatal(err)
			}
		}
	}
	readLedger := func() string {
		t.Helper()
		var v string
		if err := store.Pool.QueryRow(ctx, `SELECT jsonb_build_array((SELECT jsonb_agg(to_jsonb(h) ORDER BY h.id) FROM billing_holds h),(SELECT jsonb_agg(to_jsonb(a) ORDER BY a.operation_id) FROM runtime_attempts a),(SELECT jsonb_agg(to_jsonb(r) ORDER BY r.id) FROM runtime_runs r))::text`).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	before := readLedger()
	instance := domain.ID()
	if err := store.RecordConsoleWorkerHeartbeat(ctx, instance, "starting", []string{"orafo-creative"}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordConsoleWorkerHeartbeat(ctx, instance, "ready", []string{"orafo-creative"}); err != nil {
		t.Fatal(err)
	}
	get := func() data.ConsoleObservations {
		t.Helper()
		w := request(api, "GET", path, nil, cookie, "")
		asRow(t, w, 200)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("cached private observation")
		}
		for _, secret := range []string{foreign, "PRIVATE_", "private-project", "foreign-private", "apiKey", "messages", "snapshot"} {
			if strings.Contains(w.Body.String(), secret) {
				t.Fatal("observation exposed private source", secret)
			}
		}
		var v data.ConsoleObservations
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := get()
	if len(v.Runs) != 3 || len(v.Workers) != 1 || v.Workers[0].Freshness != "fresh" || v.BackupStatus != "uncollected" {
		t.Fatal(v)
	}
	if v.Coverage != "bounded_sample" {
		t.Fatal("bounded query implied complete coverage", v)
	}
	byID := map[string]data.ConsoleRunObservation{}
	for _, r := range v.Runs {
		byID[r.RunID] = r
	}
	if r := byID[ids[0]]; r.QueueKind != "first_running_event" || r.QueueWaitMillis == nil || *r.QueueWaitMillis != 5000 || len(r.Attempts) != 4 {
		t.Fatal(r)
	}
	if r := byID[ids[1]]; r.QueueKind != "still_queued" || r.QueueWaitMillis == nil || *r.QueueWaitMillis < 120000 {
		t.Fatal(r)
	}
	if r := byID[ids[2]]; r.QueueKind != "unknown" || r.QueueWaitMillis != nil {
		t.Fatal("updated_at invented first dispatch", r)
	}
	fees := map[string]data.ConsoleAttemptObservation{}
	for _, a := range byID[ids[0]].Attempts {
		fees[a.FeeStatus] = a
	}
	if a := fees["held"]; a.ReservedCredits == nil || *a.ReservedCredits != "9007199254740993" || a.SettledCredits != nil {
		t.Fatal("held was rounded or settled", a)
	}
	if a := fees["settled"]; a.SettledCredits == nil || *a.SettledCredits != "7" {
		t.Fatal(a)
	}
	if a := fees["unrecorded"]; a.ReservedCredits != nil {
		t.Fatal("missing ledger invented zero", a)
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE console_worker_heartbeats SET observed_at=clock_timestamp()-interval '90 seconds' WHERE instance_id=$1`, instance); err != nil {
		t.Fatal(err)
	}
	if got := get(); got.Workers[0].Freshness != "stale" || got.Workers[0].State != "ready" {
		t.Fatal("stale falsely changed process state", got)
	}
	if err := store.RecordConsoleWorkerHeartbeat(ctx, instance, "ready", []string{"different-queue"}); err == nil {
		t.Fatal("original boot silently changed queues")
	}
	if _, err := store.Pool.Exec(ctx, `UPDATE console_worker_heartbeats SET observed_at=clock_timestamp()+interval '5 minutes' WHERE instance_id=$1`, instance); err != nil {
		t.Fatal(err)
	}
	if got := get(); got.Workers[0].Freshness != "unknown" {
		t.Fatal("future sample declared fresh", got)
	}
	if err := store.RecordConsoleWorkerHeartbeat(ctx, instance, "stopped", []string{"orafo-creative"}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordConsoleWorkerHeartbeat(ctx, instance, "ready", []string{"orafo-creative"}); err == nil {
		t.Fatal("stopped boot identity resurrected")
	}
	if after := readLedger(); after != before {
		t.Fatal("read-only console rewrote original Run, attempt or fee")
	}
	failedBoot := domain.ID()
	if err := store.RecordConsoleWorkerHeartbeat(ctx, failedBoot, "starting", []string{"orafo-creative"}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordConsoleWorkerHeartbeat(ctx, failedBoot, "startup_failed", []string{"orafo-creative"}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordConsoleWorkerHeartbeat(ctx, failedBoot, "ready", []string{"orafo-creative"}); err == nil {
		t.Fatal("failed boot became ready")
	}
	if _, err := store.Pool.Exec(ctx, `ALTER TABLE console_worker_heartbeats RENAME TO console_worker_heartbeats_fixture_unavailable`); err != nil {
		t.Fatal(err)
	}
	asRow(t, request(api, "GET", path, nil, cookie, ""), 503)
	if _, err := store.Pool.Exec(ctx, `ALTER TABLE console_worker_heartbeats_fixture_unavailable RENAME TO console_worker_heartbeats`); err != nil {
		t.Fatal(err)
	}
	singleCfg := store.Pool.Config()
	singleCfg.MaxConns = 1
	singlePool, err := pgxpool.NewWithConfig(ctx, singleCfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(singlePool.Close)
	api.Store = &data.Store{Pool: singlePool}
	blocked, err := store.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocked.Rollback(ctx)
	var locked string
	if err = blocked.QueryRow(ctx, `SELECT user_id FROM memberships WHERE user_id=$1 AND workspace_id=$2 FOR UPDATE`, actor, workspace).Scan(&locked); err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	asRow(t, request(api, "GET", path, nil, cookie, ""), 503)
	if time.Since(started) > 5*time.Second {
		t.Fatal("console query exceeded its bounded deadline")
	}
	if err = blocked.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	asRow(t, request(api, "GET", path, nil, cookie, ""), 200) // MaxConns=1 must recover after timeout.
	if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET role='editor' WHERE user_id=$1 AND workspace_id=$2`, actor, workspace); err != nil {
		t.Fatal(err)
	}
	api.developerUserIDs = map[string]bool{}
	asRow(t, request(api, "GET", path, nil, cookie, ""), 403)
	api.developerUserIDs = map[string]bool{actor: true}
	asRow(t, request(api, "GET", path+"?workspaceId="+domain.ID(), nil, cookie, ""), 400)
	if _, err := store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, actor, workspace); err != nil {
		t.Fatal(err)
	}
	asRow(t, request(api, "GET", path, nil, cookie, ""), 401)
}

func TestConsoleObservationsContractIsCookieOnlyAndBounded(t *testing.T) {
	var doc map[string]any
	b, _ := json.Marshal(OpenAPI())
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	op := doc["paths"].(map[string]any)["/developer/console/observations"].(map[string]any)["get"].(map[string]any)
	security := op["security"].([]any)
	if len(security) != 1 || security[0].(map[string]any)["sessionCookie"] == nil {
		t.Fatal(security)
	}
}
