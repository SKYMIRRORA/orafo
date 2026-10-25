package harness

import (
	"bytes"
	"context"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func configurePinReferenceTxFixture(t *testing.T, f *refRuntimeFixture, max int32) {
	t.Helper()
	if max > 0 {
		cfg := f.s.Pool.Config()
		cfg.MaxConns = max
		pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		f.s.Pool = pool
		f.a.Repo.Pool = pool
	}
	f.a.Authorize = func(c context.Context, workspace, actor, project string) error {
		var role string
		err := f.s.Pool.QueryRow(c, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, workspace, actor).Scan(&role)
		if err != nil || role != "owner" && role != "editor" {
			return &RuntimeError{"AUTH_REVOKED", "current reference writer access revoked"}
		}
		return f.s.CheckProject(c, data.Principal{WorkspaceID: workspace, UserID: actor}, project)
	}
	f.svc.SetProjectAccess(f.a.Authorize)
	f.svc.SetBriefLoader(func(c context.Context, s Scope) (domain.BriefInputSnapshot, error) {
		return f.s.ResolveBriefInputs(c, data.Principal{WorkspaceID: s.WorkspaceID, UserID: s.ActorID}, s.ProjectID, s.BranchID, s.ObjectIDs)
	})
	f.svc.SetBriefLoaderTx(func(c context.Context, tx pgx.Tx, s Scope) (domain.BriefInputSnapshot, error) {
		return data.ResolveBriefInputsAuthorizedTx(c, tx, data.Principal{WorkspaceID: s.WorkspaceID, UserID: s.ActorID}, s.ProjectID, s.BranchID, s.ObjectIDs)
	})
}

func TestPinReferenceStandardSingleConnectionAdmission(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	ctx := context.Background()
	configurePinReferenceTxFixture(t, f, 1)
	in := f.request(t)
	limit, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		rec := httptest.NewRecorder()
		f.svc.Handler().ServeHTTP(rec, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(in))).WithContext(limit))
		done <- rec
	}()
	var rec *httptest.ResponseRecorder
	select {
	case rec = <-done:
	case <-time.After(time.Second):
		buf := make([]byte, 256<<10)
		n := runtime.Stack(buf, true)
		for _, stack := range strings.Split(string(buf[:n]), "\n\n") {
			if strings.Contains(stack, "PinReferenceInputs") {
				t.Logf("PIN_REFERENCE_PENDING_STACK\n%s", stack)
			}
		}
		rec = <-done
	}
	if rec.Code != 202 {
		var runs, attempts, holds int
		fresh, stop := context.WithTimeout(ctx, 2*time.Second)
		defer stop()
		if err := f.s.Pool.QueryRow(fresh, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM billing_holds)`).Scan(&runs, &attempts, &holds); err != nil {
			t.Fatal(err)
		}
		t.Fatalf("reference admission %d body=%s calls=%d runs=%d attempts=%d holds=%d", rec.Code, rec.Body.String(), f.calls.Load(), runs, attempts, holds)
	}
	if f.calls.Load() != 0 {
		t.Fatal("admission dispatched provider")
	}
}
