package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func init() {
	tableNames["creativeCollection"] = "creative_collections"
	branchResourceTables["creativeCollection"] = "creative_collections"
	branchInsertOrder = append(branchInsertOrder, "creativeCollection")
}
func collectionDefinition(r domain.Row) (domain.CollectionDefinition, error) {
	b, e := json.Marshal(r["definition"])
	if e != nil {
		return domain.CollectionDefinition{}, e
	}
	return domain.DecodeCollectionDefinition(b)
}

func (s *Store) Collections(ctx context.Context, p Principal, project, branch string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	if _, e := branchRow(ctx, s.Pool, project, branch); e != nil {
		return nil, e
	}
	rr, e := rows(ctx, s.Pool, `SELECT to_jsonb(c) FROM creative_collections c WHERE project_id=$1 AND branch_id=$2 ORDER BY created_at,id`, project, branch)
	if e != nil {
		return nil, e
	}
	items := []domain.Row{}
	for _, r := range rr {
		items = append(items, API(r))
	}
	return domain.Row{"items": items, "capabilities": domain.Row{"maxCollections": 100, "currentCollectionCount": len(items), "maxNameLength": 120, "maxDescriptionLength": 2000, "maxMembers": domain.CollectionMemberLimit, "maxRules": domain.CollectionRuleLimit, "caseSensitive": false, "semanticMatching": false}}, nil
}
func (s *Store) CollectionPreview(ctx context.Context, p Principal, project, branch, id string, revision int64, draft *domain.CollectionDefinition) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback(ctx)
	snap, e := snapshot(ctx, tx, project, branch)
	if e != nil {
		return nil, e
	}
	var def domain.CollectionDefinition
	var collection domain.Row
	if id != "" {
		collection, e = one(ctx, tx, "creative_collections", id, project, false)
		if e != nil {
			return nil, e
		}
		if domain.String(collection, "branch_id") != branch {
			return nil, domain.E("not_found", "当前方案中没有此集合")
		}
		if int64(domain.Number(collection, "revision")) != revision {
			return nil, domain.E("revision_conflict", "集合已更新，请核对服务器版本")
		}
		def, e = collectionDefinition(collection)
		if e != nil {
			return nil, e
		}
	}
	if draft != nil {
		def = *draft
	}
	resolved, e := domain.ResolveCollection(def, snap)
	if e != nil {
		return nil, e
	}
	if e = tx.Commit(ctx); e != nil {
		return nil, e
	}
	return domain.Row{"collection": API(collection), "definition": def, "projectRevision": snap.Project.Revision, "branchId": branch, "resolution": resolved}, nil
}
func (s *Store) CollectionCommandReceipt(ctx context.Context, p Principal, project, branch, id string) (domain.Row, error) {
	if !domain.ValidID(branch) || !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "需要原提交身份与方案")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	if _, e := branchRow(ctx, s.Pool, project, branch); e != nil {
		return nil, e
	}
	var b []byte
	var kind, actor string
	e := s.Pool.QueryRow(ctx, `SELECT result,type,actor_id::text FROM commands WHERE id=$1 AND project_id=$2 AND workspace_id=$3 AND branch_id=$4 AND type IN ('collection.create','collection.save','collection.archive','collection.place','collection.undo')`, id, project, p.WorkspaceID, branch).Scan(&b, &kind, &actor)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "服务器暂未查到原集合提交；这不表示请求未到达")
	}
	if e != nil {
		return nil, e
	}
	var result domain.Row
	if e = json.Unmarshal(b, &result); e != nil {
		return nil, e
	}
	return domain.Row{"commandId": id, "type": kind, "actorId": actor, "result": result}, nil
}
func (x *commandTx) saveCollection(create bool) error {
	r, e := payload(x.c, "id", "definition")
	if e != nil {
		return e
	}
	id := domain.String(r, "id")
	if !domain.ValidID(id) {
		return domain.E("invalid_collection", "集合需要固定身份")
	}
	def, e := collectionDefinition(r)
	if e != nil {
		return e
	}
	var before domain.Row
	known := map[string]bool{}
	if !create {
		before, e = x.load("creativeCollection", id, true)
		if e != nil {
			return e
		}
		if before["status"] != "active" {
			return domain.E("collection_archived", "请先恢复集合")
		}
		old, e := collectionDefinition(before)
		if e != nil {
			return e
		}
		if old.Version != def.Version || old.MemberKind != def.MemberKind {
			return domain.E("collection_member_kind", "已保存集合不能改变成员种类")
		}
		for _, ids := range [][]string{old.PinnedIDs, old.ExcludedIDs, old.Order} {
			for _, id := range ids {
				known[id] = true
			}
		}
	} else {
		var n int
		if e = x.tx.QueryRow(x.ctx, `SELECT count(*) FROM creative_collections WHERE project_id=$1 AND branch_id=$2`, x.c.ProjectID, x.c.BranchID).Scan(&n); e != nil {
			return e
		}
		if n >= 100 {
			return domain.E("collection_limit", "每个方案最多保存100个集合，包括归档定义")
		}
	}
	for _, ids := range [][]string{def.PinnedIDs, def.ExcludedIDs, def.Order} {
		for _, id := range ids {
			if known[id] {
				continue
			}
			kind := "entity"
			if def.MemberKind == "asset" {
				kind = "asset"
			}
			if _, e = x.load(kind, id, false); e != nil {
				return domain.E("invalid_collection_reference", "新增集合引用必须来自当前方案；原缺失引用可以保留")
			}
			known[id] = true
		}
	}
	data := domain.Row{"definition": domain.DecodeRow(def)}
	if create {
		data["id"] = id
		return x.insert("creativeCollection", data)
	}
	return x.update("creativeCollection", before, data)
}
func (x *commandTx) archiveCollection() error {
	r, e := payload(x.c, "id", "archived")
	if e != nil {
		return e
	}
	archived, ok := r["archived"].(bool)
	if !ok {
		return domain.E("invalid_argument", "归档状态必须为布尔值")
	}
	before, e := x.load("creativeCollection", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	state := "active"
	if archived {
		state = "archived"
	}
	return x.update("creativeCollection", before, domain.Row{"status": state})
}
func (x *commandTx) placeCollection() error {
	r, e := payload(x.c, "id", "digest", "projectRevision", "entityIds", "confirmed")
	if e != nil {
		return e
	}
	if r["confirmed"] != true {
		return domain.E("collection_confirmation_required", "请先核对本次对象与摆放范围")
	}
	row, e := x.load("creativeCollection", domain.String(r, "id"), true)
	if e != nil {
		return e
	}
	if row["status"] != "active" {
		return domain.E("collection_archived", "请先恢复集合")
	}
	if domain.Number(r, "projectRevision") != domain.Number(x.project, "revision") {
		return domain.E("revision_conflict", "作品或画布已变化，请重新核对摆放预览")
	}
	def, e := collectionDefinition(row)
	if e != nil {
		return e
	}
	if def.MemberKind == "asset" {
		return domain.E("collection_member_kind", "素材集合不能作为作品对象放回画布")
	}
	snap, e := snapshot(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	resolved, e := domain.ResolveCollection(def, snap)
	if e != nil {
		return e
	}
	if domain.String(r, "digest") != resolved.Digest {
		return domain.E("collection_result_changed", "集合结果已变化，请重新核对；不会自动扩大范围")
	}
	var ids []string
	if e = strictValue(r["entityIds"], &ids); e != nil || len(ids) == 0 || len(ids) > domain.CollectionMemberLimit {
		return domain.E("invalid_argument", "请明确勾选本次对象")
	}
	requested := map[string]bool{}
	for _, id := range ids {
		if requested[id] {
			return domain.E("invalid_argument", "本次对象重复")
		}
		requested[id] = true
	}
	members := []domain.CollectionMember{}
	for _, m := range resolved.Members {
		if !requested[m.ID] {
			continue
		}
		if e = x.scoped(m.ID); e != nil {
			return e
		}
		if _, e = x.load("entity", m.ID, true); e != nil {
			return e
		}
		members = append(members, m)
		delete(requested, m.ID)
	}
	if len(requested) > 0 {
		return domain.E("collection_result_changed", "本次范围包含不在已核对结果中的对象")
	}
	// Execute's aggregate lock serializes positions with every other board edit.
	var right float64
	if e = x.tx.QueryRow(x.ctx, `SELECT GREATEST(0,COALESCE(MAX(x+width)+48,0)) FROM board_items WHERE project_id=$1 AND branch_id=$2 AND board_id=$3`, x.c.ProjectID, x.c.BranchID, x.project["board_id"]).Scan(&right); e != nil {
		return e
	}
	added := 0
	for _, m := range members {
		if m.Placements > 0 {
			continue
		}
		// Actual rendered cards can be taller than the nominal board height.
		// One horizontal row avoids overlap without guessing media-driven heights.
		if e = x.insert("boardItem", domain.Row{"board_id": x.project["board_id"], "entity_id": m.ID, "x": right + float64(added)*368, "y": 0, "width": 320, "height": 340}); e != nil {
			return e
		}
		added++
	}
	if added == 0 {
		return domain.E("no_change", "勾选对象已有画布摆放；隐藏状态与位置保持不变")
	}
	return nil
}
func (x *commandTx) guardCollections() error {
	for _, change := range x.changes {
		if change.ResourceType != "creativeCollection" || change.After == nil {
			continue
		}
		if _, e := collectionDefinition(change.After); e != nil {
			return e
		}
		def, _ := collectionDefinition(change.After)
		if change.Before != nil {
			old, e := collectionDefinition(change.Before)
			if e != nil {
				return e
			}
			if old.Version != def.Version || old.MemberKind != def.MemberKind {
				return domain.E("collection_member_kind", "现有集合不可更换成员类型")
			}
		}
		if def.MemberKind == "asset" {
			for _, id := range def.PinnedIDs {
				if _, e := x.load("asset", id, false); e != nil {
					return domain.E("invalid_collection_reference", "素材集合成员必须属于当前项目")
				}
			}
		}
		if !in(domain.String(change.After, "status"), "active", "archived") {
			return domain.E("invalid_collection", "集合状态无效")
		}
	}
	return nil
}
