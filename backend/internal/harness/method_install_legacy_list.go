package harness

import (
	"context"
	"time"
)

type MethodLegacyItem struct {
	ID        string    `json:"id"`
	SkillRef  string    `json:"skillRef"`
	State     State     `json:"state"`
	Goal      string    `json:"goal"`
	CreatedAt time.Time `json:"createdAt"`
}
type MethodLegacyPage struct {
	Runs       []MethodLegacyItem `json:"runs"`
	NextCursor string             `json:"nextCursor"`
}

func (r *Repository) MethodLegacyPage(ctx context.Context, scope Scope, skillID, cursor string) (MethodLegacyPage, error) {
	page := MethodLegacyPage{Runs: []MethodLegacyItem{}}
	if len(skillID) > 300 || len(cursor) > 300 {
		return page, &RuntimeError{"METHOD_CURSOR_INVALID", "原制作分页位置无效"}
	}
	rows, e := r.Pool.Query(ctx, `SELECT r.id,r.data->>'skillRef',r.state,r.data->>'goal',r.created_at FROM runtime_runs r CROSS JOIN runtime_method_boundary b WHERE b.singleton=true AND r.workspace_id=$1 AND r.project_id=$2 AND r.created_at<b.enforced_after AND NOT (r.data ? 'method') AND NOT (r.data ? 'experiment') AND COALESCE(r.data->>'skillRef','')<>'' AND r.state NOT IN ('succeeded','failed','cancelled') AND ($3='' OR split_part(r.data->>'skillRef','@',1)=$3) AND ($4='' OR r.id>$4) ORDER BY r.id LIMIT 51`, scope.WorkspaceID, scope.ProjectID, skillID, cursor)
	if e != nil {
		return page, e
	}
	defer rows.Close()
	for rows.Next() {
		var item MethodLegacyItem
		if e = rows.Scan(&item.ID, &item.SkillRef, &item.State, &item.Goal, &item.CreatedAt); e != nil {
			return page, e
		}
		page.Runs = append(page.Runs, item)
	}
	if e = rows.Err(); e != nil {
		return page, e
	}
	if len(page.Runs) > 50 {
		page.Runs = page.Runs[:50]
		page.NextCursor = page.Runs[49].ID
	}
	return page, nil
}
