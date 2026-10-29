package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/color"
	"net/http"
	"net/http/httptest"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

type imageBatchFixture struct {
	assetReferenceFixture
	calls   atomic.Int32
	unknown atomic.Bool
}

func newImageBatchFixture(t *testing.T) *imageBatchFixture {
	t.Helper()
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	f := &imageBatchFixture{}
	raw := coloredPNG(t, 1536, 864, color.NRGBA{R: 29, G: 83, B: 121, A: 255})
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if f.unknown.Load() {
			c, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			c.Close()
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "batch-loopback-only", "data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(raw)}}, "base_resp": map[string]any{"status_code": 0, "status_msg": "success"}})
	}))
	t.Cleanup(provider.Close)
	g := &gateway.Gateway{Image: gateway.Channel{Endpoint: provider.URL, Model: "image-01", APIKey: "test-loopback-only", AllowHTTP: true}, ImageProtocol: "minimax", Client: provider.Client()}
	f.assetReferenceFixture = newReferenceFixture(t, g)
	f.svc.SetStoryOutlineReauthenticate(func(r *http.Request, _ bool) (string, string, error) { return f.svc.identity(r) })
	f.a.Meter = f.store
	return f
}
func (f *imageBatchFixture) body(t *testing.T, n int) ImageBatchCreateRequest {
	t.Helper()
	in := ImageBatchCreateRequest{SchemaVersion: 1, BatchID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.target}
	for i := 0; i < n; i++ {
		in.Items = append(in.Items, CreateRunRequest{ID: uuid.NewString(), ProjectID: in.ProjectID, BranchID: in.BranchID, TargetObjectID: in.TargetObjectID, Goal: "同卡原始中文场景 <>& 😀", Modality: "image", Mode: "delegate", Size: "1536x864", Budget: Budget{MaxSteps: 1, MaxImages: 1}, ImageCapabilityID: imageGenerateCapability})
	}
	var err error
	in.ExpectedQuote, err = QuotePreview(f.a.Gateway, []QuoteItem{{Modality: "image", Calls: n}})
	if err != nil {
		t.Fatal(err)
	}
	return in
}
func (f *imageBatchFixture) post(t *testing.T, in ImageBatchCreateRequest) *httptest.ResponseRecorder {
	t.Helper()
	return f.postRaw(t, imageBatchTestWire(in))
}
func imageBatchTestWire(in ImageBatchCreateRequest) []byte {
	var value map[string]any
	_ = json.Unmarshal(marshal(in), &value)
	for _, item := range value["items"].([]any) {
		m := item.(map[string]any)
		delete(m, "prompt")
		delete(m, "skillRef")
	}
	return marshal(value)
}
func (f *imageBatchFixture) postRaw(t *testing.T, raw []byte) *httptest.ResponseRecorder {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	rec := httptest.NewRecorder()
	f.svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/image-batches", bytes.NewReader(raw)).WithContext(ctx))
	return rec
}
func (f *imageBatchFixture) get(t *testing.T, id string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	f.svc.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/image-batches/"+id+"?projectId="+f.project.ID+"&branchId="+f.project.BranchID, nil))
	return rec
}
func batchReceipt(t *testing.T, rec *httptest.ResponseRecorder) ImageBatchReceipt {
	t.Helper()
	if rec.Code != 202 && rec.Code != 200 {
		t.Fatalf("batch %d %s", rec.Code, rec.Body.String())
	}
	var v ImageBatchReceipt
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}
func (f *imageBatchFixture) counts(t *testing.T, wantRuns, wantSlots, wantHits, wantHolds int) {
	t.Helper()
	var runs, slots, hits, holds int
	err := f.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM billing_inflight WHERE action='generation'),COALESCE((SELECT sum(hits) FROM billing_admit WHERE action='generation'),0),(SELECT count(*) FROM billing_holds)`).Scan(&runs, &slots, &hits, &holds)
	if err != nil || runs != wantRuns || slots != wantSlots || hits != wantHits || holds != wantHolds {
		t.Fatalf("runs/slots/hits/holds=%d/%d/%d/%d want=%d/%d/%d/%d err=%v", runs, slots, hits, holds, wantRuns, wantSlots, wantHits, wantHolds, err)
	}
	var starts int
	if err = f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM runtime_outbox WHERE kind='start'`).Scan(&starts); err != nil || starts != wantRuns {
		t.Fatal("partial/duplicate start outbox", starts, wantRuns, err)
	}
}
func (f *imageBatchFixture) tier(t *testing.T, tier string) {
	t.Helper()
	if err := f.store.GrantTier(context.Background(), f.p.WorkspaceID, tier); err != nil {
		t.Fatal(err)
	}
}
func (f *imageBatchFixture) accepted(t *testing.T) ImageBatchCreateRequest {
	t.Helper()
	f.tier(t, "chenghuai")
	in := f.body(t, 2)
	if got := batchReceipt(t, f.post(t, in)); got.State != "accepted" || len(got.Children) != 2 {
		t.Fatal(got)
	}
	return in
}

func TestImageBatchAdmissionCapacityReplayAndBodyIdentity(t *testing.T) {
	f := newImageBatchFixture(t)
	in := f.body(t, 2)
	rejected := batchReceipt(t, f.post(t, in))
	if rejected.State != "rejected" || rejected.Code != "RATE_LIMITED" || len(rejected.Children) != 0 {
		t.Fatal(rejected)
	}
	f.counts(t, 0, 0, 0, 0)
	if got := batchReceipt(t, f.get(t, in.BatchID)); got.RequestDigest != rejected.RequestDigest || got.State != "rejected" {
		t.Fatal(got)
	}
	f.tier(t, "chenghuai")
	if got := batchReceipt(t, f.post(t, in)); got.State != "rejected" {
		t.Fatal("tier change retried rejected batch", got)
	}
	f.counts(t, 0, 0, 0, 0)
	in.Items[0].Goal = "different"
	in.Items[1].Goal = "different"
	if rec := f.post(t, in); rec.Code != 409 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	in = f.body(t, 2)
	acceptedResponse := f.post(t, in)
	accepted := batchReceipt(t, acceptedResponse)
	t.Logf("IMAGE_BATCH_ACCEPTED_EXAMPLE=%s", acceptedResponse.Body.String())
	if accepted.State != "accepted" {
		t.Fatal(accepted)
	}
	f.counts(t, 2, 2, 2, 0)
	if got := batchReceipt(t, f.post(t, in)); got.RequestDigest != accepted.RequestDigest {
		t.Fatal(got)
	}
	f.counts(t, 2, 2, 2, 0)
	for i, item := range in.Items {
		run, err := f.a.Repo.Get(context.Background(), item.ID)
		if err != nil || run.ImageBatch == nil || run.ImageBatch.Ordinal != i || run.ImageBatch.OperationID != item.ID+"-step-0001" {
			t.Fatal(run, err)
		}
	}
	in.Items[0], in.Items[1] = in.Items[1], in.Items[0]
	if rec := f.post(t, in); rec.Code != 409 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	bad := f.body(t, 5)
	if rec := f.post(t, bad); rec.Code != 400 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	f.counts(t, 2, 2, 2, 0)
	raw := bytes.Replace(marshal(f.body(t, 2)), []byte(`"schemaVersion":1`), []byte(`"schemaVersion":1,"imageBatch":{"batchId":"forged"}`), 1)
	if rec := f.postRaw(t, raw); rec.Code != 400 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if f.calls.Load() != 0 {
		t.Fatal("admission called provider")
	}
}

func TestImageBatchTransactionRollbackAndLostAcknowledgement(t *testing.T) {
	for _, kind := range []string{"nth-child", "commit-rollback", "lost-ack"} {
		t.Run(kind, func(t *testing.T) {
			f := newImageBatchFixture(t)
			f.tier(t, "chenghuai")
			in := f.body(t, 2)
			ctx := context.Background()
			switch kind {
			case "nth-child":
				_, err := f.store.Pool.Exec(ctx, `CREATE FUNCTION fail_batch_child() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.id='`+in.Items[1].ID+`' THEN RAISE EXCEPTION 'injected second child failure'; END IF; RETURN NEW; END $$; CREATE TRIGGER fail_batch_child BEFORE INSERT ON runtime_runs FOR EACH ROW EXECUTE FUNCTION fail_batch_child()`)
				if err != nil {
					t.Fatal(err)
				}
			case "commit-rollback":
				f.a.Repo.imageBatchCommit = func(c context.Context, tx pgx.Tx) error { _, _ = tx.Exec(c, `SELECT 1/0`); return tx.Commit(c) }
			case "lost-ack":
				f.a.Repo.imageBatchCommit = func(c context.Context, tx pgx.Tx) error {
					if err := tx.Commit(c); err != nil {
						return err
					}
					return errors.New("injected committed ack loss")
				}
			}
			rec := f.post(t, in)
			if rec.Code != 503 {
				t.Fatal(rec.Code, rec.Body.String())
			}
			if kind == "lost-ack" {
				f.counts(t, 2, 2, 2, 0)
				got := batchReceipt(t, f.get(t, in.BatchID))
				if got.State != "accepted" || len(got.Children) != 2 {
					t.Fatal(got)
				}
				f.a.Repo.imageBatchCommit = nil
				if got := batchReceipt(t, f.post(t, in)); got.State != "accepted" {
					t.Fatal(got)
				}
				f.counts(t, 2, 2, 2, 0)
			} else {
				f.counts(t, 0, 0, 0, 0)
				if rec := f.get(t, in.BatchID); rec.Code != 404 {
					t.Fatal(rec.Code, rec.Body.String())
				}
			}
			if f.calls.Load() != 0 {
				t.Fatal("SQL fault called provider")
			}
		})
	}
}

func TestImageBatchConcurrentIdentityAndExistingOrdinaryChild(t *testing.T) {
	f := newImageBatchFixture(t)
	f.tier(t, "chenghuai")
	in := f.body(t, 2)
	var wg sync.WaitGroup
	responses := make(chan *httptest.ResponseRecorder, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); responses <- f.post(t, in) }()
	}
	wg.Wait()
	close(responses)
	for rec := range responses {
		if got := batchReceipt(t, rec); got.State != "accepted" {
			t.Fatal(got)
		}
	}
	f.counts(t, 2, 2, 2, 0)
	other := f.body(t, 2)
	other.Items[0].ID = in.Items[0].ID
	if rec := f.post(t, other); rec.Code != 409 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	f.counts(t, 2, 2, 2, 0)
	t.Run("ordinary-existing-even-identical", func(t *testing.T) {
		f := newImageBatchFixture(t)
		f.tier(t, "chenghuai")
		in := f.body(t, 2)
		rec := httptest.NewRecorder()
		f.svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(in.Items[0]))))
		if rec.Code != 202 {
			t.Fatal(rec.Code, rec.Body.String())
		}
		if rec = f.post(t, in); rec.Code != 409 {
			t.Fatal(rec.Code, rec.Body.String())
		}
		f.counts(t, 1, 0, 0, 0)
		var starts int
		if err := f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM runtime_outbox WHERE kind='start'`).Scan(&starts); err != nil || starts != 1 {
			t.Fatal(starts, err)
		}
	})
}

type imageBatchMeter struct {
	ProviderMeter
	after            func(context.Context)
	admits, reserves int
}

func (m *imageBatchMeter) AdmitProvider(ctx context.Context, w, a, o string) error {
	m.admits++
	return m.ProviderMeter.AdmitProvider(ctx, w, a, o)
}
func (m *imageBatchMeter) ReserveProvider(ctx context.Context, w, o string, q pricelist.Quote) error {
	m.reserves++
	if err := m.ProviderMeter.ReserveProvider(ctx, w, o, q); err != nil {
		return err
	}
	if m.after != nil {
		m.after(ctx)
	}
	return nil
}

func TestImageBatchWorkerOriginalSlotsAndLastSendAuthority(t *testing.T) {
	for _, kind := range []string{"success", "accepted-downgrade", "pause", "cancel", "revoked", "source", "route"} {
		t.Run(kind, func(t *testing.T) {
			f := newImageBatchFixture(t)
			in := f.accepted(t)
			ctx := context.Background()
			id := in.Items[0].ID
			if kind == "accepted-downgrade" {
				if _, err := f.store.Pool.Exec(ctx, `UPDATE billing_subscriptions SET ends_at=now()-interval '1 second' WHERE workspace_id=$1`, f.p.WorkspaceID); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := f.a.Repo.Transition(ctx, id, Running, ""); err != nil {
				t.Fatal(err)
			}
			m := &imageBatchMeter{ProviderMeter: f.store}
			f.a.Meter = m
			m.after = func(c context.Context) {
				var err error
				switch kind {
				case "pause", "cancel":
					_, err = f.store.Pool.Exec(c, `UPDATE runtime_runs SET control=$2 WHERE id=$1`, id, kind)
				case "revoked":
					_, err = f.store.Pool.Exec(c, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
				case "source":
					_, err = f.store.Pool.Exec(c, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, f.target)
				case "route":
					f.a.Gateway.Image.Model = "changed-unapproved-model"
				}
				if err != nil {
					t.Error(err)
				}
			}
			result, err := f.a.ExecuteStep(ctx, StepInput{RunID: id, Step: 1})
			if err != nil {
				t.Fatal(result, err)
			}
			if m.admits != 0 || m.reserves != 1 {
				t.Fatal("doublecount meter", m.admits, m.reserves)
			}
			if kind == "success" || kind == "accepted-downgrade" {
				if result.Outcome != "completed" || f.calls.Load() != 1 {
					t.Fatal(result, f.calls.Load())
				}
			} else {
				if f.calls.Load() != 0 {
					t.Fatal("late mutation dispatched", result)
				}
				at, err := f.a.Repo.Attempt(ctx, id+"-step-0001")
				if err != nil || at.Error == nil || at.Error.Certainty != "not_dispatched" {
					t.Fatal(at, err)
				}
			}
			f.counts(t, 2, 1, 2, 1)
			var status string
			success := kind == "success" || kind == "accepted-downgrade"
			if err = f.store.Pool.QueryRow(ctx, `SELECT status FROM billing_holds WHERE operation_id=$1`, id+"-step-0001").Scan(&status); err != nil || success && status != "settled" || !success && status != "released" {
				t.Fatal(status, err)
			}
			if success {
				id2 := in.Items[1].ID
				if _, err = f.a.Repo.Transition(ctx, id2, Running, ""); err != nil {
					t.Fatal(err)
				}
				out, err := f.a.ExecuteStep(ctx, StepInput{RunID: id2, Step: 1})
				if err != nil || out.Outcome != "completed" || f.calls.Load() != 2 {
					t.Fatal("second original child", out, err, f.calls.Load())
				}
				f.counts(t, 2, 0, 2, 2)
			}
		})
	}
}

func TestImageBatchUnknownRetainsAgedSlotsAndCancelWithSingleConnection(t *testing.T) {
	f := newImageBatchFixture(t)
	ctx := context.Background()
	cfg := f.store.Pool.Config()
	cfg.MaxConns = 1
	single, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(single.Close)
	f.store.Pool = single
	f.a.Repo.Pool = single
	f.svc.SetBriefLoader(func(c context.Context, s Scope) (domain.BriefInputSnapshot, error) {
		if f.store.Pool.Stat().AcquiredConns() > 0 {
			stack := make([]byte, 16000)
			n := runtime.Stack(stack, false)
			t.Logf("BriefLoader borrowed while sole connection held: %s", stack[:n])
		}
		return f.store.ResolveBriefInputs(c, f.p, s.ProjectID, s.BranchID, s.ObjectIDs)
	})
	in := f.accepted(t)
	id := in.Items[0].ID
	f.unknown.Store(true)
	if _, err = f.a.Repo.Transition(ctx, id, Running, ""); err != nil {
		t.Fatal(err)
	}
	limit, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	result, err := f.a.ExecuteStep(limit, StepInput{RunID: id, Step: 1})
	if err != nil {
		t.Fatal(result, err)
	}
	at, err := f.a.Repo.Attempt(ctx, id+"-step-0001")
	if err != nil || at.Error == nil || at.Error.Certainty != "unknown_outcome" || f.calls.Load() != 1 {
		t.Fatal(at, err, f.calls.Load())
	}
	f.counts(t, 2, 2, 2, 1)
	if _, err = f.store.Pool.Exec(ctx, `UPDATE billing_inflight SET started_at=now()-interval '25 minutes'`); err != nil {
		t.Fatal(err)
	}
	if err = f.store.AdmitProvider(ctx, f.p.WorkspaceID, "dictation", "unrelated-generic-slot"); err != nil {
		t.Fatal(err)
	}
	f.counts(t, 2, 2, 2, 1)
	usage, err := f.store.CapacityUsage(ctx, f.p.WorkspaceID)
	if err != nil || usage.GenerationInFlight != 2 {
		t.Fatal(usage, err)
	}
	for _, item := range in.Items {
		run, err := f.a.Repo.Get(ctx, item.ID)
		if err != nil {
			t.Fatal(err)
		}
		input := Input{MessageID: uuid.NewString(), RunID: item.ID, Kind: "cancel", ExpectedPlanRevision: run.PlanRevision}
		if _, err = f.a.Repo.AcceptInput(limit, input); err != nil {
			t.Fatal(err)
		}
		if _, err = f.a.Repo.AcceptInput(limit, input); err != nil {
			t.Fatal("original cancel replay held sole connection", err)
		}
	}
	f.counts(t, 2, 1, 2, 1)
	if rec := f.get(t, in.BatchID); rec.Code != 200 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	if _, err = f.a.ExecuteStep(limit, StepInput{RunID: id, Step: 1}); err != nil {
		t.Fatal(err)
	}
	if f.calls.Load() != 1 {
		t.Fatal("unknown redispatched")
	}
}

func TestImageBatchWindowAndRevocationBeforeAdmission(t *testing.T) {
	for _, kind := range []string{"window", "revoked", "fake-private-body", "quote-lines"} {
		t.Run(kind, func(t *testing.T) {
			f := newImageBatchFixture(t)
			f.tier(t, "chenghuai")
			in := f.body(t, 2)
			ctx := context.Background()
			switch kind {
			case "window":
				_, err := f.store.Pool.Exec(ctx, `INSERT INTO billing_admit(workspace_id,action,window_start,hits) VALUES($1,'generation',$2,19)`, f.p.WorkspaceID, time.Now().UTC().Truncate(10*time.Minute))
				if err != nil {
					t.Fatal(err)
				}
				if got := batchReceipt(t, f.post(t, in)); got.State != "rejected" {
					t.Fatal(got)
				}
				f.counts(t, 0, 0, 19, 0)
			case "revoked":
				_, err := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
				if err != nil {
					t.Fatal(err)
				}
				rec := f.post(t, in)
				if rec.Code != 403 {
					t.Fatal(rec.Code, rec.Body.String())
				}
				f.counts(t, 0, 0, 0, 0)
			case "fake-private-body":
				raw := bytes.Replace(marshal(in.Items[0]), []byte(`"goal":`), []byte(`"imageBatch":{"batchId":"forged"},"goal":`), 1)
				rec := httptest.NewRecorder()
				f.svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/runs", bytes.NewReader(raw)))
				if rec.Code != 400 {
					t.Fatal(rec.Code, rec.Body.String())
				}
				f.counts(t, 0, 0, 0, 0)
			case "quote-lines":
				in.ExpectedQuote.Lines[0].Model = "forged-same-total"
				rec := f.post(t, in)
				if rec.Code != 409 {
					t.Fatal(rec.Code, rec.Body.String())
				}
				f.counts(t, 0, 0, 0, 0)
			}
		})
	}
}
