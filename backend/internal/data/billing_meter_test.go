package data

import (
	"context"
	"sync"
	"testing"
	"time"

	"orafo/internal/domain"
	"orafo/internal/pricelist"
)

func TestReserveSpendsSoonestAndSettlesOnce(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	quote := pricelist.Quote{Version: pricelist.Version, SKU: "image.01", Model: "image-01", Credits: 26}
	if err := s.ReserveProvider(ctx, p.WorkspaceID, "op-1", quote); err != nil {
		t.Fatal(err)
	}
	if err := s.ReserveProvider(ctx, p.WorkspaceID, "op-1", quote); err != nil {
		t.Fatal("same item charged twice", err)
	}
	var daily, trial int64
	if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(sum(s.credits) FILTER(WHERE g.bucket='daily'),0), COALESCE(sum(s.credits) FILTER(WHERE g.bucket='trial'),0) FROM billing_hold_slices s JOIN billing_grants g ON g.id=s.grant_id JOIN billing_holds h ON h.id=s.hold_id WHERE h.operation_id='op-1'`).Scan(&daily, &trial); err != nil || daily != 25 || trial != 1 {
		t.Fatal(daily, trial, err)
	}
	if err := s.FinishProvider(ctx, p.WorkspaceID, "op-1", "settled", 10); err != nil {
		t.Fatal(err)
	}
	if err := s.FinishProvider(ctx, p.WorkspaceID, "op-1", "released", 0); err != nil {
		t.Fatal("settled item was refunded", err)
	}
	account, err := s.BillingAccount(ctx, p)
	if err != nil || account["balance"] != int64(3015) || account["allowanceCredits"] != int64(3015) {
		t.Fatal(account, err)
	}
	if err = s.ReserveProvider(ctx, p.WorkspaceID, "op-2", pricelist.Quote{Version: pricelist.Version, SKU: "image.01", Credits: 3016}); err == nil {
		t.Fatal("overdraw reserved")
	}
	if err = s.ReserveProvider(ctx, p.WorkspaceID, "op-2", pricelist.Quote{Version: pricelist.Version, SKU: "image.01", Credits: 3015}); err != nil {
		t.Fatal(err)
	}
	if err = s.FinishProvider(ctx, p.WorkspaceID, "op-2", "released", 0); err != nil {
		t.Fatal(err)
	}
	if err = s.FinishProvider(ctx, p.WorkspaceID, "op-2", "released", 0); err != nil {
		t.Fatal("second refund", err)
	}
	account, err = s.BillingAccount(ctx, p)
	if err != nil || account["balance"] != int64(3015) {
		t.Fatal(account, err)
	}
	if err = s.ReserveProvider(ctx, p.WorkspaceID, "op-2", quote); err == nil {
		t.Fatal("released operation reserved again")
	}
}

func TestAllowancesAreAvailableInTheirCreationTransaction(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	workspace := domain.ID()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'transaction clock')`, workspace); err != nil {
		t.Fatal(err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	// Start the database transaction before the allowance's application code.
	if _, err = tx.Exec(ctx, `SELECT transaction_timestamp()`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	if err = ensureAllowances(ctx, tx, workspace); err != nil {
		t.Fatal(err)
	}
	var available int64
	if err = tx.QueryRow(ctx, `SELECT COALESCE(sum(credits),0) FROM billing_grants WHERE workspace_id=$1 AND starts_at<=now() AND expires_at>now()`, workspace).Scan(&available); err != nil || available != 3025 {
		t.Fatal("new allowances must be spendable before the transaction commits", available, err)
	}
	var lastsSevenDays bool
	if err = tx.QueryRow(ctx, `SELECT expires_at=starts_at+interval '7 days' FROM billing_grants WHERE workspace_id=$1 AND bucket='trial'`, workspace).Scan(&lastsSevenDays); err != nil || !lastsSevenDays {
		t.Fatal("trial lifetime changed", lastsSevenDays, err)
	}
}

func TestAdmitLimitsWorkspace(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	if err := s.GrantTier(ctx, p.WorkspaceID, "chenghuai"); err != nil {
		t.Fatal(err)
	}
	if err := s.AdmitProvider(ctx, p.WorkspaceID, "dictation", "a"); err != nil {
		t.Fatal(err)
	}
	if err := s.AdmitProvider(ctx, p.WorkspaceID, "dictation", "a"); err != nil {
		t.Fatal("same slot counted twice", err)
	}
	if err := s.AdmitProvider(ctx, p.WorkspaceID, "dictation", "b"); err != nil {
		t.Fatal(err)
	}
	if err := s.AdmitProvider(ctx, p.WorkspaceID, "dictation", "c"); err == nil {
		t.Fatal("third concurrent dictation admitted")
	}
	if err := s.EndProvider(ctx, p.WorkspaceID, "dictation", "a"); err != nil {
		t.Fatal(err)
	}
	if err := s.AdmitProvider(ctx, p.WorkspaceID, "dictation", "c"); err != nil {
		t.Fatal(err)
	}
	var hits int
	if err := s.Pool.QueryRow(ctx, `SELECT hits FROM billing_admit WHERE workspace_id=$1 AND action='dictation'`, p.WorkspaceID).Scan(&hits); err != nil || hits != 3 {
		t.Fatal(hits, err)
	}
	var ready sync.WaitGroup
	ready.Add(2)
	errCh := make(chan error, 2)
	for _, slot := range []string{"x", "y"} {
		go func(slot string) {
			ready.Done()
			ready.Wait()
			errCh <- s.AdmitProvider(ctx, p.WorkspaceID, "generation", slot)
		}(slot)
	}
	if <-errCh != nil || <-errCh != nil {
		t.Fatal("concurrent admits raced")
	}
}

func TestAdmitReapsOnlyThisWorkspace(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	other := domain.ID()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'其他工作室')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO billing_inflight(workspace_id,action,slot,started_at) VALUES($1,'generation','stale',now()-interval '21 minutes'),($2,'generation','other-stale',now()-interval '21 minutes')`, p.WorkspaceID, other); err != nil {
		t.Fatal(err)
	}
	if err := s.AdmitProvider(ctx, p.WorkspaceID, "generation", "fresh"); err != nil {
		t.Fatal(err)
	}
	var own, foreign int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM billing_inflight WHERE workspace_id=$1 AND slot='stale'`, p.WorkspaceID).Scan(&own); err != nil || own != 0 {
		t.Fatal("own stale slot remained", own, err)
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM billing_inflight WHERE workspace_id=$1 AND slot='other-stale'`, other).Scan(&foreign); err != nil || foreign != 1 {
		t.Fatal("other workspace slot was deleted", foreign, err)
	}
	if err := s.AdmitProvider(ctx, p.WorkspaceID, "generation", "second"); err == nil {
		t.Fatal("fresh slot did not count toward the workspace cap")
	}
}
