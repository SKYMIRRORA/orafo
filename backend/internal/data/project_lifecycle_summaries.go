package data

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"time"

	"orafo/internal/domain"
)

// A bounded read projection of exactly the same tracked-branch facts as the
// overview. No independent phase calculator, persisted stage or fake progress.
func (s *Store) ProjectLifecycleSummaries(ctx context.Context, p Principal, ids []string) (domain.Row, error) {
	if len(ids) < 1 || len(ids) > 12 {
		return nil, domain.E("invalid_argument", "每次核对1–12个项目")
	}
	seen := map[string]bool{}
	canonical := make([]string, len(ids))
	for i, raw := range ids {
		parsed, err := uuid.Parse(raw)
		id := parsed.String()
		if err != nil || seen[id] {
			return nil, domain.E("invalid_argument", "项目身份必须为不重复的UUID")
		}
		seen[id] = true
		canonical[i] = id
	}
	items := []domain.Row{}
	issues := []domain.Row{}
	for _, id := range canonical {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		v, err := s.ProjectOverview(ctx, p, id, "")
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			code, message := "summary_unavailable", "摘要暂不可用，请重新核对"
			var de *domain.Error
			if errors.As(err, &de) && de.Code == "not_found" {
				code, message = "not_found", "项目不存在或不可访问"
			}
			issues = append(issues, domain.Row{"projectId": id, "code": code, "message": message})
			continue
		}
		m := v["management"].(domain.ProjectLifecycle)
		branch := domain.DecodeRow(v["branch"])
		items = append(items, domain.Row{
			"projectId": id, "projectRevision": v["projectRevision"],
			"phase": v["phase"], "lead": v["lead"], "branch": domain.Row{"id": branch["id"], "name": branch["name"]},
			"dueDate": m.DueDate, "pausedAt": m.PausedAt,
			"checkedAt": time.Now().UTC().Format(time.RFC3339Nano),
		})
	}
	return domain.Row{"items": items, "issues": issues}, nil
}
