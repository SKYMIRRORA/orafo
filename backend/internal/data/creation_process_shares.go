package data

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type CreationPublicMedia struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	MIMEType   string `json:"mimeType"`
	Size       int64  `json:"size"`
	SHA256     string `json:"sha256"`
	Path       string `json:"path"`
	Generation int64  `json:"-"`
}
type CreationPublicManifest struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Title         string                `json:"title"`
	Mode          string                `json:"mode"`
	VersionDigest string                `json:"versionDigest"`
	CreatedAt     time.Time             `json:"createdAt"`
	Steps         []CreationStep        `json:"steps"`
	Media         []CreationPublicMedia `json:"media"`
	Omissions     []string              `json:"omissions"`
}
type CreationShare struct {
	ID           string                 `json:"id"`
	VersionID    string                 `json:"versionId"`
	Mode         string                 `json:"mode"`
	State        string                 `json:"state"`
	Digest       string                 `json:"digest"`
	ExpiresAt    time.Time              `json:"expiresAt"`
	CreatedAt    time.Time              `json:"createdAt"`
	Manifest     CreationPublicManifest `json:"manifest"`
	URL          string                 `json:"url,omitempty"`
	Token        string                 `json:"-"`
	ActorID      string                 `json:"-"`
	WorkspaceID  string                 `json:"-"`
	ProjectID    string                 `json:"-"`
	BranchID     string                 `json:"-"`
	Generations  map[string]int64       `json:"-"`
	PolicyDigest string                 `json:"-"`
}
type PrepareCreationShare struct {
	OperationID string    `json:"operationId"`
	VersionID   string    `json:"versionId"`
	Mode        string    `json:"mode"`
	AssetIDs    []string  `json:"assetIds"`
	ExpiresAt   time.Time `json:"expiresAt"`
}
type CreationShareAction struct {
	OperationID string `json:"operationId"`
	Digest      string `json:"digest,omitempty"`
}

func creationPublicMIME(m string) bool {
	return m == "image/png" || m == "image/jpeg" || m == "image/webp" || m == "image/gif" || m == "video/mp4" || m == "video/webm" || m == "audio/mpeg" || m == "audio/mp4" || m == "audio/wav" || m == "audio/x-wav" || m == "audio/ogg" || m == "audio/webm" || m == "audio/flac"
}

func creationPublicState(s string) string {
	switch s {
	case "saved", "undone", "queued", "running", "waiting_input", "waiting_approval", "waiting_external", "pausing", "paused", "cancel_requested", "cancelled", "succeeded", "failed", "interrupted", "recorded":
		return s
	}
	return "recorded"
}
func creationExtension(m string) string {
	switch m {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	case "video/mp4":
		return ".mp4"
	case "video/webm", "audio/webm":
		return ".webm"
	case "audio/mpeg":
		return ".mp3"
	case "audio/mp4":
		return ".m4a"
	case "audio/ogg":
		return ".ogg"
	case "audio/flac":
		return ".flac"
	default:
		return ".wav"
	}
}

const creationShareColumns = `id::text,version_id::text,mode,state,digest,expires_at,created_at,manifest,token,actor_id::text,workspace_id::text,project_id::text,branch_id::text`

// Generations are stored beside the public manifest, never sent as grants.
type storedCreationManifest struct {
	Public       CreationPublicManifest `json:"public"`
	Generations  map[string]int64       `json:"generations"`
	PolicyDigest string                 `json:"policyDigest"`
}

func scanCreationShare(row pgx.Row) (CreationShare, error) {
	var out CreationShare
	var raw []byte
	e := row.Scan(&out.ID, &out.VersionID, &out.Mode, &out.State, &out.Digest, &out.ExpiresAt, &out.CreatedAt, &raw, &out.Token, &out.ActorID, &out.WorkspaceID, &out.ProjectID, &out.BranchID)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, creationNotFound()
	}
	if e != nil {
		return out, e
	}
	var stored storedCreationManifest
	if json.Unmarshal(raw, &stored) != nil {
		return out, domain.E("dependency_unavailable", "分享记录无法解释")
	}
	out.Manifest, out.Generations = stored.Public, stored.Generations
	out.PolicyDigest = stored.PolicyDigest
	if !time.Now().Before(out.ExpiresAt) && out.State != "revoked" {
		out.State = "expired"
	}
	if out.State == "published" {
		out.URL = "/api/v1/creation-shares/" + out.Token
	}
	return out, nil
}

func (s *Store) PrepareCreationShare(ctx context.Context, p Principal, project string, in PrepareCreationShare) (CreationShare, bool, error) {
	for attempt := 0; attempt < 3; attempt++ {
		v, replayed, e := s.prepareCreationShareOnce(ctx, p, project, in)
		if e == nil || !creationRetryable(e) {
			return v, replayed, e
		}
	}
	return CreationShare{}, false, creationConflict()
}
func (s *Store) prepareCreationShareOnce(ctx context.Context, p Principal, project string, in PrepareCreationShare) (CreationShare, bool, error) {
	var empty CreationShare
	if !domain.ValidID(in.OperationID) || !domain.ValidID(in.VersionID) || (in.Mode != "result" && in.Mode != "process") || len(in.AssetIDs) > 100 || in.Mode == "result" && len(in.AssetIDs) == 0 {
		return empty, false, domain.E("invalid_argument", "请选择固定版本、分享范围及不超过100份媒体；结果分享至少选择一份媒体")
	}
	in.AssetIDs = append([]string{}, in.AssetIDs...)
	sort.Strings(in.AssetIDs)
	for i, id := range in.AssetIDs {
		if !domain.ValidID(id) || i > 0 && id == in.AssetIDs[i-1] {
			return empty, false, domain.E("invalid_argument", "分享素材编号无效或重复")
		}
	}
	// A fixed expiry is part of the reviewed manifest request. Retries keep it.
	if in.ExpiresAt.IsZero() {
		return empty, false, domain.E("invalid_argument", "分享必须有到期时间")
	}
	tx, e := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return empty, false, e
	}
	defer tx.Rollback(ctx)
	if _, _, e = creationAccess(ctx, tx, p, project, "", true); e != nil {
		return empty, false, e
	}
	hash := creationHash(in)
	var oldID, oldHash string
	e = tx.QueryRow(ctx, `SELECT id::text,request_hash FROM creation_shares WHERE project_id=$1 AND actor_id=$2 AND prepare_operation_id=$3`, project, p.UserID, in.OperationID).Scan(&oldID, &oldHash)
	if e == nil {
		if hash != oldHash {
			return empty, false, domain.E("idempotency_conflict", "同一准备请求不能更换分享内容")
		}
		out, err := creationShareTx(ctx, tx, p, project, oldID)
		return out, true, err
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return empty, false, e
	}
	var now time.Time
	if e = tx.QueryRow(ctx, `SELECT transaction_timestamp()`).Scan(&now); e != nil {
		return empty, false, e
	}
	if !in.ExpiresAt.After(now) || in.ExpiresAt.After(now.Add(30*24*time.Hour)) {
		return empty, false, domain.E("invalid_argument", "分享期限须在未来30天内")
	}
	v, e := creationVersionTx(ctx, tx, p, project, in.VersionID)
	if e != nil {
		return empty, false, e
	}
	manifest := CreationPublicManifest{SchemaVersion: 1, Title: "创作作品", Mode: in.Mode, VersionDigest: v.Digest, CreatedAt: now, Steps: []CreationStep{}, Media: []CreationPublicMedia{}, Omissions: []string{"未公开工程正文、原始提示词、对话、个人记忆、完整工具参数、供应商字段和原工程写入权限", "离线包是可查看的分享副本，不恢复原任务；已下载的副本无法远程撤回"}}
	if in.Mode == "process" {
		manifest.Title = "创作过程与结果"
		for i, step := range v.Items { // Explicit public allowlist; never copy private step fields wholesale.
			manifest.Steps = append(manifest.Steps, CreationStep{ID: fmt.Sprintf("step-%06d", i+1), Kind: step.Kind, SourceID: "", Time: step.Time, Title: step.Title, State: creationPublicState(step.State), ObjectIDs: []string{}, ArtifactIDs: []string{}, Step: step.Step})
		}
	}
	originals := map[string]domain.Row{}
	for _, a := range v.Snapshot.Assets {
		originals[domain.String(a, "id")] = a
	}
	gens := map[string]int64{}
	var total int64
	for i, id := range in.AssetIDs {
		a, ok := originals[id]
		if !ok {
			return empty, false, domain.E("scope_mismatch", "素材不属于这个固定版本")
		}
		mime := domain.String(a, "mimeType")
		if !creationPublicMIME(mime) {
			return empty, false, domain.E("unsupported_format", "当前分享只允许可安全播放的图片、视频和声音")
		}
		var sha string
		var size, generation int64
		e = tx.QueryRow(ctx, `SELECT a.sha256,a.size,COALESCE(g.generation,1) FROM assets a LEFT JOIN source_publication_generations g ON g.asset_id=a.id WHERE a.id=$1 AND a.project_id=$2 AND a.workspace_id=$3`, id, project, p.WorkspaceID).Scan(&sha, &size, &generation)
		if errors.Is(e, pgx.ErrNoRows) || e == nil && (sha != domain.String(a, "sha256") || size != int64(domain.Number(a, "size"))) {
			return empty, false, domain.E("source_stale", "固定版原件已改变或删除")
		}
		if e != nil {
			return empty, false, e
		}
		total += size
		if total > 512<<20 {
			return empty, false, domain.E("file_too_large", "本次分享媒体合计超过512MiB上限")
		}
		gens[id] = generation
		manifest.Media = append(manifest.Media, CreationPublicMedia{ID: id, Name: fmt.Sprintf("作品媒体 %d", i+1), MIMEType: mime, Size: size, SHA256: sha, Path: "media/" + id + creationExtension(mime)})
	}
	if len(manifest.Media) == 0 {
		manifest.Omissions = append(manifest.Omissions, "未选择媒体，仅分享允许公开的过程记录")
	}
	policyDigest, e := creationShareUse(ctx, tx, p, project, manifest.Media, now)
	if e != nil {
		return empty, false, e
	}
	b := make([]byte, 32)
	if _, e = rand.Read(b); e != nil {
		return empty, false, e
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	out := CreationShare{ID: domain.ID(), VersionID: v.ID, Mode: in.Mode, State: "prepared", Digest: creationHash(manifest), ExpiresAt: in.ExpiresAt, CreatedAt: now, Manifest: manifest, Token: token, ActorID: p.UserID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: v.BranchID, Generations: gens}
	out.PolicyDigest = policyDigest
	raw, _ := json.Marshal(storedCreationManifest{manifest, gens, policyDigest})
	_, e = tx.Exec(ctx, `INSERT INTO creation_shares(id,workspace_id,project_id,branch_id,actor_id,version_id,prepare_operation_id,request_hash,mode,digest,manifest,token,expires_at,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, out.ID, p.WorkspaceID, project, v.BranchID, p.UserID, v.ID, in.OperationID, hash, in.Mode, out.Digest, raw, token, in.ExpiresAt, now)
	if e != nil {
		return empty, false, e
	}
	return out, false, tx.Commit(ctx)
}
func creationShareTx(ctx context.Context, q querier, p Principal, project, id string) (CreationShare, error) {
	if !domain.ValidID(id) {
		return CreationShare{}, domain.E("invalid_argument", "分享编号无效")
	}
	return scanCreationShare(q.QueryRow(ctx, `SELECT `+creationShareColumns+` FROM creation_shares WHERE id=$1 AND project_id=$2 AND workspace_id=$3 AND actor_id=$4`, id, project, p.WorkspaceID, p.UserID))
}
func (s *Store) CreationShare(ctx context.Context, p Principal, project, id string) (CreationShare, error) {
	if _, _, e := creationAccess(ctx, s.Pool, p, project, "", false); e != nil {
		return CreationShare{}, e
	}
	return creationShareTx(ctx, s.Pool, p, project, id)
}
func (s *Store) CreationShares(ctx context.Context, p Principal, project, branch string) ([]CreationShare, error) {
	resolved, _, e := creationAccess(ctx, s.Pool, p, project, branch, false)
	if e != nil {
		return nil, e
	}
	rr, e := s.Pool.Query(ctx, `SELECT `+creationShareColumns+` FROM creation_shares WHERE project_id=$1 AND branch_id=$2 AND workspace_id=$3 AND actor_id=$4 ORDER BY created_at DESC,id LIMIT 201`, project, resolved, p.WorkspaceID, p.UserID)
	if e != nil {
		return nil, e
	}
	defer rr.Close()
	out := []CreationShare{}
	for rr.Next() {
		item, err := scanCreationShare(rr)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if len(out) > 200 {
		return nil, domain.E("snapshot_limit", "分享记录超过单次200条上限")
	}
	return out, rr.Err()
}
func (s *Store) ChangeCreationShare(ctx context.Context, p Principal, project, id, action string, in CreationShareAction) (CreationShare, error) {
	var empty CreationShare
	if !domain.ValidID(in.OperationID) || !domain.ValidID(id) || (action != "publish" && action != "revoke") {
		return empty, domain.E("invalid_argument", "分享操作编号无效")
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	if _, _, e = creationAccess(ctx, tx, p, project, "", true); e != nil {
		return empty, e
	}
	if _, e = tx.Exec(ctx, `SELECT 1 FROM creation_shares WHERE id=$1 FOR UPDATE`, id); e != nil {
		return empty, e
	}
	out, e := creationShareTx(ctx, tx, p, project, id)
	if e != nil {
		return empty, e
	}
	hash := creationHash(domain.Row{"shareId": id, "action": action, "digest": in.Digest})
	var previous, previousActor string
	e = tx.QueryRow(ctx, `SELECT request_hash,actor_id::text FROM creation_share_commands WHERE operation_id=$1`, in.OperationID).Scan(&previous, &previousActor)
	if e == nil {
		if previous != hash || previousActor != p.UserID {
			return empty, domain.E("idempotency_conflict", "同一分享请求不能更换内容")
		}
		return out, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return empty, e
	}
	if action == "publish" {
		if out.State == "revoked" || out.State == "expired" {
			return empty, domain.E("source_stale", "分享已撤回或到期，请重新准备")
		}
		if in.Digest != out.Digest {
			return empty, creationConflict()
		}
		if e = creationShareSources(ctx, tx, out); e != nil {
			return empty, e
		}
		_, e = tx.Exec(ctx, `UPDATE creation_shares SET state='published',published_at=COALESCE(published_at,now()) WHERE id=$1`, id)
		out.State = "published"
		out.URL = "/api/v1/creation-shares/" + out.Token
	} else {
		_, e = tx.Exec(ctx, `UPDATE creation_shares SET state='revoked',revoked_at=COALESCE(revoked_at,now()) WHERE id=$1`, id)
		out.State = "revoked"
		out.URL = ""
	}
	if e != nil {
		return empty, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO creation_share_commands(operation_id,share_id,actor_id,action,request_hash)VALUES($1,$2,$3,$4,$5)`, in.OperationID, id, p.UserID, action, hash); e != nil {
		if creationRetryable(e) {
			return empty, domain.E("idempotency_conflict", "同一分享操作编号已用于其他内容，请读取原分享记录核对")
		}
		return empty, e
	}
	return out, tx.Commit(ctx)
}
func creationShareSources(ctx context.Context, q querier, share CreationShare) error {
	var active bool
	if e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id AND m.user_id=$3 WHERE p.id=$1 AND p.workspace_id=$2 AND m.disabled_at IS NULL AND m.role IN ('owner','editor'))`, share.ProjectID, share.WorkspaceID, share.ActorID).Scan(&active); e != nil {
		return e
	}
	if !active {
		return creationNotFound()
	}
	for _, media := range share.Manifest.Media {
		var matches bool
		e := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM assets a LEFT JOIN source_publication_generations g ON g.asset_id=a.id WHERE a.id=$1 AND a.project_id=$2 AND a.workspace_id=$3 AND a.sha256=$4 AND a.size=$5 AND COALESCE(g.generation,1)=$6)`, media.ID, share.ProjectID, share.WorkspaceID, media.SHA256, media.Size, share.Generations[media.ID]).Scan(&matches)
		if e != nil {
			return e
		}
		if !matches {
			return domain.E("source_stale", "分享来源已撤回、删除或改变")
		}
	}
	now, e := AssetUseDatabaseTime(ctx, q)
	if e != nil {
		return e
	}
	digest, e := creationShareUse(ctx, q, Principal{UserID: share.ActorID, WorkspaceID: share.WorkspaceID, Role: "editor"}, share.ProjectID, share.Manifest.Media, now)
	if e != nil {
		return e
	}
	if digest != share.PolicyDigest {
		return domain.E("source_stale", "素材使用条件已改变，请重新准备分享预览")
	}
	return nil
}

func creationShareUse(ctx context.Context, q querier, p Principal, project string, media []CreationPublicMedia, now time.Time) (string, error) {
	ids := []domain.AssetUseIdentity{}
	for _, m := range media {
		ids = append(ids, domain.AssetUseIdentity{AssetID: m.ID, SHA256: m.SHA256, Size: m.Size})
	}
	records, e := LoadAssetUseRecords(ctx, q, p, project, ids, false)
	if e != nil {
		return "", e
	}
	findings := []domain.Row{}
	pins := []domain.Row{}
	for _, r := range records {
		pins = append(pins, domain.Row{"assetId": r.AssetID, "revision": r.Revision, "valuesDigest": r.ValuesDigest})
		evaluation := domain.EvaluateAssetUse(r, domain.AssetUseContext{Purpose: "public_distribution", Commercial: "unspecified"}, true, now)
		for _, f := range evaluation.Findings {
			if f.Status != "satisfied" {
				findings = append(findings, domain.Row{"assetId": r.AssetID, "code": f.Code, "status": f.Status, "field": f.Field, "message": f.Message})
			}
		}
	}
	if len(findings) > 0 {
		return "", &domain.Error{Code: "delivery_use_blocked", Message: "所选素材的公开分发条件尚未满足。请在素材的使用记录中登记来源、公开用途、原件分发许可和使用期限，再重新准备分享。", Details: domain.Row{"findings": findings, "purpose": "public_distribution", "originalDistribution": true}}
	}
	return creationHash(pins), nil
}
func (s *Store) PublicCreationShare(ctx context.Context, token string) (CreationShare, error) {
	if len(token) != 43 || strings.ContainsAny(token, "/\\ ") {
		return CreationShare{}, creationNotFound()
	}
	out, e := scanCreationShare(s.Pool.QueryRow(ctx, `SELECT `+creationShareColumns+` FROM creation_shares WHERE token=$1 AND state='published' AND expires_at>now()`, token))
	if e != nil {
		return out, e
	}
	if out.State != "published" {
		return out, creationNotFound()
	}
	if e = creationShareSources(ctx, s.Pool, out); e != nil {
		return out, creationNotFound()
	}
	return out, nil
}
func (s *Store) CheckCreationShareSources(ctx context.Context, p Principal, project, id string) (CreationShare, error) {
	out, e := s.CreationShare(ctx, p, project, id)
	if e != nil {
		return out, e
	}
	if out.State == "revoked" || out.State == "expired" {
		return out, domain.E("source_stale", "分享已撤回或到期")
	}
	if e = creationShareSources(ctx, s.Pool, out); e != nil {
		return out, e
	}
	return out, nil
}
