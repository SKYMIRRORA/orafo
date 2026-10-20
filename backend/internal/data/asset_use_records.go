package data

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"math"
	"orafo/internal/domain"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

func init() {
	tableNames["assetUseRecord"] = "asset_use_records"
	tableNames["deliveryUseDecision"] = "delivery_use_decisions"
}
func AssetUseDatabaseTime(ctx context.Context, q querier) (time.Time, error) {
	var t time.Time
	e := q.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&t)
	return t, e
}
func assetUseRecord(row domain.Row) (domain.AssetUseRecord, error) {
	var r domain.AssetUseRecord
	v := API(row)
	v["values"] = row["body"]
	delete(v, "body")
	for _, k := range []string{"registeredBy", "registeredAt"} {
		if v[k] == nil {
			v[k] = ""
		}
	}
	b, e := json.Marshal(v)
	if e != nil {
		return r, e
	}
	if e = json.Unmarshal(b, &r); e != nil {
		return r, domain.E("asset_use_unavailable", "素材使用记录无法读取")
	}
	if r.SourceAudit == nil {
		r.SourceAudit = []domain.AssetUseSourceAudit{}
	}
	digest := domain.AssetUseValuesDigest(r.Values)
	if r.ValuesDigest == "" && r.RegisteredBy == "" && r.Revision == 1 && digest == domain.AssetUseValuesDigest(domain.UnknownAssetUseValues()) {
		r.ValuesDigest = digest
	}
	if e = validateStoredAssetUse(r); e != nil {
		return r, e
	}
	return r, nil
}
func validUseRecordUUID(v string) bool { return len(v) == 36 && domain.ValidID(v) }

func validateStoredAssetUse(r domain.AssetUseRecord) error {
	if !validUseRecordUUID(r.ID) || !validUseRecordUUID(r.WorkspaceID) || !validUseRecordUUID(r.ProjectID) || !validUseRecordUUID(r.AssetID) || !domain.ValidSHA256(r.SHA256) || r.Size <= 0 || r.Revision < 1 || r.ValuesDigest != domain.AssetUseValuesDigest(r.Values) || domain.ValidateAssetUseValues(r.Values) != nil || len(r.SourceAudit) > 50 {
		return domain.E("asset_use_unavailable", "素材使用记录身份或校验值损坏")
	}
	a, b := domain.AssetUseNormalizedTimes(r.Values)
	if a != r.ValidFromUTC || b != r.ExpiresAtUTC {
		return domain.E("asset_use_unavailable", "素材使用记录的规范时间不一致")
	}
	if (r.RegisteredBy == "") != (r.RegisteredAt == "") {
		return domain.E("asset_use_unavailable", "素材使用记录的登记身份不完整")
	}
	if r.RegisteredBy != "" && !validUseRecordUUID(r.RegisteredBy) {
		return domain.E("asset_use_unavailable", "素材使用记录的登记人无效")
	}
	if r.RegisteredBy == "" && (r.Revision != 1 || r.ValuesDigest != domain.AssetUseValuesDigest(domain.UnknownAssetUseValues()) || r.ImportedPending) {
		return domain.E("asset_use_unavailable", "未登记记录不能包含人工使用条件")
	}
	if r.UpdatedAt == "" {
		return domain.E("asset_use_unavailable", "使用记录更新时间缺失")
	}
	for _, stamp := range []string{r.RegisteredAt, r.UpdatedAt} {
		if stamp != "" {
			if _, e := time.Parse(time.RFC3339Nano, stamp); e != nil {
				return domain.E("asset_use_unavailable", "使用记录时间无效")
			}
		}
	}
	for _, a := range r.SourceAudit {
		if !validUseRecordUUID(a.SourceWorkspaceID) || !validUseRecordUUID(a.SourceProjectID) || !validUseRecordUUID(a.SourceAssetID) || !validUseRecordUUID(a.SourceRecordID) || !validUseRecordUUID(a.ImportedBy) || a.SourceRevision < 1 || a.SourceSize <= 0 || !domain.ValidSHA256(a.SourceSHA256) || !domain.ValidSHA256(a.SourceValuesDigest) || !domain.ValidSHA256(a.ArchiveSHA256) || (a.SourceRegisteredBy != "" && !validUseRecordUUID(a.SourceRegisteredBy)) || (a.SourceRegisteredBy == "") != (a.SourceRegisteredAt == "") {
			return domain.E("asset_use_unavailable", "使用记录来源审计身份无效")
		}
		if a.ImportedAt == "" {
			return domain.E("asset_use_unavailable", "使用记录来源导入时间缺失")
		}
		for _, stamp := range []string{a.ImportedAt, a.SourceRegisteredAt} {
			if stamp == "" {
				continue
			}
			if _, e := time.Parse(time.RFC3339Nano, stamp); e != nil {
				return domain.E("asset_use_unavailable", "使用记录来源审计时间无效")
			}
		}
	}
	if b, e := json.Marshal(r); e != nil || len(b) > 128<<10 {
		return domain.E("asset_use_unavailable", "使用记录含来源审计最多 128 KiB")
	}
	return nil
}

// Callers that use this for a write gate hold the existing project aggregate
// lock first. Eager record creation shares the asset transaction, so absent rows
// are damaged dependencies, never a permission-shaped unknown default.
func LoadAssetUseRecords(ctx context.Context, q querier, p Principal, project string, ids []domain.AssetUseIdentity, lock bool) ([]domain.AssetUseRecord, error) {
	if len(ids) > domain.AssetUseMaxRecords {
		return nil, domain.E("asset_use_limit", "素材检查超过 5000 原件上限")
	}
	ordered := append([]domain.AssetUseIdentity{}, ids...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].AssetID < ordered[j].AssetID })
	out := make([]domain.AssetUseRecord, 0, len(ids))
	seen := map[string]domain.AssetUseIdentity{}
	wanted := []string{}
	for _, id := range ordered {
		if !domain.ValidID(id.AssetID) || !domain.ValidSHA256(id.SHA256) || id.Size <= 0 {
			return nil, domain.E("asset_use_unavailable", "待检查原件身份无效")
		}
		if previous, ok := seen[id.AssetID]; ok {
			if previous != id {
				return nil, domain.E("asset_use_unavailable", "同一原件出现不一致的固定身份")
			}
			continue
		}
		seen[id.AssetID] = id
		wanted = append(wanted, id.AssetID)
	}
	if len(wanted) == 0 {
		return out, nil
	}
	query := `SELECT to_jsonb(r) FROM asset_use_records r JOIN assets a ON a.id=r.asset_id AND a.project_id=r.project_id AND a.workspace_id=r.workspace_id WHERE r.asset_id=ANY($1::uuid[]) AND r.project_id=$2 AND r.workspace_id=$3 AND r.sha256=a.sha256 AND r.size=a.size ORDER BY r.asset_id`
	if lock {
		query += ` FOR SHARE OF r`
	}
	rr, e := q.Query(ctx, query, wanted, project, p.WorkspaceID)
	if e != nil {
		return nil, e
	}
	defer rr.Close()
	bytesRead := 0
	for rr.Next() {
		var raw []byte
		if e = rr.Scan(&raw); e != nil {
			return nil, e
		}
		bytesRead += len(raw)
		if len(raw) > 256<<10 || bytesRead > domain.AssetUseMaxBatchBytes {
			return nil, domain.E("asset_use_limit", "本次素材使用记录超过 8 MiB 检查预算；未截断任何限制，请缩小交付范围")
		}
		var row domain.Row
		if e = json.Unmarshal(raw, &row); e != nil {
			return nil, domain.E("asset_use_unavailable", "素材使用记录无法解析")
		}
		r, e := assetUseRecord(row)
		if e != nil {
			return nil, e
		}
		id, ok := seen[r.AssetID]
		if !ok || r.SHA256 != id.SHA256 || r.Size != id.Size {
			return nil, domain.E("asset_use_unavailable", "待检查原件的固定字节身份已变化")
		}
		out = append(out, r)
	}
	if e = rr.Err(); e != nil {
		return nil, e
	}
	if len(out) != len(wanted) {
		return nil, domain.E("asset_use_unavailable", "固定原件或其使用记录缺失、范围不符")
	}
	return out, nil
}
func assetUseIdentities(assets []domain.Row) []domain.AssetUseIdentity {
	out := make([]domain.AssetUseIdentity, 0, len(assets))
	for _, a := range assets {
		out = append(out, domain.AssetUseIdentity{AssetID: domain.String(a, "id"), SHA256: domain.String(a, "sha256"), Size: int64(domain.Number(a, "size"))})
	}
	return out
}
func (s *Store) assetUseReadScope(ctx context.Context, p Principal, project, branch, asset string) error {
	if !domain.ValidID(project) || !domain.ValidID(branch) || !domain.ValidID(asset) {
		return domain.E("invalid_argument", "项目、方案和原件身份须为 UUID")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return e
	}
	_, e := branchRow(ctx, s.Pool, project, branch)
	return e
}
func (s *Store) AssetUseRecord(ctx context.Context, p Principal, project, branch, asset string) (domain.AssetUseRecord, error) {
	var empty domain.AssetUseRecord
	if e := s.assetUseReadScope(ctx, p, project, branch, asset); e != nil {
		return empty, e
	}
	a, e := one(ctx, s.Pool, "assets", asset, project, false)
	if e != nil {
		return empty, e
	}
	rr, e := LoadAssetUseRecords(ctx, s.Pool, p, project, []domain.AssetUseIdentity{{AssetID: asset, SHA256: domain.String(a, "sha256"), Size: int64(domain.Number(a, "size"))}}, false)
	if e != nil {
		return empty, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		if ctx.Err() != nil {
			return empty, ctx.Err()
		}
		return empty, domain.E("forbidden", "读取期间成员权限已失效")
	}
	return rr[0], nil
}

type assetUseHistoryCursor struct {
	RecordID string `json:"recordId"`
	Limit    int    `json:"limit"`
	Before   int64  `json:"before"`
}

func (s *Store) AssetUseHistory(ctx context.Context, p Principal, project, branch, asset, cursor string, limit int) (domain.AssetUseHistoryPage, error) {
	out := domain.AssetUseHistoryPage{Items: []domain.AssetUseHistoryItem{}}
	if limit < 1 || limit > 50 {
		return out, domain.E("invalid_argument", "历史每页数量应为 1–50")
	}
	r, e := s.AssetUseRecord(ctx, p, project, branch, asset)
	if e != nil {
		return out, e
	}
	before := int64(math.MaxInt64)
	if cursor != "" {
		var c assetUseHistoryCursor
		b, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil || len(cursor) > 1024 || domain.StrictAssetUseJSON(b, &c) != nil {
			return out, domain.E("invalid_argument", "历史游标无效")
		}
		canon, _ := json.Marshal(c)
		if base64.RawURLEncoding.EncodeToString(canon) != cursor || c.RecordID != r.ID || c.Limit != limit || c.Before < 1 {
			return out, domain.E("invalid_argument", "历史游标范围不符")
		}
		before = c.Before
	}
	rr, e := rows(ctx, s.Pool, `SELECT jsonb_build_object('id',e.id,'commandId',e.command_id,'actorId',e.actor_id,'reason',e.reason,'createdAt',e.created_at,'record',e.record) FROM asset_use_record_events e WHERE e.record_id=$1 AND e.project_id=$2 AND e.workspace_id=$3 AND e.revision<$4 ORDER BY e.revision DESC LIMIT $5`, r.ID, project, p.WorkspaceID, before, limit+1)
	if e != nil {
		return out, e
	}
	more := len(rr) > limit
	if more {
		rr = rr[:limit]
	}
	for _, row := range rr {
		b, _ := json.Marshal(row)
		var item domain.AssetUseHistoryItem
		if e = json.Unmarshal(b, &item); e != nil {
			return out, domain.E("asset_use_unavailable", "使用记录历史损坏")
		}
		if validateStoredAssetUse(item.Record) != nil || item.Record.ID != r.ID || item.Record.AssetID != asset || item.Record.ProjectID != project || item.Record.WorkspaceID != p.WorkspaceID || !domain.ValidID(item.ID) || !domain.ValidID(item.CommandID) || !domain.ValidID(item.ActorID) {
			return domain.AssetUseHistoryPage{}, domain.E("asset_use_unavailable", "使用记录历史身份或内容损坏")
		}
		out.Items = append(out.Items, item)
	}
	if more {
		b, _ := json.Marshal(assetUseHistoryCursor{r.ID, limit, out.Items[len(out.Items)-1].Record.Revision})
		out.NextCursor = base64.RawURLEncoding.EncodeToString(b)
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		if ctx.Err() != nil {
			return domain.AssetUseHistoryPage{}, ctx.Err()
		}
		return domain.AssetUseHistoryPage{}, domain.E("forbidden", "读取期间成员权限已失效")
	}
	return out, nil
}
func (x *commandTx) saveAssetUse() error {
	var in struct {
		AssetID         string                `json:"assetId"`
		Values          domain.AssetUseValues `json:"values"`
		Reason          string                `json:"reason"`
		ConfirmImported bool                  `json:"confirmImported"`
	}
	if e := domain.StrictAssetUseJSON(x.c.Payload, &in); e != nil {
		return e
	}
	if !domain.ValidID(in.AssetID) || strings.TrimSpace(in.Reason) == "" || !utf8.ValidString(in.Reason) || strings.ContainsRune(in.Reason, 0) || utf8.RuneCountInString(in.Reason) > 1000 {
		return domain.E("invalid_asset_use", "请填写至多 1000 字的本次修改原因")
	}
	if e := domain.ValidateAssetUseValues(in.Values); e != nil {
		return e
	}
	if e := x.scopedAssets([]string{in.AssetID}); e != nil {
		return e
	}
	var id string
	if e := x.tx.QueryRow(x.ctx, `SELECT id::text FROM asset_use_records WHERE asset_id=$1 AND project_id=$2 AND workspace_id=$3`, in.AssetID, x.c.ProjectID, x.p.WorkspaceID).Scan(&id); e != nil {
		return domain.E("asset_use_unavailable", "此原件的使用记录不存在")
	}
	before, e := x.load("assetUseRecord", id, true)
	if e != nil {
		return e
	}
	current, e := assetUseRecord(before)
	if e != nil {
		return e
	}
	a, e := x.load("asset", in.AssetID, false)
	if e != nil {
		return e
	}
	if a["sha256"] != current.SHA256 || int64(domain.Number(a, "size")) != current.Size {
		return domain.E("asset_use_unavailable", "原件固定身份不一致")
	}
	now, e := AssetUseDatabaseTime(x.ctx, x.tx)
	if e != nil {
		return e
	}
	stamp := now.UTC().Format(time.RFC3339Nano)
	from, until := domain.AssetUseNormalizedTimes(in.Values)
	pending := current.ImportedPending && !in.ConfirmImported
	patch := domain.Row{"body": domain.DecodeRow(in.Values), "values_digest": domain.AssetUseValuesDigest(in.Values), "registered_by": x.p.UserID, "registered_at": stamp, "updated_at": stamp, "valid_from_utc": from, "expires_at_utc": until, "imported_pending": pending}
	if e = x.update("assetUseRecord", before, patch); e != nil {
		return e
	}
	after, e := one(x.ctx, x.tx, "asset_use_records", id, x.c.ProjectID, false)
	if e != nil {
		return e
	}
	record, e := assetUseRecord(after)
	if e != nil {
		return e
	}
	b, _ := json.Marshal(record)
	_, e = x.tx.Exec(x.ctx, `INSERT INTO asset_use_record_events(id,workspace_id,project_id,record_id,revision,command_id,actor_id,reason,record,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, domain.ID(), x.p.WorkspaceID, x.c.ProjectID, id, record.Revision, x.c.CommandID, x.p.UserID, in.Reason, b, now)
	return e
}
func (s *Store) AssetUseReceipt(ctx context.Context, p Principal, project, branch, asset, id string) (domain.Row, error) {
	if e := s.assetUseReadScope(ctx, p, project, branch, asset); e != nil {
		return nil, e
	}
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "命令身份无效")
	}
	var raw []byte
	var actor string
	e := s.Pool.QueryRow(ctx, `SELECT result,actor_id::text FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='assetUse.save' AND payload->>'assetId'=$5`, id, p.WorkspaceID, project, branch, asset).Scan(&raw, &actor)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "尚未查到原命令回执；不代表请求未执行")
	}
	if e != nil {
		return nil, e
	}
	var result domain.Result
	if e = json.Unmarshal(raw, &result); e != nil {
		return nil, e
	}
	if e = s.CheckProject(ctx, p, project); e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, domain.E("forbidden", "读取期间成员权限已失效")
	}
	return domain.Row{"commandId": id, "type": "assetUse.save", "actorId": actor, "branchId": branch, "assetId": asset, "result": result}, nil
}
