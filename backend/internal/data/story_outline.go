package data

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func storyOutlineScope(ctx context.Context, tx pgx.Tx, p Principal, project, branch string) (domain.StoryOutlineScope, error) {
	var out domain.StoryOutlineScope
	pr, e := one(ctx, tx, "projects", project, project, false)
	if e != nil {
		return out, e
	}
	if domain.String(pr, "status") == "archived" {
		return out, domain.E("project_archived", "项目已归档，请恢复后再起稿")
	}
	br, e := branchRow(ctx, tx, project, branch)
	if e != nil {
		return out, e
	}
	board, e := one(ctx, tx, "boards", domain.String(br, "board_id"), project, false)
	if e != nil {
		return out, e
	}
	brief, e := ReadStoryOutlineBriefTx(ctx, tx, p, project, branch)
	if e != nil {
		return out, e
	}
	out = domain.StoryOutlineScope{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID, BoardID: domain.String(board, "id"), BriefID: brief.BriefID, ProjectRevision: int64(domain.Number(pr, "revision")), BranchRevision: int64(domain.Number(br, "revision")), BoardRevision: int64(domain.Number(board, "revision")), BriefRevision: brief.Revision, BriefDigest: BriefInputDigest(brief)}
	return out, nil
}
func loadStoryOutlinePlan(ctx context.Context, tx pgx.Tx, p Principal, project string, r domain.StoryOutlineRequest) (domain.StoryOutlinePlan, error) {
	var out domain.StoryOutlinePlan
	if !domain.ValidProjectRecipeID(project) {
		return out, domain.E("invalid_argument", "项目身份无效")
	}
	if e := domain.ValidateStoryOutlineRequest(r); e != nil {
		return out, e
	}
	if e := guardStoryMethodOutlineProposal(ctx, tx, r); e != nil {
		return out, e
	}
	scope, e := storyOutlineScope(ctx, tx, p, project, r.BranchID)
	if e != nil {
		return out, e
	}
	resolver, ok := ctx.Value(storyOutlineResolverKey{}).(StoryOutlineProposalResolver)
	if !ok || resolver == nil {
		return out, domain.E("capability_unavailable", "原起稿提案读取服务暂不可用")
	}
	source, e := resolver(ctx, tx, p, project, r.BranchID, r.Proposal)
	if e != nil {
		return out, e
	}
	if source.WorkspaceID != p.WorkspaceID || source.ProjectID != project || source.BranchID != r.BranchID || source.ActorID != p.UserID || source.Input.RunID != r.Proposal.RunID || source.Proposal.RunID != r.Proposal.RunID || source.Proposal.ID != r.Proposal.ProposalID {
		return out, domain.E("scope_mismatch", "原提案不属于当前用户、项目与分支")
	}
	plan, e := domain.CompileStoryOutline(scope, source.Input, source.Proposal, r.Draft, r.CommandID)
	if e != nil {
		return out, e
	}
	if e = domain.ValidateStoryOutlineApplySize(r, plan); e != nil {
		return out, e
	}
	return plan, nil
}
func storyOutlineIDs(plan domain.StoryOutlinePlan) []string {
	ids := []string{plan.ScriptDocumentID}
	for _, v := range plan.Entities {
		ids = append(ids, v.ID)
	}
	for _, v := range plan.BoardItems {
		ids = append(ids, v.ID)
	}
	for _, v := range plan.Document.Blocks {
		ids = append(ids, v.ID)
	}
	for _, v := range plan.Document.Scenes {
		ids = append(ids, v.ID)
	}
	for _, v := range plan.Document.Requirements {
		ids = append(ids, v.ID)
	}
	for _, v := range plan.Document.Links {
		ids = append(ids, v.ID)
	}
	for _, v := range plan.Document.Proposals {
		ids = append(ids, v.ID)
	}
	return ids
}
func storyOutlineOutputAvailable(ctx context.Context, tx pgx.Tx, plan domain.StoryOutlinePlan) error {
	ids := storyOutlineIDs(plan)
	var exists bool
	// Every existing command-owned identity participates, including tombstones.
	// The SQL identifiers come only from the server's static resource registry.
	tables := map[string]bool{"commands": true}
	for _, table := range tableNames {
		tables[table] = true
	}
	queries := []string{}
	for table := range tables {
		queries = append(queries, "SELECT 1 FROM "+table+" WHERE id=ANY($1::uuid[])")
	}
	sort.Strings(queries)
	queries = append(queries, "SELECT 1 FROM branch_identities WHERE resource_id=ANY($1::uuid[]) OR logical_id=ANY($1::uuid[])", "SELECT 1 FROM entity_revisions WHERE resource_id=ANY($1::uuid[])", "SELECT 1 FROM script_revisions WHERE script_id=ANY($1::uuid[])")
	e := tx.QueryRow(ctx, "SELECT EXISTS("+strings.Join(queries, " UNION ALL ")+")", ids).Scan(&exists)
	if e != nil {
		return e
	}
	if exists {
		return domain.E("story_outline_output_conflict", "新稿身份已被使用，请保留原回执并重新预览")
	}
	// Nested script identities are branch-portable and must also remain unused.
	rows, e := rows(ctx, tx, `SELECT to_jsonb(s) FROM script_documents s WHERE project_id=$1`, plan.Scope.ProjectID)
	if e != nil {
		return e
	}
	for _, row := range rows {
		for _, id := range ids {
			if storyOutlineContainsID(row, id) {
				return domain.E("story_outline_output_conflict", "场镜来源身份已被使用")
			}
		}
	}
	return nil
}
func storyOutlineContainsID(v any, id string) bool {
	switch x := v.(type) {
	case string:
		return x == id
	case map[string]any:
		for key, v := range x {
			if key == id {
				return true
			}
			if storyOutlineContainsID(v, id) {
				return true
			}
		}
	case domain.Row:
		for key, v := range x {
			if key == id {
				return true
			}
			if storyOutlineContainsID(v, id) {
				return true
			}
		}
	case []any:
		for _, v := range x {
			if storyOutlineContainsID(v, id) {
				return true
			}
		}
	}
	return false
}
func (s *Store) PreviewStoryOutline(ctx context.Context, p Principal, project string, r domain.StoryOutlineRequest) (domain.StoryOutlinePreview, error) {
	var out domain.StoryOutlinePreview
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	plan, e := loadStoryOutlinePlan(ctx, tx, p, project, r)
	if e != nil {
		return out, e
	}
	if e = storyOutlineOutputAvailable(ctx, tx, plan); e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	return domain.StoryOutlinePreview{Plan: plan, CommandScope: plan.CommandScope, ExpectedRevisions: plan.ExpectedRevisions}, tx.Commit(ctx)
}
func (x *commandTx) applyStoryOutline() error {
	p, e := domain.DecodeStoryOutlineApplyPayload(x.c.Payload)
	if e != nil {
		return e
	}
	if p.Request.CommandID != x.c.CommandID || p.Request.BranchID != x.c.BranchID {
		return domain.E("scope_mismatch", "起稿请求身份与命令不一致")
	}
	compiled, e := loadStoryOutlinePlan(x.ctx, x.tx, x.p, x.c.ProjectID, p.Request)
	if e != nil {
		return e
	}
	a, _ := json.Marshal(compiled)
	b, _ := json.Marshal(p.Plan)
	if !sameTextRevisionJSON(a, b) {
		return domain.E("story_outline_changed", "原提案、简报或项目版本已变化，请保留人稿并重新预览")
	}
	if !reflect.DeepEqual(x.c.Scope, compiled.CommandScope) || !reflect.DeepEqual(x.c.ExpectedRevisions, compiled.ExpectedRevisions) {
		return domain.E("scope_mismatch", "起稿提交必须保留完整作用域与预期修订")
	}
	if e = storyOutlineOutputAvailable(x.ctx, x.tx, compiled); e != nil {
		return e
	}
	for _, v := range compiled.Entities {
		if e = x.insert("entity", domain.Row{"id": v.ID, "type": v.Type, "title": v.Title, "content": v.Content, "properties": v.Properties}); e != nil {
			return e
		}
	}
	for _, v := range compiled.BoardItems {
		if e = x.insert("boardItem", domain.Row{"id": v.ID, "board_id": v.BoardID, "entity_id": v.EntityID, "x": v.X, "y": v.Y, "width": 320, "height": 240}); e != nil {
			return e
		}
	}
	if e = x.scriptRefs(compiled.Document); e != nil {
		return e
	}
	original := domain.ScriptOriginal{EntityRevision: 1, Content: domain.ScriptText(compiled.Document), SHA256: domain.ScriptHash(domain.ScriptText(compiled.Document))}
	return x.insert("scriptDocument", domain.Row{"id": compiled.ScriptDocumentID, "entity_id": compiled.ScriptEntityID, "original_document": asRow(original), "document": asRow(compiled.Document)})
}
