package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

func (s *Store) AssetOrganizationUndoPreview(ctx context.Context, p Principal, project, branch, id string) (domain.AssetOrganizationUndoPreview, error) {
	var out domain.AssetOrganizationUndoPreview
	if !CanEdit(p) {
		return out, domain.E("forbidden", "当前权限只能查看批次历史")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	snap, e := snapshot(ctx, tx, project, branch)
	if e != nil {
		return out, e
	}
	if snap.Project.Status == "archived" {
		return out, domain.E("project_archived", "归档项目不可撤销资料更改")
	}
	out, e = assetUndoPreview(ctx, tx, p, project, branch, id, snap)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func assetUndoPreview(ctx context.Context, q querier, p Principal, project, branch, id string, snap domain.Snapshot) (domain.AssetOrganizationUndoPreview, error) {
	out := domain.AssetOrganizationUndoPreview{CommandID: id, BranchID: branch, AssetIDs: []string{}, Items: []domain.AssetOrganizationItem{}, Conflicts: []domain.AssetOrganizationConflict{}, ExpectedRevisions: map[string]int64{}}
	if !domain.ValidID(id) {
		return out, domain.E("invalid_argument", "原批次身份无效")
	}
	var b []byte
	var actor, originalBranch string
	var undone *string
	e := q.QueryRow(ctx, `SELECT b.preview,b.actor_id::text,b.branch_id::text,c.undone_by::text FROM asset_organization_batches b JOIN commands c ON c.id=b.command_id WHERE b.command_id=$1 AND b.project_id=$2 AND b.workspace_id=$3`, id, project, p.WorkspaceID).Scan(&b, &actor, &originalBranch, &undone)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "此项目不存在该素材批次")
	}
	if e != nil {
		return out, e
	}
	if actor != p.UserID {
		return out, domain.E("forbidden", "只能撤销本人整理批次")
	}
	if originalBranch != branch {
		return out, domain.E("scope_mismatch", "请使用原批次所属方案核对集合撤销")
	}
	var original domain.AssetOrganizationPreview
	if e = json.Unmarshal(b, &original); e != nil {
		return out, e
	}
	out.AssetIDs = append([]string{}, original.AssetIDs...)
	conflict := func(asset, collection, field, reason string) {
		out.Conflicts = append(out.Conflicts, domain.AssetOrganizationConflict{AssetID: asset, CollectionID: collection, Field: field, Reason: reason})
	}
	if undone != nil {
		conflict("", "", "batch", "此批次已经撤销")
	}
	metadata := map[string]domain.Row{}
	for _, m := range snap.AssetMetadata {
		metadata[domain.String(m, "id")] = m
	}
	for _, item := range original.Items {
		if len(item.ChangedFields) == 0 {
			continue
		}
		current := metadata[item.MetadataID]
		if current == nil {
			conflict(item.AssetID, "", "metadata", "素材资料已不存在")
			continue
		}
		values := decodeMetadataValue(current)
		after := values
		after.Tags = append([]string{}, values.Tags...)
		writes := domain.DecodeRow(current["fieldWrites"])
		for _, field := range item.ChangedFields {
			w := domain.DecodeRow(writes[field])
			if domain.String(w, "commandId") != id {
				conflict(item.AssetID, "", field, "本批次后此字段被修改；即使改回相同文字也不可直接撤销")
			}
			switch field {
			case "displayName":
				if values.DisplayName != item.After.DisplayName {
					conflict(item.AssetID, "", field, "当前名称与批次写入结果不一致")
				}
				after.DisplayName = item.Before.DisplayName
			case "tags":
				if !reflect.DeepEqual(values.Tags, item.After.Tags) {
					conflict(item.AssetID, "", field, "当前标签与批次写入结果不一致")
				}
				after.Tags = append([]string{}, item.Before.Tags...)
			case "purpose":
				if values.Purpose != item.After.Purpose {
					conflict(item.AssetID, "", field, "当前用途与批次写入结果不一致")
				}
				after.Purpose = item.Before.Purpose
			}
		}
		out.ExpectedRevisions[item.MetadataID] = int64(domain.Number(current, "revision"))
		out.Items = append(out.Items, domain.AssetOrganizationItem{AssetID: item.AssetID, OriginalName: item.OriginalName, MetadataID: item.MetadataID, Revision: int64(domain.Number(current, "revision")), Before: values, After: after, ChangedFields: append([]string{}, item.ChangedFields...)})
	}
	if c := original.Collection; c != nil && len(c.AddedIDs)+len(c.RemovedIDs) > 0 {
		var current domain.Row
		for _, r := range snap.Collections {
			if domain.String(r, "id") == c.ID {
				current = r
				break
			}
		}
		if current == nil || current["status"] != "active" {
			conflict("", c.ID, "members", "原素材集合不存在或已归档")
		} else {
			def, e := collectionDefinition(current)
			if e != nil {
				return out, e
			}
			if def.MemberKind != "asset" {
				conflict("", c.ID, "memberKind", "集合成员类型已改变")
			} else {
				before := orderedCollectionIDs(def)
				present := stringSet(before)
				for _, asset := range append(append([]string{}, c.AddedIDs...), c.RemovedIDs...) {
					var last string
					var exists bool
					e := q.QueryRow(ctx, `SELECT command_id::text,present FROM collection_asset_member_versions WHERE collection_id=$1 AND asset_id=$2`, c.ID, asset).Scan(&last, &exists)
					if e != nil && !errors.Is(e, pgx.ErrNoRows) {
						return out, e
					}
					if e != nil || last != id || exists != present[asset] {
						conflict(asset, c.ID, "members", "本批次后该成员被修改，整批暂不可撤销")
					}
				}
				after := []string{}
				remove := stringSet(c.AddedIDs)
				for _, asset := range before {
					if !remove[asset] {
						after = append(after, asset)
					}
				}
				// Restore removed members beside their surviving original neighbors, retaining
				// every unrelated new member. Reversed anchors are an explicit order conflict.
				for _, asset := range c.BeforeIDs {
					if !stringSet(c.RemovedIDs)[asset] {
						continue
					}
					if present[asset] {
						conflict(asset, c.ID, "members", "待恢复成员已经重新加入")
						continue
					}
					index := indexOf(c.BeforeIDs, asset)
					prev, next := "", ""
					for j := index - 1; j >= 0; j-- {
						if indexOf(after, c.BeforeIDs[j]) >= 0 {
							prev = c.BeforeIDs[j]
							break
						}
					}
					for j := index + 1; j < len(c.BeforeIDs); j++ {
						if indexOf(after, c.BeforeIDs[j]) >= 0 {
							next = c.BeforeIDs[j]
							break
						}
					}
					pi, ni := indexOf(after, prev), indexOf(after, next)
					if pi >= 0 && ni >= 0 && pi >= ni {
						conflict(asset, c.ID, "order", "原成员前后位置已被重排，请重新核对")
						continue
					}
					pos := len(after)
					if ni >= 0 {
						pos = ni
					} else if pi >= 0 {
						pos = pi + 1
					}
					after = append(after, "")
					copy(after[pos+1:], after[pos:])
					after[pos] = asset
				}
				if len(after) > domain.CollectionMemberLimit {
					conflict("", c.ID, "members", "撤销后集合将超过成员上限")
				}
				out.Collection = &domain.AssetCollectionChange{ID: c.ID, Name: def.Name, Revision: int64(domain.Number(current, "revision")), BeforeIDs: before, AfterIDs: after, AddedIDs: append([]string{}, c.RemovedIDs...), RemovedIDs: append([]string{}, c.AddedIDs...)}
				out.ExpectedRevisions[c.ID] = out.Collection.Revision
			}
		}
	}
	out.CanUndo = len(out.Conflicts) == 0
	out.Digest = domain.AssetDigest(out)
	return out, nil
}
func indexOf(ids []string, id string) int {
	for i, v := range ids {
		if v == id {
			return i
		}
	}
	return -1
}
func (x *commandTx) undoAssetOrganization() error {
	r, e := payload(x.c, "batchCommandId", "digest")
	if e != nil {
		return e
	}
	id := domain.String(r, "batchCommandId")
	snap, e := snapshot(x.ctx, x.tx, x.c.ProjectID, x.c.BranchID)
	if e != nil {
		return e
	}
	preview, e := assetUndoPreview(x.ctx, x.tx, x.p, x.c.ProjectID, x.c.BranchID, id, snap)
	if e != nil {
		return e
	}
	if !preview.CanUndo {
		return &domain.Error{Code: "asset_metadata_undo_conflict", Message: "本批次的字段或成员已有后续变化，整批未撤销", Details: preview.Conflicts}
	}
	if preview.Digest != domain.String(r, "digest") {
		return domain.E("asset_metadata_preview_changed", "撤销预览已变化，请重新核对")
	}
	if e = x.scopedAssets(preview.AssetIDs); e != nil {
		return e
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
		if e = x.setAssetCollectionMembers(before, c.AfterIDs); e != nil {
			return e
		}
	}
	_, e = x.tx.Exec(x.ctx, `UPDATE commands SET undone_by=$2 WHERE id=$1 AND project_id=$3 AND undone_by IS NULL`, id, x.c.CommandID, x.c.ProjectID)
	return e
}
