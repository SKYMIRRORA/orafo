package data

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// AdmitImageBatchCapacityTx requires the caller's workspace NO KEY UPDATE lock.
// It deliberately neither reserves credits nor opens/borrows another connection.
func AdmitImageBatchCapacityTx(ctx context.Context, tx pgx.Tx, workspace string, operations []string) error {
	if len(operations) < 2 || len(operations) > 4 {
		return domain.E("invalid_argument", "普通同卡批次需要 2 到 4 张图片")
	}
	cap, err := capacityTx(ctx, tx, workspace)
	if err != nil {
		return err
	}
	concurrent, limit, label, _ := admitNumbers(cap, "generation")
	if _, err = tx.Exec(ctx, `DELETE FROM billing_inflight b WHERE workspace_id=$1 AND started_at<now()-interval '20 minutes' AND NOT EXISTS(SELECT 1 FROM runtime_image_batch_items i WHERE i.operation_id=b.slot)`, workspace); err != nil {
		return err
	}
	var n, hits int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM billing_inflight WHERE workspace_id=$1 AND action='generation'`, workspace).Scan(&n); err != nil {
		return err
	}
	if n+len(operations) > concurrent {
		return domain.E("rate_limited", fmt.Sprintf("这一档同时最多 %d 项%s，本批 %d 项超过剩余名额，整批没有提交", concurrent, label, len(operations)))
	}
	start := time.Now().UTC().Truncate(10 * time.Minute)
	if err = tx.QueryRow(ctx, `SELECT COALESCE((SELECT hits FROM billing_admit WHERE workspace_id=$1 AND action='generation' AND window_start=$2),0)`, workspace, start).Scan(&hits); err != nil {
		return err
	}
	if hits+len(operations) > limit {
		return domain.E("rate_limited", fmt.Sprintf("这一档每 10 分钟最多新受理 %d 次%s，本批超过剩余次数，整批没有提交", limit, label))
	}
	if _, err = tx.Exec(ctx, `INSERT INTO billing_admit(workspace_id,action,window_start,hits) VALUES($1,'generation',$2,$3) ON CONFLICT(workspace_id,action,window_start) DO UPDATE SET hits=billing_admit.hits+EXCLUDED.hits`, workspace, start, len(operations)); err != nil {
		return err
	}
	for _, op := range operations {
		if _, err = tx.Exec(ctx, `INSERT INTO billing_inflight(workspace_id,action,slot) VALUES($1,'generation',$2)`, workspace, op); err != nil {
			return err
		}
	}
	return nil
}
