package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

// ConfigureDeveloperMembership is a local startup operation, never a public HTTP action.
// It grants the named existing owner's first workspace an explicit complimentary plan.
func (s *Store) ConfigureDeveloperMembership(ctx context.Context, name string) error {
	var p Principal
	err := s.Pool.QueryRow(ctx, `SELECT u.id,m.workspace_id FROM users u JOIN memberships m ON m.user_id=u.id WHERE lower(u.name)=lower($1) AND m.role='owner' AND m.disabled_at IS NULL ORDER BY m.created_at,m.id LIMIT 1`, name).Scan(&p.UserID, &p.WorkspaceID)
	if err != nil {
		return err
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR UPDATE`, p.WorkspaceID); err != nil {
		return err
	}
	var source string
	var active bool
	err = tx.QueryRow(ctx, `SELECT source,ends_at>now() FROM billing_subscriptions WHERE workspace_id=$1`, p.WorkspaceID).Scan(&source, &active)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if active {
		if source == "developer" {
			return tx.Commit(ctx)
		}
		return domain.E("conflict", "已有付费会员，开发配置不会覆盖有效订阅")
	}
	now := time.Now().UTC()
	end := now.Add(372 * 24 * time.Hour)
	_, err = tx.Exec(ctx, `INSERT INTO billing_subscriptions(workspace_id,tier,cycle,monthly_credits,starts_at,ends_at,source) VALUES($1,'yuhua','year',2400000,$2,$3,'developer') ON CONFLICT(workspace_id) DO UPDATE SET tier='yuhua',cycle='year',monthly_credits=2400000,starts_at=excluded.starts_at,ends_at=excluded.ends_at,source='developer'`, p.WorkspaceID, now, end)
	if err != nil {
		return err
	}
	for i := 0; i < 12; i++ {
		start := now.Add(time.Duration(i) * 31 * 24 * time.Hour)
		expires := start.Add(31 * 24 * time.Hour)
		_, err = tx.Exec(ctx, `INSERT INTO billing_grants(id,workspace_id,order_id,period,bucket,credits,starts_at,expires_at,source) VALUES($1,$2,NULL,$3,'subscription',2400000,$4,$5,'developer')`, domain.ID(), p.WorkspaceID, i, start, expires)
		if err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
