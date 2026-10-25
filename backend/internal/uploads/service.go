// Package uploads stores resumable upload intent and independently verified
// chunks. Browser disappearance never changes the identity of a final Asset.
package uploads

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
)

const ChunkSize int64 = 8 * 1024 * 1024

type Input struct {
	RelativePath      string `json:"relativePath,omitempty"`
	ImportBatchID     string `json:"importBatchId,omitempty"`
	ImportBatchItemID string `json:"importBatchItemId,omitempty"`
	ID                string `json:"id"`
	ProjectID         string `json:"projectId"`
	BranchID          string `json:"branchId"`
	EntityID          string `json:"entityId,omitempty"`
	Name              string `json:"name"`
	Kind              string `json:"kind"`
	MIME              string `json:"mimeType"`
	Size              int64  `json:"size"`
	SHA256            string `json:"sha256"`
}
type Chunk struct {
	Part   int    `json:"part"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Key    string `json:"-"`
}
type Result struct {
	Asset domain.Asset `json:"asset"`
	Take  domain.Take  `json:"take"`
}
type Session struct {
	Input
	ChunkSize     int64     `json:"chunkSize"`
	State         string    `json:"state"`
	ErrorCode     string    `json:"errorCode,omitempty"`
	ErrorMessage  string    `json:"errorMessage,omitempty"`
	ReceivedBytes int64     `json:"receivedBytes"`
	Parts         []Chunk   `json:"parts"`
	Result        *Result   `json:"result,omitempty"`
	ExpiresAt     time.Time `json:"expiresAt"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}
type Quota struct {
	UsedBytes     int64            `json:"usedBytes"`
	ReservedBytes int64            `json:"reservedBytes"`
	LimitBytes    int64            `json:"limitBytes"`
	Limits        map[string]int64 `json:"limits"`
}
type Listing struct {
	Items []Session `json:"items"`
	Quota Quota     `json:"quota"`
}
type Service struct {
	Store  *data.Store
	Assets *assets.Service
}

func positiveEnv(name string, fallback int64) int64 {
	v, e := strconv.ParseInt(os.Getenv(name), 10, 64)
	if e != nil || v <= 0 {
		return fallback
	}
	return v
}
func Limits() map[string]int64 {
	return map[string]int64{"brand-svg": 10 << 20, "image": positiveEnv("ORAFO_UPLOAD_IMAGE_BYTES", 50<<20), "audio": positiveEnv("ORAFO_UPLOAD_AUDIO_BYTES", 500<<20), "video": positiveEnv("ORAFO_UPLOAD_VIDEO_BYTES", 2<<30), "text": positiveEnv("ORAFO_UPLOAD_TEXT_BYTES", 20<<20)}
}
func validHash(v string) bool {
	b, e := hex.DecodeString(v)
	return e == nil && len(b) == 32 && v == strings.ToLower(v)
}

func (s *Service) authorize(ctx context.Context, p data.Principal, projectID, branchID string, edit bool) error {
	if !domain.ValidID(projectID) || !domain.ValidID(branchID) {
		return domain.E("invalid_argument", "项目与方案身份无效")
	}
	var role, status string
	e := s.Store.Pool.QueryRow(ctx, `SELECT m.role,p.status FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id JOIN branches b ON b.project_id=p.id WHERE p.id=$1 AND b.id=$2 AND p.workspace_id=$3 AND m.user_id=$4 AND m.disabled_at IS NULL`, projectID, branchID, p.WorkspaceID, p.UserID).Scan(&role, &status)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("not_found", "上传范围不存在或已无权访问")
	}
	if e != nil {
		return e
	}
	if edit && (p.TokenScope == "read" || role != "owner" && role != "editor") {
		return domain.E("forbidden", "需要素材上传权限")
	}
	if edit && status == "archived" {
		return domain.E("project_archived", "项目已归档，恢复后才能继续上传")
	}
	return nil
}
func (s *Service) lock(ctx context.Context, key string) (func(), error) {
	c, e := s.Store.Pool.Acquire(ctx)
	if e != nil {
		return nil, e
	}
	if _, e = c.Exec(ctx, `SELECT pg_advisory_lock(hashtextextended($1,0))`, "orafo.upload:"+key); e != nil {
		// Cancellation can race the lock response; discard the connection so a
		// possibly acquired session lock cannot return to the shared pool.
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		c.Conn().Close(closeCtx)
		cancel()
		c.Release()
		return nil, e
	}
	return func() {
		q, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, e := c.Exec(q, `SELECT pg_advisory_unlock(hashtextextended($1,0))`, "orafo.upload:"+key); e != nil {
			c.Conn().Close(q)
		}
		c.Release()
	}, nil
}
func (s *Service) quota(ctx context.Context, p data.Principal) (Quota, error) {
	limit, e := s.Store.StorageLimit(ctx, p.WorkspaceID)
	if e != nil {
		return Quota{}, e
	}
	q := Quota{LimitBytes: limit, Limits: Limits()}
	e = s.Store.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT sum(size) FROM assets WHERE workspace_id=$1),0),COALESCE((SELECT sum(size) FROM upload_sessions WHERE workspace_id=$1 AND state IN ('uploading','checking') AND expires_at>now()),0)+COALESCE((SELECT sum(reserved_bytes) FROM archive_import_operations WHERE workspace_id=$1),0)`, p.WorkspaceID).Scan(&q.UsedBytes, &q.ReservedBytes)
	return q, e
}
func (s *Service) Create(ctx context.Context, p data.Principal, in Input) (Session, error) {
	if (in.ImportBatchID == "") != (in.ImportBatchItemID == "") || in.ImportBatchID != "" && (!domain.ValidID(in.ImportBatchID) || !domain.ValidID(in.ImportBatchItemID)) {
		return Session{}, domain.E("invalid_argument", "导入批次与文件身份必须成对有效")
	}
	if in.RelativePath != "" {
		value, e := NormalizeRelativePath(in.RelativePath)
		if e != nil {
			return Session{}, e
		}
		in.RelativePath = value
		if filepath.Base(value) != in.Name {
			return Session{}, domain.E("invalid_relative_path", "相对路径必须指向本项文件名")
		}
	}
	if !domain.ValidID(in.ID) || !validHash(in.SHA256) || in.Size <= 0 || Limits()[in.Kind] == 0 || in.Size > Limits()[in.Kind] || strings.TrimSpace(in.Name) == "" || len(in.Name) > 300 || in.EntityID != "" && !domain.ValidID(in.EntityID) {
		return Session{}, domain.E("invalid_argument", "文件身份、大小、类型或完整校验值无效")
	}
	if e := s.authorize(ctx, p, in.ProjectID, in.BranchID, true); e != nil {
		return Session{}, e
	}
	if filepath.Base(strings.ReplaceAll(in.Name, "\\", "/")) != in.Name {
		return Session{}, domain.E("invalid_argument", "文件名称不能包含路径")
	}
	unlock, e := s.lock(ctx, "workspace:"+p.WorkspaceID)
	if e != nil {
		return Session{}, e
	}
	defer unlock()
	if old, e := s.Get(ctx, p, in.ID); e == nil {
		a, _ := json.Marshal(in)
		b, _ := json.Marshal(old.Input)
		if string(a) != string(b) {
			return Session{}, domain.E("idempotency_conflict", "同一上传身份不能用于不同文件或范围")
		}
		return old, nil
	} else {
		var de *domain.Error
		if !errors.As(e, &de) || de.Code != "not_found" {
			return Session{}, e
		}
	}
	if in.EntityID != "" {
		actual, e := s.Store.EntityBranch(ctx, p, in.ProjectID, in.EntityID)
		if e != nil {
			return Session{}, e
		}
		if actual != in.BranchID {
			return Session{}, domain.E("scope_mismatch", "目标对象不属于此方案")
		}
	}
	q, e := s.quota(ctx, p)
	if e != nil {
		return Session{}, e
	}
	if q.UsedBytes+q.ReservedBytes+in.Size > q.LimitBytes {
		return Session{}, domain.E("storage_quota_exceeded", "工作室可用空间不足，请减少待上传内容或联系所有者调整额度")
	}
	e = s.insertSession(ctx, p, in)
	if e != nil {
		return Session{}, e
	}
	return s.Get(ctx, p, in.ID)
}
func (s *Service) Get(ctx context.Context, p data.Principal, id string) (Session, error) {
	return s.read(ctx, p, id, true)
}

// Inspect reads the durable upload state without reconciling a partially
// acknowledged commit. HTTP recovery retains Get's existing reconciliation.
func (s *Service) Inspect(ctx context.Context, p data.Principal, id string) (Session, error) {
	return s.read(ctx, p, id, false)
}

func (s *Service) read(ctx context.Context, p data.Principal, id string, reconcile bool) (Session, error) {
	out := Session{Parts: []Chunk{}}
	if !domain.ValidID(id) {
		return out, domain.E("invalid_argument", "上传身份无效")
	}
	var result []byte
	e := s.Store.Pool.QueryRow(ctx, `SELECT id,project_id,branch_id,COALESCE(entity_id::text,''),name,kind,mime_type,size,sha256,chunk_size,state,error_code,error_message,result,expires_at,created_at,updated_at,relative_path,COALESCE(import_batch_id::text,''),COALESCE(import_batch_item_id::text,'') FROM upload_sessions WHERE id=$1 AND workspace_id=$2 AND user_id=$3`, id, p.WorkspaceID, p.UserID).Scan(&out.ID, &out.ProjectID, &out.BranchID, &out.EntityID, &out.Name, &out.Kind, &out.MIME, &out.Size, &out.SHA256, &out.ChunkSize, &out.State, &out.ErrorCode, &out.ErrorMessage, &result, &out.ExpiresAt, &out.CreatedAt, &out.UpdatedAt, &out.RelativePath, &out.ImportBatchID, &out.ImportBatchItemID)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "上传任务不存在或不属于当前账户")
	}
	if e != nil {
		return out, e
	}
	if e = s.authorize(ctx, p, out.ProjectID, out.BranchID, false); e != nil {
		return out, e
	}
	if result != nil {
		if e = json.Unmarshal(result, &out.Result); e != nil {
			return out, e
		}
	}
	// The asset transaction may have committed just before process termination.
	// Reconcile its deterministic identity without needing the staging bytes.
	if reconcile && out.State == "checking" && out.Result == nil {
		assetID, takeID := OutputIDs(p.WorkspaceID, out.ProjectID, out.ID)
		ar, ae := s.Store.Asset(ctx, p, assetID)
		tr, te := s.Store.Take(ctx, p, takeID)
		if ae == nil && te == nil && domain.String(ar, "sha256") == out.SHA256 && int64(domain.Number(ar, "size")) == out.Size {
			out.Result = &Result{}
			a, _ := json.Marshal(data.API(ar))
			t, _ := json.Marshal(data.API(tr))
			json.Unmarshal(a, &out.Result.Asset)
			json.Unmarshal(t, &out.Result.Take)
			b, _ := json.Marshal(out.Result)
			if _, e = s.Store.Pool.Exec(ctx, `WITH changed AS (UPDATE upload_sessions SET state='completed',result=$2,error_code='',error_message='',updated_at=now() WHERE id=$1 AND state='checking' RETURNING import_batch_item_id) UPDATE import_batch_items SET state='completed',result=$2,error_code='',error_message='',revision=revision+1,updated_at=now() WHERE id IN (SELECT import_batch_item_id FROM changed)`, id, b); e != nil {
				return out, e
			}
			out.State = "completed"
		}
	}
	rows, e := s.Store.Pool.Query(ctx, `SELECT part,size,sha256,storage_key FROM upload_chunks WHERE upload_id=$1 ORDER BY part`, id)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var c Chunk
		if e = rows.Scan(&c.Part, &c.Size, &c.SHA256, &c.Key); e != nil {
			return out, e
		}
		out.Parts = append(out.Parts, c)
		out.ReceivedBytes += c.Size
	}
	if (out.State == "uploading" || out.State == "checking") && time.Now().After(out.ExpiresAt) {
		out.State = "expired"
	}
	return out, rows.Err()
}
func (s *Service) List(ctx context.Context, p data.Principal, projectID, branchID string) (Listing, error) {
	out := Listing{Items: []Session{}}
	if e := s.authorize(ctx, p, projectID, branchID, false); e != nil {
		return out, e
	}
	rows, e := s.Store.Pool.Query(ctx, `SELECT id FROM upload_sessions WHERE workspace_id=$1 AND user_id=$2 AND project_id=$3 AND branch_id=$4 ORDER BY created_at DESC LIMIT 200`, p.WorkspaceID, p.UserID, projectID, branchID)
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
	rows.Close()
	if e = rows.Err(); e != nil {
		return out, e
	}
	for _, id := range ids {
		item, e := s.Get(ctx, p, id)
		if e != nil {
			return out, e
		}
		out.Items = append(out.Items, item)
	}
	out.Quota, e = s.quota(ctx, p)
	return out, e
}
func (s *Service) writable(ctx context.Context, p data.Principal, id string) (Session, error) {
	v, e := s.Get(ctx, p, id)
	if e != nil {
		return v, e
	}
	if e = s.authorize(ctx, p, v.ProjectID, v.BranchID, true); e != nil {
		return v, e
	}
	return v, nil
}
func (s *Service) chunkPath(id string, part int, sum string) (string, string, error) {
	key := fmt.Sprintf("uploads/%s/%06d-%s", id, part, sum)
	path, e := s.Assets.Path(key)
	return key, path, e
}
func (s *Service) Put(ctx context.Context, p data.Principal, id string, part int, sum string, reader io.Reader) (Session, error) {
	if !validHash(sum) || part < 0 {
		return Session{}, domain.E("invalid_argument", "分片身份或校验值无效")
	}
	unlock, e := s.lock(ctx, id)
	if e != nil {
		return Session{}, e
	}
	defer unlock()
	v, e := s.writable(ctx, p, id)
	if e != nil {
		return v, e
	}
	if v.State != "uploading" {
		return v, domain.E("upload_not_writable", "此上传已停止接收新内容")
	}
	if int64(part) >= (v.Size+v.ChunkSize-1)/v.ChunkSize {
		return v, domain.E("invalid_argument", "分片超出原件范围")
	}
	expected := v.ChunkSize
	if remaining := v.Size - int64(part)*v.ChunkSize; remaining <= 0 {
		return v, domain.E("invalid_argument", "分片超出原件范围")
	} else if remaining < expected {
		expected = remaining
	}
	key, path, e := s.chunkPath(id, part, sum)
	if e != nil {
		return v, e
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return v, e
	}
	f, e := os.CreateTemp(filepath.Dir(path), "receiving-*")
	if e != nil {
		return v, e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, h), io.LimitReader(reader, expected+1))
	if e == nil {
		e = f.Sync()
	}
	closeErr := f.Close()
	if e != nil {
		return v, e
	}
	if closeErr != nil {
		return v, closeErr
	}
	if n != expected || hex.EncodeToString(h.Sum(nil)) != sum {
		return v, domain.E("checksum_mismatch", "分片大小或内容校验不符，已确认部分未改变")
	}
	repeated := false
	for _, c := range v.Parts {
		if c.Part == part {
			if c.SHA256 != sum || c.Size != n {
				return v, domain.E("idempotency_conflict", "已确认分片不能替换为不同内容")
			}
			repeated = true
		}
	}
	if actual, size, err := objectstore.HashFile(path); err != nil || actual != sum || size != n {
		if err == nil {
			os.Remove(path)
			if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
				return v, e
			}
		}
		if e = os.Rename(tmp, path); e != nil {
			return v, e
		}
	}
	if e = s.Assets.Ready(ctx); e != nil {
		return v, e
	}
	if s.Assets.ObjectStore != nil {
		if e = s.Assets.ObjectStore.PutFile(ctx, objectstore.Key(p.WorkspaceID, key), path, "application/octet-stream", v.Name, sum); e != nil {
			return v, e
		}
	}
	// Recheck revocation after the potentially slow network transfer.
	if e = s.authorize(ctx, p, v.ProjectID, v.BranchID, true); e != nil {
		return v, e
	}
	if repeated {
		return v, nil
	}
	_, e = s.Store.Pool.Exec(ctx, `INSERT INTO upload_chunks(upload_id,part,sha256,size,storage_key) VALUES($1,$2,$3,$4,$5)`, id, part, sum, n, key)
	if e != nil {
		return v, e
	}
	_, e = s.Store.Pool.Exec(ctx, `UPDATE upload_sessions SET updated_at=now() WHERE id=$1`, id)
	if e != nil {
		return v, e
	}
	return s.Get(ctx, p, id)
}
func (s *Service) terminal(ctx context.Context, id, state string, cause error) error {
	code, msg := "", ""
	var de *domain.Error
	if errors.As(cause, &de) {
		code, msg = de.Code, de.Message
	}
	_, err := s.Store.Pool.Exec(ctx, `WITH changed AS (UPDATE upload_sessions SET state=$2,error_code=$3,error_message=$4,updated_at=now() WHERE id=$1 RETURNING import_batch_item_id) UPDATE import_batch_items SET state=$2,error_code=$3,error_message=$4,revision=revision+1,updated_at=now() WHERE id IN (SELECT import_batch_item_id FROM changed) AND $2 IN ('failed','cancelled','expired') AND state NOT IN ('completed','skipped','cancelled')`, id, state, code, msg)
	return err
}
func (s *Service) Complete(ctx context.Context, p data.Principal, id string) (Session, error) {
	unlock, e := s.lock(ctx, id)
	if e != nil {
		return Session{}, e
	}
	defer unlock()
	v, e := s.writable(ctx, p, id)
	if e != nil {
		return v, e
	}
	if v.State == "completed" {
		return v, nil
	}
	if v.State != "uploading" && v.State != "checking" {
		return v, domain.E("upload_not_writable", "此任务已取消、过期或校验失败")
	}
	if v.ReceivedBytes != v.Size || len(v.Parts) != int((v.Size+v.ChunkSize-1)/v.ChunkSize) {
		return v, domain.E("upload_incomplete", "原件尚未完整传输，请继续上传缺少的部分")
	}
	if e = s.terminal(ctx, id, "checking", nil); e != nil {
		return v, e
	}
	if e = s.Assets.Ready(ctx); e != nil {
		return v, e
	}
	if e = os.MkdirAll(s.Assets.Root, 0700); e != nil {
		return v, e
	}
	f, e := os.CreateTemp(s.Assets.Root, "assembled-*")
	if e != nil {
		return v, e
	}
	defer os.Remove(f.Name())
	defer f.Close()
	h := sha256.New()
	for part, c := range v.Parts {
		if part != c.Part {
			return v, domain.E("upload_incomplete", "存在缺少的分片")
		}
		path, e := s.Assets.Path(c.Key)
		if e != nil {
			return v, e
		}
		if sum, size, err := objectstore.HashFile(path); err != nil || sum != c.SHA256 || size != c.Size {
			if s.Assets.ObjectStore == nil {
				return v, domain.E("storage_unavailable", "已确认分片暂时不可读，请检查素材存储")
			}
			os.Remove(path)
			if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
				return v, e
			}
			if e = s.Assets.ObjectStore.Materialize(ctx, objectstore.Key(p.WorkspaceID, c.Key), path, c.SHA256, c.Size); e != nil {
				return v, e
			}
		}
		chunk, e := os.Open(path)
		if e != nil {
			return v, e
		}
		_, e = io.Copy(io.MultiWriter(f, h), chunk)
		chunk.Close()
		if e != nil {
			return v, e
		}
	}
	if hex.EncodeToString(h.Sum(nil)) != v.SHA256 {
		e = domain.E("checksum_mismatch", "完整原件校验失败，未登记可用素材")
		if markErr := s.terminal(ctx, id, "failed", e); markErr != nil {
			return v, markErr
		}
		return v, e
	}
	if _, e = f.Seek(0, 0); e != nil {
		return v, e
	}
	asset, take, e := s.Assets.RegisterResumable(ctx, p, v.ProjectID, v.BranchID, v.EntityID, v.ID, v.Name, v.MIME, f, v.Size, v.SHA256, v.Kind)
	if e != nil {
		var de *domain.Error
		if errors.As(e, &de) && de.Code == "duplicate_review_required" {
			if markErr := s.markImportDuplicate(ctx, id); markErr != nil {
				return v, markErr
			}
			return v, e
		}
		if errors.As(e, &de) && (de.Code == "unsupported_format" || de.Code == "media_probe_failed" || de.Code == "file_too_large" || de.Code == "checksum_mismatch") {
			if markErr := s.terminal(ctx, id, "failed", e); markErr != nil {
				return v, markErr
			}
		}
		return v, e
	}
	result, _ := json.Marshal(Result{Asset: asset, Take: take})
	_, e = s.Store.Pool.Exec(ctx, `WITH changed AS (UPDATE upload_sessions SET state='completed',result=$2,error_code='',error_message='',updated_at=now() WHERE id=$1 RETURNING import_batch_item_id) UPDATE import_batch_items SET state='completed',result=$2,error_code='',error_message='',revision=revision+1,updated_at=now() WHERE id IN (SELECT import_batch_item_id FROM changed)`, id, result)
	if e != nil {
		return v, e
	}
	return s.Get(ctx, p, id)
}
func (s *Service) Cancel(ctx context.Context, p data.Principal, id string) (Session, error) {
	unlock, e := s.lock(ctx, id)
	if e != nil {
		return Session{}, e
	}
	defer unlock()
	v, e := s.writable(ctx, p, id)
	if e != nil {
		return v, e
	}
	if v.State == "completed" {
		return v, domain.E("upload_completed", "素材已经登记，取消上传不会删除该素材")
	}
	if v.State == "uploading" || v.State == "checking" {
		if e = s.terminal(ctx, id, "cancelled", nil); e != nil {
			return v, e
		}
	}
	return s.Get(ctx, p, id)
}

// Cleanup runs from the API lifetime, and removes only terminal session staging
// prefixes. Final content-addressed objects are never under these prefixes.
func (s *Service) Cleanup(ctx context.Context) error {
	rows, e := s.Store.Pool.Query(ctx, `SELECT id,workspace_id FROM upload_sessions WHERE cleaned_at IS NULL AND (state IN ('completed','failed','cancelled','expired') OR expires_at<now()) LIMIT 100`)
	if e != nil {
		return e
	}
	type item struct{ id, workspace string }
	items := []item{}
	for rows.Next() {
		var x item
		if e = rows.Scan(&x.id, &x.workspace); e != nil {
			rows.Close()
			return e
		}
		items = append(items, x)
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return e
	}
	for _, x := range items {
		if e = s.cleanupOne(ctx, x.id, x.workspace); e != nil {
			return e
		}
	}
	return nil
}
func (s *Service) cleanupOne(ctx context.Context, id, workspace string) error {
	if !domain.ValidID(id) || !domain.ValidID(workspace) {
		return domain.E("invalid_argument", "清理范围无效")
	}
	unlock, e := s.lock(ctx, id)
	if e != nil {
		return e
	}
	defer unlock()
	var state string
	var expires time.Time
	e = s.Store.Pool.QueryRow(ctx, `SELECT state,expires_at FROM upload_sessions WHERE id=$1`, id).Scan(&state, &expires)
	if e != nil {
		return e
	}
	if state == "uploading" || state == "checking" {
		if time.Now().Before(expires) {
			return nil
		}
		// A committed Asset can outlive a lost session completion receipt.
		var committed bool
		if state == "checking" {
			var project string
			if e = s.Store.Pool.QueryRow(ctx, `SELECT project_id FROM upload_sessions WHERE id=$1`, id).Scan(&project); e != nil {
				return e
			}
			assetID, _ := OutputIDs(workspace, project, id)
			if e = s.Store.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM assets a JOIN upload_sessions u ON u.id=$1 WHERE a.id=$2 AND a.sha256=u.sha256 AND a.size=u.size)`, id, assetID).Scan(&committed); e != nil {
				return e
			}
		}
		if !committed {
			if e = s.terminal(ctx, id, "expired", nil); e != nil {
				return e
			}
		}
	}
	if e = s.Assets.Ready(ctx); e != nil {
		return e
	}
	prefix := objectstore.Key(workspace, "uploads/"+id+"/")
	if s.Assets.ObjectStore != nil {
		if e = s.Assets.ObjectStore.RemovePrefix(ctx, prefix); e != nil {
			return e
		}
	}
	path, e := s.Assets.Path("uploads/" + id)
	if e != nil {
		return e
	}
	if e = os.RemoveAll(path); e != nil {
		return e
	}
	_, e = s.Store.Pool.Exec(ctx, `UPDATE upload_sessions SET cleaned_at=now() WHERE id=$1`, id)
	return e
}
func (s *Service) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		clean, cancel := context.WithTimeout(ctx, 2*time.Minute)
		s.Cleanup(clean)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// OutputIDs allows lost completion receipts to be independently reconciled.
func OutputIDs(workspace, project, operation string) (asset, take string) {
	c := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+workspace+":"+project+":"+operation)).String()
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte(c+":asset")).String(), uuid.NewSHA1(uuid.NameSpaceURL, []byte(c+":take")).String()
}
