package data

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"orafo/internal/pricelist"
)

func (s *Store) AdmitProvider(ctx context.Context, workspace, action, slot string) error {
	if !domain.ValidID(workspace) || slot == "" || (action != "generation" && action != "dictation" && action != "transcription") {
		return domain.E("invalid_argument", "这次调用没有可限制的工作区")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR UPDATE`, workspace); err != nil {
		return err
	}
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM billing_inflight WHERE workspace_id=$1 AND action=$2 AND slot=$3)`, workspace, action, slot).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return tx.Commit(ctx)
	}
	cap, err := capacityTx(ctx, tx, workspace)
	if err != nil {
		return err
	}
	concurrent, limit, label, ok := admitNumbers(cap, action)
	if !ok {
		return domain.E("invalid_argument", "这次调用没有可限制的工作区")
	}
	if _, err = tx.Exec(ctx, `DELETE FROM billing_inflight b WHERE workspace_id=$1 AND started_at < now() - interval '20 minutes' AND NOT EXISTS(SELECT 1 FROM runtime_image_batch_items i WHERE i.operation_id=b.slot)`, workspace); err != nil {
		return err
	}
	var n int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM billing_inflight WHERE workspace_id=$1 AND action=$2`, workspace, action).Scan(&n); err != nil {
		return err
	}
	if n >= concurrent {
		return domain.E("rate_limited", fmt.Sprintf("这一档同时最多 %d 项%s，请等当前这几项完成", concurrent, label))
	}
	start := time.Now().UTC().Truncate(10 * time.Minute)
	var hits int
	err = tx.QueryRow(ctx, `INSERT INTO billing_admit(workspace_id,action,window_start,hits) VALUES($1,$2,$3,1) ON CONFLICT(workspace_id,action,window_start) DO UPDATE SET hits=billing_admit.hits+1 WHERE billing_admit.hits<$4 RETURNING hits`, workspace, action, start, limit).Scan(&hits)
	if err == pgx.ErrNoRows {
		return domain.E("rate_limited", fmt.Sprintf("这一档每 10 分钟最多新受理 %d 次%s，请过几分钟再试", limit, label))
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO billing_inflight(workspace_id,action,slot) VALUES($1,$2,$3)`, workspace, action, slot); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) EndProvider(ctx context.Context, workspace, action, slot string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM billing_inflight WHERE workspace_id=$1 AND action=$2 AND slot=$3`, workspace, action, slot)
	return err
}

func (s *Store) ReserveProvider(ctx context.Context, workspace, operationID string, quote pricelist.Quote) error {
	if !domain.ValidID(workspace) || operationID == "" || quote.Credits < 1 || quote.Version == "" || quote.SKU == "" {
		return domain.E("price_unavailable", "这次生成还不能冻结积分")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR UPDATE`, workspace); err != nil {
		return err
	}
	if err = ensureAllowances(ctx, tx, workspace); err != nil {
		return err
	}
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM billing_holds WHERE workspace_id=$1 AND operation_id=$2 FOR UPDATE`, workspace, operationID).Scan(&status)
	if err == nil {
		if status == "held" || status == "settled" {
			return tx.Commit(ctx)
		}
		return domain.E("conflict", "这一项已经退回，请另开一次生成")
	}
	if err != pgx.ErrNoRows {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT g.id, g.credits-COALESCE((SELECT sum(s.credits) FROM billing_hold_slices s JOIN billing_holds h ON h.id=s.hold_id WHERE s.grant_id=g.id AND h.status IN ('held','settled')),0) FROM billing_grants g WHERE g.workspace_id=$1 AND g.starts_at<=now() AND g.expires_at>now() ORDER BY g.expires_at, CASE g.bucket WHEN 'daily' THEN 0 WHEN 'trial' THEN 1 WHEN 'subscription' THEN 2 ELSE 3 END, g.id FOR UPDATE OF g`, workspace)
	if err != nil {
		return err
	}
	type slice struct {
		id      string
		credits int64
	}
	var taken []slice
	need := quote.Credits
	for rows.Next() {
		var id string
		var left int64
		if err = rows.Scan(&id, &left); err != nil {
			rows.Close()
			return err
		}
		if left <= 0 || need <= 0 {
			continue
		}
		part := left
		if part > need {
			part = need
		}
		taken = append(taken, slice{id, part})
		need -= part
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	if need > 0 {
		return domain.E("credits_insufficient", "积分不够冻结这次生成")
	}
	hold := domain.ID()
	if _, err = tx.Exec(ctx, `INSERT INTO billing_holds(id,workspace_id,operation_id,price_version,sku,reserved_credits,status) VALUES($1,$2,$3,$4,$5,$6,'held')`, hold, workspace, operationID, quote.Version, quote.SKU, quote.Credits); err != nil {
		return err
	}
	for _, part := range taken {
		if _, err = tx.Exec(ctx, `INSERT INTO billing_hold_slices(hold_id,grant_id,credits) VALUES($1,$2,$3)`, hold, part.id, part.credits); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) FinishProvider(ctx context.Context, workspace, operationID, outcome string, actual int64) error {
	if !domain.ValidID(workspace) || operationID == "" {
		return nil
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR UPDATE`, workspace); err != nil {
		return err
	}
	var hold, status string
	var reserved int64
	err = tx.QueryRow(ctx, `SELECT id,status,reserved_credits FROM billing_holds WHERE workspace_id=$1 AND operation_id=$2 FOR UPDATE`, workspace, operationID).Scan(&hold, &status, &reserved)
	if err == pgx.ErrNoRows {
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	switch outcome {
	case "held":
		return tx.Commit(ctx)
	case "released":
		if status != "held" {
			return tx.Commit(ctx)
		}
		if _, err = tx.Exec(ctx, `DELETE FROM billing_hold_slices WHERE hold_id=$1`, hold); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE billing_holds SET status='released',settled_credits=0,updated_at=now() WHERE id=$1`, hold)
	case "settled":
		if status == "settled" || status == "released" {
			return tx.Commit(ctx)
		}
		if actual < 1 {
			actual = 1
		}
		if actual > reserved {
			actual = reserved
		}
		if err = shrinkHold(ctx, tx, hold, reserved-actual); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE billing_holds SET status='settled',settled_credits=$2,updated_at=now() WHERE id=$1`, hold, actual)
	default:
		return domain.E("invalid_argument", "积分结算状态无效")
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func shrinkHold(ctx context.Context, tx pgx.Tx, hold string, refund int64) error {
	if refund <= 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT s.grant_id,s.credits FROM billing_hold_slices s JOIN billing_grants g ON g.id=s.grant_id WHERE s.hold_id=$1 ORDER BY g.expires_at DESC, g.id DESC`, hold)
	if err != nil {
		return err
	}
	type slice struct {
		id      string
		credits int64
	}
	var parts []slice
	for rows.Next() {
		var part slice
		if err = rows.Scan(&part.id, &part.credits); err != nil {
			rows.Close()
			return err
		}
		parts = append(parts, part)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return err
	}
	for _, part := range parts {
		if refund <= 0 {
			break
		}
		if part.credits <= refund {
			if _, err = tx.Exec(ctx, `DELETE FROM billing_hold_slices WHERE hold_id=$1 AND grant_id=$2`, hold, part.id); err != nil {
				return err
			}
			refund -= part.credits
			continue
		}
		if _, err = tx.Exec(ctx, `UPDATE billing_hold_slices SET credits=credits-$3 WHERE hold_id=$1 AND grant_id=$2`, hold, part.id, refund); err != nil {
			return err
		}
		refund = 0
	}
	return nil
}

func ensureAllowances(ctx context.Context, tx pgx.Tx, workspace string) error {
	// The grants are queried against PostgreSQL's transaction time below. A
	// later application clock would make a new trial unavailable in this tx.
	var now time.Time
	if err := tx.QueryRow(ctx, `SELECT transaction_timestamp()`).Scan(&now); err != nil {
		return err
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.FixedZone("CST", 8*3600)
	}
	local := now.In(loc)
	start := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
	end := start.Add(24 * time.Hour)
	period := local.Year()*10000 + int(local.Month())*100 + local.Day()
	if _, err = tx.Exec(ctx, `INSERT INTO billing_grants(id,workspace_id,order_id,period,bucket,credits,starts_at,expires_at,source) VALUES($1,$2,NULL,$3,'daily',25,$4,$5,'allowance') ON CONFLICT(workspace_id,period) WHERE bucket='daily' DO NOTHING`, domain.ID(), workspace, period, start, end); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO billing_grants(id,workspace_id,order_id,period,bucket,credits,starts_at,expires_at,source) VALUES($1,$2,NULL,0,'trial',3000,$3,$4,'allowance') ON CONFLICT(workspace_id) WHERE bucket='trial' DO NOTHING`, domain.ID(), workspace, now, now.Add(7*24*time.Hour))
	return err
}
