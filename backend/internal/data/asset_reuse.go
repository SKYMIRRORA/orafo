package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type AssetReuseInput struct {
	RequestID       string `json:"requestId"`
	TargetProjectID string `json:"targetProjectId"`
	TargetBranchID  string `json:"targetBranchId"`
}
type AssetReuseReceipt struct {
	RequestID       string    `json:"requestId"`
	SourceAssetID   string    `json:"sourceAssetId"`
	SourceProjectID string    `json:"sourceProjectId"`
	TargetProjectID string    `json:"targetProjectId"`
	TargetBranchID  string    `json:"targetBranchId"`
	AssetID         string    `json:"assetId"`
	TakeID          string    `json:"takeId"`
	EntityID        string    `json:"entityId"`
	RegisteredBytes int64     `json:"registeredBytes"`
	State           string    `json:"state"`
	CreatedAt       time.Time `json:"createdAt"`
}

// AssetReuseSourcePin is internal proof data, never an HTTP response. Resolve
// verifies its actual bytes before this pin is rechecked under database locks.
type AssetReuseSourcePin struct {
	ID, ProjectID, Name, MIME, SHA256, StorageKey string
	Size                                          int64
	Width, Height                                 int
	DurationMS                                    int64
	Metadata                                      domain.Row
}

func AssetReuseValidate(in AssetReuseInput, source string) error {
	for _, id := range []string{in.RequestID, in.TargetProjectID, in.TargetBranchID, source} {
		if !domain.ValidProjectRecipeID(id) {
			return domain.E("invalid_argument", "复用需要固定原件、目标工程、分支与请求UUID")
		}
	}
	return nil
}
func reuseID(p Principal, request, kind string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:asset-reuse:"+p.WorkspaceID+":"+p.UserID+":"+request+":"+kind)).String()
}
func reusePin(row domain.Row) (AssetReuseSourcePin, error) {
	pin := AssetReuseSourcePin{ID: domain.String(row, "id"), ProjectID: domain.String(row, "project_id"), Name: domain.String(row, "name"), MIME: domain.String(row, "mime_type"), SHA256: domain.String(row, "sha256"), StorageKey: domain.String(row, "storage_key"), Size: int64(domain.Number(row, "size")), Width: int(domain.Number(row, "width")), Height: int(domain.Number(row, "height")), DurationMS: int64(domain.Number(row, "duration_ms")), Metadata: domain.DecodeRow(row["metadata"])}
	if !domain.ValidID(pin.ID) || !domain.ValidID(pin.ProjectID) || pin.Size < 1 || len(pin.SHA256) != 64 || pin.StorageKey == "" {
		return pin, domain.E("asset_reuse_unverifiable", "原件登记信息不完整，不能复用")
	}
	return pin, nil
}
func (s *Store) AssetReuseSource(ctx context.Context, p Principal, id string) (AssetReuseSourcePin, error) {
	row, e := s.Asset(ctx, p, id)
	if e != nil {
		return AssetReuseSourcePin{}, e
	}
	return reusePin(row)
}
func (s *Store) AssetReuseReceipt(ctx context.Context, p Principal, id string) (AssetReuseReceipt, error) {
	var out AssetReuseReceipt
	if !domain.ValidProjectRecipeID(id) {
		return out, domain.E("invalid_argument", "复用请求身份无效")
	}
	e := s.Pool.QueryRow(ctx, `SELECT r.request_id,r.source_asset_id,r.source_project_id,r.target_project_id,r.target_branch_id,r.asset_id,r.take_id,r.entity_id,r.registered_bytes,r.created_at FROM asset_reuse_receipts r JOIN memberships m ON m.workspace_id=r.workspace_id AND m.user_id=r.actor_id AND m.disabled_at IS NULL WHERE r.workspace_id=$1 AND r.actor_id=$2 AND r.request_id=$3`, p.WorkspaceID, p.UserID, id).Scan(&out.RequestID, &out.SourceAssetID, &out.SourceProjectID, &out.TargetProjectID, &out.TargetBranchID, &out.AssetID, &out.TakeID, &out.EntityID, &out.RegisteredBytes, &out.CreatedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "原复用回执不存在或无权查看")
	}
	out.State = "applied"
	return out, e
}
func MatchAssetReuseReceipt(out AssetReuseReceipt, source string, in AssetReuseInput) error {
	if out.SourceAssetID != source || out.TargetProjectID != in.TargetProjectID || out.TargetBranchID != in.TargetBranchID || out.RequestID != in.RequestID {
		return domain.E("idempotency_conflict", "同一复用请求不能更换原件或目标")
	}
	return nil
}
func assetReuseCommand(p Principal, pin AssetReuseSourcePin, in AssetReuseInput) domain.Command {
	assetID, takeID, entityID := reuseID(p, in.RequestID, "asset"), reuseID(p, in.RequestID, "take"), reuseID(p, in.RequestID, "entity")
	source := domain.Row{"kind": "cross_project_reuse", "sourceAssetId": pin.ID, "sourceProjectId": pin.ProjectID, "sourceSHA256": pin.SHA256, "requestId": in.RequestID}
	meta := domain.Row{}
	for k, v := range pin.Metadata {
		meta[k] = v
	}
	meta["reuseSource"] = source
	body, _ := json.Marshal(domain.Row{"asset": domain.Row{"id": assetID, "name": pin.Name, "mime_type": pin.MIME, "size": pin.Size, "sha256": pin.SHA256, "storage_key": pin.StorageKey, "width": pin.Width, "height": pin.Height, "duration_ms": pin.DurationMS, "metadata": meta}, "entity": domain.Row{"id": entityID, "type": "reference", "title": pin.Name, "properties": domain.Row{"reuseSource": source}}, "take": domain.Row{"id": takeID, "entity_id": entityID, "asset_id": assetID, "label": pin.Name, "status": "candidate", "selected": false, "provenance": source}})
	return domain.Command{CommandID: reuseID(p, in.RequestID, "command"), Type: "asset.import", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: in.TargetProjectID, BranchID: in.TargetBranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{entityID}}, ExpectedRevisions: map[string]int64{}, Payload: body, CorrelationID: in.RequestID}
}
func (s *Store) ReuseAsset(ctx context.Context, p Principal, pin AssetReuseSourcePin, in AssetReuseInput) (AssetReuseReceipt, error) {
	if e := AssetReuseValidate(in, pin.ID); e != nil {
		return AssetReuseReceipt{}, e
	}
	if !CanEdit(p) {
		return AssetReuseReceipt{}, domain.E("forbidden", "需要目标工程的编辑权限")
	}
	if old, e := s.AssetReuseReceipt(ctx, p, in.RequestID); e == nil {
		return old, MatchAssetReuseReceipt(old, pin.ID, in)
	} else {
		var de *domain.Error
		if !errors.As(e, &de) || de.Code != "not_found" {
			return old, e
		}
	}
	if pin.ProjectID == in.TargetProjectID {
		return AssetReuseReceipt{}, domain.E("invalid_argument", "请选择另一个活动工程复用原件")
	}
	command := assetReuseCommand(p, pin, in)
	if _, e := s.execute(ctx, p, command, &assetReuseBridge{pin: pin, in: in}); e != nil {
		return AssetReuseReceipt{}, e
	}
	return s.AssetReuseReceipt(ctx, p, in.RequestID)
}

type assetReuseBridge struct {
	pin AssetReuseSourcePin
	in  AssetReuseInput
	use domain.AssetUseRecord
}

func (b *assetReuseBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "orafo.assetReuse:"+p.WorkspaceID+":"+p.UserID+":"+b.in.RequestID); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "orafo.upload:workspace:"+p.WorkspaceID); e != nil {
		return e
	}
	ids := []string{b.pin.ProjectID, b.in.TargetProjectID}
	sort.Strings(ids)
	for _, id := range ids {
		var found string
		if e := tx.QueryRow(ctx, `SELECT id FROM projects WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, id, p.WorkspaceID).Scan(&found); e != nil {
			if errors.Is(e, pgx.ErrNoRows) {
				return domain.E("not_found", "源或目标工程不存在或无权访问")
			}
			return e
		}
	}
	return nil
}
func (b *assetReuseBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	if domain.String(project, "status") != "active" {
		return domain.E("project_archived", "复用目标必须是活动工程")
	}
	var raw []byte
	if e := tx.QueryRow(ctx, `SELECT to_jsonb(a) FROM assets a WHERE a.id=$1 AND a.workspace_id=$2 FOR UPDATE`, b.pin.ID, p.WorkspaceID).Scan(&raw); e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return domain.E("not_found", "原件不存在或无权访问")
		}
		return e
	}
	var row domain.Row
	if e := json.Unmarshal(raw, &row); e != nil {
		return e
	}
	actual, e := reusePin(row)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(actual, b.pin) {
		return domain.E("asset_reuse_unverifiable", "原件身份或登记内容已变化，未创建复用")
	}
	var trashed bool
	if e = tx.QueryRow(ctx, `SELECT COALESCE((SELECT trashed FROM asset_trash WHERE asset_id=$1 AND workspace_id=$2),false)`, b.pin.ID, p.WorkspaceID).Scan(&trashed); e != nil {
		return e
	}
	if trashed {
		return domain.E("asset_trashed", "原件已在回收站，恢复后才能复用")
	}
	use, e := LoadAssetUseRecords(ctx, tx, p, b.pin.ProjectID, []domain.AssetUseIdentity{{AssetID: b.pin.ID, SHA256: b.pin.SHA256, Size: b.pin.Size}}, true)
	if e != nil {
		return e
	}
	b.use = use[0]
	usage, e := capacityUsageTx(ctx, tx, p.WorkspaceID)
	if e != nil {
		return e
	}
	if usage.StorageUsedBytes > usage.StorageBytesEffective || usage.StorageReservedBytes > usage.StorageBytesEffective-usage.StorageUsedBytes || b.pin.Size > usage.StorageBytesEffective-usage.StorageUsedBytes-usage.StorageReservedBytes {
		return domain.E("storage_quota_exceeded", "复用会新增完整原件登记占用，当前工作室可用空间不足")
	}
	expected := assetReuseCommand(p, b.pin, b.in)
	if !reflect.DeepEqual(expected, c) {
		return domain.E("asset_reuse_unverifiable", "复用命令不符合固定范围")
	}
	return nil
}
func (b *assetReuseBridge) prepare(x *commandTx) {}
func (b *assetReuseBridge) verifyChanges(x *commandTx) error {
	want := map[string]string{"entity": reuseID(x.p, b.in.RequestID, "entity"), "asset": reuseID(x.p, b.in.RequestID, "asset"), "take": reuseID(x.p, b.in.RequestID, "take")}
	seen := map[string]bool{}
	for _, change := range x.changes {
		if change.Before != nil {
			return domain.E("asset_reuse_unverifiable", "复用不得改写现有作品")
		}
		if id, ok := want[change.ResourceType]; ok {
			if change.ResourceID != id || seen[change.ResourceType] {
				return domain.E("asset_reuse_unverifiable", "复用对象身份不符")
			}
			seen[change.ResourceType] = true
			continue
		}
		if change.ResourceType != "boardItem" && change.ResourceType != "assetMetadata" {
			return domain.E("asset_reuse_unverifiable", "复用超出固定对象范围")
		}
	}
	if len(x.changes) != 5 || len(seen) != 3 {
		return domain.E("asset_reuse_unverifiable", "复用对象不完整")
	}
	return b.copyUseRecord(x)
}

// Only the trigger-created head belonging to this command's new target may be
// populated. Source restrictions are copied, never turned into fresh approval.
func (b *assetReuseBridge) copyUseRecord(x *commandTx) error {
	if b.use.RegisteredBy == "" && len(b.use.SourceAudit) == 0 {
		return nil
	}
	now, e := AssetUseDatabaseTime(x.ctx, x.tx)
	if e != nil {
		return e
	}
	stamp := now.UTC().Format(time.RFC3339Nano)
	body, _ := json.Marshal(b.use.Values)
	audit, _ := json.Marshal(b.use.SourceAudit)
	var actor, registeredAt any
	pending := b.use.RegisteredBy != ""
	if pending {
		actor = x.p.UserID
		registeredAt = stamp
	}
	var raw []byte
	e = x.tx.QueryRow(x.ctx, `UPDATE asset_use_records r SET body=$1,values_digest=$2,registered_by=$3,registered_at=$4,updated_at=$11,valid_from_utc=$5,expires_at_utc=$6,source_audit=$7,imported_pending=$12 WHERE asset_id=$8 AND project_id=$9 AND workspace_id=$10 AND revision=1 AND registered_by IS NULL AND values_digest='' AND source_audit='[]'::jsonb RETURNING to_jsonb(r)`, body, b.use.ValuesDigest, actor, registeredAt, b.use.ValidFromUTC, b.use.ExpiresAtUTC, audit, reuseID(x.p, b.in.RequestID, "asset"), x.c.ProjectID, x.p.WorkspaceID, stamp, pending).Scan(&raw)
	if e != nil {
		return e
	}
	var after domain.Row
	if e = json.Unmarshal(raw, &after); e != nil {
		return e
	}
	record, e := assetUseRecord(after)
	if e != nil {
		return e
	}
	if e = x.record("assetUseRecord", nil, after, []string{"body", "source_audit", "registered_by", "registered_at", "imported_pending"}); e != nil {
		return e
	}
	snapshot, _ := json.Marshal(record)
	_, e = x.tx.Exec(x.ctx, `INSERT INTO asset_use_record_events(id,workspace_id,project_id,record_id,revision,command_id,actor_id,reason,record,created_at) VALUES($1,$2,$3,$4,1,$5,$6,$7,$8,$9)`, domain.ID(), x.p.WorkspaceID, x.c.ProjectID, record.ID, x.c.CommandID, x.p.UserID, "跨工程复用来源声明，保留原限制并等待目标工程确认", snapshot, now)
	return e
}
func (b *assetReuseBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	sourceUse, _ := json.Marshal(b.use)
	_, e := tx.Exec(ctx, `INSERT INTO asset_reuse_receipts(workspace_id,actor_id,request_id,source_asset_id,source_project_id,target_project_id,target_branch_id,asset_id,take_id,entity_id,command_id,registered_bytes,source_use_record_id,source_use_revision,source_use_digest,source_use_record) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16)`, p.WorkspaceID, p.UserID, b.in.RequestID, b.pin.ID, b.pin.ProjectID, b.in.TargetProjectID, b.in.TargetBranchID, reuseID(p, b.in.RequestID, "asset"), reuseID(p, b.in.RequestID, "take"), reuseID(p, b.in.RequestID, "entity"), c.CommandID, b.pin.Size, b.use.ID, b.use.Revision, b.use.ValuesDigest, sourceUse)
	return e
}
