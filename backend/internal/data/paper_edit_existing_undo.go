package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"sort"
)

func paperExistingUndoHistory(ctx context.Context, q querier, p Principal, project, branch, id string, original []domain.Change) error {
	var seq int64
	if e := q.QueryRow(ctx, `SELECT seq FROM domain_events WHERE command_id=$1 AND project_id=$2 AND workspace_id=$3`, id, project, p.WorkspaceID).Scan(&seq); e != nil {
		return e
	}
	rr, e := q.Query(ctx, `SELECT c.changes FROM commands c JOIN domain_events e ON e.command_id=c.id WHERE c.workspace_id=$1 AND c.project_id=$2 AND c.branch_id=$3 AND e.seq>$4 ORDER BY e.seq`, p.WorkspaceID, project, branch, seq)
	if e != nil {
		return e
	}
	defer rr.Close()
	for rr.Next() {
		var raw []byte
		if e = rr.Scan(&raw); e != nil {
			return e
		}
		var later []domain.Change
		if e = json.Unmarshal(raw, &later); e != nil {
			return e
		}
		for _, ch := range later {
			for _, old := range original {
				if paperExistingUndoTouched(old, ch) {
					return paperExistingError("undo_conflict", "本组使用或字幕字段有后续修改，即使改回原值也不会覆盖", old.ResourceID)
				}
			}
		}
	}
	return rr.Err()
}
func paperExistingUndoTouched(old, ch domain.Change) bool {
	if old.ResourceType != ch.ResourceType || old.ResourceID != ch.ResourceID {
		return false
	}
	if old.Before == nil || old.After == nil || ch.Before == nil || ch.After == nil {
		return true
	}
	for _, f := range append(append([]string{}, old.Fields...), "id", "workspace_id", "project_id", "branch_id", "timeline_id", "entity_id", "take_id", "kind") {
		if !reflect.DeepEqual(ch.Before[f], ch.After[f]) {
			return true
		}
	}
	return false
}
func loadPaperExistingUndo(ctx context.Context, q querier, p Principal, project string, r domain.PaperExistingUndoRequest) (domain.PaperExistingUndoPreview, error) {
	var out domain.PaperExistingUndoPreview
	for _, id := range []string{project, r.BranchID, r.CommandID, r.OriginalCommandID} {
		if !domain.ValidProjectRecipeID(id) {
			return out, domain.E("invalid_argument", "撤销身份必须为规范 UUID")
		}
	}
	if r.SchemaVersion != 1 || r.CommandID == r.OriginalCommandID {
		return out, domain.E("invalid_argument", "撤销需要新的稳定命令身份")
	}
	pr, e := one(ctx, q, "projects", project, project, false)
	if e != nil {
		return out, e
	}
	if domain.String(pr, "status") == "archived" {
		return out, domain.E("project_archived", "项目已归档")
	}
	branch, e := branchRow(ctx, q, project, r.BranchID)
	if e != nil {
		return out, e
	}
	tl, e := one(ctx, q, "timelines", domain.String(branch, "timeline_id"), project, false)
	if e != nil {
		return out, e
	}
	var raw, payload []byte
	var undone *string
	e = q.QueryRow(ctx, `SELECT changes,payload,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type=$6`, r.OriginalCommandID, p.WorkspaceID, project, r.BranchID, p.UserID, domain.PaperExistingApply).Scan(&raw, &payload, &undone)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "当前身份下没有可撤销的原纸剪命令")
	}
	if e != nil {
		return out, e
	}
	if undone != nil {
		return out, domain.E("not_undoable", "本组已经撤销")
	}
	original, e := domain.DecodePaperExistingPayload(payload)
	if e != nil {
		return out, domain.E("paper_existing_receipt_unavailable", "原计划暂不可核对")
	}
	var changes []domain.Change
	if e = json.Unmarshal(raw, &changes); e != nil {
		return out, e
	}
	if len(changes) == 0 {
		return out, domain.E("not_undoable", "没有原变更记录")
	}
	if e = paperExistingUndoHistory(ctx, q, p, project, r.BranchID, r.OriginalCommandID, changes); e != nil {
		return out, e
	}
	plan := domain.PaperExistingUndoPlan{Kind: "paper-edit-existing-undo", SchemaVersion: 1, CompilerVersion: domain.PaperExistingCompiler, Scope: domain.PaperExistingScope{WorkspaceID: p.WorkspaceID, ActorID: p.UserID, ProjectID: project, BranchID: r.BranchID, TimelineID: domain.String(tl, "id"), ProjectRevision: timelineTick(pr, "revision"), BranchRevision: timelineTick(branch, "revision"), TimelineRevision: timelineTick(tl, "revision")}, Request: r, OriginalPlanDigest: original.Digest, Changes: []domain.Change{}}
	expected := map[string]int64{project: plan.Scope.ProjectRevision, r.BranchID: plan.Scope.BranchRevision, plan.Scope.TimelineID: plan.Scope.TimelineRevision}
	owners, usages := map[string]bool{}, map[string]bool{}
	clipRows, e := rows(ctx, q, `SELECT to_jsonb(c) FROM clips c WHERE project_id=$1 AND branch_id=$2`, project, r.BranchID)
	if e != nil {
		return out, e
	}
	next, e := paperExistingRows(clipRows)
	if e != nil {
		return out, e
	}
	touched := map[string]bool{}
	for _, old := range changes {
		if old.ResourceType != "clip" && old.ResourceType != "caption" {
			return out, domain.E("not_undoable", "原组包含不支持的资源")
		}
		current, err := one(ctx, q, tableNames[old.ResourceType], old.ResourceID, project, false)
		if old.After == nil {
			var de *domain.Error
			if err == nil {
				return out, domain.E("undo_conflict", "原删除位置已有同身份资源")
			}
			if !errors.As(err, &de) || de.Code != "not_found" {
				return out, err
			}
			current = nil
		} else if err != nil {
			return out, domain.E("undo_conflict", "原使用或字幕已不存在")
		}
		if current != nil && (domain.String(current, "branch_id") != r.BranchID || domain.String(current, "workspace_id") != p.WorkspaceID) {
			return out, domain.E("undo_conflict", "资源身份范围已改变")
		}
		ch := domain.Change{ResourceType: old.ResourceType, ResourceID: old.ResourceID, Before: current, Fields: []string{}}
		if old.Before == nil {
			if timelineTick(current, "revision") != timelineTick(old.After, "revision") {
				return out, domain.E("undo_conflict", "拆分的新使用已有后续编辑")
			}
			ch.After = nil
			expected[ch.ResourceID] = timelineTick(current, "revision")
		} else if old.After == nil {
			ch.After = cloneTimelineRow(old.Before)
			ch.After["revision"] = timelineTick(old.Before, "revision") + 1
			expected[ch.ResourceID] = 0
		} else {
			ch.After = cloneTimelineRow(current)
			expected[ch.ResourceID] = timelineTick(current, "revision")
			for _, f := range old.Fields {
				if f == "revision" || f == "updated_at" {
					continue
				}
				if !reflect.DeepEqual(current[f], old.After[f]) {
					return out, domain.E("undo_conflict", "原字段已有后续修改")
				}
				ch.After[f] = old.Before[f]
				ch.Fields = append(ch.Fields, f)
			}
			ch.After["revision"] = timelineTick(current, "revision") + 1
			sort.Strings(ch.Fields)
		}
		if ch.ResourceType == "clip" {
			row := ch.Before
			if row == nil {
				row = ch.After
			}
			track, e := one(ctx, q, "tracks", domain.String(row, "track_id"), project, false)
			if e != nil {
				return out, e
			}
			if track["locked"] == true {
				return out, domain.E("track_locked", "轨道已锁定，不能撤销")
			}
			expected[domain.String(track, "id")] = timelineTick(track, "revision")
			owners[domain.String(row, "entity_id")] = true
			usages[ch.ResourceID] = true
			touched[ch.ResourceID] = true
			if ch.After == nil {
				delete(next, ch.ResourceID)
			} else {
				next[ch.ResourceID] = ch.After
			}
		}
		plan.Changes = append(plan.Changes, ch)
	}
	if e = paperExistingNoNewOverlap(next, touched); e != nil {
		return out, domain.E("undo_conflict", "原位置已有新片段，整组未撤销")
	}
	captions, e := rows(ctx, q, `SELECT to_jsonb(c) FROM captions c WHERE project_id=$1 AND branch_id=$2`, project, r.BranchID)
	if e != nil {
		return out, e
	}
	if e = paperExistingUndoCaptions(captions, plan.Changes, next); e != nil {
		return out, e
	}
	for _, ch := range plan.Changes {
		if ch.ResourceType != "caption" {
			continue
		}
		tracks, err := rows(ctx, q, `SELECT to_jsonb(t) FROM tracks t WHERE project_id=$1 AND branch_id=$2 AND kind='caption'`, project, r.BranchID)
		if err != nil {
			return out, err
		}
		for _, track := range tracks {
			if track["locked"] == true {
				return out, domain.E("track_locked", "字幕轨道已锁定，不能撤销本组")
			}
			expected[domain.String(track, "id")] = timelineTick(track, "revision")
		}
		break
	}
	sort.Slice(plan.Changes, func(i, j int) bool {
		if plan.Changes[i].ResourceType != plan.Changes[j].ResourceType {
			return plan.Changes[i].ResourceType == "clip"
		}
		return plan.Changes[i].ResourceID < plan.Changes[j].ResourceID
	})
	plan.Digest = domain.PaperExistingHash(plan)
	return domain.PaperExistingUndoPreview{Plan: plan, CommandScope: domain.Scope{EntityIDs: paperExistingKeys(owners), UsageIDs: paperExistingKeys(usages)}, ExpectedRevisions: expected}, nil
}

// A newly attached caption is a new reference, not part of the original undo
// group. Never remove its usage and let the generic invalidation guard silently
// turn it into an orphaned needs-review caption.
func paperExistingUndoCaptions(current []domain.Row, changes []domain.Change, clips map[string]domain.Row) error {
	before, e := paperExistingRows(current)
	if e != nil {
		return e
	}
	after := map[string]domain.Row{}
	for id, row := range before {
		after[id] = row
	}
	touched, owned := map[string]bool{}, map[string]bool{}
	for _, ch := range changes {
		if ch.ResourceType == "clip" {
			touched[ch.ResourceID] = true
		} else if ch.ResourceType == "caption" {
			owned[ch.ResourceID] = true
			if ch.After == nil {
				delete(after, ch.ResourceID)
			} else {
				after[ch.ResourceID] = ch.After
			}
		}
	}
	for id, c := range before {
		if !owned[id] && touched[domain.String(asRow(c["source_anchor"]), "usageId")] {
			return paperExistingError("undo_conflict", "受影响使用新增了字幕引用，请先明确处理后再撤销", id)
		}
	}
	for id, clip := range clips {
		if timelineTick(clip, "timebase") != 1000 || timelineTick(clip, "source_timebase") != 1000 {
			return paperExistingError("undo_conflict", "当前节目存在其它时间基准，不能安全核对撤销范围", id)
		}
	}
	end := (paperExistingDuration(clips, after) + 39) / 40 * 40
	ids := paperExistingKeys(after)
	for i, id := range ids {
		c := after[id]
		if timelineTick(c, "end_tick") > end {
			return paperExistingError("undo_conflict", "撤销后字幕将超出节目范围", id)
		}
		for _, other := range ids[i+1:] {
			d := after[other]
			a, b := before[id], before[other]
			overlap := timelineTick(c, "start_tick") < timelineTick(d, "end_tick") && timelineTick(d, "start_tick") < timelineTick(c, "end_tick")
			prior := a != nil && b != nil && timelineTick(a, "start_tick") < timelineTick(b, "end_tick") && timelineTick(b, "start_tick") < timelineTick(a, "end_tick")
			if overlap && !prior {
				return domain.E("undo_conflict", "原字幕位置已有新字幕，整组未撤销")
			}
		}
	}
	return nil
}
func (s *Store) PreviewPaperExistingUndo(ctx context.Context, p Principal, project string, r domain.PaperExistingUndoRequest) (domain.PaperExistingUndoPreview, error) {
	var out domain.PaperExistingUndoPreview
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out, e = loadPaperExistingUndo(ctx, tx, p, project, r)
	if e != nil {
		return out, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		return domain.PaperExistingUndoPreview{}, e
	}
	return out, tx.Commit(ctx)
}
func (x *commandTx) undoPaperExisting() error {
	plan, e := domain.DecodePaperExistingUndoPayload(x.c.Payload)
	if e != nil {
		return e
	}
	if plan.Scope.ActorID != x.p.UserID || plan.Scope.WorkspaceID != x.p.WorkspaceID || plan.Scope.ProjectID != x.c.ProjectID || plan.Scope.BranchID != x.c.BranchID || plan.Request.CommandID != x.c.CommandID {
		return domain.E("scope_mismatch", "撤销计划与原身份不符")
	}
	expected, e := loadPaperExistingUndo(x.ctx, x.tx, x.p, x.c.ProjectID, plan.Request)
	if e != nil {
		return e
	}
	a, _ := json.Marshal(plan)
	b, _ := json.Marshal(expected.Plan)
	if !sameTextRevisionJSON(a, b) {
		return domain.E("paper_existing_changed", "撤销预检已变化，请核对当前作品")
	}
	if !reflect.DeepEqual(x.c.Scope, expected.CommandScope) || !reflect.DeepEqual(x.c.ExpectedRevisions, expected.ExpectedRevisions) {
		return domain.E("scope_mismatch", "撤销必须保留完整作用域与修订")
	}
	x.undo = true
	if e = x.writePaperExistingChanges(expected.Plan.Changes); e != nil {
		return e
	}
	if e = x.validateTimelineUndo(); e != nil {
		return e
	}
	_, e = x.tx.Exec(x.ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1 AND undone_by IS NULL`, plan.Request.OriginalCommandID, x.c.CommandID)
	return e
}
