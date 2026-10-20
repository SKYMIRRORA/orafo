package uploads

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Service) insertSession(ctx context.Context, p data.Principal, in Input) error {
	tx, e := s.Store.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = authorizeImportTx(ctx, tx, p, in.ProjectID, in.BranchID); e != nil {
		return e
	}
	if in.ImportBatchID != "" {
		var project, branch, relative, name, kind, mime, sum, uploadID, state, decision string
		var size int64
		e = tx.QueryRow(ctx, `SELECT b.project_id,b.branch_id,i.relative_path,i.name,i.kind,i.mime_type,i.sha256,COALESCE(i.upload_id::text,''),i.state,i.decision,i.size FROM import_batch_items i JOIN import_batches b ON b.id=i.batch_id WHERE i.id=$1 AND b.id=$2 AND b.workspace_id=$3 AND b.user_id=$4 AND i.workspace_id=b.workspace_id AND i.project_id=b.project_id FOR UPDATE OF i`, in.ImportBatchItemID, in.ImportBatchID, p.WorkspaceID, p.UserID).Scan(&project, &branch, &relative, &name, &kind, &mime, &sum, &uploadID, &state, &decision, &size)
		if errors.Is(e, pgx.ErrNoRows) {
			return domain.E("not_found", "上传对应的导入项不存在")
		}
		if e != nil {
			return e
		}
		if project != in.ProjectID || branch != in.BranchID || relative != in.RelativePath || name != in.Name || kind != in.Kind || mime != in.MIME || sum != in.SHA256 || size != in.Size || uploadID != in.ID || in.EntityID != "" {
			return domain.E("scope_mismatch", "上传必须使用导入项已冻结的文件和范围")
		}
		if state != "ready" && state != "uploading" {
			return domain.E("import_item_not_ready", "请先核对本项；跳过或结束的文件不能继续上传")
		}
	}
	_, e = tx.Exec(ctx, `INSERT INTO upload_sessions(id,workspace_id,user_id,project_id,branch_id,entity_id,name,kind,mime_type,size,sha256,chunk_size,expires_at,relative_path,import_batch_id,import_batch_item_id) VALUES($1,$2,$3,$4,$5,NULLIF($6,'')::uuid,$7,$8,$9,$10,$11,$12,now()+interval '24 hours',$13,NULLIF($14,'')::uuid,NULLIF($15,'')::uuid)`, in.ID, p.WorkspaceID, p.UserID, in.ProjectID, in.BranchID, in.EntityID, in.Name, in.Kind, in.MIME, in.Size, in.SHA256, ChunkSize, in.RelativePath, in.ImportBatchID, in.ImportBatchItemID)
	if e != nil {
		return e
	}
	if in.ImportBatchItemID != "" {
		if _, e = tx.Exec(ctx, `UPDATE import_batch_items SET state='uploading',revision=revision+1,updated_at=now() WHERE id=$1`, in.ImportBatchItemID); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}

func (s *Service) markImportDuplicate(ctx context.Context, uploadID string) error {
	_, e := s.Store.Pool.Exec(ctx, `UPDATE import_batch_items i SET state='needs_review',error_code='duplicate_review_required',error_message='登记前发现相同字节，请重新核对并决定',revision=i.revision+1,updated_at=now() FROM upload_sessions u WHERE u.id=$1 AND u.import_batch_item_id=i.id AND i.state NOT IN ('completed','skipped','cancelled','failed')`, uploadID)
	return e
}
