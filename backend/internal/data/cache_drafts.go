package data

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type CacheBootstrap struct {
	SchemaVersion int       `json:"schemaVersion"`
	AuthorityID   string    `json:"authorityId"`
	DataEpoch     string    `json:"dataEpoch"`
	WorkspaceID   string    `json:"workspaceId"`
	ActorID       string    `json:"actorId"`
	AccessEpoch   string    `json:"accessEpoch"`
	ServerTime    time.Time `json:"serverTime"`
}
type DraftScope struct {
	Kind           string `json:"kind"`
	ProjectID      string `json:"projectId,omitempty"`
	BranchID       string `json:"branchId,omitempty"`
	TargetObjectID string `json:"targetObjectId,omitempty"`
	ThreadID       string `json:"threadId,omitempty"`
}
type DraftSourceRef struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision string `json:"revision,omitempty"`
}
type UserDraft struct {
	ID             string           `json:"id"`
	AuthorityID    string           `json:"authorityId"`
	DataEpoch      string           `json:"dataEpoch"`
	WorkspaceID    string           `json:"workspaceId"`
	ActorID        string           `json:"actorId"`
	Scope          DraftScope       `json:"scope"`
	Text           string           `json:"text"`
	Classification string           `json:"classification"`
	SourceRefs     []DraftSourceRef `json:"sourceRefs"`
	DeviceID       string           `json:"deviceId"`
	Revision       string           `json:"revision"`
	UpdatedAt      time.Time        `json:"updatedAt"`
}
type SaveUserDraftInput struct {
	AuthorityID      string           `json:"authorityId"`
	DataEpoch        string           `json:"dataEpoch"`
	RequestID        string           `json:"requestId"`
	ExpectedRevision string           `json:"expectedRevision"`
	DeviceID         string           `json:"deviceId"`
	Scope            DraftScope       `json:"scope"`
	Text             string           `json:"text"`
	Classification   string           `json:"classification"`
	SourceRefs       []DraftSourceRef `json:"sourceRefs,omitempty"`
}
type UserDraftResult struct {
	Draft *UserDraft `json:"draft"`
}

func cacheID(value string) bool {
	id, e := uuid.Parse(value)
	return e == nil && id != uuid.Nil && id.String() == value
}
func cacheDecimal(value string) (int64, bool) {
	n, e := strconv.ParseInt(value, 10, 64)
	return n, e == nil && n >= 0 && strconv.FormatInt(n, 10) == value
}
func cacheDigest(value any) string {
	body, _ := json.Marshal(value)
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}
func validateDraftScope(scope DraftScope) error {
	if scope.Kind != "personal" && scope.Kind != "node" {
		return domain.E("invalid_argument", "草稿来源无效")
	}
	for _, id := range []string{scope.ProjectID, scope.BranchID, scope.TargetObjectID, scope.ThreadID} {
		if id != "" && !cacheID(id) {
			return domain.E("invalid_argument", "草稿范围编号须为规范UUID")
		}
	}
	if (scope.ProjectID == "") != (scope.BranchID == "") || scope.TargetObjectID != "" && scope.ProjectID == "" {
		return domain.E("invalid_argument", "草稿工程与方案须同时指定")
	}
	if scope.Kind == "node" && (scope.ProjectID == "" || scope.TargetObjectID == "") {
		return domain.E("invalid_argument", "节点草稿须绑定原工程、方案和节点")
	}
	return nil
}
func validateSaveUserDraft(in *SaveUserDraftInput) error {
	if !cacheID(in.AuthorityID) || !cacheID(in.RequestID) || !cacheID(in.DeviceID) {
		return domain.E("invalid_argument", "草稿请求身份无效")
	}
	if n, ok := cacheDecimal(in.DataEpoch); !ok || n == 0 {
		return domain.E("invalid_argument", "草稿数据代际无效")
	}
	if _, ok := cacheDecimal(in.ExpectedRevision); !ok {
		return domain.E("invalid_argument", "草稿基线修订无效")
	}
	if err := validateDraftScope(in.Scope); err != nil {
		return err
	}
	if !utf8.ValidString(in.Text) || strings.ContainsRune(in.Text, 0) || len(in.Text) > 128<<10 || utf8.RuneCountInString(in.Text) > 32000 {
		return domain.E("invalid_argument", "草稿内容超限或编码无效；已保留原输入")
	}
	if in.Classification != "user_input" && in.Classification != "mixed" && in.Classification != "unknown" {
		return domain.E("invalid_argument", "草稿来源分类无效")
	}
	if in.SourceRefs == nil {
		in.SourceRefs = []DraftSourceRef{}
	}
	if len(in.SourceRefs) > 20 {
		return domain.E("invalid_argument", "草稿引用过多")
	}
	for _, ref := range in.SourceRefs {
		if ref.Kind == "" || len(ref.Kind) > 60 || ref.ID == "" || len(ref.ID) > 200 || len(ref.Revision) > 120 || strings.ContainsAny(ref.Kind+ref.ID+ref.Revision, "\x00\r\n") || !utf8.ValidString(ref.Kind+ref.ID+ref.Revision) {
			return domain.E("invalid_argument", "草稿来源引用无效")
		}
	}
	// Supplied provenance describes material, never an authorization proof. A
	// mixed/unknown input cannot be made exportable by claiming user_input.
	if len(in.SourceRefs) > 0 && in.Classification == "user_input" {
		return domain.E("invalid_argument", "含来源引用的草稿不能声明纯用户输入")
	}
	return nil
}

func cacheMember(ctx context.Context, tx pgx.Tx, p Principal) (string, error) {
	if !cacheID(p.WorkspaceID) || !cacheID(p.UserID) {
		return "", domain.E("forbidden", "当前草稿身份无效")
	}
	var revision string
	err := tx.QueryRow(ctx, `SELECT revision::text FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL AND role IN ('owner','editor','reviewer','viewer') FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&revision)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.E("forbidden", "当前身份已不能读取私有草稿")
	}
	return revision, err
}
func readCacheAuthority(ctx context.Context, tx pgx.Tx) (authority, epoch string, err error) {
	err = tx.QueryRow(ctx, `SELECT authority_id::text,data_epoch::text FROM cache_authority WHERE singleton=true FOR SHARE`).Scan(&authority, &epoch)
	return
}
func requireCacheAuthority(ctx context.Context, tx pgx.Tx, authority, epoch string) error {
	if n, ok := cacheDecimal(epoch); !cacheID(authority) || !ok || n == 0 {
		return domain.E("invalid_argument", "数据服务身份或代际无效")
	}
	current, currentEpoch, err := readCacheAuthority(ctx, tx)
	if err != nil {
		return err
	}
	if authority != current || epoch != currentEpoch {
		return domain.E("cache_authority_changed", "数据服务或恢复代际已变化；请重新核对身份，不回放旧草稿或任务")
	}
	return nil
}
func (s *Store) CacheBootstrap(ctx context.Context, p Principal) (out CacheBootstrap, err error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	out.AccessEpoch, err = cacheMember(ctx, tx, p)
	if err != nil {
		return out, err
	}
	out.AuthorityID, out.DataEpoch, err = readCacheAuthority(ctx, tx)
	if err != nil {
		return out, err
	}
	out.SchemaVersion, out.WorkspaceID, out.ActorID, out.ServerTime = 1, p.WorkspaceID, p.UserID, time.Now().UTC()
	return out, tx.Commit(ctx)
}
func authorizeDraftScope(ctx context.Context, tx pgx.Tx, p Principal, scope DraftScope, requireTarget bool) error {
	if err := validateDraftScope(scope); err != nil {
		return err
	}
	var exists bool
	if scope.ProjectID != "" {
		var projectID string
		err := tx.QueryRow(ctx, `SELECT p.id::text FROM projects p JOIN branches b ON b.project_id=p.id AND b.workspace_id=p.workspace_id WHERE p.workspace_id=$1 AND p.id=$2 AND b.id=$3 FOR SHARE OF p,b`, p.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&projectID)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.E("not_found", "原工程或方案不存在或无权访问")
		}
		if err != nil {
			return err
		}
	}
	if scope.ThreadID != "" {
		var err error
		if scope.Kind == "personal" {
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3)`, scope.ThreadID, p.WorkspaceID, p.UserID).Scan(&exists)
		} else {
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM node_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 AND project_id=$4 AND branch_id=$5 AND target_object_id=$6)`, scope.ThreadID, p.WorkspaceID, p.UserID, scope.ProjectID, scope.BranchID, scope.TargetObjectID).Scan(&exists)
		}
		if err != nil {
			return err
		}
		if !exists {
			return domain.E("not_found", "原私有对话不存在或不属于当前作者与范围")
		}
	} else if requireTarget && (scope.Kind == "node" || scope.TargetObjectID != "") {
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4)`, scope.TargetObjectID, p.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return domain.E("not_found", "原草稿目标已不可用")
		}
	}
	return nil
}
func readDraftRow(row pgx.Row, authority string) (*UserDraft, error) {
	var out UserDraft
	var scope, refs []byte
	err := row.Scan(&out.ID, &out.DataEpoch, &out.WorkspaceID, &out.ActorID, &scope, &out.Text, &out.Classification, &refs, &out.DeviceID, &out.Revision, &out.UpdatedAt)
	if err != nil {
		return nil, err
	}
	out.AuthorityID = authority
	if err = json.Unmarshal(scope, &out.Scope); err != nil {
		return nil, err
	}
	if err = json.Unmarshal(refs, &out.SourceRefs); err != nil {
		return nil, err
	}
	out.UpdatedAt = out.UpdatedAt.UTC()
	return &out, nil
}

const userDraftColumns = `id::text,data_epoch::text,workspace_id::text,actor_id::text,scope,text,classification,source_refs,device_id::text,revision::text,updated_at`

func (s *Store) UserDraft(ctx context.Context, p Principal, authority, epoch string, scope DraftScope) (out *UserDraft, err error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = cacheMember(ctx, tx, p); err != nil {
		return nil, err
	}
	if err = requireCacheAuthority(ctx, tx, authority, epoch); err != nil {
		return nil, err
	}
	if err = authorizeDraftScope(ctx, tx, p, scope, false); err != nil {
		return nil, err
	}
	out, err = readDraftRow(tx.QueryRow(ctx, `SELECT `+userDraftColumns+` FROM user_drafts WHERE workspace_id=$1 AND actor_id=$2 AND data_epoch=$3 AND scope_key=$4`, p.WorkspaceID, p.UserID, epoch, cacheDigest(scope)), authority)
	if errors.Is(err, pgx.ErrNoRows) {
		out, err = nil, nil
	}
	if err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
func (s *Store) SaveUserDraft(ctx context.Context, p Principal, in SaveUserDraftInput) (out *UserDraft, err error) {
	if err = validateSaveUserDraft(&in); err != nil {
		return nil, err
	}
	if p.TokenScope == "read" {
		return nil, domain.E("forbidden", "只读密钥不能保存草稿")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = cacheMember(ctx, tx, p); err != nil {
		return nil, err
	}
	if err = requireCacheAuthority(ctx, tx, in.AuthorityID, in.DataEpoch); err != nil {
		return nil, err
	}
	if err = authorizeDraftScope(ctx, tx, p, in.Scope, false); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('orafo-draft-request'),hashtext($1))`, p.WorkspaceID+":"+p.UserID+":"+in.RequestID); err != nil {
		return nil, err
	}
	digest := cacheDigest(in)
	var previousDigest string
	var saved []byte
	err = tx.QueryRow(ctx, `SELECT digest,response FROM user_draft_requests WHERE workspace_id=$1 AND actor_id=$2 AND request_id=$3`, p.WorkspaceID, p.UserID, in.RequestID).Scan(&previousDigest, &saved)
	if err == nil {
		if previousDigest != digest {
			return nil, domain.E("idempotency_conflict", "原草稿请求编号不能用于不同内容")
		}
		if err = json.Unmarshal(saved, &out); err != nil {
			return nil, err
		}
		return out, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	// A genuine accepted retry can recover its receipt even if the target was
	// removed meanwhile; only a new draft write needs a surviving unbound target.
	if err = authorizeDraftScope(ctx, tx, p, in.Scope, true); err != nil {
		return nil, err
	}
	key := cacheDigest(in.Scope)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('orafo-draft-slot'),hashtext($1))`, p.WorkspaceID+":"+p.UserID+":"+in.DataEpoch+":"+key); err != nil {
		return nil, err
	}
	current, lookupErr := readDraftRow(tx.QueryRow(ctx, `SELECT `+userDraftColumns+` FROM user_drafts WHERE workspace_id=$1 AND actor_id=$2 AND data_epoch=$3 AND scope_key=$4 FOR UPDATE`, p.WorkspaceID, p.UserID, in.DataEpoch, key), in.AuthorityID)
	revision := "0"
	if lookupErr == nil {
		revision = current.Revision
	} else if !errors.Is(lookupErr, pgx.ErrNoRows) {
		return nil, lookupErr
	}
	if revision != in.ExpectedRevision {
		return nil, domain.E("draft_revision_conflict", "草稿已在别处更新；请读取并保留两份内容后选择合并")
	}
	scope, _ := json.Marshal(in.Scope)
	refs, _ := json.Marshal(in.SourceRefs)
	out, err = readDraftRow(tx.QueryRow(ctx, `INSERT INTO user_drafts(id,workspace_id,actor_id,data_epoch,scope_key,scope,text,classification,source_refs,device_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT(workspace_id,actor_id,data_epoch,scope_key) DO UPDATE SET text=EXCLUDED.text,classification=EXCLUDED.classification,source_refs=EXCLUDED.source_refs,device_id=EXCLUDED.device_id,revision=user_drafts.revision+1,updated_at=now() RETURNING `+userDraftColumns, domain.ID(), p.WorkspaceID, p.UserID, in.DataEpoch, key, scope, in.Text, in.Classification, refs, in.DeviceID), in.AuthorityID)
	if err != nil {
		return nil, err
	}
	snapshot, _ := json.Marshal(out)
	if _, err = tx.Exec(ctx, `INSERT INTO user_draft_requests(workspace_id,actor_id,request_id,data_epoch,digest,response) VALUES($1,$2,$3,$4,$5,$6)`, p.WorkspaceID, p.UserID, in.RequestID, in.DataEpoch, digest, snapshot); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
func (s *Store) UserDraftRequest(ctx context.Context, p Principal, authority, epoch, requestID string) (out *UserDraft, err error) {
	if !cacheID(requestID) {
		return nil, domain.E("invalid_argument", "原草稿请求编号无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = cacheMember(ctx, tx, p); err != nil {
		return nil, err
	}
	if err = requireCacheAuthority(ctx, tx, authority, epoch); err != nil {
		return nil, err
	}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT response FROM user_draft_requests WHERE workspace_id=$1 AND actor_id=$2 AND request_id=$3 AND data_epoch=$4`, p.WorkspaceID, p.UserID, requestID, epoch).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "未查到原草稿保存回执；请保留原请求编号和输入")
	}
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if err = authorizeDraftScope(ctx, tx, p, out.Scope, false); err != nil {
		return nil, err
	}
	return out, tx.Commit(ctx)
}
