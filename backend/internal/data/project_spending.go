package data

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type ProjectSpending struct {
	ProjectID       string    `json:"projectId"`
	SettledCredits  int64     `json:"settledCredits"`
	HeldCredits     int64     `json:"heldCredits"`
	ReleasedCredits int64     `json:"releasedCredits"`
	Operations      int64     `json:"operations"`
	AsOf            time.Time `json:"asOf"`
	Scope           string    `json:"scope"`
}

// Attribution follows persisted operation IDs, never a guessed prefix or UI count.
// Unattributed workspace work is not silently assigned to this project.
func (s *Store) ProjectSpending(ctx context.Context, p Principal, project string) (ProjectSpending, error) {
	out := ProjectSpending{ProjectID: project, Scope: "runtime-attempts-and-transcription"}
	if !domain.ValidID(project) || p.TokenScope != "" {
		return out, domain.E("forbidden", "请使用本人工作室会话读取项目积分")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	var id string
	err = tx.QueryRow(ctx, `SELECT p.id::text FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL FOR SHARE OF p,m`, project, p.WorkspaceID, p.UserID).Scan(&id)
	if err == pgx.ErrNoRows {
		return out, domain.E("not_found", "项目不存在或当前权限已失效")
	}
	if err != nil {
		return out, err
	}
	err = tx.QueryRow(ctx, `WITH operations AS (
  SELECT a.operation_id FROM runtime_attempts a JOIN runtime_runs r ON r.id=a.run_id WHERE r.workspace_id=$1::text AND r.project_id=$2::text
  UNION SELECT j.id::text FROM transcription_jobs j WHERE j.workspace_id=$1::uuid AND j.project_id=$2::uuid
 ) SELECT COALESCE(sum(h.settled_credits) FILTER(WHERE h.status='settled'),0),COALESCE(sum(h.reserved_credits) FILTER(WHERE h.status='held'),0),COALESCE(sum(h.reserved_credits) FILTER(WHERE h.status='released'),0),count(*),now() FROM billing_holds h JOIN operations o ON o.operation_id=h.operation_id WHERE h.workspace_id=$1::uuid`, p.WorkspaceID, project).Scan(&out.SettledCredits, &out.HeldCredits, &out.ReleasedCredits, &out.Operations, &out.AsOf)
	if err != nil {
		return out, err
	}
	for _, n := range []int64{out.SettledCredits, out.HeldCredits, out.ReleasedCredits} {
		if n < 0 || n > 9007199254740991 {
			return out, domain.E("invalid_state", "积分记录超出当前页面可精确表示范围")
		}
	}
	return out, tx.Commit(ctx)
}
