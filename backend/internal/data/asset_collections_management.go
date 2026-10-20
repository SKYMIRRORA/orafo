package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

// Inspect the whole command before generic undo writes any resource, including
// legacy v2 commands whose type predates the dedicated management UI.
func containsAssetCollectionChange(changes []domain.Change) bool {
	for _, c := range changes {
		if c.ResourceType != "creativeCollection" {
			continue
		}
		for _, r := range []domain.Row{c.Before, c.After} {
			var def domain.Row
			b, _ := json.Marshal(r["definition"])
			if json.Unmarshal(b, &def) == nil && (domain.Number(def, "version") == 2 || domain.String(def, "memberKind") == "asset") {
				return true
			}
		}
	}
	return false
}

func assetCollectionRow(ctx context.Context, q querier, project, branch, id string, lock bool) (domain.Row, error) {
	if !domain.ValidID(branch) || !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "需要有效的方案与素材集合身份")
	}
	r, e := one(ctx, q, "creative_collections", id, project, lock)
	if e != nil {
		return nil, e
	}
	if domain.String(r, "branch_id") != branch {
		return nil, domain.E("not_found", "当前方案中没有此素材集合")
	}
	d, e := collectionDefinition(r)
	if e != nil {
		return nil, e
	}
	if d.Version != 2 || d.MemberKind != "asset" {
		return nil, domain.E("collection_member_kind", "此入口只管理素材集合")
	}
	return r, nil
}

func (s *Store) AssetCollectionHistory(ctx context.Context, p Principal, project, branch, collection, cursor string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	current, e := assetCollectionRow(ctx, tx, project, branch, collection, false)
	if e != nil {
		return nil, e
	}
	before, lastID := time.Now().Add(time.Hour), "ffffffff-ffff-ffff-ffff-ffffffffffff"
	if cursor != "" {
		var c struct {
			At time.Time `json:"at"`
			ID string    `json:"id"`
		}
		if json.Unmarshal([]byte(cursor), &c) != nil || c.At.IsZero() || !domain.ValidID(c.ID) {
			return nil, domain.E("invalid_argument", "集合历史游标无效")
		}
		before, lastID = c.At, c.ID
	}
	match, _ := json.Marshal([]domain.Row{{"resourceType": "creativeCollection", "resourceId": collection}})
	items, e := rows(ctx, tx, `SELECT jsonb_build_object('commandId',id,'type',type,'actorId',actor_id,'createdAt',created_at,'undoneBy',undone_by,'changes',changes) FROM commands WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND changes @> $4::jsonb AND (created_at,id)<($5,$6::uuid) ORDER BY created_at DESC,id DESC LIMIT 51`, p.WorkspaceID, project, branch, match, before, lastID)
	if e != nil {
		return nil, e
	}
	var next any
	if len(items) > 50 {
		items = items[:50]
		last := items[len(items)-1]
		b, _ := json.Marshal(domain.Row{"at": last["createdAt"], "id": last["commandId"]})
		next = string(b)
	}
	for _, item := range items {
		var changes []domain.Change
		b, _ := json.Marshal(item["changes"])
		if e = json.Unmarshal(b, &changes); e != nil {
			return nil, e
		}
		delete(item, "changes")
		for _, c := range changes {
			if c.ResourceType == "creativeCollection" && c.ResourceID == collection {
				item["change"] = domain.Row{"before": API(c.Before), "after": API(c.After), "fields": c.Fields}
				break
			}
		}
		item["source"] = "management"
		if in(domain.String(item, "type"), "assetMetadata.organize", "assetMetadata.undo") {
			item["source"] = "membershipBatch"
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return domain.Row{"collection": API(current), "items": items, "nextCursor": next}, nil
}

func (s *Store) AssetCollectionUndoPreview(ctx context.Context, p Principal, project, branch, collection, command string) (domain.AssetCollectionUndoPreview, error) {
	var out domain.AssetCollectionUndoPreview
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	out, e = assetCollectionUndoPreview(ctx, tx, p, project, branch, collection, command, false)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}

func assetCollectionUndoPreview(ctx context.Context, q querier, p Principal, project, branch, collection, command string, lock bool) (domain.AssetCollectionUndoPreview, error) {
	out := domain.AssetCollectionUndoPreview{CommandID: command, CollectionID: collection, BranchID: branch, Restore: domain.Row{}, ExpectedRevisions: map[string]int64{}}
	if !domain.ValidID(branch) || !domain.ValidID(command) || (collection != "" && !domain.ValidID(collection)) {
		return out, domain.E("invalid_argument", "需要原提交、方案和素材集合身份")
	}
	var raw []byte
	var undone *string
	sql := `SELECT actor_id::text,type,changes,undone_by::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`
	if lock {
		sql += " FOR UPDATE"
	}
	e := q.QueryRow(ctx, sql, command, p.WorkspaceID, project, branch).Scan(&out.ActorID, &out.Type, &raw, &undone)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "暂未查到此方案中的原集合提交")
	}
	if e != nil {
		return out, e
	}
	var changes []domain.Change
	if e = json.Unmarshal(raw, &changes); e != nil {
		return out, e
	}
	var selected *domain.Change
	for i := range changes {
		c := &changes[i]
		if c.ResourceType == "creativeCollection" && (collection == "" || c.ResourceID == collection) && containsAssetCollectionChange([]domain.Change{*c}) {
			if selected != nil {
				return out, domain.E("not_undoable", "此记录包含多个集合，不能作为单个集合管理撤销")
			}
			selected = c
		}
	}
	if selected == nil {
		return out, domain.E("not_found", "原提交不属于此素材集合")
	}
	out.CollectionID = selected.ResourceID
	current, e := assetCollectionRow(ctx, q, project, branch, selected.ResourceID, lock)
	if e != nil {
		return out, e
	}
	out.Current, out.OriginalBefore, out.OriginalAfter = API(current), API(selected.Before), API(selected.After)
	out.OriginalAfterRevision = int64(domain.Number(selected.After, "revision"))
	out.CurrentRevision = int64(domain.Number(current, "revision"))
	out.ExpectedRevisions[out.CollectionID] = out.CurrentRevision
	if undone != nil {
		out.UndoneBy = *undone
	}
	switch {
	case out.ActorID != p.UserID:
		out.Conflict = "只能撤销本人提交的集合管理记录"
	case undone != nil:
		out.Conflict = "此记录已经撤销"
	case out.Type == "collection.create":
		out.Conflict = "创建的集合保留身份与历史；不再使用时请归档集合"
	case !in(out.Type, "collection.save", "collection.archive"):
		out.Conflict = "成员批次请在素材整理记录中核对精确撤销；撤销记录不能再次撤销"
	case len(changes) != 1 || selected.Before == nil || selected.After == nil:
		out.Conflict = "此记录含有其他资源变化，不能作为单个集合管理撤销"
	default:
		old, oldErr := collectionDefinition(selected.Before)
		after, afterErr := collectionDefinition(selected.After)
		if oldErr != nil || afterErr != nil || old.Version != 2 || after.Version != 2 || old.MemberKind != "asset" || after.MemberKind != "asset" {
			out.Conflict = "原记录不是完整的素材集合管理修改"
		} else if !reflect.DeepEqual(stringSet(old.PinnedIDs), stringSet(after.PinnedIDs)) {
			out.Conflict = "此记录包含成员增删，请使用素材整理批次的精确撤销"
		} else {
			for _, f := range selected.Fields {
				if f == "updated_at" {
					continue
				}
				if (out.Type == "collection.save" && f != "definition") || (out.Type == "collection.archive" && f != "status") {
					out.Conflict = "原记录包含不支持的管理字段，未提供直接撤销"
					break
				}
				out.Restore[f] = selected.Before[f]
			}
			if out.Conflict == "" && out.CurrentRevision != out.OriginalAfterRevision {
				out.Conflict = "集合已有后续修改；即使值已改回，原记录也不能直接撤销"
			}
			if out.Conflict == "" {
				for f := range out.Restore {
					if !reflect.DeepEqual(current[f], selected.After[f]) {
						out.Conflict = "集合当前内容与原提交后的内容不一致，不能直接撤销"
						break
					}
				}
			}
		}
	}
	out.CanUndo = out.Conflict == "" && len(out.Restore) > 0
	// Bind actor, scope and every observed/restore value, including undoneBy.
	// Execute calls this exact helper again in its current transaction.
	canonical, _ := json.Marshal(domain.Row{"workspaceId": p.WorkspaceID, "projectId": project, "branchId": branch, "requestActorId": p.UserID, "preview": out})
	out.Digest = Hash(string(canonical))
	return out, nil
}

func (x *commandTx) undoAssetCollection() error {
	r, e := payload(x.c, "commandId", "digest")
	if e != nil {
		return e
	}
	out, e := assetCollectionUndoPreview(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, "", domain.String(r, "commandId"), true)
	if e != nil {
		return e
	}
	if !out.CanUndo {
		return &domain.Error{Code: "undo_conflict", Message: out.Conflict, Details: out}
	}
	if out.Digest != domain.String(r, "digest") {
		return domain.E("revision_conflict", "集合撤销预览已变化，请重新核对；本次没有修改")
	}
	current, e := x.load("creativeCollection", out.CollectionID, true)
	if e != nil {
		return e
	}
	if e = x.update("creativeCollection", current, out.Restore); e != nil {
		return e
	}
	_, e = x.tx.Exec(x.ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1 AND workspace_id=$3 AND project_id=$4 AND branch_id=$5 AND undone_by IS NULL`, out.CommandID, x.c.CommandID, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID)
	return e
}
