package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func newBriefLoaderFixture(t *testing.T, maxConns int32) *imageBatchFixture {
	t.Helper()
	f := newImageBatchFixture(t)
	if maxConns > 0 {
		cfg := f.store.Pool.Config()
		cfg.MaxConns = maxConns
		pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		f.store.Pool = pool
		f.a.Repo.Pool = pool
	}
	f.svc.SetBriefLoader(func(c context.Context, s Scope) (domain.BriefInputSnapshot, error) {
		return f.store.ResolveBriefInputs(c, f.p, s.ProjectID, s.BranchID, s.ObjectIDs)
	})
	return f
}
func createBriefLoaderRun(t *testing.T, f *imageBatchFixture) Run {
	t.Helper()
	in := f.body(t, 2).Items[0]
	rec := httptest.NewRecorder()
	f.svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(in))))
	if rec.Code != 202 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	var run Run
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil || run.Brief == nil {
		t.Fatal(run, err)
	}
	current, err := f.a.Repo.Transition(context.Background(), run.ID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	return current
}
func TestBriefTxStandardSingleConnection(t *testing.T) {
	f := newBriefLoaderFixture(t, 1)
	enableBriefTxLoader(f)
	run := createBriefLoaderRun(t, f)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	out, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || out.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal(out, err, f.calls.Load())
	}
}
func enableBriefTxLoader(f *imageBatchFixture) {
	f.svc.SetBriefLoaderTx(func(c context.Context, tx pgx.Tx, s Scope) (domain.BriefInputSnapshot, error) {
		return data.ResolveBriefInputsAuthorizedTx(c, tx, data.Principal{WorkspaceID: s.WorkspaceID, UserID: s.ActorID}, s.ProjectID, s.BranchID, s.ObjectIDs)
	})
}

func briefLoaderAttempt(run Run) Attempt {
	op := run.ID + "-step-0001"
	return Attempt{OperationID: op, RunID: run.ID, Step: 1, Status: "dispatching", MethodConfigurationID: run.ImageCapabilityConfigurationID, Request: gateway.Request{OperationID: op, Modality: run.Modality, Count: 1, Size: run.Size, MaxOutputTokens: run.Budget.MaxOutputTokens}}
}
func assertBriefNoAttempt(t *testing.T, f *imageBatchFixture) {
	t.Helper()
	var attempts, budgets int
	if err := f.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM runtime_budget)`).Scan(&attempts, &budgets); err != nil || attempts != 0 || budgets != 0 || f.calls.Load() != 0 {
		t.Fatal(attempts, budgets, f.calls.Load(), err)
	}
}

func TestBriefTxStandardBatchSingleConnection(t *testing.T) {
	f := newBriefLoaderFixture(t, 1)
	enableBriefTxLoader(f)
	in := f.accepted(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := f.a.Repo.Transition(ctx, in.Items[0].ID, Running, ""); err != nil {
		t.Fatal(err)
	}
	out, err := f.a.ExecuteStep(ctx, StepInput{RunID: in.Items[0].ID, Step: 1})
	if err != nil || out.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal(out, err, f.calls.Load())
	}
	f.counts(t, 2, 1, 2, 1)
}

func TestBriefTxCustomLoaderOverrideAndOriginalErrors(t *testing.T) {
	ctx := context.Background()
	scope := Scope{WorkspaceID: "original-workspace", ProjectID: "original-project", ActorID: "original-actor"}
	frozen := &domain.BriefInputSnapshot{Ready: true, Revisions: map[string]int64{"source": 1}}
	run := Run{Scope: scope, Modality: "image", Brief: frozen}
	for _, kind := range []string{"direct-legacy", "setter-clears-old-tx", "source-changed", "source-unreadable", "frozen-incomplete", "missing-loader"} {
		t.Run(kind, func(t *testing.T) {
			poolCalls, txCalls := 0, 0
			r := &Repository{}
			s := &Service{Repo: r}
			reader := func(_ context.Context, got Scope) (domain.BriefInputSnapshot, error) {
				poolCalls++
				if !reflect.DeepEqual(got, scope) {
					t.Fatal("scope changed", got)
				}
				if kind == "source-unreadable" {
					return domain.BriefInputSnapshot{}, domain.E("not_found", "original custom access failure")
				}
				current := *frozen
				if kind == "source-changed" {
					current.Revisions = map[string]int64{"source": 2}
				}
				return current, nil
			}
			if kind == "setter-clears-old-tx" {
				s.SetBriefLoaderTx(func(context.Context, pgx.Tx, Scope) (domain.BriefInputSnapshot, error) {
					txCalls++
					return domain.BriefInputSnapshot{}, errors.New("stale standard tx hook")
				})
				s.SetBriefLoader(reader)
				if r.LoadBriefTx != nil {
					t.Fatal("setter retained stale tx hook")
				}
			} else if kind != "missing-loader" {
				r.LoadBrief = reader
			}
			current := run
			if kind == "frozen-incomplete" {
				copy := *frozen
				copy.Ready = false
				current.Brief = &copy
			}
			err := r.checkBriefTx(ctx, nil, current)
			switch kind {
			case "source-changed":
				var re *RuntimeError
				if !errors.As(err, &re) || re.Code != "BRIEF_REVISION_CONFLICT" {
					t.Fatal(err)
				}
			case "source-unreadable":
				var de *domain.Error
				if !errors.As(err, &de) || de.Code != "not_found" {
					t.Fatal(err)
				}
			case "frozen-incomplete":
				var re *RuntimeError
				if !errors.As(err, &re) || re.Code != "BRIEF_INPUT_REQUIRED" || poolCalls != 0 {
					t.Fatal(err, poolCalls)
				}
			case "missing-loader":
				var re *RuntimeError
				if !errors.As(err, &re) || re.Code != "BRIEF_LOADER_UNAVAILABLE" {
					t.Fatal(err)
				}
			default:
				if err != nil || poolCalls != 1 {
					t.Fatal(err, poolCalls)
				}
			}
			if txCalls != 0 {
				t.Fatal("custom callback was overwritten by an old tx hook")
			}
		})
	}
}

func TestBriefTxSaturatedPoolAndLegacyFallback(t *testing.T) {
	for _, useTx := range []bool{false, true} {
		name := "legacy-pool-reader-retains-own-behavior"
		if useTx {
			name = "standard-tx-reader-finishes-with-all-connections-held"
		}
		t.Run(name, func(t *testing.T) {
			f := newBriefLoaderFixture(t, 2)
			runs := []Run{createBriefLoaderRun(t, f), createBriefLoaderRun(t, f)}
			entered, proceed := make(chan struct{}, 2), make(chan struct{})
			barrier := func(ctx context.Context) error {
				entered <- struct{}{}
				select {
				case <-proceed:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			if useTx {
				f.svc.SetBriefLoaderTx(func(c context.Context, tx pgx.Tx, s Scope) (domain.BriefInputSnapshot, error) {
					if err := barrier(c); err != nil {
						return domain.BriefInputSnapshot{}, err
					}
					return data.ResolveBriefInputsAuthorizedTx(c, tx, data.Principal{WorkspaceID: s.WorkspaceID, UserID: s.ActorID}, s.ProjectID, s.BranchID, s.ObjectIDs)
				})
			} else {
				f.svc.SetBriefLoader(func(c context.Context, s Scope) (domain.BriefInputSnapshot, error) {
					if err := barrier(c); err != nil {
						return domain.BriefInputSnapshot{}, err
					}
					return f.store.ResolveBriefInputs(c, f.p, s.ProjectID, s.BranchID, s.ObjectIDs)
				})
			}
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			type result struct {
				owned bool
				err   error
			}
			done := make(chan result, 2)
			for _, run := range runs {
				go func(run Run) {
					owned, err := f.a.Repo.PrepareAttempt(ctx, run, briefLoaderAttempt(run))
					done <- result{owned, err}
				}(run)
			}
			for i := 0; i < 2; i++ {
				select {
				case <-entered:
				case <-ctx.Done():
					t.Fatal("did not reach two real transaction readers", ctx.Err())
				}
			}
			if n := f.store.Pool.Stat().AcquiredConns(); n != 2 {
				t.Fatal("pool was not saturated", n)
			}
			close(proceed)
			for i := 0; i < 2; i++ {
				got := <-done
				if useTx {
					if !got.owned || got.err != nil {
						t.Fatal(got)
					}
				} else if got.owned || !errors.Is(got.err, context.DeadlineExceeded) {
					t.Fatal("legacy callback changed", got)
				}
			}
			fresh, stop := context.WithTimeout(context.Background(), 2*time.Second)
			defer stop()
			if err := f.store.Pool.Ping(fresh); err != nil {
				t.Fatal("canceled pool did not recover", err)
			}
			if useTx {
				var attempts int
				if err := f.store.Pool.QueryRow(fresh, `SELECT count(*) FROM runtime_attempts`).Scan(&attempts); err != nil || attempts != 2 {
					t.Fatal(attempts, err)
				}
			} else {
				assertBriefNoAttempt(t, f)
			}
			if f.calls.Load() != 0 {
				t.Fatal("PrepareAttempt called provider")
			}
		})
	}
}

func TestBriefTxCurrentAccessAndSourceAfterRealLockWait(t *testing.T) {
	for _, kind := range []string{"source", "revoke"} {
		t.Run(kind, func(t *testing.T) {
			f := newBriefLoaderFixture(t, 0)
			enableBriefTxLoader(f)
			run := createBriefLoaderRun(t, f)
			original := marshal(run.Brief)
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			writer, err := f.store.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer writer.Rollback(ctx)
			if kind == "source" {
				if _, err = writer.Exec(ctx, `SELECT id FROM projects WHERE id=$1 FOR UPDATE`, f.project.ID); err == nil {
					_, err = writer.Exec(ctx, `UPDATE briefs SET revision=revision+1 WHERE id=$1`, run.Brief.BriefID)
				}
			} else {
				if _, err = writer.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR NO KEY UPDATE`, f.p.WorkspaceID); err == nil {
					_, err = writer.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID)
				}
			}
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				owned, err := f.a.Repo.PrepareAttempt(ctx, run, briefLoaderAttempt(run))
				if owned && err == nil {
					done <- errors.New("stale source admitted")
					return
				}
				done <- err
			}()
			waitImageBatchBlockedBy(t, f.store.Pool, writer.Conn().PgConn().PID())
			if kind == "source" {
				limit, stop := context.WithTimeout(ctx, time.Second)
				_, lockErr := writer.Exec(limit, `UPDATE runtime_runs SET reason=reason WHERE id=$1`, run.ID)
				stop()
				if lockErr != nil {
					t.Fatal("project-first source writer waited on Run held by new Brief reader", lockErr)
				}
			}
			if err = writer.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			err = <-done
			if kind == "source" {
				var re *RuntimeError
				if !errors.As(err, &re) || re.Code != "BRIEF_REVISION_CONFLICT" {
					t.Fatal(err)
				}
			} else {
				var de *domain.Error
				if !errors.As(err, &de) || de.Code != "not_found" {
					t.Fatal(err)
				}
			}
			assertBriefNoAttempt(t, f)
			stored, err := f.a.Repo.Get(ctx, run.ID)
			if err != nil || !bytes.Equal(marshal(stored.Brief), original) || stored.Goal != run.Goal {
				t.Fatal("original input changed", stored, err)
			}
		})
	}
}

func TestBriefTxReadAuthorityMatchesOriginalStore(t *testing.T) {
	f := newBriefLoaderFixture(t, 1)
	ctx := context.Background()
	for _, kind := range []string{"owner", "editor", "reviewer", "viewer", "archived", "wrong-actor", "wrong-workspace", "disabled"} {
		t.Run(kind, func(t *testing.T) {
			role := kind
			if kind == "archived" || kind == "wrong-actor" || kind == "wrong-workspace" || kind == "disabled" {
				role = "owner"
			}
			if _, err := f.store.Pool.Exec(ctx, `UPDATE memberships SET role=$3,disabled_at=NULL WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID, role); err != nil {
				t.Fatal(err)
			}
			if kind == "archived" {
				if _, err := f.store.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, f.project.ID); err != nil {
					t.Fatal(err)
				}
			}
			p := f.p
			if kind == "wrong-actor" {
				p.UserID = uuid.NewString()
			}
			if kind == "wrong-workspace" {
				p.WorkspaceID = uuid.NewString()
			}
			if kind == "disabled" {
				if _, err := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.p.WorkspaceID, f.p.UserID); err != nil {
					t.Fatal(err)
				}
			}
			want := f.store.CheckProject(ctx, p, f.project.ID)
			tx, err := f.store.Pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			got := data.CheckProjectTx(ctx, tx, p, f.project.ID)
			_ = tx.Rollback(ctx)
			if (want == nil) != (got == nil) {
				t.Fatal(want, got)
			}
			if want != nil {
				var a, b *domain.Error
				if !errors.As(want, &a) || !errors.As(got, &b) || a.Code != b.Code || a.Message != b.Message {
					t.Fatal(want, got)
				}
			}
		})
	}
}

func TestBriefTxOriginalUnknownPrecedesChangedSourceAndLoader(t *testing.T) {
	f := newBriefLoaderFixture(t, 1)
	enableBriefTxLoader(f)
	run := createBriefLoaderRun(t, f)
	f.unknown.Store(true)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil {
		t.Fatal(err)
	}
	original, err := f.a.Repo.Attempt(ctx, run.ID+"-step-0001")
	if err != nil || original.Error == nil || original.Error.Certainty != "unknown_outcome" {
		t.Fatal(original, err)
	}
	if _, err = f.store.Pool.Exec(ctx, `UPDATE briefs SET revision=revision+1 WHERE id=$1`, run.Brief.BriefID); err != nil {
		t.Fatal(err)
	}
	f.a.Gateway.Image.Model = "changed-after-original-unknown"
	f.svc.SetBriefLoader(func(context.Context, Scope) (domain.BriefInputSnapshot, error) {
		t.Error("new pool loader ran for old unknown")
		return domain.BriefInputSnapshot{}, errors.New("new source unavailable")
	})
	f.svc.SetBriefLoaderTx(func(context.Context, pgx.Tx, Scope) (domain.BriefInputSnapshot, error) {
		t.Error("new tx loader ran for old unknown")
		return domain.BriefInputSnapshot{}, errors.New("new source unavailable")
	})
	if _, err = f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1}); err != nil {
		t.Fatal(err)
	}
	again, err := f.a.Repo.Attempt(ctx, original.OperationID)
	if err != nil || again.OperationID != original.OperationID || again.Error == nil || again.Error.Certainty != "unknown_outcome" || f.calls.Load() != 1 {
		t.Fatal(again, err, f.calls.Load())
	}
	var held string
	if err = f.store.Pool.QueryRow(ctx, `SELECT status FROM billing_holds WHERE operation_id=$1`, original.OperationID).Scan(&held); err != nil || held != "held" {
		t.Fatal(held, err)
	}
	if strings.TrimSpace(again.Request.OperationID) != original.OperationID {
		t.Fatal("operation identity changed")
	}
}

func TestBriefTxKeepsOriginalRequestAndQuote(t *testing.T) {
	f := newBriefLoaderFixture(t, 2)
	before := createBriefLoaderRun(t, f)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if out, err := f.a.ExecuteStep(ctx, StepInput{RunID: before.ID, Step: 1}); err != nil || out.Outcome != "completed" {
		t.Fatal(out, err)
	}
	old, err := f.a.Repo.Attempt(ctx, before.ID+"-step-0001")
	if err != nil {
		t.Fatal(err)
	}
	enableBriefTxLoader(f)
	after := createBriefLoaderRun(t, f)
	if out, err := f.a.ExecuteStep(ctx, StepInput{RunID: after.ID, Step: 1}); err != nil || out.Outcome != "completed" {
		t.Fatal(out, err)
	}
	current, err := f.a.Repo.Attempt(ctx, after.ID+"-step-0001")
	if err != nil {
		t.Fatal(err)
	}
	left, right := old.Request, current.Request
	left.OperationID = "original-operation"
	right.OperationID = "original-operation"
	if !reflect.DeepEqual(left, right) {
		t.Fatalf("request changed:\n%s\n%s", marshal(left), marshal(right))
	}
	var n int
	var credits int64
	if err = f.store.Pool.QueryRow(ctx, `SELECT count(*),sum(settled_credits) FROM billing_holds WHERE status='settled'`).Scan(&n, &credits); err != nil || n != 2 || credits != 50 || f.calls.Load() != 2 {
		t.Fatal(n, credits, f.calls.Load(), err)
	}
}
