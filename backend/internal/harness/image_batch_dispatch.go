package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func checkImageBatchBindingTx(ctx context.Context, tx pgx.Tx, run Run, operation string) error {
	b := run.ImageBatch
	if b == nil || operation != fmt.Sprintf("%s-step-0001", run.ID) || b.OperationID != operation || b.Ordinal < 0 || b.Ordinal > 3 || run.Modality != "image" || run.Mode != "delegate" || run.Budget.MaxSteps != 1 || run.Budget.MaxImages != 1 {
		return imageBatchError("IMAGE_BATCH_BINDING_CONFLICT", "原批次子任务绑定不可核对，未回退普通准入")
	}
	var raw []byte
	var scope Scope
	var digest, state string
	err := tx.QueryRow(ctx, `SELECT i.binding,a.workspace_id::text,a.project_id::text,a.branch_id::text,a.actor_id::text,a.request_digest,a.state FROM runtime_image_batch_items i JOIN runtime_image_batch_admissions a USING(batch_id) WHERE i.batch_id=$1 AND i.ordinal=$2 AND i.run_id=$3 AND i.operation_id=$4`, b.BatchID, b.Ordinal, run.ID, operation).Scan(&raw, &scope.WorkspaceID, &scope.ProjectID, &scope.BranchID, &scope.ActorID, &digest, &state)
	if err != nil {
		return imageBatchUnavailable()
	}
	var saved ImageBatchBinding
	if json.Unmarshal(raw, &saved) != nil || !reflect.DeepEqual(saved, *b) || digest != b.RequestDigest || state != "accepted" || scope.WorkspaceID != run.Scope.WorkspaceID || scope.ProjectID != run.Scope.ProjectID || scope.BranchID != run.Scope.BranchID || scope.ActorID != run.Scope.ActorID {
		return imageBatchError("IMAGE_BATCH_BINDING_CONFLICT", "原批次子任务、作者或冻结请求不一致")
	}
	receipt, err := imageBatchReadTx(ctx, tx, run.Scope, b.BatchID)
	if err != nil {
		return err
	}
	var request ImageBatchCreateRequest
	if json.Unmarshal(receipt.Request, &request) != nil || b.Ordinal >= len(request.Items) || request.Items[b.Ordinal].ID != run.ID || len(run.Scope.ObjectIDs) != 1 || run.Scope.ObjectIDs[0] != request.TargetObjectID {
		return imageBatchUnavailable()
	}
	if b.ExecutionPolicy != request.ExecutionPolicy {
		return imageBatchUnavailable()
	}
	if b.ExecutionPolicy == "sequential-v1" {
		previous := []string{}
		for ordinal := 0; ordinal < b.Ordinal; ordinal++ {
			previous = append(previous, request.Items[ordinal].ID)
		}
		if len(previous) != len(b.PreviousRunIDs) || len(previous) > 0 && !reflect.DeepEqual(previous, b.PreviousRunIDs) {
			return imageBatchUnavailable()
		}
		if err := checkSequentialImageBatchPredecessors(ctx, tx, b); err != nil {
			return err
		}
	}
	in := request.Items[b.Ordinal]
	in.Budget.Defaults()
	if in.SessionID == "" {
		in.SessionID = in.ID
	}
	if run.Goal != in.Goal || run.Size != in.Size || run.SessionID != in.SessionID || run.Budget != in.Budget || run.ImageProvider != in.ImageProvider || run.ImageCapabilityID != string(in.ImageCapabilityID) || !reflect.DeepEqual(run.ReferenceFence, in.ReferenceFence) || !reflect.DeepEqual(run.ReferenceAssetIDs, in.ReferenceAssetIDs) {
		return imageBatchError("IMAGE_BATCH_BINDING_CONFLICT", "原批次图片原文与冻结请求不一致")
	}
	var slot bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM billing_inflight WHERE workspace_id=$1 AND action='generation' AND slot=$2)`, run.Scope.WorkspaceID, operation).Scan(&slot); err != nil {
		return err
	}
	if !slot {
		return imageBatchError("IMAGE_BATCH_RESERVATION_CONFLICT", "原批次预留已结束，不会新建名额或重新派发")
	}
	return nil
}

func checkImageBatchSourceTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if err := projectAuthoringAuthority(ctx, tx, run.Scope); err != nil {
		return err
	}
	if err := validateBranch(ctx, tx, run.Scope, true); err != nil {
		return err
	}
	if err := checkProjectProduction(ctx, tx, run.Scope); err != nil {
		return err
	}
	if err := lockReferenceFence(ctx, tx, run); err != nil {
		return err
	}
	if len(run.ReferenceAssetIDs) > 0 {
		var withdrawn bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM asset_trash WHERE workspace_id=$1 AND asset_id=ANY($2::uuid[]) AND trashed)`, run.Scope.WorkspaceID, run.ReferenceAssetIDs).Scan(&withdrawn); err != nil {
			return err
		}
		if withdrawn {
			return imageBatchError("IMAGE_REFERENCE_SOURCE_UNAVAILABLE", "原批次参考已撤回，停止新派发")
		}
		for _, id := range run.ReferenceAssetIDs {
			var found string
			if err := tx.QueryRow(ctx, `SELECT id::text FROM assets WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, id, run.Scope.WorkspaceID, run.Scope.ProjectID).Scan(&found); err != nil {
				return err
			}
		}
	}
	var revision int64
	if run.TargetSnapshot == nil || len(run.Scope.ObjectIDs) != 1 {
		return imageBatchUnavailable()
	}
	if err := tx.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, run.Scope.ObjectIDs[0], run.Scope.WorkspaceID, run.Scope.ProjectID, run.Scope.BranchID).Scan(&revision); err != nil {
		return err
	}
	if revision != run.TargetSnapshot.Revision {
		return imageBatchError("IMAGE_BATCH_SOURCE_CONFLICT", "原图片目标已修改，尚未发送的原批次子任务停止新派发")
	}
	return checkImageBatchBriefTx(ctx, tx, run)
}

func checkImageBatchBriefTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.Brief != nil {
		current, err := data.ResolveBriefInputsTx(ctx, tx, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs)
		if err != nil {
			return err
		}
		if !current.Ready || !reflect.DeepEqual(current.Revisions, run.Brief.Revisions) {
			return imageBatchError("BRIEF_REVISION_CONFLICT", "原批次需求或参考已变化，停止新派发")
		}
	}
	return nil
}

func lockImageBatchFirstAttempt(ctx context.Context, tx pgx.Tx, run Run, a Attempt) error {
	if run.ImageBatch == nil {
		return nil
	}
	if a.Request.Decision != nil {
		return imageBatchError("IMAGE_BATCH_QUOTE_CONFLICT", "图片批次不能混入决策派发")
	}
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE operation_id=$1)`, a.OperationID).Scan(&exists); err != nil {
		return err
	}
	// Never reinterpret an original receipt/unknown operation as new admission.
	if exists {
		return nil
	}
	if err := checkImageBatchSourceTx(ctx, tx, run); err != nil {
		return err
	}
	return checkImageBatchBindingTx(ctx, tx, run, a.OperationID)
}

func (r *Repository) checkImageBatchReservation(ctx context.Context, run Run, operation string) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = checkImageBatchBindingTx(ctx, tx, run, operation); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (a *Activities) guardImageBatchProvider(ctx context.Context, run Run, req gateway.Request) error {
	if run.ImageBatch == nil {
		return nil
	}
	if req.Decision != nil {
		return imageBatchError("IMAGE_BATCH_QUOTE_CONFLICT", "图片批次不能混入决策派发")
	}
	if err := a.guard(ctx, run); err != nil {
		return err
	}
	model, cfg, err := imageBatchRoute(a.Gateway, run)
	if err != nil {
		return err
	}
	if model != run.ImageBatch.RouteModel || cfg != run.ImageBatch.RouteConfigurationID {
		return imageBatchError("IMAGE_BATCH_ROUTE_CONFLICT", "原批次模型配置已变化，未换模型或重报价格")
	}
	quote, err := QuoteProvider(a.Gateway, req)
	if err != nil {
		return err
	}
	if quote != run.ImageBatch.Quote || req.Modality != "image" || req.Count != 1 || req.Size != run.Size || req.ImageProvider != run.ImageProvider || req.ImageEdit != nil || req.Reference != nil || req.Speech != nil || req.Video != nil || len(req.Tools) > 0 {
		return imageBatchError("IMAGE_BATCH_QUOTE_CONFLICT", "实际图片请求与原批次报价不一致，未发送")
	}
	tx, err := a.Repo.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = checkImageBatchSourceTx(ctx, tx, run); err != nil {
		return err
	}
	current, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, run.ID))
	if err != nil {
		return err
	}
	if current.Control != "" || current.State != Running || current.PlanRevision != run.PlanRevision {
		return imageBatchError("CONTROL_PENDING", "原批次子任务已暂停或取消，停止新派发")
	}
	if !reflect.DeepEqual(current.ImageBatch, run.ImageBatch) || !reflect.DeepEqual(current.Scope, run.Scope) || !reflect.DeepEqual(current.TargetSnapshot, run.TargetSnapshot) {
		return imageBatchError("IMAGE_BATCH_BINDING_CONFLICT", "原批次子任务绑定不可替换")
	}
	if err = checkImageBatchBindingTx(ctx, tx, current, req.OperationID); err != nil {
		return err
	}
	if err = checkImageBatchReferenceBytesTx(ctx, tx, current, req); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func checkImageBatchReferenceBytesTx(ctx context.Context, tx pgx.Tx, run Run, req gateway.Request) error {
	refs := len(run.ReferenceAssetIDs)
	multi := run.ImageCapabilityID == gateway.SeedreamReferenceCapability || refs > 0 && run.ImageProvider == ""
	if multi {
		if req.ImageReferencePlan == nil || req.ImageReferencePlan.Model != run.ImageBatch.RouteModel || req.ImageReferencePlan.ConfigurationDigest != run.ImageBatch.RouteConfigurationID || req.RunID != run.ID || (!reflect.DeepEqual(req.ReferenceAssetIDs, run.ReferenceAssetIDs) && !(refs == 0 && len(req.ReferenceAssetIDs) == 0)) {
			return imageBatchError("IMAGE_BATCH_BINDING_CONFLICT", "实际参考图片计划与原批次不一致")
		}
	} else if req.ImageReferencePlan != nil {
		return imageBatchError("IMAGE_BATCH_BINDING_CONFLICT", "普通图片不能暗换参考通道")
	}
	if refs == 0 && !multi {
		if req.ImageReferences != nil {
			return imageBatchError("IMAGE_BATCH_BINDING_CONFLICT", "普通图片不能暗加参考")
		}
		return nil
	}
	if req.ImageReferences == nil || len(req.ImageReferences.Images) != refs {
		return imageBatchError("IMAGE_BATCH_BINDING_CONFLICT", "实际参考图片数量不一致")
	}
	for i, id := range run.ReferenceAssetIDs {
		var sha, mime string
		var width, height int
		if err := tx.QueryRow(ctx, `SELECT sha256,mime_type,width,height FROM assets WHERE id=$1 AND workspace_id=$2 AND project_id=$3`, id, run.Scope.WorkspaceID, run.Scope.ProjectID).Scan(&sha, &mime, &width, &height); err != nil {
			return err
		}
		image := req.ImageReferences.Images[i]
		if image.Index != i+1 || image.Role != projectReferenceRole || image.SHA256 != sha || imageHash(image.Data) != sha || image.MIME != mime || image.Width != width || image.Height != height || image.Orientation != 1 {
			return imageBatchError("IMAGE_REFERENCE_SOURCE_UNAVAILABLE", "实际参考原件与原批次登记字节不一致")
		}
	}
	return nil
}

// Only a certified pre-attempt stop or a completed accounting record releases
// this original slot. No age/timeout/404/terminal Run proves an unknown send safe.
// This is called after the Run transaction committed: workspace -> Run, never
// while holding a Run connection and borrowing the pool (MaxConns=1 is valid).
func (r *Repository) releaseImageBatchStopped(ctx context.Context, run Run) error {
	if run.ImageBatch == nil {
		return nil
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR NO KEY UPDATE`, run.Scope.WorkspaceID); err != nil {
		return err
	}
	current, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID))
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(current.ImageBatch, run.ImageBatch) {
		return imageBatchUnavailable()
	}
	binding := current.ImageBatch
	var owns bool
	if binding.OperationID != fmt.Sprintf("%s-step-0001", current.ID) {
		return imageBatchError("IMAGE_BATCH_BINDING_CONFLICT", "原批次成员不可核对，未释放任何容量")
	}
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_image_batch_items i JOIN runtime_image_batch_admissions a USING(batch_id) WHERE i.batch_id=$1 AND i.ordinal=$2 AND i.run_id=$3 AND i.operation_id=$4 AND i.binding=$5::jsonb AND a.request_digest=$6 AND a.workspace_id::text=$7 AND a.project_id::text=$8 AND a.branch_id::text=$9 AND a.actor_id::text=$10 AND a.state='accepted')`, binding.BatchID, binding.Ordinal, current.ID, binding.OperationID, marshal(binding), binding.RequestDigest, current.Scope.WorkspaceID, current.Scope.ProjectID, current.Scope.BranchID, current.Scope.ActorID).Scan(&owns); err != nil {
		return err
	}
	if !owns {
		return imageBatchError("IMAGE_BATCH_BINDING_CONFLICT", "原批次成员不可核对，未释放任何容量")
	}
	if current.Control != "cancel" && !current.State.Terminal() {
		return tx.Commit(ctx)
	}
	var attempts, unresolved, held int
	if err = tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE status NOT IN ('succeeded','failed') OR (status='failed' AND COALESCE(error->>'certainty','unknown_outcome') NOT IN ('not_dispatched','confirmed_failed'))) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts, &unresolved); err != nil {
		return err
	}
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM billing_holds WHERE workspace_id=$1 AND operation_id=$2 AND status='held'`, run.Scope.WorkspaceID, run.ImageBatch.OperationID).Scan(&held); err != nil {
		return err
	}
	if unresolved > 0 || held > 0 {
		return tx.Commit(ctx)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM billing_inflight WHERE workspace_id=$1 AND action='generation' AND slot=$2`, run.Scope.WorkspaceID, run.ImageBatch.OperationID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
