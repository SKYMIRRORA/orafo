package data

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type BillingPlan struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Credits  int64  `json:"credits"`
	MonthFen int64  `json:"monthFen"`
	YearFen  int64  `json:"yearFen"`
}

var BillingPlans = []BillingPlan{{"chenghuai", "澄怀", 100000, 11000, 126000}, {"yishi", "遗世", 200000, 22000, 252000}, {"yufeng", "御风", 600000, 66000, 756000}, {"lingxu", "凌虚", 1200000, 132000, 1512000}, {"yuhua", "羽化", 2400000, 264000, 3024000}}

type BillingPurchase struct {
	RequestKey string `json:"requestKey"`
	Kind       string `json:"kind"`
	Tier       string `json:"tier"`
	Cycle      string `json:"cycle"`
	Credits    int64  `json:"credits"`
}

func BillingQuote(in BillingPurchase, memberCycle string) (int64, int64, error) {
	if in.Kind == "subscription" {
		for _, p := range BillingPlans {
			if p.ID == in.Tier {
				if in.Cycle == "month" {
					return p.Credits, p.MonthFen, nil
				}
				if in.Cycle == "year" {
					return p.Credits, p.YearFen, nil
				}
			}
		}
	} else if in.Kind == "topup" && in.Credits >= 10000 && in.Credits <= 5000000 && in.Credits%1000 == 0 {
		rate := int64(120)
		if memberCycle == "month" {
			rate = 110
		}
		if memberCycle == "year" {
			rate = 105
		}
		return in.Credits, in.Credits * rate / 1000, nil
	}
	return 0, 0, domain.E("invalid_argument", "请选择有效的会员方案或积分数量（1 万至 500 万，按千递增）")
}

func (s *Store) BillingAccount(ctx context.Context, p Principal) (domain.Row, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR UPDATE`, p.WorkspaceID); err != nil {
		return nil, err
	}
	if err = ensureAllowances(ctx, tx, p.WorkspaceID); err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	var sub json.RawMessage
	err = s.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT jsonb_build_object('tier',tier,'cycle',cycle,'monthlyCredits',monthly_credits,'startsAt',starts_at,'endsAt',ends_at,'source',source) FROM billing_subscriptions WHERE workspace_id=$1 AND ends_at>now()),'null'::jsonb)`, p.WorkspaceID).Scan(&sub)
	if err != nil {
		return nil, err
	}
	var member, topup, allowance int64
	err = s.Pool.QueryRow(ctx, `WITH active AS (SELECT id,bucket,credits FROM billing_grants WHERE workspace_id=$1 AND starts_at<=now() AND expires_at>now()), used AS (SELECT s.grant_id,sum(s.credits) credits FROM billing_hold_slices s JOIN billing_holds h ON h.id=s.hold_id WHERE h.workspace_id=$1 AND h.status IN ('held','settled') GROUP BY s.grant_id) SELECT COALESCE(sum(GREATEST(a.credits-COALESCE(u.credits,0),0)) FILTER(WHERE a.bucket='subscription'),0), COALESCE(sum(GREATEST(a.credits-COALESCE(u.credits,0),0)) FILTER(WHERE a.bucket='topup'),0), COALESCE(sum(GREATEST(a.credits-COALESCE(u.credits,0),0)) FILTER(WHERE a.bucket IN ('daily','trial')),0) FROM active a LEFT JOIN used u ON u.grant_id=a.id`, p.WorkspaceID).Scan(&member, &topup, &allowance)
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT jsonb_build_object('id',id,'kind',kind,'tier',tier,'cycle',cycle,'credits',credits,'amountFen',amount_fen,'status',status,'createdAt',created_at) FROM billing_orders WHERE workspace_id=$1 ORDER BY created_at DESC LIMIT 50`, p.WorkspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	orders := []json.RawMessage{}
	for rows.Next() {
		var v json.RawMessage
		if err = rows.Scan(&v); err != nil {
			return nil, err
		}
		orders = append(orders, v)
	}
	return domain.Row{"subscription": sub, "subscriptionCredits": member, "topupCredits": topup, "allowanceCredits": allowance, "balance": member + topup + allowance, "orders": orders}, rows.Err()
}

func (s *Store) CreateBillingOrder(ctx context.Context, p Principal, in BillingPurchase) (string, error) {
	if p.Role != "owner" || p.TokenScope == "read" {
		return "", domain.E("forbidden", "仅工作区所有者可以购买")
	}
	if _, err := uuid.Parse(in.RequestKey); err != nil {
		return "", domain.E("invalid_argument", "缺少有效订单请求号")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx)
	// Serialize purchases with fulfillment so the member price cannot race an activation.
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR UPDATE`, p.WorkspaceID); err != nil {
		return "", err
	}
	var existing, oldKind, oldTier, oldCycle, oldStatus string
	var oldCredits int64
	err = tx.QueryRow(ctx, `SELECT id,kind,tier,cycle,credits,status FROM billing_orders WHERE workspace_id=$1 AND request_key=$2`, p.WorkspaceID, in.RequestKey).Scan(&existing, &oldKind, &oldTier, &oldCycle, &oldCredits, &oldStatus)
	if err == nil {
		if oldKind != in.Kind || (in.Kind == "subscription" && (oldTier != in.Tier || oldCycle != in.Cycle)) || (in.Kind == "topup" && oldCredits != in.Credits) {
			return "", domain.E("conflict", "请求号已用于其他订单，请重新选择方案")
		}
		if oldStatus == "cancelled" {
			return "", domain.E("conflict", "请求号已用于已取消的订单，请重新选择方案")
		}
		return existing, tx.Commit(ctx)
	}
	if err != pgx.ErrNoRows {
		return "", err
	}
	cycle := ""
	err = tx.QueryRow(ctx, `SELECT cycle FROM billing_subscriptions WHERE workspace_id=$1 AND ends_at>now()`, p.WorkspaceID).Scan(&cycle)
	if err != nil && err != pgx.ErrNoRows {
		return "", err
	}
	if in.Kind == "subscription" && cycle != "" {
		return "", domain.E("conflict", "当前会员仍有效，请到期后购买新方案")
	}
	if in.Kind == "subscription" {
		var pending string
		err = tx.QueryRow(ctx, `SELECT id::text FROM billing_orders WHERE workspace_id=$1 AND kind='subscription' AND status='pending'`, p.WorkspaceID).Scan(&pending)
		if err == nil {
			return "", domain.E("conflict", "已有待支付的会员订单，请先完成支付或取消")
		}
		if err != pgx.ErrNoRows {
			return "", err
		}
	}
	credits, amount, err := BillingQuote(in, cycle)
	if err != nil {
		return "", err
	}
	id := domain.ID()
	_, err = tx.Exec(ctx, `INSERT INTO billing_orders(id,workspace_id,actor_id,request_key,kind,tier,cycle,credits,amount_fen) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, p.WorkspaceID, p.UserID, in.RequestKey, in.Kind, in.Tier, in.Cycle, credits, amount)
	if err != nil {
		return "", err
	}
	return id, tx.Commit(ctx)
}

func (s *Store) CancelBillingOrder(ctx context.Context, p Principal, id string) error {
	if p.Role != "owner" || p.TokenScope == "read" {
		return domain.E("forbidden", "仅工作区所有者可以取消订单")
	}
	tag, err := s.Pool.Exec(ctx, `UPDATE billing_orders SET status='cancelled' WHERE id::text=$1 AND workspace_id=$2 AND status='pending'`, id, p.WorkspaceID)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.E("conflict", "订单已支付、已取消或不存在")
	}
	return err
}

// FulfillBillingOrder is called only by a verified payment service, never by the browser.
func (s *Store) FulfillBillingOrder(ctx context.Context, id, ref string, amount int64) error {
	if ref == "" || len(ref) > 200 {
		return domain.E("invalid_argument", "缺少支付凭证")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var workspace, previewStatus string
	var previewAmount int64
	var previewRef *string
	if err = tx.QueryRow(ctx, `SELECT workspace_id,status,amount_fen,payment_ref FROM billing_orders WHERE id::text=$1`, id).Scan(&workspace, &previewStatus, &previewAmount, &previewRef); err != nil {
		return err
	}
	if previewAmount != amount {
		return domain.E("invalid_argument", "支付金额与订单不符")
	}
	if previewStatus == "paid" && previewRef != nil && *previewRef == ref {
		return tx.Commit(ctx)
	}
	if previewStatus != "pending" {
		return domain.E("conflict", "订单状态不允许入账")
	}
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR UPDATE`, workspace); err != nil {
		return err
	}
	var kind, tier, cycle, status string
	var credits, want int64
	var oldRef *string
	err = tx.QueryRow(ctx, `SELECT kind,tier,cycle,status,credits,amount_fen,payment_ref FROM billing_orders WHERE id::text=$1 FOR UPDATE`, id).Scan(&kind, &tier, &cycle, &status, &credits, &want, &oldRef)
	if err != nil {
		return err
	}
	if want != amount {
		return domain.E("invalid_argument", "支付金额与订单不符")
	}
	if status == "paid" && oldRef != nil && *oldRef == ref {
		return tx.Commit(ctx)
	}
	if status != "pending" {
		return domain.E("conflict", "订单状态不允许入账")
	}
	now := time.Now().UTC()
	periods := 1
	bucket := "topup"
	expires := now.AddDate(2, 0, 0)
	if kind == "subscription" {
		var active bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM billing_subscriptions WHERE workspace_id=$1 AND ends_at>now())`, workspace).Scan(&active); err != nil {
			return err
		}
		if active {
			return domain.E("conflict", "已有有效会员，需要人工处理重复付款")
		}
		bucket = "subscription"
		if cycle == "year" {
			periods = 12
		}
		expires = now.Add(time.Duration(periods) * 31 * 24 * time.Hour)
		_, err = tx.Exec(ctx, `INSERT INTO billing_subscriptions(workspace_id,tier,cycle,monthly_credits,starts_at,ends_at) VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(workspace_id) DO UPDATE SET tier=excluded.tier,cycle=excluded.cycle,monthly_credits=excluded.monthly_credits,starts_at=excluded.starts_at,ends_at=excluded.ends_at,source='purchase'`, workspace, tier, cycle, credits, now, expires)
		if err != nil {
			return err
		}
	}
	for i := 0; i < periods; i++ {
		start := now
		if bucket == "subscription" {
			start = now.Add(time.Duration(i) * 31 * 24 * time.Hour)
			expires = start.Add(31 * 24 * time.Hour)
		}
		_, err = tx.Exec(ctx, `INSERT INTO billing_grants(id,workspace_id,order_id,period,bucket,credits,starts_at,expires_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, domain.ID(), workspace, id, i, bucket, credits, start, expires)
		if err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `UPDATE billing_orders SET status='paid',paid_at=$2,payment_ref=$3 WHERE id::text=$1`, id, now, ref)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
