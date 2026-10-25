package data

import (
	"context"
	"orafo/internal/domain"
)

// AuthorizeNovelSourcePreview is a current read of the same parent entity scope
// used by novel notes. Parsing never creates a note, asset, command or Run.
func (s *Store) AuthorizeNovelSourcePreview(ctx context.Context, p Principal, project, branch, script string) error {
	for _, id := range []string{project, branch, script} {
		if !domain.ValidID(id) {
			return domain.E("invalid_argument", "小说项目、方案与原文稿身份必须完整")
		}
	}
	if _, e := collaborationAccess(ctx, s.Pool, p, project, true, false); e != nil {
		return e
	}
	var found bool
	if e := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities e JOIN branches b ON b.id=e.branch_id AND b.project_id=e.project_id WHERE e.id=$1 AND e.project_id=$2 AND e.branch_id=$3 AND e.workspace_id=$4 AND e.type IN ('script','text'))`, script, project, branch, p.WorkspaceID).Scan(&found); e != nil {
		return e
	}
	if !found {
		return domain.E("not_found", "原文稿或方案不存在于当前小说工程")
	}
	return nil
}
