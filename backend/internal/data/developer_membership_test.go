package data

import (
	"context"
	"encoding/json"
	"testing"
)

func TestDeveloperMembershipIsDurableAndIdempotent(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := s.ConfigureDeveloperMembership(ctx, "test-owner"); err != nil {
			t.Fatal(err)
		}
	}
	a, err := s.BillingAccount(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	var sub struct {
		Tier   string `json:"tier"`
		Source string `json:"source"`
		Cycle  string `json:"cycle"`
	}
	if err = json.Unmarshal(a["subscription"].(json.RawMessage), &sub); err != nil {
		t.Fatal(err)
	}
	if sub.Tier != "yuhua" || sub.Source != "developer" || sub.Cycle != "year" || a["balance"] != int64(2403025) {
		t.Fatal(a)
	}
	var grants, orders int
	if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM billing_grants WHERE workspace_id=$1),(SELECT count(*) FROM billing_orders WHERE workspace_id=$1)`, p.WorkspaceID).Scan(&grants, &orders); err != nil {
		t.Fatal(err)
	}
	if grants != 14 || orders != 0 {
		t.Fatal("restart duplicated credits or fabricated a payment", grants, orders)
	}
	if err = s.ConfigureDeveloperMembership(ctx, "missing-owner"); err == nil {
		t.Fatal("missing account accepted")
	}
}

func TestDeveloperMembershipPreservesPaidPlan(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO billing_subscriptions(workspace_id,tier,cycle,monthly_credits,starts_at,ends_at) VALUES($1,'chenghuai','month',100000,now(),now()+interval '31 days')`, p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfigureDeveloperMembership(ctx, "test-owner"); err == nil {
		t.Fatal("overwrote paid membership")
	}
	var tier string
	if err := s.Pool.QueryRow(ctx, `SELECT tier FROM billing_subscriptions WHERE workspace_id=$1`, p.WorkspaceID).Scan(&tier); err != nil || tier != "chenghuai" {
		t.Fatal(tier, err)
	}
}
