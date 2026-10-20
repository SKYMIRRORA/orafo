package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

type ProjectRecipePreview struct {
	Plan              domain.ProjectRecipePlan `json:"plan"`
	CommandScope      domain.Scope             `json:"commandScope"`
	ExpectedRevisions map[string]int64         `json:"expectedRevisions"`
}

// The server capability verifies actual bytes. A browser-supplied source proof cannot replace it.
type ProjectRecipeSourceVerifier func(context.Context, Principal, domain.ProjectRecipeSource) (int, error)
type projectRecipeVerifierKey struct{}

func WithProjectRecipeSourceVerifier(ctx context.Context, v ProjectRecipeSourceVerifier) context.Context {
	return context.WithValue(ctx, projectRecipeVerifierKey{}, v)
}
func verifyProjectRecipeSource(ctx context.Context, p Principal, s *domain.ProjectRecipeSource) error {
	v, ok := ctx.Value(projectRecipeVerifierKey{}).(ProjectRecipeSourceVerifier)
	if !ok || v == nil {
		return domain.E("capability_unavailable", "主图验证服务暂不可用")
	}
	orientation, e := v(ctx, p, *s)
	if e != nil {
		return e
	}
	if orientation < 1 || orientation > 8 {
		return domain.E("recipe_source_changed", "主图实际方向未核验")
	}
	s.Orientation = orientation
	s.DisplayWidth = s.Width
	s.DisplayHeight = s.Height
	if orientation >= 5 {
		s.DisplayWidth, s.DisplayHeight = s.Height, s.Width
	}
	return nil
}

func recipeSource(ctx context.Context, q querier, p Principal, project, branch, id string) (domain.ProjectRecipeSource, error) {
	var s domain.ProjectRecipeSource
	// Assets are project-wide; this first recipe requires a real Take in the selected branch.
	e := q.QueryRow(ctx, `SELECT a.id::text,a.sha256,a.size,a.mime_type,a.width,a.height FROM assets a WHERE a.id=$1 AND a.project_id=$2 AND a.workspace_id=$3 AND COALESCE(a.metadata->>'purpose','')<>'mask' AND EXISTS(SELECT 1 FROM takes t WHERE t.asset_id=a.id AND t.project_id=$2 AND t.branch_id=$4)`, id, project, p.WorkspaceID, branch).Scan(&s.AssetID, &s.SHA256, &s.Size, &s.MimeType, &s.Width, &s.Height)
	if errors.Is(e, pgx.ErrNoRows) {
		return s, domain.E("not_found", "主图不在当前项目分支的可用素材中")
	}
	return s, e
}
func recipeScope(p Principal, project, branch domain.Row) domain.ProjectRecipeScope {
	return domain.ProjectRecipeScope{WorkspaceID: p.WorkspaceID, ProjectID: domain.String(project, "id"), BranchID: domain.String(branch, "id"), ActorID: p.UserID, BoardID: domain.String(branch, "board_id"), ProjectRevision: int64(domain.Number(project, "revision")), BranchRevision: int64(domain.Number(branch, "revision"))}
}
func recipePreview(plan domain.ProjectRecipePlan) ProjectRecipePreview {
	ids := plan.Request.OutputIDs
	return ProjectRecipePreview{Plan: plan, CommandScope: domain.Scope{EntityIDs: []string{ids.ArtboardID}, AssetIDs: []string{plan.Source.AssetID}, BoardItemIDs: []string{ids.BoardItemID}}, ExpectedRevisions: map[string]int64{plan.Scope.ProjectID: plan.Scope.ProjectRevision, plan.Scope.BranchID: plan.Scope.BranchRevision, ids.ArtboardID: 0, ids.BoardItemID: 0}}
}
func (s *Store) PreviewProjectRecipe(ctx context.Context, p Principal, project string, r domain.ProjectRecipeRequest) (ProjectRecipePreview, error) {
	var out ProjectRecipePreview
	if !domain.ValidProjectRecipeID(project) {
		return out, domain.E("invalid_argument", "项目身份无效")
	}
	if e := domain.ValidateProjectRecipeRequest(r); e != nil {
		return out, e
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	projectRow, e := one(ctx, tx, "projects", project, project, false)
	if e != nil {
		return out, e
	}
	if domain.String(projectRow, "status") == "archived" {
		return out, domain.E("project_archived", "项目已归档，请先恢复项目")
	}
	branch, e := branchRow(ctx, tx, project, r.BranchID)
	if e != nil {
		return out, e
	}
	source, e := recipeSource(ctx, tx, p, project, r.BranchID, r.AssetID)
	if e != nil {
		return out, e
	}
	if e = verifyProjectRecipeSource(ctx, p, &source); e != nil {
		return out, e
	}
	plan, e := domain.CompileProjectRecipe(recipeScope(p, projectRow, branch), r, source)
	if e != nil {
		return out, e
	}
	if e = recipeOutputAvailable(ctx, tx, r.OutputIDs); e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	return recipePreview(plan), tx.Commit(ctx)
}
func recipeOutputAvailable(ctx context.Context, q querier, ids domain.ProjectRecipeOutputIDs) error {
	var exists bool
	e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=ANY($1::uuid[]) UNION ALL SELECT 1 FROM board_items WHERE id=ANY($1::uuid[]) UNION ALL SELECT 1 FROM branch_identities WHERE resource_id=ANY($1::uuid[]))`, []string{ids.ArtboardID, ids.BoardItemID, ids.ImageLayerID, ids.TitleLayerID}).Scan(&exists)
	if e != nil {
		return e
	}
	if exists {
		return domain.E("recipe_output_conflict", "预分配对象身份已使用，请保留原回执并使用新计划")
	}
	return nil
}
func (x *commandTx) instantiateProjectRecipe() error {
	plan, e := domain.DecodeProjectRecipePayload(x.c.Payload)
	if e != nil {
		return e
	}
	if e = domain.ValidateProjectRecipeRequest(plan.Request); e != nil {
		return e
	}
	if plan.Scope.WorkspaceID != x.p.WorkspaceID || plan.Scope.ActorID != x.p.UserID || plan.Scope.ProjectID != x.c.ProjectID || plan.Scope.BranchID != x.c.BranchID || plan.Request.BranchID != x.c.BranchID {
		return domain.E("scope_mismatch", "配方计划不属于当前命令身份")
	}
	branch, e := branchRow(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	source, e := recipeSource(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, plan.Request.AssetID)
	if e != nil {
		return e
	}
	scope := recipeScope(x.p, x.project, branch)
	if e = verifyProjectRecipeSource(x.ctx, x.p, &source); e != nil {
		return e
	}
	compiled, e := domain.CompileProjectRecipe(scope, plan.Request, source)
	if e != nil {
		return e
	}
	a, _ := json.Marshal(plan)
	b, _ := json.Marshal(compiled)
	if !sameTextRevisionJSON(a, b) {
		return domain.E("recipe_changed", "项目、主图或计划内容已变化，请重新预览")
	}
	expected := recipePreview(compiled)
	if !reflect.DeepEqual(x.c.Scope, expected.CommandScope) || !reflect.DeepEqual(x.c.ExpectedRevisions, expected.ExpectedRevisions) {
		return domain.E("scope_mismatch", "配方命令必须保持预览的完整作用域与版本")
	}
	if e = recipeOutputAvailable(x.ctx, x.tx, plan.Request.OutputIDs); e != nil {
		return e
	}
	if e = x.propertyRefs(plan.Request.OutputIDs.ArtboardID, compiled.Design); e != nil {
		return e
	}
	if e = x.insert("entity", domain.Row{"id": plan.Request.OutputIDs.ArtboardID, "type": "design", "title": "商品图文卡片", "content": "", "properties": compiled.Design}); e != nil {
		return e
	}
	return x.insert("boardItem", domain.Row{"id": plan.Request.OutputIDs.BoardItemID, "board_id": scope.BoardID, "entity_id": plan.Request.OutputIDs.ArtboardID, "x": 80, "y": 80, "width": 320, "height": float64(compiled.Output.Height) * 320 / float64(compiled.Output.Width)})
}

func (x *commandTx) guardProjectRecipeUndo(kind string, changes []domain.Change) error {
	if kind != domain.ProjectRecipeCommand {
		return nil
	}
	if len(changes) != 2 {
		return domain.E("not_undoable", "配方原始变更记录不完整")
	}
	for _, c := range changes {
		if c.Before != nil || c.After == nil || (c.ResourceType != "entity" && c.ResourceType != "boardItem") {
			return domain.E("not_undoable", "配方原始变更记录无效")
		}
		current, e := x.load(c.ResourceType, c.ResourceID, false)
		if e != nil {
			return e
		}
		if domain.Number(current, "revision") != domain.Number(c.After, "revision") {
			return domain.E("undo_conflict", "此画板或位置已继续编辑；保留本次作品，不能撤销初始化")
		}
		if c.ResourceType == "entity" {
			if e = x.scoped(c.ResourceID); e != nil {
				return e
			}
			var count int
			e = x.tx.QueryRow(x.ctx, `SELECT (SELECT count(*) FROM takes WHERE entity_id=$1)+(SELECT count(*) FROM clips WHERE entity_id=$1)+(SELECT count(*) FROM relations WHERE source_id=$1 OR target_id=$1)+(SELECT count(*) FROM constraints WHERE entity_id=$1)+(SELECT count(*) FROM review_comments WHERE entity_id=$1)+(SELECT count(*) FROM board_items WHERE entity_id=$1 AND id<>$2)`, c.ResourceID, changes[1].ResourceID).Scan(&count)
			if e != nil {
				return e
			}
			if count != 0 {
				return domain.E("undo_conflict", "画板已有后续引用，不能撤销初始化")
			}
		}
	}
	return nil
}
