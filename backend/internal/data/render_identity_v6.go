package data

import (
	"context"
	"orafo/internal/domain"
)

// Preflight reports a typed conflict without exposing another actor's record.
// Migration 077 supplies the atomic INSERT fence for racing old/new callers.
func checkRenderV6Identity(ctx context.Context, q ProjectProductionQuery, id string, version int) error {
	var used bool
	query := `SELECT EXISTS(SELECT 1 FROM render_plan_v6_admissions WHERE id=$1)`
	if version == 6 {
		query = `SELECT EXISTS(SELECT 1 FROM render_plan_v5_admissions WHERE id=$1)`
	}
	if e := q.QueryRow(ctx, query, id).Scan(&used); e != nil {
		return e
	}
	if used {
		return domain.E("idempotency_conflict", "导出身份已被另一版本的原请求占用，请核对原记录")
	}
	return nil
}
