package harness

import (
	"context"
	"encoding/json"
	"reflect"

	"github.com/jackc/pgx/v5"
)

// i is an immutable journal member. Run success alone is insufficient: the
// predecessor's exact operation must also have a successful receipt and a
// settled application-credit hold before the next original child may start.
const sequentialImageBatchReadySQL = `NOT EXISTS (
 SELECT 1 FROM runtime_image_batch_items prev JOIN runtime_runs p ON p.id=prev.run_id
 WHERE prev.batch_id=i.batch_id AND prev.ordinal<i.ordinal AND (
 p.state<>'succeeded' OR p.control<>'' OR
 NOT EXISTS(SELECT 1 FROM runtime_attempts ap WHERE ap.operation_id=prev.operation_id AND ap.run_id=prev.run_id AND ap.status='succeeded') OR
 NOT EXISTS(SELECT 1 FROM billing_holds hp WHERE hp.operation_id=prev.operation_id AND hp.workspace_id::text=p.workspace_id::text AND hp.status='settled')))`

const sequentialImageBatchStoppedSQL = `EXISTS (
 SELECT 1 FROM runtime_image_batch_items prev JOIN runtime_runs p ON p.id=prev.run_id
 WHERE prev.batch_id=i.batch_id AND prev.ordinal<i.ordinal AND (
 p.control<>'' OR p.state IN('failed','cancelled','paused','pausing','cancel_requested','interrupted','waiting_input','waiting_approval','waiting_external') OR
 EXISTS(SELECT 1 FROM runtime_attempts ap WHERE ap.operation_id=prev.operation_id AND ap.run_id=prev.run_id AND ap.status IN('failed','unknown_outcome','accepted_pending'))))`

// The outbox waits for predecessor Run/Attempt success using core Runtime
// tables, preserving old minimal schemas. The final guard additionally checks
// the immutable batch journal and settled credit hold before any provider call.
// Existing batches with no policy retain their original scheduling semantics.
const sequentialImageBatchOutboxSQL = `NOT EXISTS (
 SELECT 1 FROM runtime_runs child WHERE child.id=o.run_id AND child.data#>>'{imageBatch,executionPolicy}'='sequential-v1'
 AND EXISTS(SELECT 1 FROM jsonb_array_elements_text(COALESCE(child.data#>'{imageBatch,previousRunIds}','[]'::jsonb)) previous(id)
 WHERE NOT EXISTS(SELECT 1 FROM runtime_runs p WHERE p.id=previous.id AND p.state='succeeded' AND p.control=''
 AND EXISTS(SELECT 1 FROM runtime_attempts ap WHERE ap.run_id=p.id AND ap.operation_id=p.id||'-step-0001' AND ap.status='succeeded'))))`

func checkSequentialImageBatchPredecessors(ctx context.Context, tx pgx.Tx, b *ImageBatchBinding) error {
	var ready bool
	if err := tx.QueryRow(ctx, `SELECT `+sequentialImageBatchReadySQL+` FROM runtime_image_batch_items i WHERE i.batch_id=$1 AND i.ordinal=$2 AND i.operation_id=$3`, b.BatchID, b.Ordinal, b.OperationID).Scan(&ready); err != nil {
		return imageBatchUnavailable()
	}
	if !ready {
		return imageBatchError("IMAGE_BATCH_SEQUENCE_BLOCKED", "本批前序原任务尚未成功结算，后续图片没有派发；请核对原批次回执")
	}
	return nil
}

// Stop only children whose original workflow has never been delivered and
// which have no Attempt or hold at all. The predecessor's receipt/unknown hold
// is never changed. The stop is permanent even if a late receipt later arrives.
func (r *Repository) stopSequentialImageBatchTails(ctx context.Context) error {
	var present bool
	if err := r.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_outbox o JOIN runtime_runs r ON r.id=o.run_id WHERE o.delivered_at IS NULL AND o.kind='start' AND r.data#>>'{imageBatch,executionPolicy}'='sequential-v1' AND r.state='queued')`).Scan(&present); err != nil {
		return err
	}
	if !present {
		return nil
	}
	rows, err := r.Pool.Query(ctx, `SELECT i.run_id FROM runtime_image_batch_items i JOIN runtime_image_batch_admissions ba USING(batch_id) JOIN runtime_runs child ON child.id=i.run_id
 WHERE ba.state='accepted' AND ba.request->>'executionPolicy'='sequential-v1' AND child.state='queued'
 AND EXISTS(SELECT 1 FROM runtime_outbox o WHERE o.run_id=i.run_id AND o.kind='start' AND o.delivered_at IS NULL)
 AND NOT EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=i.run_id) AND `+sequentialImageBatchStoppedSQL+` ORDER BY i.batch_id,i.ordinal LIMIT 16`)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err = r.stopSequentialImageBatchTail(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repository) stopSequentialImageBatchTail(ctx context.Context, id string) error {
	var workspace, project string
	if err := r.Pool.QueryRow(ctx, `SELECT workspace_id::text,project_id::text FROM runtime_runs WHERE id=$1`, id).Scan(&workspace, &project); err != nil {
		return err
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR NO KEY UPDATE`, workspace); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `SELECT id FROM projects WHERE id=$1 FOR UPDATE`, project); err != nil {
		return err
	}
	run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, id))
	if err != nil {
		return err
	}
	if run.State != Queued || run.ImageBatch == nil || run.ImageBatch.ExecutionPolicy != "sequential-v1" {
		return tx.Commit(ctx)
	}
	var binding []byte
	var stopped, neverStarted bool
	if err = tx.QueryRow(ctx, `SELECT i.binding,`+sequentialImageBatchStoppedSQL+`,
 NOT EXISTS(SELECT 1 FROM runtime_outbox o WHERE o.run_id=i.run_id AND o.kind='start' AND o.delivered_at IS NOT NULL)
 AND NOT EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=i.run_id)
 AND NOT EXISTS(SELECT 1 FROM billing_holds h WHERE h.workspace_id=$4 AND h.operation_id=i.operation_id)
 FROM runtime_image_batch_items i JOIN runtime_image_batch_admissions ba USING(batch_id)
 WHERE i.batch_id=$1 AND i.ordinal=$2 AND i.run_id=$3 AND ba.state='accepted' AND ba.request_digest=$5 AND ba.request->>'executionPolicy'='sequential-v1'`, run.ImageBatch.BatchID, run.ImageBatch.Ordinal, id, workspace, run.ImageBatch.RequestDigest).Scan(&binding, &stopped, &neverStarted); err != nil {
		return err
	}
	var saved ImageBatchBinding
	if json.Unmarshal(binding, &saved) != nil || !reflect.DeepEqual(saved, *run.ImageBatch) {
		return imageBatchUnavailable()
	}
	if !stopped || !neverStarted {
		return tx.Commit(ctx)
	}
	const reason = "本批前序任务已停止或结果未确认，后续原图片已停止且未派发；原编号与回执保留"
	if _, err = tx.Exec(ctx, `UPDATE runtime_runs SET state='cancelled',control='cancel',reason=$2,revision=revision+1,updated_at=now() WHERE id=$1`, id, reason); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE runtime_outbox SET delivered_at=now(),last_error='sequential predecessor stopped; never dispatched' WHERE run_id=$1 AND kind='start' AND delivered_at IS NULL`, id); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM billing_inflight WHERE workspace_id=$1 AND action='generation' AND slot=$2`, workspace, run.ImageBatch.OperationID); err != nil {
		return err
	}
	if err = appendEvent(ctx, tx, id, "run.state_changed", map[string]any{"from": Queued, "to": Cancelled, "reason": reason, "batchId": run.ImageBatch.BatchID, "notDispatched": true}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
