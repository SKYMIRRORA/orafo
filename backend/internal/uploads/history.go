package uploads

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
	"unicode/utf8"
)

type HistoryItem struct {
	Session
	ProjectName   string `json:"projectName"`
	ProjectStatus string `json:"projectStatus"`
}
type History struct {
	Items      []HistoryItem `json:"items"`
	NextCursor string        `json:"nextCursor"`
}

func (s *Service) History(ctx context.Context, p data.Principal, project, before, scope, query string) (out History, e error) {
	out.Items = []HistoryItem{}
	if project != "" && !domain.ValidID(project) || before != "" && !domain.ValidID(before) || !utf8.ValidString(query) || len([]rune(query)) > 120 || strings.ContainsRune(query, '\x00') || (scope != "" && scope != "all" && scope != "active" && scope != "archived") {
		return out, domain.E("invalid_argument", "传输历史筛选无效")
	}
	tx, e := s.Store.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	var role string
	e = tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role)
	if e == pgx.ErrNoRows {
		return out, domain.E("forbidden", "当前成员无权查看传输记录")
	}
	if e != nil {
		return out, e
	}
	rows, e := tx.Query(ctx, `SELECT u.id::text,p.name,p.status FROM upload_sessions u JOIN projects p ON p.id=u.project_id AND p.workspace_id=u.workspace_id JOIN branches b ON b.id=u.branch_id AND b.project_id=p.id WHERE u.workspace_id=$1 AND u.user_id=$2 AND ($3::text='' OR u.project_id=NULLIF($3,'')::uuid) AND ($4::text='' OR (u.created_at,u.id)<(SELECT created_at,id FROM upload_sessions WHERE workspace_id=$1 AND user_id=$2 AND id=NULLIF($4,'')::uuid)) AND ($5::text='' OR $5='all' OR p.status=$5) AND ($6::text='' OR strpos(lower(u.name||' '||p.name),lower($6))>0) ORDER BY u.created_at DESC,u.id DESC LIMIT 51`, p.WorkspaceID, p.UserID, project, before, scope, strings.TrimSpace(query))
	if e != nil {
		return out, e
	}
	type item struct{ id, name, status string }
	ids := []item{}
	for rows.Next() {
		var row item
		if e = rows.Scan(&row.id, &row.name, &row.status); e != nil {
			rows.Close()
			return out, e
		}
		ids = append(ids, row)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	if len(ids) > 50 {
		ids = ids[:50]
		out.NextCursor = ids[49].id
	}
	for _, row := range ids {
		value, err := s.Inspect(ctx, p, row.id)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, HistoryItem{Session: value, ProjectName: row.name, ProjectStatus: row.status})
	}
	return out, nil
}
