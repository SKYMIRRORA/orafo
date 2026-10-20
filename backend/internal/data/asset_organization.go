package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"sort"
	"time"
)

func init() { tableNames["assetMetadata"] = "asset_metadata" }
func decodeMetadataValue(row domain.Row) domain.AssetMetadataValues {
	var v domain.AssetMetadataValues
	b, _ := json.Marshal(row)
	_ = json.Unmarshal(b, &v)
	if v.Tags == nil {
		v.Tags = []string{}
	}
	return v
}
func (s *Store) AssetMetadata(ctx context.Context, p Principal, project string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	rr, e := rows(ctx, s.Pool, `SELECT to_jsonb(m) FROM asset_metadata m WHERE project_id=$1 ORDER BY id`, project)
	if e != nil {
		return nil, e
	}
	items := []domain.Row{}
	for _, r := range rr {
		items = append(items, API(r))
	}
	return domain.Row{"items": items, "limits": domain.AssetOrganizationLimits()}, nil
}
func (s *Store) AssetOrganizationPreview(ctx context.Context, p Principal, project string, in domain.AssetOrganizationInput) (domain.AssetOrganizationPreview, error) {
	var empty domain.AssetOrganizationPreview
	if !CanEdit(p) {
		return empty, domain.E("forbidden", "当前权限只能查看素材资料")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return empty, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	snap, e := snapshot(ctx, tx, project, in.BranchID)
	if e != nil {
		return empty, e
	}
	if snap.Project.Status == "archived" {
		return empty, domain.E("project_archived", "归档项目只能查看素材资料")
	}
	out, e := previewAssetOrganization(in, snap)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func previewAssetOrganization(in domain.AssetOrganizationInput, snap domain.Snapshot) (domain.AssetOrganizationPreview, error) {
	out := domain.AssetOrganizationPreview{BranchID: in.BranchID, AssetIDs: append([]string{}, in.AssetIDs...), Rules: in.Rules, Items: []domain.AssetOrganizationItem{}, ExpectedRevisions: map[string]int64{}, Warnings: []string{}}
	if !domain.ValidID(in.BranchID) || len(in.AssetIDs) == 0 || len(in.AssetIDs) > domain.AssetOrganizationLimit {
		return out, domain.E("invalid_argument", "请选择1至2000份固定素材")
	}
	if e := in.Rules.Validate(); e != nil {
		return out, e
	}
	assets, metadata := map[string]domain.Row{}, map[string]domain.Row{}
	for _, a := range snap.Assets {
		assets[domain.String(a, "id")] = a
	}
	for _, m := range snap.AssetMetadata {
		metadata[domain.String(m, "assetId")] = m
	}
	seen, names := map[string]bool{}, map[string]bool{}
	changed := map[string]bool{}
	for i, id := range in.AssetIDs {
		if !domain.ValidID(id) || seen[id] {
			return out, domain.E("invalid_argument", "素材范围包含重复或无效身份")
		}
		seen[id] = true
		a, m := assets[id], metadata[id]
		if a == nil || m == nil {
			return out, domain.E("asset_not_found", "素材或资料不在当前项目，未应用任何更改")
		}
		before := decodeMetadataValue(m)
		after, fields, e := domain.ApplyAssetRules(before, in.Rules, i)
		if e != nil {
			return out, e
		}
		if names[after.DisplayName] {
			out.Warnings = append(out.Warnings, "多个原件将使用相同显示名，原件身份保持独立："+after.DisplayName)
		}
		names[after.DisplayName] = true
		item := domain.AssetOrganizationItem{AssetID: id, OriginalName: domain.String(a, "name"), MetadataID: domain.String(m, "id"), Revision: int64(domain.Number(m, "revision")), Before: before, After: after, ChangedFields: fields}
		out.Items = append(out.Items, item)
		out.ExpectedRevisions[item.MetadataID] = item.Revision
		if len(fields) > 0 {
			changed[id] = true
		}
	}
	if in.Rules.Collection.Mode != "keep" {
		var row domain.Row
		for _, c := range snap.Collections {
			if domain.String(c, "id") == in.Rules.Collection.ID {
				row = c
				break
			}
		}
		if row == nil || row["status"] != "active" {
			return out, domain.E("collection_not_available", "请选择当前方案中可用的素材集合")
		}
		def, e := collectionDefinition(row)
		if e != nil {
			return out, e
		}
		if def.MemberKind != "asset" {
			return out, domain.E("collection_member_kind", "不能把素材加入作品对象集合")
		}
		before := orderedCollectionIDs(def)
		after := append([]string{}, before...)
		present := stringSet(before)
		added, removed := []string{}, []string{}
		for _, id := range in.AssetIDs {
			if in.Rules.Collection.Mode == "add" && !present[id] {
				after = append(after, id)
				present[id] = true
				added = append(added, id)
				changed[id] = true
			} else if in.Rules.Collection.Mode == "remove" && present[id] {
				delete(present, id)
				removed = append(removed, id)
				changed[id] = true
			}
		}
		if in.Rules.Collection.Mode == "remove" {
			after = []string{}
			for _, id := range before {
				if present[id] {
					after = append(after, id)
				}
			}
		}
		if len(after) > domain.CollectionMemberLimit {
			return out, domain.E("collection_too_large", "整理后集合超过成员上限，整批未应用")
		}
		out.Collection = &domain.AssetCollectionChange{ID: domain.String(row, "id"), Name: def.Name, Revision: int64(domain.Number(row, "revision")), BeforeIDs: before, AfterIDs: after, AddedIDs: added, RemovedIDs: removed}
		out.ExpectedRevisions[out.Collection.ID] = out.Collection.Revision
	}
	out.ChangedCount = len(changed)
	out.NoChange = len(changed) == 0
	out.Digest = domain.AssetDigest(out)
	return out, nil
}
func stringSet(ids []string) map[string]bool {
	r := map[string]bool{}
	for _, id := range ids {
		r[id] = true
	}
	return r
}
func orderedCollectionIDs(d domain.CollectionDefinition) []string {
	p := stringSet(d.PinnedIDs)
	out := []string{}
	for _, id := range d.Order {
		if p[id] {
			out = append(out, id)
			delete(p, id)
		}
	}
	for _, id := range d.PinnedIDs {
		if p[id] {
			out = append(out, id)
			delete(p, id)
		}
	}
	return out
}
func (x *commandTx) scopedAssets(ids []string) error {
	want := stringSet(ids)
	if len(want) != len(ids) || len(x.c.Scope.AssetIDs) != len(ids) {
		return domain.E("scope_mismatch", "素材范围与冻结assetIds不一致")
	}
	for _, id := range x.c.Scope.AssetIDs {
		if !want[id] {
			return domain.E("scope_mismatch", "素材范围与冻结assetIds不一致")
		}
		delete(want, id)
	}
	if len(want) != 0 {
		return domain.E("scope_mismatch", "素材范围缺失")
	}
	return nil
}
func (x *commandTx) organizeAssets() error {
	r, e := payload(x.c, "assetIds", "rules", "digest")
	if e != nil {
		return e
	}
	var in domain.AssetOrganizationInput
	if e = strictValue(r["assetIds"], &in.AssetIDs); e != nil {
		return e
	}
	if e = strictValue(r["rules"], &in.Rules); e != nil {
		return e
	}
	in.BranchID = x.c.BranchID
	if e = x.scopedAssets(in.AssetIDs); e != nil {
		return e
	}
	snap, e := snapshot(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	preview, e := previewAssetOrganization(in, snap)
	if e != nil {
		return e
	}
	if preview.Digest != domain.String(r, "digest") {
		return domain.E("asset_metadata_preview_changed", "资料或集合已变化，请重新预览整批更改")
	}
	if preview.NoChange {
		return domain.E("no_change", "没有需要应用的资料或集合更改")
	}
	for _, item := range preview.Items {
		before, e := x.load("assetMetadata", item.MetadataID, true)
		if e != nil {
			return e
		}
		if e = x.patchAssetMetadata(before, item.After, item.ChangedFields); e != nil {
			return e
		}
	}
	if c := preview.Collection; c != nil {
		before, e := x.load("creativeCollection", c.ID, true)
		if e != nil {
			return e
		}
		if len(c.AddedIDs)+len(c.RemovedIDs) > 0 {
			if e = x.setAssetCollectionMembers(before, c.AfterIDs); e != nil {
				return e
			}
		}
	}
	b, _ := json.Marshal(preview)
	ids, _ := json.Marshal(preview.AssetIDs)
	_, e = x.tx.Exec(x.ctx, `INSERT INTO asset_organization_batches(command_id,workspace_id,project_id,branch_id,actor_id,asset_ids,preview) VALUES($1,$2,$3,$4,$5,$6,$7)`, x.c.CommandID, x.p.WorkspaceID, x.c.ProjectID, x.c.BranchID, x.p.UserID, ids, b)
	return e
}
func (x *commandTx) patchAssetMetadata(before domain.Row, after domain.AssetMetadataValues, fields []string) error {
	if len(fields) == 0 {
		return nil
	}
	patch := domain.Row{}
	writes := domain.DecodeRow(before["field_writes"])
	revision := int64(domain.Number(before, "revision")) + 1
	for _, f := range fields {
		switch f {
		case "displayName":
			patch["display_name"] = after.DisplayName
		case "tags":
			patch["tags"] = domain.DecodeRow(domain.Row{"v": after.Tags})["v"]
		case "purpose":
			patch["purpose"] = after.Purpose
		default:
			return domain.E("invalid_argument", "未知素材资料字段")
		}
		writes[f] = domain.Row{"revision": revision, "commandId": x.c.CommandID}
	}
	patch["field_writes"] = writes
	patch["updated_at"] = Now()
	return x.update("assetMetadata", before, patch)
}
func (x *commandTx) setAssetCollectionMembers(before domain.Row, ids []string) error {
	d, e := collectionDefinition(before)
	if e != nil {
		return e
	}
	if d.MemberKind != "asset" || before["status"] != "active" {
		return domain.E("collection_not_available", "当前素材集合不可编辑")
	}
	d.PinnedIDs = append([]string{}, ids...)
	d.Order = append([]string{}, ids...)
	return x.update("creativeCollection", before, domain.Row{"definition": domain.DecodeRow(d)})
}
func (x *commandTx) recordAssetCollectionWrites(before, after domain.Row) error {
	if after == nil {
		return nil
	}
	a, e := collectionDefinition(after)
	if e != nil {
		return e
	}
	if a.MemberKind != "asset" {
		return nil
	}
	old := []string{}
	if before != nil {
		b, e := collectionDefinition(before)
		if e != nil {
			return e
		}
		old = orderedCollectionIDs(b)
	}
	next := orderedCollectionIDs(a)
	oldSet, nextSet := stringSet(old), stringSet(next)
	all := stringSet(append(append([]string{}, old...), next...))
	// Relative ordering of surviving members detects actual reorder without marking
	// every member merely because an unrelated member was inserted or removed.
	commonOld, commonNext := []string{}, []string{}
	for _, id := range old {
		if nextSet[id] {
			commonOld = append(commonOld, id)
		}
	}
	for _, id := range next {
		if oldSet[id] {
			commonNext = append(commonNext, id)
		}
	}
	oldOrder, nextOrder := map[string]int{}, map[string]int{}
	for i, id := range commonOld {
		oldOrder[id] = i
	}
	for i, id := range commonNext {
		nextOrder[id] = i
	}
	ids := []string{}
	for id := range all {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if before != nil && oldSet[id] == nextSet[id] && oldOrder[id] == nextOrder[id] {
			continue
		}
		_, e = x.tx.Exec(x.ctx, `INSERT INTO collection_asset_member_versions(collection_id,asset_id,command_id,present) VALUES($1,$2,$3,$4) ON CONFLICT(collection_id,asset_id) DO UPDATE SET generation=collection_asset_member_versions.generation+1,command_id=EXCLUDED.command_id,present=EXCLUDED.present`, after["id"], id, x.c.CommandID, nextSet[id])
		if e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) AssetOrganizationReceipt(ctx context.Context, p Principal, project, id string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "提交身份无效")
	}
	var result []byte
	var kind, actor, branch string
	e := s.Pool.QueryRow(ctx, `SELECT result,type,actor_id::text,branch_id::text FROM commands WHERE id=$1 AND project_id=$2 AND workspace_id=$3 AND actor_id=$4 AND type IN ('assetMetadata.organize','assetMetadata.undo')`, id, project, p.WorkspaceID, p.UserID).Scan(&result, &kind, &actor, &branch)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "暂未查询到本人原批次回执；这不表示请求未执行")
	}
	if e != nil {
		return nil, e
	}
	var value domain.Row
	if e = json.Unmarshal(result, &value); e != nil {
		return nil, e
	}
	return domain.Row{"commandId": id, "type": kind, "actorId": actor, "branchId": branch, "result": value}, nil
}
func (s *Store) AssetOrganizationHistory(ctx context.Context, p Principal, project, cursor string) (domain.Row, error) {
	if e := s.CheckProject(ctx, p, project); e != nil {
		return nil, e
	}
	before := time.Now().Add(time.Hour)
	id := "ffffffff-ffff-ffff-ffff-ffffffffffff"
	if cursor != "" {
		var c struct {
			At time.Time `json:"at"`
			ID string    `json:"id"`
		}
		if json.Unmarshal([]byte(cursor), &c) != nil || c.At.IsZero() || !domain.ValidID(c.ID) {
			return nil, domain.E("invalid_argument", "历史游标无效")
		}
		before, id = c.At, c.ID
	}
	rr, e := rows(ctx, s.Pool, `SELECT jsonb_build_object('commandId',b.command_id,'projectId',b.project_id,'branchId',b.branch_id,'actorId',b.actor_id,'assetIds',b.asset_ids,'createdAt',b.created_at,'undoneBy',c.undone_by,'preview',b.preview) FROM asset_organization_batches b JOIN commands c ON c.id=b.command_id WHERE b.project_id=$1 AND b.workspace_id=$2 AND (b.created_at,b.command_id)<($3,$4::uuid) ORDER BY b.created_at DESC,b.command_id DESC LIMIT 51`, project, p.WorkspaceID, before, id)
	if e != nil {
		return nil, e
	}
	if rr == nil {
		rr = []domain.Row{}
	}
	var next any
	if len(rr) > 50 {
		rr = rr[:50]
		last := rr[49]
		b, _ := json.Marshal(domain.Row{"at": last["createdAt"], "id": last["commandId"]})
		next = string(b)
	}
	return domain.Row{"items": rr, "nextCursor": next}, nil
}
