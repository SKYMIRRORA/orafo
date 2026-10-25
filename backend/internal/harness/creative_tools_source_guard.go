package harness

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// This same guard runs during admission and the worker's byte preparation.
// A frozen asset identity is not authorization to consume a withdrawn original.
func checkProjectReferenceTrash(ctx context.Context, pool *pgxpool.Pool, workspace string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	var withdrawn bool
	if e := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM asset_trash WHERE workspace_id=$1 AND asset_id=ANY($2::uuid[]) AND trashed)`, workspace, ids).Scan(&withdrawn); e != nil {
		return &RuntimeError{"IMAGE_REFERENCE_SOURCE_UNAVAILABLE", "参考图状态暂时无法核对，请保留原任务"}
	}
	if withdrawn {
		return &RuntimeError{"IMAGE_REFERENCE_SOURCE_UNAVAILABLE", "参考原件已移到回收站；未派发，请保留原任务并核对来源"}
	}
	return nil
}
