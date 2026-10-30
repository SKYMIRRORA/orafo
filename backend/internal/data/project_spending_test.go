package data

import (
	"context"
	"orafo/internal/domain"
	"testing"
)

func TestProjectSpendingPGOriginalAttribution(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	run := domain.ID()
	op := run + "-step-0000"
	_, err := s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,'succeeded','{}')`, run, p.WorkspaceID, project.ID, p.UserID, domain.ID())
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,0,'succeeded','{}','{}')`, op, run)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO billing_holds(id,workspace_id,operation_id,price_version,sku,reserved_credits,settled_credits,status) VALUES($1,$2,$3,'test','test',100,70,'settled'),($4,$2,$5,'test','test',9999,NULL,'held')`, domain.ID(), p.WorkspaceID, op, domain.ID(), run+"-step-guessed")
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.ProjectSpending(ctx, p, project.ID)
	if err != nil || out.SettledCredits != 70 || out.HeldCredits != 0 || out.Operations != 1 {
		t.Fatal("guessed operation leaked into project totals", out, err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE billing_holds SET status='held',settled_credits=NULL WHERE operation_id=$1`, op); err != nil {
		t.Fatal(err)
	}
	out, err = s.ProjectSpending(ctx, p, project.ID)
	if err != nil || out.SettledCredits != 0 || out.HeldCredits != 100 {
		t.Fatal("held mistaken for settled", out, err)
	}
	if _, err = s.ProjectSpending(ctx, Principal{UserID: p.UserID, WorkspaceID: domain.ID()}, project.ID); err == nil {
		t.Fatal("cross-workspace spending read")
	}
	if _, err = s.ProjectSpending(ctx, Principal{UserID: p.UserID, WorkspaceID: p.WorkspaceID, TokenScope: "read"}, project.ID); err == nil {
		t.Fatal("bearer opened private budget")
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, p.UserID, p.WorkspaceID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ProjectSpending(ctx, p, project.ID); err == nil {
		t.Fatal("revoked member read budget")
	}
}
