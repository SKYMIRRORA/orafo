package uploads

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

const MaxBatchItems = 1000

type ImportItemInput struct {
	ID           string `json:"id"`
	RelativePath string `json:"relativePath"`
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	MIME         string `json:"mimeType"`
	Kind         string `json:"kind"`
}
type ImportBatchInput struct {
	ID        string            `json:"id"`
	ProjectID string            `json:"projectId"`
	BranchID  string            `json:"branchId"`
	Name      string            `json:"name"`
	Items     []ImportItemInput `json:"items"`
}
type ImportItem struct {
	ImportItemInput
	Ordinal          int     `json:"ordinal"`
	SHA256           string  `json:"sha256"`
	UploadID         string  `json:"uploadId,omitempty"`
	State            string  `json:"state"`
	Decision         string  `json:"decision,omitempty"`
	DuplicateAssetID string  `json:"duplicateAssetId,omitempty"`
	DuplicateItemID  string  `json:"duplicateItemId,omitempty"`
	ErrorCode        string  `json:"errorCode,omitempty"`
	ErrorMessage     string  `json:"errorMessage,omitempty"`
	Result           *Result `json:"result,omitempty"`
	Revision         int64   `json:"revision"`
	ReceivedBytes    int64   `json:"receivedBytes"`
}
type ImportBatch struct {
	ID        string       `json:"id"`
	ProjectID string       `json:"projectId"`
	BranchID  string       `json:"branchId"`
	Name      string       `json:"name"`
	Revision  int64        `json:"revision"`
	CreatedAt time.Time    `json:"createdAt"`
	Items     []ImportItem `json:"items"`
}
type DuplicateMatch struct {
	Kind         string `json:"kind"`
	ID           string `json:"id"`
	Name         string `json:"name"`
	RelativePath string `json:"relativePath,omitempty"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256"`
	UsageCount   int    `json:"usageCount"`
}
type ImportInspection struct {
	Item     ImportItem       `json:"item"`
	Exact    []DuplicateMatch `json:"exact"`
	SameName []DuplicateMatch `json:"sameName"`
}
type InspectImportInput struct {
	ExpectedRevision int64  `json:"expectedRevision"`
	SHA256           string `json:"sha256"`
}
type DecideImportInput struct {
	ExpectedRevision int64  `json:"expectedRevision"`
	Action           string `json:"action"`
	DuplicateAssetID string `json:"duplicateAssetId,omitempty"`
	DuplicateItemID  string `json:"duplicateItemId,omitempty"`
}

// Relative names are metadata, never storage keys. Reject rather than clean
// traversal, absolute paths, drive prefixes, or empty/dot segments.
func NormalizeRelativePath(value string) (string, error) {
	value = strings.ReplaceAll(value, "\\", "/")
	if value == "" || strings.HasPrefix(value, "/") || strings.ContainsAny(value, "\x00:") || utf8.RuneCountInString(value) > 2048 {
		return "", domain.E("invalid_relative_path", "目录路径必须是有效的相对路径")
	}
	parts := strings.Split(value, "/")
	if len(parts) > 32 {
		return "", domain.E("invalid_relative_path", "相对目录最多32层")
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || utf8.RuneCountInString(part) > 255 || strings.ContainsAny(part, "\r\n") {
			return "", domain.E("invalid_relative_path", "目录不能包含空段、点段或过长名称")
		}
	}
	return value, nil
}

func (s *Service) importBatch(ctx context.Context, p data.Principal, id string) (ImportBatch, error) {
	out := ImportBatch{Items: []ImportItem{}}
	if !domain.ValidID(id) {
		return out, domain.E("invalid_argument", "导入批次身份无效")
	}
	e := s.Store.Pool.QueryRow(ctx, `SELECT id,project_id,branch_id,name,revision,created_at FROM import_batches WHERE id=$1 AND workspace_id=$2 AND user_id=$3`, id, p.WorkspaceID, p.UserID).Scan(&out.ID, &out.ProjectID, &out.BranchID, &out.Name, &out.Revision, &out.CreatedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, domain.E("not_found", "导入批次不存在或不属于当前账户")
	}
	if e != nil {
		return out, e
	}
	if e = s.authorize(ctx, p, out.ProjectID, out.BranchID, false); e != nil {
		return out, e
	}
	rows, e := s.Store.Pool.Query(ctx, `SELECT i.id,i.relative_path,i.name,i.size,i.mime_type,i.kind,i.ordinal,i.sha256,COALESCE(i.upload_id::text,''),CASE WHEN i.state IN ('completed','skipped','cancelled','failed','expired') THEN i.state WHEN u.state IN ('uploading','checking') AND u.expires_at<now() THEN 'expired' WHEN i.state='needs_review' THEN i.state ELSE COALESCE(u.state,i.state) END,i.decision,COALESCE(i.duplicate_asset_id::text,''),COALESCE(i.duplicate_item_id::text,''),CASE WHEN i.error_code<>'' THEN i.error_code ELSE COALESCE(u.error_code,'') END,CASE WHEN i.error_message<>'' THEN i.error_message ELSE COALESCE(u.error_message,'') END,COALESCE(u.result,i.result),i.revision,COALESCE((SELECT sum(c.size) FROM upload_chunks c WHERE c.upload_id=u.id),0) FROM import_batch_items i LEFT JOIN upload_sessions u ON u.id=i.upload_id AND u.import_batch_item_id=i.id WHERE i.batch_id=$1 ORDER BY i.ordinal,i.id`, id)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var v ImportItem
		var result []byte
		if e = rows.Scan(&v.ID, &v.RelativePath, &v.Name, &v.Size, &v.MIME, &v.Kind, &v.Ordinal, &v.SHA256, &v.UploadID, &v.State, &v.Decision, &v.DuplicateAssetID, &v.DuplicateItemID, &v.ErrorCode, &v.ErrorMessage, &result, &v.Revision, &v.ReceivedBytes); e != nil {
			return out, e
		}
		if len(result) > 0 {
			if e = json.Unmarshal(result, &v.Result); e != nil {
				return out, e
			}
		}
		out.Items = append(out.Items, v)
	}
	return out, rows.Err()
}
func (s *Service) GetImportBatch(ctx context.Context, p data.Principal, id string) (ImportBatch, error) {
	return s.importBatch(ctx, p, id)
}
func (s *Service) ListImportBatches(ctx context.Context, p data.Principal, projectID, branchID string) ([]ImportBatch, error) {
	out := []ImportBatch{}
	if e := s.authorize(ctx, p, projectID, branchID, false); e != nil {
		return out, e
	}
	rows, e := s.Store.Pool.Query(ctx, `SELECT id FROM import_batches WHERE workspace_id=$1 AND user_id=$2 AND project_id=$3 AND branch_id=$4 ORDER BY created_at DESC,id LIMIT 50`, p.WorkspaceID, p.UserID, projectID, branchID)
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
		v, e := s.importBatch(ctx, p, id)
		if e != nil {
			return out, e
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *Service) CreateImportBatch(ctx context.Context, p data.Principal, in ImportBatchInput) (ImportBatch, error) {
	var empty ImportBatch
	if !domain.ValidID(in.ID) || len(in.Items) == 0 || len(in.Items) > MaxBatchItems || utf8.RuneCountInString(in.Name) > 300 {
		return empty, domain.E("invalid_argument", "批次身份、名称或文件数量无效；每批最多1000项")
	}
	if e := s.authorize(ctx, p, in.ProjectID, in.BranchID, true); e != nil {
		return empty, e
	}
	seen := map[string]bool{}
	for _, v := range in.Items {
		if !domain.ValidID(v.ID) || seen[v.ID] || v.Size < 0 {
			return empty, domain.E("invalid_argument", "每项必须有唯一身份与非负文件大小")
		}
		seen[v.ID] = true
	}
	body, _ := json.Marshal(in)
	sum := sha256.Sum256(body)
	digest := hex.EncodeToString(sum[:])
	unlock, e := s.lock(ctx, "batch:"+in.ID)
	if e != nil {
		return empty, e
	}
	defer unlock()
	var prior string
	e = s.Store.Pool.QueryRow(ctx, `SELECT manifest_hash FROM import_batches WHERE id=$1 AND workspace_id=$2 AND user_id=$3`, in.ID, p.WorkspaceID, p.UserID).Scan(&prior)
	if e == nil {
		if prior != digest {
			return empty, domain.E("idempotency_conflict", "同一批次身份不能替换文件清单")
		}
		return s.importBatch(ctx, p, in.ID)
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return empty, e
	}
	tx, e := s.Store.Pool.Begin(ctx)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback(ctx)
	if e = authorizeImportTx(ctx, tx, p, in.ProjectID, in.BranchID); e != nil {
		return empty, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO import_batches(id,workspace_id,user_id,project_id,branch_id,name,manifest_hash) VALUES($1,$2,$3,$4,$5,$6,$7)`, in.ID, p.WorkspaceID, p.UserID, in.ProjectID, in.BranchID, in.Name, digest)
	if e != nil {
		return empty, e
	}
	for ordinal, v := range in.Items {
		state, code, message := "pending", "", ""
		relative, err := NormalizeRelativePath(v.RelativePath)
		if err != nil {
			state, code, message = "failed", "invalid_relative_path", "相对路径无效；本项未上传。绝对路径没有保存"
			relative = ""
		}
		name := v.Name
		if strings.TrimSpace(name) == "" || strings.ContainsAny(name, "/\\\x00\r\n") || len(name) > 300 || utf8.RuneCountInString(name) > 255 {
			state, code, message = "failed", "invalid_name", "原文件名称无效；本项未上传"
			name = "无效文件名"
		}
		if state == "pending" && relative != "" && path.Base(relative) != name {
			state, code, message = "failed", "path_name_mismatch", "相对路径与原文件名不符；本项未上传"
		}
		if state == "pending" && (Limits()[v.Kind] == 0 || v.Size == 0 || v.Size > Limits()[v.Kind]) {
			state, code, message = "failed", "unsupported_input", "此文件的类型或大小不受支持；其他文件继续"
		}
		_, e = tx.Exec(ctx, `INSERT INTO import_batch_items(id,batch_id,workspace_id,project_id,ordinal,relative_path,name,size,mime_type,kind,state,error_code,error_message) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, v.ID, in.ID, p.WorkspaceID, in.ProjectID, ordinal, relative, name, v.Size, v.MIME, v.Kind, state, code, message)
		if e != nil {
			return empty, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return empty, e
	}
	return s.importBatch(ctx, p, in.ID)
}

func authorizeImportTx(ctx context.Context, tx pgx.Tx, p data.Principal, project, branch string) error {
	var role, status string
	e := tx.QueryRow(ctx, `SELECT m.role,p.status FROM projects p JOIN memberships m ON m.workspace_id=p.workspace_id JOIN branches b ON b.project_id=p.id WHERE p.id=$1 AND b.id=$2 AND p.workspace_id=$3 AND m.user_id=$4 AND m.disabled_at IS NULL FOR SHARE OF p,m,b`, project, branch, p.WorkspaceID, p.UserID).Scan(&role, &status)
	if errors.Is(e, pgx.ErrNoRows) {
		return domain.E("not_found", "批次范围不存在或已无权访问")
	}
	if e != nil {
		return e
	}
	if p.TokenScope == "read" || (role != "owner" && role != "editor") {
		return domain.E("forbidden", "需要素材导入权限")
	}
	if status == "archived" {
		return domain.E("project_archived", "项目已归档，不能更改导入批次")
	}
	return nil
}
func itemInBatch(batch ImportBatch, id string) (ImportItem, error) {
	for _, v := range batch.Items {
		if v.ID == id {
			return v, nil
		}
	}
	return ImportItem{}, domain.E("not_found", "文件不属于此导入批次")
}

type importQuery interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

func duplicateMatches(ctx context.Context, q importQuery, p data.Principal, batch ImportBatch, item ImportItem) ([]DuplicateMatch, []DuplicateMatch, error) {
	exact, names := []DuplicateMatch{}, []DuplicateMatch{}
	rows, e := q.Query(ctx, `SELECT a.id,a.name,a.size,a.sha256,(SELECT count(DISTINCT t.entity_id) FROM takes t WHERE t.asset_id=a.id) FROM assets a WHERE a.workspace_id=$1 AND a.project_id=$2 AND ((a.sha256=$3 AND a.size=$4) OR a.name=$5) ORDER BY a.created_at,a.id`, p.WorkspaceID, batch.ProjectID, item.SHA256, item.Size, item.Name)
	if e != nil {
		return exact, names, e
	}
	for rows.Next() {
		v := DuplicateMatch{Kind: "asset"}
		if e = rows.Scan(&v.ID, &v.Name, &v.Size, &v.SHA256, &v.UsageCount); e != nil {
			rows.Close()
			return exact, names, e
		}
		if v.SHA256 == item.SHA256 && v.Size == item.Size {
			exact = append(exact, v)
		} else {
			names = append(names, v)
		}
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return exact, names, e
	}
	rows, e = q.Query(ctx, `SELECT i.id,i.name,i.relative_path,i.size,i.sha256 FROM import_batch_items i LEFT JOIN upload_sessions u ON u.id=i.upload_id WHERE i.batch_id=$1 AND i.ordinal<$2 AND i.state NOT IN ('failed','cancelled','skipped','expired') AND (u.id IS NULL OR u.state='completed' OR (u.state IN ('uploading','checking') AND u.expires_at>now())) AND ((i.sha256=$3 AND i.size=$4 AND i.sha256<>'') OR i.name=$5) ORDER BY i.ordinal,i.id FOR SHARE OF i`, batch.ID, item.Ordinal, item.SHA256, item.Size, item.Name)
	if e != nil {
		return exact, names, e
	}
	defer rows.Close()
	for rows.Next() {
		v := DuplicateMatch{Kind: "item"}
		if e = rows.Scan(&v.ID, &v.Name, &v.RelativePath, &v.Size, &v.SHA256); e != nil {
			return exact, names, e
		}
		if v.SHA256 == item.SHA256 && v.Size == item.Size {
			exact = append(exact, v)
		} else if v.SHA256 != "" {
			names = append(names, v)
		}
	}
	return exact, names, rows.Err()
}

func (s *Service) InspectImportItem(ctx context.Context, p data.Principal, batchID, itemID string, in InspectImportInput) (ImportInspection, error) {
	out := ImportInspection{Exact: []DuplicateMatch{}, SameName: []DuplicateMatch{}}
	if !validHash(in.SHA256) {
		return out, domain.E("invalid_argument", "完整原件SHA无效")
	}
	unlock, e := s.lock(ctx, "batch:"+batchID)
	if e != nil {
		return out, e
	}
	defer unlock()
	batch, e := s.importBatch(ctx, p, batchID)
	if e != nil {
		return out, e
	}
	item, e := itemInBatch(batch, itemID)
	if e != nil {
		return out, e
	}
	if item.SHA256 != "" && item.SHA256 != in.SHA256 {
		return out, domain.E("file_changed", "所选文件内容不同，不能继续原上传；请作为新文件导入")
	}
	if item.Revision != in.ExpectedRevision {
		return out, domain.E("revision_conflict", "此项已变化，请读取原批次后核对")
	}
	if item.State == "completed" || item.State == "failed" || item.State == "cancelled" || item.State == "skipped" || item.State == "expired" {
		return out, domain.E("import_item_terminal", "此项已经结束，不能替换为另一个文件")
	}
	tx, e := s.Store.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = authorizeImportTx(ctx, tx, p, batch.ProjectID, batch.BranchID); e != nil {
		return out, e
	}
	item.SHA256 = in.SHA256
	out.Exact, out.SameName, e = duplicateMatches(ctx, tx, p, batch, item)
	if e != nil {
		return out, e
	}
	state := "ready"
	if len(out.Exact) > 0 && item.Decision != "keep" {
		state = "needs_review"
	}
	if item.UploadID == "" {
		item.UploadID = uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:import-item-upload:"+p.WorkspaceID+":"+item.ID)).String()
	}
	tag, e := tx.Exec(ctx, `UPDATE import_batch_items SET sha256=$2,upload_id=$3,state=$4,error_code='',error_message='',revision=revision+1,updated_at=now() WHERE id=$1 AND revision=$5`, item.ID, item.SHA256, item.UploadID, state, item.Revision)
	if e != nil {
		return out, e
	}
	if tag.RowsAffected() != 1 {
		return out, domain.E("revision_conflict", "此项已变化，请重新核对")
	}
	if _, e = tx.Exec(ctx, `UPDATE import_batches SET revision=revision+1,updated_at=now() WHERE id=$1`, batch.ID); e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	batch, e = s.importBatch(ctx, p, batchID)
	if e != nil {
		return out, e
	}
	out.Item, e = itemInBatch(batch, itemID)
	return out, e
}

func (s *Service) DecideImportItem(ctx context.Context, p data.Principal, batchID, itemID string, in DecideImportInput) (ImportInspection, error) {
	out := ImportInspection{Exact: []DuplicateMatch{}, SameName: []DuplicateMatch{}}
	if in.Action != "keep" && in.Action != "skip" && in.Action != "cancel" {
		return out, domain.E("invalid_argument", "请选择保留另一份、跳过或取消本项")
	}
	unlock, e := s.lock(ctx, "batch:"+batchID)
	if e != nil {
		return out, e
	}
	defer unlock()
	batch, e := s.importBatch(ctx, p, batchID)
	if e != nil {
		return out, e
	}
	item, e := itemInBatch(batch, itemID)
	if e != nil {
		return out, e
	}
	if item.Revision != in.ExpectedRevision {
		return out, domain.E("revision_conflict", "此项已变化，请读取原批次后核对")
	}
	if item.State == "completed" || item.State == "skipped" || item.State == "cancelled" || item.State == "failed" || item.State == "expired" {
		return out, domain.E("import_item_terminal", "此项已经结束")
	}
	// Serialize with chunk/complete/cancel, then update the item and its session
	// in one transaction. An invalid duplicate choice must not cancel an upload.
	if item.UploadID != "" {
		uploadUnlock, err := s.lock(ctx, item.UploadID)
		if err != nil {
			return out, err
		}
		defer uploadUnlock()
		if session, err := s.Get(ctx, p, item.UploadID); err == nil {
			if session.State == "completed" {
				return out, domain.E("upload_completed", "素材已经登记，请核验批次记录")
			}
			if session.State != "uploading" && session.State != "checking" {
				return out, domain.E("import_item_terminal", "原上传已结束，不能改变本项决定")
			}
		} else {
			var de *domain.Error
			if !errors.As(err, &de) || de.Code != "not_found" {
				return out, err
			}
		}
	}
	tx, e := s.Store.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = authorizeImportTx(ctx, tx, p, batch.ProjectID, batch.BranchID); e != nil {
		return out, e
	}
	state := "cancelled"
	if in.Action != "cancel" {
		if !validHash(item.SHA256) {
			return out, domain.E("invalid_argument", "请先核对本项完整原件")
		}
		out.Exact, out.SameName, e = duplicateMatches(ctx, tx, p, batch, item)
		if e != nil {
			return out, e
		}
		matched := false
		for _, v := range out.Exact {
			if v.Kind == "asset" && v.ID == in.DuplicateAssetID && in.DuplicateItemID == "" || v.Kind == "item" && v.ID == in.DuplicateItemID && in.DuplicateAssetID == "" {
				matched = true
			}
		}
		if !matched {
			return out, domain.E("duplicate_changed", "已选重复依据不再有效，请重新核对")
		}
		if in.Action == "skip" {
			state = "skipped"
		} else {
			state = "ready"
		}
	} else if in.DuplicateAssetID != "" || in.DuplicateItemID != "" {
		return out, domain.E("invalid_argument", "取消本项不接受重复来源")
	}
	tag, e := tx.Exec(ctx, `UPDATE import_batch_items SET state=$2,decision=$3,duplicate_asset_id=NULLIF($4,'')::uuid,duplicate_item_id=NULLIF($5,'')::uuid,error_code='',error_message='',revision=revision+1,updated_at=now() WHERE id=$1 AND revision=$6`, item.ID, state, in.Action, in.DuplicateAssetID, in.DuplicateItemID, item.Revision)
	if e != nil {
		return out, e
	}
	if tag.RowsAffected() != 1 {
		return out, domain.E("revision_conflict", "此项已变化，请重新核对")
	}
	if state == "skipped" || state == "cancelled" {
		if _, e = tx.Exec(ctx, `UPDATE upload_sessions SET state='cancelled',error_code='',error_message='',updated_at=now() WHERE id=NULLIF($1,'')::uuid AND import_batch_item_id=$2 AND state IN ('uploading','checking')`, item.UploadID, item.ID); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE import_batches SET revision=revision+1,updated_at=now() WHERE id=$1`, batch.ID); e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	batch, e = s.importBatch(ctx, p, batchID)
	if e != nil {
		return out, e
	}
	out.Item, e = itemInBatch(batch, itemID)
	return out, e
}
