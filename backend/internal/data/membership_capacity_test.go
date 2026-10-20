package data

import (
	"context"
	"reflect"
	"strconv"
	"testing"

	"orafo/internal/domain"
)

func TestMembershipCapacityGatesSeatsTokensAndAdmission(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	if _, err := s.IssueToken(ctx, p, "未订阅", "read"); errorCode(err) != "membership_capacity" {
		t.Fatal(err)
	}
	if _, err := s.CreateInvitation(ctx, p, "viewer", 1); errorCode(err) != "membership_capacity" {
		t.Fatal(err)
	}
	if err := s.AdmitProvider(ctx, p.WorkspaceID, "generation", "one"); err != nil {
		t.Fatal(err)
	}
	if err := s.AdmitProvider(ctx, p.WorkspaceID, "generation", "two"); errorCode(err) != "rate_limited" {
		t.Fatal(err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = AdmitInspection(ctx, tx, p.WorkspaceID); errorCode(err) != "membership_capacity" {
		t.Fatal(err)
	}
	_ = tx.Rollback(ctx)

	if err = s.GrantTier(ctx, p.WorkspaceID, "chenghuai"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.IssueToken(ctx, p, "只读", "read"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.IssueToken(ctx, p, "可写", "write"); errorCode(err) != "membership_capacity" {
		t.Fatal(err)
	}
	if _, err = s.IssueToken(ctx, p, "第二把", "read"); errorCode(err) != "membership_capacity" {
		t.Fatal(err)
	}
	if _, err = s.CreateInvitation(ctx, p, "viewer", 1); errorCode(err) != "membership_capacity" {
		t.Fatal(err)
	}
	tx, err = s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = AdmitInspection(ctx, tx, p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	_ = tx.Rollback(ctx)

	if err = s.GrantTier(ctx, p.WorkspaceID, "yishi"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateInvitation(ctx, p, "viewer", 1); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateInvitation(ctx, p, "editor", 1); errorCode(err) != "membership_capacity" {
		t.Fatal(err)
	}

	if err = s.GrantTier(ctx, p.WorkspaceID, "yufeng"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateInvitation(ctx, p, "editor", 1); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreateInvitation(ctx, p, "editor", 1); errorCode(err) != "membership_capacity" {
		t.Fatal(err)
	}
	if _, err = s.IssueToken(ctx, p, "可写", "write"); err != nil {
		t.Fatal(err)
	}
}

func TestCapacityUsageGenerationSlotsAreExactScopedAndCurrent(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	other := domain.ID()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'other capacity workspace')`, other); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []struct{ workspace, action, slot, age string }{
		{p.WorkspaceID, "generation", "current-z", "0 minutes"},
		{p.WorkspaceID, "generation", "current-a", "0 minutes"},
		{p.WorkspaceID, "generation", "expired-generation", "21 minutes"},
		{p.WorkspaceID, "dictation", "not-generation", "0 minutes"},
		{other, "generation", "other-workspace-private-slot", "0 minutes"},
	} {
		if _, err := s.Pool.Exec(ctx, `INSERT INTO billing_inflight(workspace_id,action,slot,started_at) VALUES($1,$2,$3,now()-$4::interval)`, entry.workspace, entry.action, entry.slot, entry.age); err != nil {
			t.Fatal(err)
		}
	}
	usage, err := s.CapacityUsage(ctx, p.WorkspaceID)
	if err != nil || usage.GenerationInFlight != 2 || !reflect.DeepEqual(usage.GenerationInFlightSlots, []string{"current-a", "current-z"}) || usage.GenerationConcurrent != 1 {
		t.Fatal(usage, err)
	}
	// Projection is read-only: it neither reaps old billing rows nor changes
	// another workspace. Effective age matches AdmitProvider's existing reap.
	var count int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*) FROM billing_inflight`).Scan(&count); err != nil || count != 5 {
		t.Fatal(count, err)
	}
	for _, slot := range []string{"current-a", "current-z"} {
		if err = s.EndProvider(ctx, p.WorkspaceID, "generation", slot); err != nil {
			t.Fatal(err)
		}
	}
	usage, err = s.CapacityUsage(ctx, p.WorkspaceID)
	if err != nil || usage.GenerationInFlight != 0 || usage.GenerationInFlightSlots == nil || len(usage.GenerationInFlightSlots) != 0 {
		t.Fatal(usage, err)
	}
}

func TestStorageLimitUsesTierAndDeploymentCeiling(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(100<<30, 10))
	limit, err := s.StorageLimit(ctx, p.WorkspaceID)
	if err != nil || limit != 5<<30 {
		t.Fatal(limit, err)
	}
	if err = s.GrantTier(ctx, p.WorkspaceID, "yuhua"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORAFO_UPLOAD_WORKSPACE_BYTES", strconv.FormatInt(20<<30, 10))
	limit, err = s.StorageLimit(ctx, p.WorkspaceID)
	if err != nil || limit != 20<<30 {
		t.Fatal(limit, err)
	}
	usage, err := s.CapacityUsage(ctx, p.WorkspaceID)
	if err != nil || usage.Tier != "yuhua" || usage.GenerationConcurrent != 6 || usage.MemberCount != 1 || usage.StorageBytesEffective != 20<<30 {
		t.Fatal(usage, err)
	}
	catalog := CapacityCatalog()
	if len(catalog) != 5 || catalog[0].Tier != "chenghuai" || catalog[4].InspectConcurrent != 2 || catalog[4].StorageBytesEffective != 20<<30 {
		t.Fatal(catalog)
	}
}
