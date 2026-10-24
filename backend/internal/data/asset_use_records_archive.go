package data

import (
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

func assetUseArchiveRows(rr []domain.AssetUseRecord) []domain.Row {
	out := make([]domain.Row, 0, len(rr))
	for _, r := range rr {
		out = append(out, domain.DecodeRow(r))
	}
	return out
}
func validateAssetUseArchive(v domain.Snapshot, kinds map[string]string) error {
	assets := map[string]domain.Row{}
	for _, a := range v.Assets {
		assets[domain.String(a, "id")] = a
	}
	seen := map[string]bool{}
	for _, r := range v.AssetUseRecords {
		if e := validateStoredAssetUse(r); e != nil {
			return domain.E("invalid_archive", "使用记录身份、类型或校验值无效")
		}
		a, ok := assets[r.AssetID]
		if !ok || seen[r.AssetID] || kinds[r.AssetID] != "asset" || domain.String(a, "sha256") != r.SHA256 || int64(domain.Number(a, "size")) != r.Size || r.ProjectID != v.Project.ID || r.WorkspaceID != v.Project.WorkspaceID {
			return domain.E("invalid_archive", "使用记录必须指向包内准确原件，不能跨范围或重复")
		}
		seen[r.AssetID] = true
	}
	return nil
}

// This is an explicit typed projection. Historical namespaces and statements
// never pass through remapArchive's generic reference walker.
func (x *commandTx) importAssetUseRecords(v domain.Snapshot, ids map[string]string, archiveHash string) error {
	byAsset := map[string]domain.AssetUseRecord{}
	for _, r := range v.AssetUseRecords {
		byAsset[r.AssetID] = r
	}
	now, e := AssetUseDatabaseTime(x.ctx, x.tx)
	if e != nil {
		return e
	}
	stamp := now.UTC().Format(time.RFC3339Nano)
	for _, a := range v.Assets {
		oldID := domain.String(a, "id")
		r, has := byAsset[oldID]
		if origin, err := archiveForeignOrigin(a); err != nil {
			return err
		} else if origin != nil && !origin.Imported {
			r = origin.AssetUseRecord
		}
		row := domain.Row{"asset_id": ids[oldID], "sha256": a["sha256"], "size": a["size"]}
		if has {
			if len(r.SourceAudit) >= 50 {
				return domain.E("archive_limit", "使用记录来源链超过 50 项；未丢弃历史来源")
			}
			audit := append([]domain.AssetUseSourceAudit{}, r.SourceAudit...)
			audit = append(audit, domain.AssetUseSourceAudit{SourceWorkspaceID: r.WorkspaceID, SourceProjectID: r.ProjectID, SourceAssetID: r.AssetID, SourceRecordID: r.ID, SourceRevision: r.Revision, SourceSHA256: r.SHA256, SourceSize: r.Size, SourceValuesDigest: r.ValuesDigest, SourceRegisteredBy: r.RegisteredBy, SourceRegisteredAt: r.RegisteredAt, ArchiveSHA256: archiveHash, ImportedBy: x.p.UserID, ImportedAt: stamp})
			row["id"] = ids[r.ID]
			row["source_audit"] = audit
			row["body"] = domain.DecodeRow(r.Values)
			row["values_digest"] = r.ValuesDigest
			row["valid_from_utc"], row["expires_at_utc"] = domain.AssetUseNormalizedTimes(r.Values)
			if r.RegisteredBy != "" {
				row["registered_by"] = x.p.UserID
				row["registered_at"] = stamp
				row["imported_pending"] = true
			}
		}
		if e = x.restoreImportedAssetUseHead(row, stamp); e != nil {
			return e
		}
		if has && r.RegisteredBy != "" {
			saved, e := one(x.ctx, x.tx, "asset_use_records", domain.String(row, "id"), x.c.ProjectID, false)
			if e != nil {
				return e
			}
			record, e := assetUseRecord(saved)
			if e != nil {
				return e
			}
			b, _ := json.Marshal(record)
			if _, e = x.tx.Exec(x.ctx, `INSERT INTO asset_use_record_events(id,workspace_id,project_id,record_id,revision,command_id,actor_id,reason,record,created_at) VALUES($1,$2,$3,$4,1,$5,$6,$7,$8,$9)`, domain.ID(), x.p.WorkspaceID, x.c.ProjectID, record.ID, x.c.CommandID, x.p.UserID, "从工程包导入来源记录，尚待本工作区核对", b, now); e != nil {
				return e
			}
		}
	}
	return nil
}

// Only a brand-new imported project's trigger-created unregistered head can be
// replaced. There is no route for this operation and no old-project mutation.
func (x *commandTx) restoreImportedAssetUseHead(row domain.Row, stamp string) error {
	if x.c.Type != "project.import" {
		return domain.E("invalid_archive", "来源记录只能在原子项目导入中映射")
	}
	asset := domain.String(row, "asset_id")
	if _, ok := row["body"]; !ok {
		return nil
	} // Legacy archive keeps the exact unknown trigger head.
	var actor any
	if v := domain.String(row, "registered_by"); v != "" {
		actor = v
	}
	var at any
	if actor != nil {
		at = stamp
	}
	body, _ := json.Marshal(row["body"])
	audit, _ := json.Marshal(row["source_audit"])
	pending, _ := row["imported_pending"].(bool)
	var raw []byte
	e := x.tx.QueryRow(x.ctx, `UPDATE asset_use_records r SET id=$1,body=$2,values_digest=$3,registered_by=$4,registered_at=$5,updated_at=$6,valid_from_utc=$7,expires_at_utc=$8,source_audit=$9,imported_pending=$10 WHERE r.asset_id=$11 AND r.project_id=$12 AND r.workspace_id=$13 AND r.sha256=$14 AND r.size=$15 AND r.revision=1 AND r.registered_by IS NULL AND r.values_digest='' AND r.source_audit='[]'::jsonb AND NOT EXISTS(SELECT 1 FROM asset_use_record_events e WHERE e.record_id=r.id) RETURNING to_jsonb(r)`, row["id"], body, row["values_digest"], actor, at, stamp, row["valid_from_utc"], row["expires_at_utc"], audit, pending, asset, x.c.ProjectID, x.p.WorkspaceID, row["sha256"], row["size"]).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("invalid_archive", "新导入原件的未登记记录已经变化，未覆盖")
	}
	if e != nil {
		return e
	}
	var after domain.Row
	if e = json.Unmarshal(raw, &after); e != nil {
		return e
	}
	if _, e = assetUseRecord(after); e != nil {
		return e
	}
	return x.record("assetUseRecord", nil, after, []string{"body", "source_audit", "registered_by", "registered_at"})
}
