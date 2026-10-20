package data

import (
	"context"
	"orafo/internal/domain"
	"testing"
)

func TestBillingQuote(t *testing.T) {
	for _, tc := range []struct {
		cycle string
		want  int64
	}{{"", 12000}, {"month", 11000}, {"year", 10500}} {
		_, got, err := BillingQuote(BillingPurchase{Kind: "topup", Credits: 100000}, tc.cycle)
		if err != nil || got != tc.want {
			t.Fatalf("%s: %d %v", tc.cycle, got, err)
		}
	}
	for _, p := range BillingPlans {
		for _, cycle := range []string{"month", "year"} {
			credits, price, err := BillingQuote(BillingPurchase{Kind: "subscription", Tier: p.ID, Cycle: cycle}, "")
			want := p.MonthFen
			if cycle == "year" {
				want = p.YearFen
			}
			if err != nil || credits != p.Credits || price != want {
				t.Fatal(p, cycle, credits, price, err)
			}
		}
	}
	for _, n := range []int64{-1, 0, 9999, 10001, 5000001} {
		if _, _, err := BillingQuote(BillingPurchase{Kind: "topup", Credits: n}, ""); err == nil {
			t.Fatalf("accepted %d", n)
		}
	}
	if _, _, err := BillingQuote(BillingPurchase{Kind: "subscription", Tier: "fake", Cycle: "month"}, ""); err == nil {
		t.Fatal("invalid tier")
	}
}

func TestBillingPersistenceAndFulfillment(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	in := BillingPurchase{RequestKey: domain.ID(), Kind: "subscription", Tier: "chenghuai", Cycle: "year"}
	id, err := s.CreateBillingOrder(ctx, p, in)
	if err != nil {
		t.Fatal(err)
	}
	same, err := s.CreateBillingOrder(ctx, p, in)
	if err != nil || same != id {
		t.Fatal("idempotency", same, err)
	}
	changed := in
	changed.Tier = "yishi"
	if _, err = s.CreateBillingOrder(ctx, p, changed); err == nil {
		t.Fatal("same request key accepted different plan")
	}
	a, err := s.BillingAccount(ctx, p)
	if err != nil || a["balance"] != int64(3025) {
		t.Fatal("pending granted credits", a, err)
	}
	if err = s.FulfillBillingOrder(ctx, id, "billing-test-pay", 1); err == nil {
		t.Fatal("wrong amount accepted")
	}
	if err = s.FulfillBillingOrder(ctx, id, "billing-test-pay", 126000); err != nil {
		t.Fatal(err)
	}
	if err = s.FulfillBillingOrder(ctx, id, "billing-test-pay", 126000); err != nil {
		t.Fatal("duplicate callback", err)
	}
	a, err = s.BillingAccount(ctx, p)
	if err != nil || a["balance"] != int64(103025) {
		t.Fatal("annual must release one period", a, err)
	}
	var grants int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM billing_grants WHERE order_id=$1`, id).Scan(&grants); err != nil || grants != 12 {
		t.Fatal(grants, err)
	}
	topup := BillingPurchase{RequestKey: domain.ID(), Kind: "topup", Credits: 100000}
	tid, err := s.CreateBillingOrder(ctx, p, topup)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.FulfillBillingOrder(ctx, tid, "billing-test-topup", 10500); err != nil {
		t.Fatal("member price", err)
	}
	a, err = s.BillingAccount(ctx, p)
	if err != nil || a["balance"] != int64(203025) {
		t.Fatal(a, err)
	}
	cancelID, err := s.CreateBillingOrder(ctx, p, BillingPurchase{RequestKey: domain.ID(), Kind: "topup", Credits: 10000})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.CancelBillingOrder(ctx, p, cancelID); err != nil {
		t.Fatal(err)
	}
	if err = s.FulfillBillingOrder(ctx, cancelID, "cancelled-payment", 1050); err == nil {
		t.Fatal("cancelled order fulfilled")
	}
	viewer := p
	viewer.Role = "viewer"
	topup.RequestKey = domain.ID()
	if _, err = s.CreateBillingOrder(ctx, viewer, topup); err == nil {
		t.Fatal("viewer purchased")
	}
	readOnly := p
	readOnly.TokenScope = "read"
	if _, err = s.CreateBillingOrder(ctx, readOnly, topup); err == nil {
		t.Fatal("read token purchased")
	}
	other := p
	other.WorkspaceID = domain.ID()
	if err = s.CancelBillingOrder(ctx, other, tid); err == nil {
		t.Fatal("cross workspace cancel")
	}
	// Advance all grants beyond validity: future annual periods become available by time, no scheduler required.
	if _, err = s.Pool.Exec(ctx, `UPDATE billing_grants SET starts_at=now()-interval '2 days',expires_at=now()-interval '1 day' WHERE workspace_id=$1`, p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	a, err = s.BillingAccount(ctx, p)
	if err != nil || a["balance"] != int64(0) {
		t.Fatal("expired credits retained", a, err)
	}
}

func TestBillingPendingSubscriptionAndCancelledKey(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	first := BillingPurchase{RequestKey: domain.ID(), Kind: "subscription", Tier: "chenghuai", Cycle: "month"}
	id, err := s.CreateBillingOrder(ctx, p, first)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateBillingOrder(ctx, p, BillingPurchase{RequestKey: domain.ID(), Kind: "subscription", Tier: "yishi", Cycle: "month"}); err == nil {
		t.Fatal("second pending subscription accepted")
	}
	if err = s.CancelBillingOrder(ctx, p, id); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateBillingOrder(ctx, p, first); err == nil {
		t.Fatal("cancelled request key reused")
	}
	next, err := s.CreateBillingOrder(ctx, p, BillingPurchase{RequestKey: domain.ID(), Kind: "subscription", Tier: "chenghuai", Cycle: "month"})
	if err != nil || next == id {
		t.Fatal(next, err)
	}
}
