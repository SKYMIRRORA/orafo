package data

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func characterIdentityID(p Principal, request, kind string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:character-identity:"+p.WorkspaceID+":"+p.UserID+":"+request+":"+kind)).String()
}
func characterIdentityHash(p Principal, v any) string {
	b, _ := json.Marshal(struct {
		Workspace, Actor string
		Request          any
	}{p.WorkspaceID, p.UserID, v})
	return Hash(string(b))
}
func characterIdentityMember(ctx context.Context, q querier, p Principal, edit bool) error {
	var role string
	e := q.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, p.WorkspaceID, p.UserID).Scan(&role)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("not_found", "人物库不存在或成员权限已撤销")
	}
	if e != nil {
		return e
	}
	if edit && (!editRole(role) || p.TokenScope == "read") {
		return domain.E("forbidden", "人物基准需要编辑权限")
	}
	return nil
}
func identitySource(ctx context.Context, q querier, p Principal, in domain.CharacterIdentitySave, lock bool) (domain.CharacterIdentitySource, error) {
	out := domain.CharacterIdentitySource{ProjectID: in.SourceProjectID, BranchID: in.SourceBranchID, EntityID: in.SourceEntityID, TakeID: in.SourceTakeID}
	if _, e := collaborationAccess(ctx, q, p, in.SourceProjectID, false, lock); e != nil {
		return out, e
	}
	query := `SELECT a.id::text,a.sha256,a.mime_type,a.size,a.width,a.height FROM takes t JOIN assets a ON a.id=t.asset_id JOIN creative_entities e ON e.id=t.entity_id WHERE t.id=$1 AND t.entity_id=$2 AND t.project_id=$3 AND t.branch_id=$4 AND t.workspace_id=$5 AND a.project_id=$3 AND a.workspace_id=$5 AND e.project_id=$3 AND e.branch_id=$4 AND t.status<>'rejected'`
	if lock {
		query += ` FOR SHARE OF t,a,e`
	}
	e := q.QueryRow(ctx, query, in.SourceTakeID, in.SourceEntityID, in.SourceProjectID, in.SourceBranchID, p.WorkspaceID).Scan(&out.AssetID, &out.SHA256, &out.MIME, &out.Size, &out.Width, &out.Height)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("character_identity_source_unavailable", "请明确选择此工程和分支内可读取的原图片候选")
	}
	if e != nil {
		return out, e
	}
	if (out.MIME != "image/png" && out.MIME != "image/jpeg") || out.Size < 1 || out.Size > 10000000 || out.Width < 1 || out.Height < 1 || !domain.ValidSHA256(out.SHA256) {
		return out, domain.E("character_identity_source_unavailable", "人物基准必须为10MB以内的真实PNG或JPEG原件")
	}
	if e = identityAssetAvailable(ctx, q, p, out); e != nil {
		return out, e
	}
	return out, nil
}
func identityAssetAvailable(ctx context.Context, q querier, p Principal, source domain.CharacterIdentitySource) error {
	var trash bool
	if e := q.QueryRow(ctx, `SELECT COALESCE((SELECT trashed FROM asset_trash WHERE asset_id=$1 AND workspace_id=$2),false)`, source.AssetID, p.WorkspaceID).Scan(&trash); e != nil {
		return e
	}
	if trash {
		return domain.E("character_identity_source_unavailable", "人物基准原件已撤回到回收站，不能继续生成")
	}
	_, e := LoadAssetUseRecords(ctx, q, p, source.ProjectID, []domain.AssetUseIdentity{{AssetID: source.AssetID, SHA256: source.SHA256, Size: source.Size}}, false)
	return e
}
func (s *Store) CharacterIdentitySource(ctx context.Context, p Principal, in domain.CharacterIdentitySave) (domain.CharacterIdentitySource, error) {
	if e := in.Validate(); e != nil {
		return domain.CharacterIdentitySource{}, e
	}
	return identitySource(ctx, s.Pool, p, in, false)
}
func readIdentity(ctx context.Context, q querier, p Principal, id string) (domain.CharacterIdentity, error) {
	out := domain.CharacterIdentity{Versions: []domain.CharacterIdentityVersion{}}
	e := q.QueryRow(ctx, `SELECT id::text,name,revision,latest_version_id::text FROM character_identities WHERE id=$1 AND workspace_id=$2`, id, p.WorkspaceID).Scan(&out.ID, &out.Name, &out.Revision, &out.LatestVersionID)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "人物身份不存在")
	}
	if e != nil {
		return out, e
	}
	rows, e := q.Query(ctx, `SELECT body FROM character_identity_versions WHERE identity_id=$1 AND workspace_id=$2 ORDER BY version_number DESC`, id, p.WorkspaceID)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		var v domain.CharacterIdentityVersion
		if e = rows.Scan(&raw); e != nil {
			return out, e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return out, e
		}
		out.Versions = append(out.Versions, v)
	}
	return out, rows.Err()
}
func (s *Store) CharacterIdentity(ctx context.Context, p Principal, id string) (domain.CharacterIdentity, error) {
	if !domain.ValidID(id) {
		return domain.CharacterIdentity{}, domain.E("invalid_argument", "人物身份无效")
	}
	if e := characterIdentityMember(ctx, s.Pool, p, false); e != nil {
		return domain.CharacterIdentity{}, e
	}
	return readIdentity(ctx, s.Pool, p, id)
}
func (s *Store) CharacterIdentities(ctx context.Context, p Principal) ([]domain.CharacterIdentity, error) {
	out := []domain.CharacterIdentity{}
	if e := characterIdentityMember(ctx, s.Pool, p, false); e != nil {
		return out, e
	}
	rows, e := s.Pool.Query(ctx, `SELECT id::text FROM character_identities WHERE workspace_id=$1 ORDER BY updated_at DESC,id LIMIT 200`, p.WorkspaceID)
	if e != nil {
		return out, e
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return out, e
		}
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for _, id := range ids {
		v, e := readIdentity(ctx, s.Pool, p, id)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func readIdentitySave(ctx context.Context, q querier, p Principal, request string) (domain.CharacterIdentity, string, error) {
	var out domain.CharacterIdentity
	var raw []byte
	var hash string
	e := q.QueryRow(ctx, `SELECT receipt,request_hash FROM character_identity_save_requests WHERE request_id=$1 AND workspace_id=$2 AND actor_id=$3`, request, p.WorkspaceID, p.UserID).Scan(&raw, &hash)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, "", domain.E("not_found", "未读到原人物保存回执，请保留原请求身份")
	}
	if e != nil {
		return out, "", e
	}
	e = json.Unmarshal(raw, &out)
	return out, hash, e
}
func (s *Store) CharacterIdentitySaveReceipt(ctx context.Context, p Principal, request string) (domain.CharacterIdentity, error) {
	if !domain.ValidID(request) {
		return domain.CharacterIdentity{}, domain.E("invalid_argument", "原请求身份无效")
	}
	if e := characterIdentityMember(ctx, s.Pool, p, false); e != nil {
		return domain.CharacterIdentity{}, e
	}
	v, _, e := readIdentitySave(ctx, s.Pool, p, request)
	return v, e
}
func (s *Store) SaveCharacterIdentity(ctx context.Context, p Principal, in domain.CharacterIdentitySave, source domain.CharacterIdentitySource) (domain.CharacterIdentity, error) {
	var out domain.CharacterIdentity
	if e := in.Validate(); e != nil {
		return out, e
	}
	if e := characterIdentityMember(ctx, s.Pool, p, true); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "orafo.characterIdentity:"+in.IdentityID); e != nil {
		return out, e
	}
	hash := characterIdentityHash(p, in)
	old, oldHash, e := readIdentitySave(ctx, tx, p, in.RequestID)
	if e == nil {
		if oldHash != hash {
			return out, domain.E("idempotency_conflict", "同一人物保存请求不能换内容")
		}
		return old, nil
	}
	var de *domain.Error
	if !errors.As(e, &de) || de.Code != "not_found" {
		return out, e
	}
	if e = characterIdentityMember(ctx, tx, p, true); e != nil {
		return out, e
	}
	actual, e := identitySource(ctx, tx, p, in, true)
	if e != nil {
		return out, e
	}
	if actual != source {
		return out, domain.E("character_identity_source_unavailable", "原图登记已变化，请重新核对")
	}
	var revision int64
	e = tx.QueryRow(ctx, `SELECT revision FROM character_identities WHERE id=$1 AND workspace_id=$2 FOR UPDATE`, in.IdentityID, p.WorkspaceID).Scan(&revision)
	if errors.Is(e, pgx.ErrNoRows) {
		if in.ExpectedRevision != 0 {
			return out, domain.E("revision_conflict", "人物身份或版本已经变化")
		}
		revision = 0
	} else if e != nil {
		return out, e
	}
	if revision != in.ExpectedRevision {
		return out, domain.E("revision_conflict", "人物身份已有新版本，请先读取；旧作品仍固定原版本")
	}
	version := domain.CharacterIdentityVersion{ID: characterIdentityID(p, in.RequestID, "version"), IdentityID: in.IdentityID, Number: revision + 1, Name: in.Name, Invariants: in.Invariants, Source: source, ReviewNote: in.ReviewNote}
	if e = tx.QueryRow(ctx, `SELECT now()`).Scan(&version.CreatedAt); e != nil {
		return out, e
	}
	body, _ := json.Marshal(version)
	if revision == 0 {
		_, e = tx.Exec(ctx, `INSERT INTO character_identities(id,workspace_id,name,revision,latest_version_id,created_by) VALUES($1,$2,$3,1,$4,$5)`, in.IdentityID, p.WorkspaceID, in.Name, version.ID, p.UserID)
	} else {
		_, e = tx.Exec(ctx, `UPDATE character_identities SET name=$3,revision=revision+1,latest_version_id=$4,updated_at=now() WHERE id=$1 AND workspace_id=$2`, in.IdentityID, p.WorkspaceID, in.Name, version.ID)
	}
	if e != nil {
		return out, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO character_identity_versions(id,identity_id,workspace_id,version_number,source_project_id,source_branch_id,source_entity_id,source_take_id,source_asset_id,source_sha256,source_size,body,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, version.ID, in.IdentityID, p.WorkspaceID, version.Number, source.ProjectID, source.BranchID, source.EntityID, source.TakeID, source.AssetID, source.SHA256, source.Size, body, p.UserID)
	if e != nil {
		return out, e
	}
	out, e = readIdentity(ctx, tx, p, in.IdentityID)
	if e != nil {
		return out, e
	}
	receipt, _ := json.Marshal(out)
	if _, e = tx.Exec(ctx, `INSERT INTO character_identity_save_requests(request_id,workspace_id,actor_id,identity_id,request_hash,receipt)VALUES($1,$2,$3,$4,$5,$6)`, in.RequestID, p.WorkspaceID, p.UserID, in.IdentityID, hash, receipt); e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return out, nil
}
func (s *Store) CharacterIdentityVersion(ctx context.Context, p Principal, identity, version string) (domain.CharacterIdentityVersion, error) {
	var out domain.CharacterIdentityVersion
	if !domain.ValidID(identity) || !domain.ValidID(version) {
		return out, domain.E("invalid_argument", "人物版本身份无效")
	}
	if e := characterIdentityMember(ctx, s.Pool, p, false); e != nil {
		return out, e
	}
	var raw []byte
	e := s.Pool.QueryRow(ctx, `SELECT body FROM character_identity_versions WHERE id=$1 AND identity_id=$2 AND workspace_id=$3`, version, identity, p.WorkspaceID).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "人物固定版本不存在")
	}
	if e != nil {
		return out, e
	}
	e = json.Unmarshal(raw, &out)
	return out, e
}
func (s *Store) CheckCharacterIdentityVersion(ctx context.Context, p Principal, v domain.CharacterIdentityVersion) error {
	actual, e := identitySource(ctx, s.Pool, p, domain.CharacterIdentitySave{SourceProjectID: v.Source.ProjectID, SourceBranchID: v.Source.BranchID, SourceEntityID: v.Source.EntityID, SourceTakeID: v.Source.TakeID}, false)
	if e != nil {
		return e
	}
	if actual != v.Source {
		return domain.E("character_identity_source_unavailable", "人物固定版本原图身份已变化")
	}
	return nil
}
func readIdentityBinding(ctx context.Context, q querier, p Principal, request string) (domain.CharacterIdentityBinding, string, error) {
	var out domain.CharacterIdentityBinding
	var raw []byte
	var hash string
	e := q.QueryRow(ctx, `SELECT body,request_hash FROM character_identity_bindings WHERE id=$1 AND workspace_id=$2`, request, p.WorkspaceID).Scan(&raw, &hash)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, "", domain.E("not_found", "未读到原人物绑定")
	}
	if e != nil {
		return out, "", e
	}
	e = json.Unmarshal(raw, &out)
	return out, hash, e
}
func (s *Store) CharacterIdentityBindingReceipt(ctx context.Context, p Principal, request string) (domain.CharacterIdentityBinding, error) {
	var out domain.CharacterIdentityBinding
	if !domain.ValidID(request) {
		return out, domain.E("invalid_argument", "原绑定身份无效")
	}
	out, _, e := readIdentityBinding(ctx, s.Pool, p, request)
	if e != nil {
		return out, e
	}
	if _, e = collaborationAccess(ctx, s.Pool, p, out.ProjectID, false, false); e != nil {
		return domain.CharacterIdentityBinding{}, e
	}
	return out, nil
}
func (s *Store) CharacterIdentityBinding(ctx context.Context, p Principal, project, branch, target string) (domain.CharacterIdentityBinding, error) {
	var out domain.CharacterIdentityBinding
	for _, id := range []string{project, branch, target} {
		if !domain.ValidID(id) {
			return out, domain.E("invalid_argument", "人物绑定目标身份无效")
		}
	}
	if _, e := collaborationAccess(ctx, s.Pool, p, project, false, false); e != nil {
		return out, e
	}
	var request string
	e := s.Pool.QueryRow(ctx, `SELECT id::text FROM character_identity_bindings WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND target_entity_id=$4 ORDER BY binding_number DESC LIMIT 1`, p.WorkspaceID, project, branch, target).Scan(&request)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "此角色尚未绑定固定人物版本")
	}
	if e != nil {
		return out, e
	}
	return s.CharacterIdentityBindingReceipt(ctx, p, request)
}

// Read-only preflight precedes the separate, quota-accounted original reuse.
// The transaction repeats these checks after reuse to handle concurrent edits.
func (s *Store) PreflightCharacterIdentityBind(ctx context.Context, p Principal, in domain.CharacterIdentityBind) error {
	if e := in.Validate(); e != nil {
		return e
	}
	if _, e := collaborationAccess(ctx, s.Pool, p, in.ProjectID, true, false); e != nil {
		return e
	}
	var kind string
	e := s.Pool.QueryRow(ctx, `SELECT type FROM creative_entities WHERE id=$1 AND project_id=$2 AND branch_id=$3`, in.TargetEntityID, in.ProjectID, in.BranchID).Scan(&kind)
	if errors.Is(e, pgx.ErrNoRows) || e == nil && kind != "character" {
		return domain.E("character_identity_target_invalid", "请明确选择当前工程的角色节点")
	}
	if e != nil {
		return e
	}
	var current string
	e = s.Pool.QueryRow(ctx, `SELECT id::text FROM character_identity_bindings WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND target_entity_id=$4 ORDER BY binding_number DESC LIMIT 1`, p.WorkspaceID, in.ProjectID, in.BranchID, in.TargetEntityID).Scan(&current)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if current != in.ExpectedBindingID {
		return domain.E("revision_conflict", "角色绑定已变化，请先读取再明确替换")
	}
	return nil
}
func (s *Store) BindCharacterIdentity(ctx context.Context, p Principal, identity string, in domain.CharacterIdentityBind, reference domain.CharacterIdentitySource, reuseRequest string, registered int64) (domain.CharacterIdentityBinding, error) {
	var out domain.CharacterIdentityBinding
	if e := in.Validate(); e != nil {
		return out, e
	}
	if !domain.ValidID(identity) {
		return out, domain.E("invalid_argument", "人物身份无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "orafo.characterIdentity.bind:"+in.ProjectID+":"+in.BranchID+":"+in.TargetEntityID); e != nil {
		return out, e
	}
	hash := characterIdentityHash(p, struct {
		Identity string
		Input    domain.CharacterIdentityBind
	}{identity, in})
	old, oldHash, e := readIdentityBinding(ctx, tx, p, in.RequestID)
	if e == nil {
		if oldHash != hash {
			return out, domain.E("idempotency_conflict", "同一人物绑定请求不能换人物、版本或目标")
		}
		if _, e = collaborationAccess(ctx, tx, p, old.ProjectID, false, false); e != nil {
			return out, e
		}
		return old, nil
	}
	var de *domain.Error
	if !errors.As(e, &de) || de.Code != "not_found" {
		return out, e
	}
	if _, e = collaborationAccess(ctx, tx, p, in.ProjectID, true, true); e != nil {
		return out, e
	}
	var entityType string
	if e = tx.QueryRow(ctx, `SELECT type FROM creative_entities WHERE id=$1 AND project_id=$2 AND branch_id=$3 FOR SHARE`, in.TargetEntityID, in.ProjectID, in.BranchID).Scan(&entityType); e != nil || entityType != "character" {
		return out, domain.E("character_identity_target_invalid", "人物基准只能明确绑定当前工程的角色节点")
	}
	var current string
	var number int64
	e = tx.QueryRow(ctx, `SELECT id::text,binding_number FROM character_identity_bindings WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND target_entity_id=$4 ORDER BY binding_number DESC LIMIT 1`, p.WorkspaceID, in.ProjectID, in.BranchID, in.TargetEntityID).Scan(&current, &number)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	if current != in.ExpectedBindingID {
		return out, domain.E("revision_conflict", "角色已有另一固定绑定，请先读取并明确替换")
	}
	var raw []byte
	var version domain.CharacterIdentityVersion
	e = tx.QueryRow(ctx, `SELECT body FROM character_identity_versions WHERE id=$1 AND identity_id=$2 AND workspace_id=$3 FOR SHARE`, in.VersionID, identity, p.WorkspaceID).Scan(&raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "人物版本不存在")
	}
	if e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &version); e != nil {
		return out, e
	}
	actual, e := identitySource(ctx, tx, p, domain.CharacterIdentitySave{SourceProjectID: version.Source.ProjectID, SourceBranchID: version.Source.BranchID, SourceEntityID: version.Source.EntityID, SourceTakeID: version.Source.TakeID}, true)
	if e != nil {
		return out, e
	}
	if actual != version.Source {
		return out, domain.E("character_identity_source_unavailable", "固定原图已变化")
	}
	local, e := identitySource(ctx, tx, p, domain.CharacterIdentitySave{SourceProjectID: in.ProjectID, SourceBranchID: in.BranchID, SourceEntityID: reference.EntityID, SourceTakeID: reference.TakeID}, true)
	if e != nil {
		return out, e
	}
	if !reflect.DeepEqual(local, reference) || local.SHA256 != version.Source.SHA256 || local.Size != version.Source.Size {
		return out, domain.E("character_identity_source_unavailable", "本工程参考不是固定基准的完整原件")
	}
	if reuseRequest != "" {
		var found bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM asset_reuse_receipts WHERE request_id=$1 AND actor_id=$2 AND workspace_id=$3 AND source_asset_id=$4 AND target_project_id=$5 AND target_branch_id=$6 AND asset_id=$7 AND take_id=$8)`, reuseRequest, p.UserID, p.WorkspaceID, version.Source.AssetID, in.ProjectID, in.BranchID, local.AssetID, local.TakeID).Scan(&found)
		if e != nil {
			return out, e
		}
		if !found {
			return out, domain.E("character_identity_source_unavailable", "缺少原件跨工程复用回执")
		}
	}
	out = domain.CharacterIdentityBinding{ID: in.RequestID, IdentityID: identity, VersionID: version.ID, ProjectID: in.ProjectID, BranchID: in.BranchID, TargetEntityID: in.TargetEntityID, Number: number + 1, ReferenceAssetID: local.AssetID, ReferenceTakeID: local.TakeID, ReuseRequestID: reuseRequest, RegisteredBytes: registered, Version: version, GenerationPrefix: domain.CharacterIdentityGenerationPrefix(version)}
	if e = tx.QueryRow(ctx, `SELECT now()`).Scan(&out.CreatedAt); e != nil {
		return out, e
	}
	body, _ := json.Marshal(out)
	_, e = tx.Exec(ctx, `INSERT INTO character_identity_bindings(id,workspace_id,actor_id,identity_id,version_id,project_id,branch_id,target_entity_id,binding_number,reference_asset_id,request_hash,body)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, out.ID, p.WorkspaceID, p.UserID, identity, version.ID, in.ProjectID, in.BranchID, in.TargetEntityID, out.Number, local.AssetID, hash, body)
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	return out, nil
}
