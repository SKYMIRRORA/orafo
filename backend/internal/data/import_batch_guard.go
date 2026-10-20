package data

import (
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Called inside the existing project-locked asset.import transaction. A lookup
// before uploading is advisory; this check is authoritative at registration.
func (x *commandTx) guardImportBatch(asset domain.Row) error {
	if !domain.ValidID(x.c.CorrelationID) {
		return nil
	}
	var item, batch, itemBatch, workspace, owner, project, branch, itemWorkspace, itemProject, batchWorkspace, batchOwner, batchProject, batchBranch, state, decision, sum, name string
	var size int64
	var ordinal int
	e := x.tx.QueryRow(x.ctx, `SELECT i.id,b.id,i.batch_id,u.workspace_id,u.user_id,u.project_id,u.branch_id,i.workspace_id,i.project_id,b.workspace_id,b.user_id,b.project_id,b.branch_id,i.state,i.decision,i.sha256,i.name,i.size,i.ordinal FROM upload_sessions u JOIN import_batch_items i ON i.id=u.import_batch_item_id JOIN import_batches b ON b.id=u.import_batch_id WHERE u.id=$1 FOR UPDATE OF i,u`, x.c.CorrelationID).Scan(&item, &batch, &itemBatch, &workspace, &owner, &project, &branch, &itemWorkspace, &itemProject, &batchWorkspace, &batchOwner, &batchProject, &batchBranch, &state, &decision, &sum, &name, &size, &ordinal)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	if workspace != x.p.WorkspaceID || owner != x.p.UserID || project != x.c.ProjectID || branch != x.c.BranchID || itemWorkspace != workspace || itemProject != project || batchWorkspace != workspace || batchOwner != owner || batchProject != project || batchBranch != branch || itemBatch != batch {
		return domain.E("scope_mismatch", "导入项与当前原件登记范围不符")
	}
	expectedCommand := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo:artifact:"+workspace+":"+project+":"+x.c.CorrelationID)).String()
	expectedAsset := uuid.NewSHA1(uuid.NameSpaceURL, []byte(expectedCommand+":asset")).String()
	if x.c.CommandID != expectedCommand || domain.String(asset, "id") != expectedAsset || domain.String(asset, "sha256") != sum || int64(domain.Number(asset, "size")) != size || domain.String(asset, "name") != name {
		return domain.E("scope_mismatch", "登记内容必须对应本项已冻结的原件和上传身份")
	}
	if state != "ready" && state != "uploading" && state != "checking" {
		return domain.E("import_item_not_ready", "此项尚未核对、已跳过或已停止，不能登记原件")
	}
	if decision != "keep" {
		var duplicate bool
		e = x.tx.QueryRow(x.ctx, `SELECT EXISTS(SELECT 1 FROM assets WHERE workspace_id=$1 AND project_id=$2 AND sha256=$3 AND size=$4) OR EXISTS(SELECT 1 FROM import_batch_items i LEFT JOIN upload_sessions u ON u.id=i.upload_id WHERE i.batch_id=$5 AND i.ordinal<$6 AND i.sha256=$3 AND i.size=$4 AND i.state NOT IN ('failed','cancelled','skipped','expired') AND (u.id IS NULL OR u.state='completed' OR (u.state IN ('uploading','checking') AND u.expires_at>now())))`, workspace, project, sum, size, batch, ordinal).Scan(&duplicate)
		if e != nil {
			return e
		}
		if duplicate {
			return domain.E("duplicate_review_required", "已有相同字节原件或本批较早文件，请核对后选择跳过或保留另一份登记")
		}
	}
	// Prevent a stale skip/cancel decision, made before registration, from winning
	// after the asset transaction commits. Rollback also rolls back this marker.
	_, e = x.tx.Exec(x.ctx, `UPDATE import_batch_items SET state='checking',revision=revision+1,updated_at=now() WHERE id=$1`, item)
	return e
}
