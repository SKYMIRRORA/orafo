package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func storyOutlineUndoReferences(ctx context.Context, tx pgx.Tx, p Principal, project, branch, command string, plan domain.StoryOutlinePlan, changes []domain.Change) error {
	ids := storyOutlineIDs(plan)
	return createdObjectUndoReferences(ctx, tx, p, project, branch, command, ids, changes)
}

// The reference fence is shared by concrete, admitted creation-undo bridges;
// callers pass actual original object IDs, never a fabricated Story source.
func createdObjectUndoReferences(ctx context.Context, tx pgx.Tx, p Principal, project, branch, command string, ids []string, changes []domain.Change) error {
	own := map[string]bool{}
	for _, ch := range changes {
		own[ch.ResourceID] = true
	}
	if e := fixedMethodSourceUndoReferences(ctx, tx, p, project, ids); e != nil {
		return e
	}
	// Scan current mutable facts in all branches, including nested script anchors,
	// Brief references and entity properties. History and original receipts are kept.
	tables := []string{"creative_entities", "board_items", "script_documents", "takes", "clips", "relations", "constraints", "review_comments", "reference_bindings", "briefs", "speech_documents", "transcripts", "paper_edits", "captions", "delivery_drafts", "delivery_revisions", "delivery_packages", "assets", "asset_metadata", "creative_collections", "entity_detail_documents", "entity_detail_versions", "entity_detail_decisions", "requirement_changes", "clip_replacement_plans", "review_rounds", "checkpoints", "media_exports", "runtime_runs", "production_plans"}
	for _, table := range tables {
		current, e := rows(ctx, tx, "SELECT to_jsonb(v) FROM "+table+" v WHERE project_id=$1", project)
		if e != nil {
			return e
		}
		for _, row := range current {
			if own[domain.String(row, "id")] {
				continue
			}
			for _, id := range ids {
				if storyOutlineContainsID(row, id) {
					return &domain.Error{Code: "undo_conflict", Message: "新稿已有后续引用，整组保留", Details: domain.Row{"resourceId": id, "referencingId": domain.String(row, "id"), "table": table}}
				}
			}
		}
	}
	// Production freezes live under their plan rather than carrying project_id.
	// A pending production task is a real reference even before a Take exists.
	production, e := rows(ctx, tx, `SELECT to_jsonb(t) FROM production_tasks t JOIN production_plans p ON p.id=t.plan_id WHERE p.project_id=$1 UNION ALL SELECT to_jsonb(t) FROM production_task_runs t JOIN production_tasks task ON task.id=t.task_id JOIN production_plans p ON p.id=task.plan_id WHERE p.project_id=$1`, project)
	if e != nil {
		return e
	}
	for _, row := range production {
		for _, id := range ids {
			if storyOutlineContainsID(row, id) {
				return domain.E("undo_conflict", "新稿已被制作任务冻结引用，整组保留")
			}
		}
	}
	var cloned bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM branch_identities WHERE project_id=$1 AND branch_id<>$2 AND logical_id=ANY($3::uuid[]))`, project, branch, ids).Scan(&cloned); e != nil {
		return e
	}
	if cloned {
		return domain.E("undo_conflict", "新稿已被其它分支引用，整组保留")
	}
	// A create/edit/delete cycle cannot hide subsequent use from the undo guard.
	var seq int64
	if e := tx.QueryRow(ctx, `SELECT seq FROM domain_events WHERE command_id=$1 AND project_id=$2 AND workspace_id=$3`, command, project, p.WorkspaceID).Scan(&seq); e != nil {
		return e
	}
	history, e := tx.Query(ctx, `SELECT c.changes FROM commands c JOIN domain_events e ON e.command_id=c.id WHERE c.project_id=$1 AND c.workspace_id=$2 AND e.seq>$3 ORDER BY e.seq`, project, p.WorkspaceID, seq)
	if e != nil {
		return e
	}
	defer history.Close()
	for history.Next() {
		var raw []byte
		if e = history.Scan(&raw); e != nil {
			return e
		}
		var later []domain.Change
		if e = json.Unmarshal(raw, &later); e != nil {
			return e
		}
		for _, ch := range later {
			if own[ch.ResourceID] {
				return domain.E("undo_conflict", "新稿已有后续编辑，即使改回原值也不会删除")
			}
			for _, id := range ids {
				if storyOutlineContainsID(ch.Before, id) || storyOutlineContainsID(ch.After, id) {
					return domain.E("undo_conflict", "新稿曾被后续操作引用，请保留现有内容")
				}
			}
		}
	}
	return history.Err()
}
func loadStoryOutlineUndo(ctx context.Context, tx pgx.Tx, p Principal, project string, r domain.StoryOutlineUndoRequest) (domain.StoryOutlineUndoPreview, error) {
	var out domain.StoryOutlineUndoPreview
	for _, id := range []string{project, r.CommandID, r.BranchID, r.OriginalCommandID} {
		if !domain.ValidProjectRecipeID(id) {
			return out, domain.E("invalid_argument", "撤销身份必须为规范 UUID")
		}
	}
	if r.SchemaVersion != 1 || r.CommandID == r.OriginalCommandID {
		return out, domain.E("invalid_argument", "整组撤销需要新的稳定命令身份")
	}
	scope, e := storyOutlineScope(ctx, tx, p, project, r.BranchID)
	if e != nil {
		return out, e
	}
	var raw, payload []byte
	var hash string
	var undone *string
	e = tx.QueryRow(ctx, `SELECT changes,payload,request_hash,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type=$6`, r.OriginalCommandID, p.WorkspaceID, project, r.BranchID, p.UserID, domain.StoryOutlineApply).Scan(&raw, &payload, &hash, &undone)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "当前身份下没有可撤销的原起稿命令")
	}
	if e != nil {
		return out, e
	}
	if undone != nil {
		return out, domain.E("not_undoable", "本组起稿已经撤销")
	}
	original, e := domain.DecodeStoryOutlineApplyPayload(payload)
	if e != nil {
		return out, domain.E("story_outline_receipt_unavailable", "原起稿计划暂不可核对")
	}
	var changes []domain.Change
	if e = json.Unmarshal(raw, &changes); e != nil {
		return out, e
	}
	want := map[string]string{original.Plan.ScriptDocumentID: "scriptDocument"}
	for _, v := range original.Plan.Entities {
		want[v.ID] = "entity"
	}
	for _, v := range original.Plan.BoardItems {
		want[v.ID] = "boardItem"
	}
	if len(changes) != len(want) {
		return out, domain.E("not_undoable", "原起稿变更组不完整")
	}
	plan := domain.StoryOutlineUndoPlan{Kind: "story-outline-undo", SchemaVersion: 1, CompilerVersion: domain.StoryOutlineCompiler, Scope: scope, Request: r, OriginalPlanDigest: original.Plan.Digest, OriginalRequestHash: hash, Changes: []domain.Change{}, CommandScope: original.Plan.CommandScope, ExpectedRevisions: map[string]int64{project: scope.ProjectRevision, r.BranchID: scope.BranchRevision, scope.BoardID: scope.BoardRevision, scope.BriefID: scope.BriefRevision}}
	for _, ch := range changes {
		if ch.Before != nil || ch.After == nil || want[ch.ResourceID] != ch.ResourceType {
			return out, domain.E("not_undoable", "原起稿含不支持的资源变更")
		}
		delete(want, ch.ResourceID)
		current, err := one(ctx, tx, tableNames[ch.ResourceType], ch.ResourceID, project, false)
		if err != nil {
			return out, domain.E("undo_conflict", "新稿对象已被删除或迁移")
		}
		if !reflect.DeepEqual(current, ch.After) {
			return out, &domain.Error{Code: "undo_conflict", Message: "新稿对象已有后续编辑，整组保留", Details: domain.Row{"resourceId": ch.ResourceID}}
		}
		plan.ExpectedRevisions[ch.ResourceID] = int64(domain.Number(current, "revision"))
		plan.Changes = append(plan.Changes, domain.Change{ResourceType: ch.ResourceType, ResourceID: ch.ResourceID, Before: current, After: nil, Fields: []string{"*"}})
	}
	if e = storyOutlineUndoReferences(ctx, tx, p, project, r.BranchID, r.OriginalCommandID, original.Plan, changes); e != nil {
		return out, e
	}
	// Foreign-key dependants are removed before their owning entities.
	rank := map[string]int{"scriptDocument": 0, "boardItem": 1, "entity": 2}
	sort.Slice(plan.Changes, func(i, j int) bool {
		a, b := plan.Changes[i], plan.Changes[j]
		if rank[a.ResourceType] != rank[b.ResourceType] {
			return rank[a.ResourceType] < rank[b.ResourceType]
		}
		return a.ResourceID < b.ResourceID
	})
	b, _ := json.Marshal(plan)
	plan.Digest = Hash(string(b))
	if e = domain.ValidateStoryOutlineUndoSize(plan); e != nil {
		return out, e
	}
	return domain.StoryOutlineUndoPreview{Plan: plan, CommandScope: plan.CommandScope, ExpectedRevisions: plan.ExpectedRevisions}, nil
}
func (s *Store) PreviewStoryOutlineUndo(ctx context.Context, p Principal, project string, r domain.StoryOutlineUndoRequest) (domain.StoryOutlineUndoPreview, error) {
	var out domain.StoryOutlineUndoPreview
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out, e = loadStoryOutlineUndo(ctx, tx, p, project, r)
	if e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return domain.StoryOutlineUndoPreview{}, e
	}
	return out, tx.Commit(ctx)
}
func (x *commandTx) undoStoryOutline() error {
	plan, e := domain.DecodeStoryOutlineUndoPayload(x.c.Payload)
	if e != nil {
		return e
	}
	if plan.Request.CommandID != x.c.CommandID || plan.Request.BranchID != x.c.BranchID {
		return domain.E("scope_mismatch", "撤销身份与命令不一致")
	}
	compiled, e := loadStoryOutlineUndo(x.ctx, x.tx, x.p, x.c.ProjectID, plan.Request)
	if e != nil {
		return e
	}
	a, _ := json.Marshal(plan)
	b, _ := json.Marshal(compiled.Plan)
	if !sameTextRevisionJSON(a, b) {
		return domain.E("story_outline_changed", "撤销范围或项目版本已变化，请重新核对")
	}
	if !reflect.DeepEqual(x.c.Scope, compiled.CommandScope) || !reflect.DeepEqual(x.c.ExpectedRevisions, compiled.ExpectedRevisions) {
		return domain.E("scope_mismatch", "撤销必须保留整组作用域与修订")
	}
	for _, ch := range compiled.Plan.Changes {
		if e = x.remove(ch.ResourceType, ch.Before); e != nil {
			return e
		}
	}
	_, e = x.tx.Exec(x.ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1 AND undone_by IS NULL`, plan.Request.OriginalCommandID, x.c.CommandID)
	return e
}
