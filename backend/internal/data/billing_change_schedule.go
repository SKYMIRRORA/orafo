package data

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type BillingChangeSchedule struct {
	ExpectedSubscriptionEndsAt string `json:"expectedSubscriptionEndsAt"`
	TargetTier                 string `json:"targetTier"`
	TargetCycle                string `json:"targetCycle"`
	Active                     bool   `json:"active"`
	Revision                   int64  `json:"revision"`
	State                      string `json:"state"`
}

func scanBillingChange(row pgx.Row) (out BillingChangeSchedule, e error) {
	var at time.Time
	e = row.Scan(&at, &out.TargetTier, &out.TargetCycle, &out.Active, &out.Revision)
	out.ExpectedSubscriptionEndsAt = at.UTC().Format(time.RFC3339Nano)
	return
}

const billingChangeColumns = `expected_subscription_ends_at,target_tier,target_cycle,active,revision`

func (s *Store) BillingChangeSchedule(ctx context.Context, p Principal) (out *BillingChangeSchedule, e error) {
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	if e = supportMember(ctx, tx, p, true); e != nil {
		return nil, e
	}
	value, e := scanBillingChange(tx.QueryRow(ctx, `SELECT `+billingChangeColumns+` FROM billing_change_schedules WHERE workspace_id=$1`, p.WorkspaceID))
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	value.State = "scheduled"
	if !value.Active {
		value.State = "cancelled"
	} else {
		expected, _ := time.Parse(time.RFC3339Nano, value.ExpectedSubscriptionEndsAt)
		var activeEnd time.Time
		e = tx.QueryRow(ctx, `SELECT ends_at FROM billing_subscriptions WHERE workspace_id=$1 AND ends_at>now()`, p.WorkspaceID).Scan(&activeEnd)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return nil, e
		}
		if e == nil && !activeEnd.Equal(expected) {
			value.State = "needs_review"
		} else if !time.Now().Before(expected) {
			value.State = "ready"
		}
	}
	return &value, nil
}
func (s *Store) SaveBillingChangeSchedule(ctx context.Context, p Principal, in BillingChangeSchedule, cancel bool) (out BillingChangeSchedule, e error) {
	if in.Revision < 0 {
		return out, domain.E("invalid_argument", "预约版本无效")
	}
	expected, e := time.Parse(time.RFC3339Nano, in.ExpectedSubscriptionEndsAt)
	if !cancel && e != nil {
		return out, domain.E("invalid_argument", "原会员结束时间无效")
	}
	if !cancel {
		valid := false
		for _, plan := range BillingPlans {
			if plan.ID == in.TargetTier {
				valid = true
			}
		}
		if !valid || (in.TargetCycle != "month" && in.TargetCycle != "year") {
			return out, domain.E("invalid_argument", "预约会员方案无效")
		}
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if p.TokenScope == "read" {
		return out, domain.E("forbidden", "只读凭据不能设置预约")
	}
	if e = supportMember(ctx, tx, p, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR UPDATE`, p.WorkspaceID); e != nil {
		return out, e
	}
	var revision int64
	e = tx.QueryRow(ctx, `SELECT revision FROM billing_change_schedules WHERE workspace_id=$1`, p.WorkspaceID).Scan(&revision)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if revision != in.Revision {
		return out, domain.E("revision_conflict", "预约已有变化，请读取原预约后核对")
	}
	if cancel {
		out, e = scanBillingChange(tx.QueryRow(ctx, `UPDATE billing_change_schedules SET active=false,revision=revision+1,updated_by=$2,updated_at=now() WHERE workspace_id=$1 RETURNING `+billingChangeColumns, p.WorkspaceID, p.UserID))
	} else {
		var currentEnd time.Time
		e = tx.QueryRow(ctx, `SELECT ends_at FROM billing_subscriptions WHERE workspace_id=$1 AND ends_at>now()`, p.WorkspaceID).Scan(&currentEnd)
		if errors.Is(e, pgx.ErrNoRows) {
			return out, domain.E("conflict", "原会员已经结束，请核对当前方案与订单后明确购买")
		}
		if e != nil {
			return out, e
		}
		if !currentEnd.Equal(expected) {
			return out, domain.E("revision_conflict", "原会员结束时间已变化，预约没有保存")
		}
		out, e = scanBillingChange(tx.QueryRow(ctx, `INSERT INTO billing_change_schedules(workspace_id,expected_subscription_ends_at,target_tier,target_cycle,updated_by) VALUES($1,$2,$3,$4,$5) ON CONFLICT(workspace_id) DO UPDATE SET expected_subscription_ends_at=excluded.expected_subscription_ends_at,target_tier=excluded.target_tier,target_cycle=excluded.target_cycle,active=true,revision=billing_change_schedules.revision+1,updated_by=excluded.updated_by,updated_at=now() RETURNING `+billingChangeColumns, p.WorkspaceID, expected, in.TargetTier, in.TargetCycle, p.UserID))
	}
	if e != nil {
		return out, e
	}
	out.State = "scheduled"
	if cancel {
		out.State = "cancelled"
	}
	return out, tx.Commit(ctx)
}
