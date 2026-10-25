package harness

import (
	"context"
	"orafo/internal/webread"
	"time"
)

func (w *WebReadRuntime) Step(ctx context.Context, id string) (StepResult, error) {
	out := StepResult{Step: 1}
	run, e := w.Repo.ApplyInputs(ctx, id)
	if e != nil {
		return out, e
	}
	if !validWebReadBinding(run.WebRead) {
		return out, sandboxError("WEB_READ_RUN_REQUIRED", "不是固定浏览任务")
	}
	if run.Control != "" {
		out.Outcome = "controlled"
		return out, nil
	}
	if !w.Available() || w.ProfileDigest != run.WebRead.ProfileDigest {
		out.Outcome = "requires_input"
		out.Reason = "WEB_READ_UNAVAILABLE: 原固定浏览环境不可用，未转用其他执行环境"
		return out, nil
	}
	req := webread.Request{OperationID: run.WebRead.OperationID, URLs: append([]string{}, run.WebRead.URLs...)}
	hash, e := webread.Validate(req)
	if e != nil {
		return out, e
	}
	tx, e := w.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	current, e := w.Repo.webReadFenceTx(ctx, tx, run)
	if e != nil {
		return out, e
	}
	if current.Control != "" || current.State != Running {
		out.Outcome = "controlled"
		return out, nil
	}
	var count int
	var old, profile, state string
	if e = tx.QueryRow(ctx, `SELECT dispatch_count,exec_hash,profile_digest,state FROM sandbox_web_reads WHERE run_id=$1 FOR UPDATE`, id).Scan(&count, &old, &profile, &state); e != nil {
		return out, e
	}
	if profile != w.ProfileDigest || count > 0 && old != hash {
		return out, sandboxError("WEB_READ_BINDING_CONFLICT", "原请求摘要或环境不符")
	}
	if state == "succeeded" {
		out.Outcome = "completed"
		return out, nil
	}
	start := count == 0
	if start && w.Repo.Expired(current) {
		out.Outcome = "requires_input"
		out.Reason = "WEB_READ_DEADLINE_REACHED: 原期限已到，未派新请求"
		return out, nil
	}
	if start {
		if _, e = tx.Exec(ctx, `UPDATE sandbox_web_reads SET dispatch_count=1,exec_hash=$2,state='committed',termination_proven=false,updated_at=now() WHERE run_id=$1`, id, hash); e != nil {
			return out, e
		}
		if e = appendEvent(ctx, tx, id, "web_read.send_committed", map[string]any{"operationId": req.OperationID, "requestHash": hash, "urlCount": len(req.URLs), "policyVersion": webread.PolicyVersion}); e != nil {
			return out, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return out, e
	}
	var op webread.Operation
	if start {
		if e = w.Repo.CheckCollaborationChildAdmission(ctx, run); e != nil {
			// This branch has not called Start. Record that positive local fact
			// under the original parent barrier; a 404 or unknown transport after
			// Start can never enter this cleanup path.
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			suppressed := w.Repo.suppressWebReadBeforeStart(cleanup, run, hash, profile)
			cancel()
			out.Outcome = "requires_input"
			out.Reason = "COLLABORATION_STOPPED: 父任务已停止新读取"
			if suppressed != nil {
				out.Reason = "WEB_READ_SEND_SUPPRESSION_CONFLICT: 未调用Start，本地派发记录需核对"
			}
			return out, nil
		}
	}
	if start {
		op, e = w.Client.Start(ctx, req)
	} else {
		op, e = w.Client.Get(ctx, req.OperationID)
	}
	until := time.Now().Add(110 * time.Second)
	for e == nil && !op.Terminal() && time.Now().Before(until) {
		latest, err := w.Repo.ApplyInputs(ctx, id)
		if err != nil {
			return out, err
		}
		if latest.Control != "" {
			if latest.Control == "cancel" {
				_ = w.Stop(ctx, id)
			}
			out.Outcome = "controlled"
			return out, nil
		}
		timer := time.NewTimer(300 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return out, ctx.Err()
		case <-timer.C:
		}
		op, e = w.Client.Get(ctx, req.OperationID)
	}
	if e != nil || !op.Terminal() || op.State == "unknown" {
		_ = w.observation(ctx, id, "unknown", "operation_unknown", false)
		out.Outcome = "requires_input"
		out.Reason = "WEB_READ_OPERATION_UNKNOWN: 只查询原操作，不重新派发"
		return out, nil
	}
	if op.OperationID != req.OperationID || op.RequestHash != hash || op.ProfileDigest != profile {
		_ = w.observation(ctx, id, "quarantined", "receipt_invalid", false)
		out.Outcome = "requires_input"
		out.Reason = "WEB_READ_OUTPUT_INVALID: 原操作回执身份无效"
		return out, nil
	}
	if op.State != "succeeded" {
		_ = w.observation(ctx, id, op.State, op.ErrorCode, op.TerminationProven)
		out.Outcome = "failed"
		out.Reason = "WEB_READ_FAILED: 公开网页读取未完成；未发布网页内容"
		return out, nil
	}
	if e = webread.ValidateOperation(req, op, profile); e != nil {
		_ = w.observation(ctx, id, "quarantined", "output_invalid", op.TerminationProven)
		out.Outcome = "requires_input"
		out.Reason = "WEB_READ_OUTPUT_INVALID: 字节、来源或隔离证明无效，结果未发布"
		return out, nil
	}
	if e = w.Repo.publishWebRead(ctx, run, op); e != nil {
		out.Outcome = "requires_input"
		out.Reason = "WEB_READ_RESULT_NOT_PUBLISHED: 权限、控制或结果登记需核对，未重发"
		return out, nil
	}
	out.Outcome = "completed"
	return out, nil
}
func (w *WebReadRuntime) Stop(ctx context.Context, id string) error {
	run, e := w.Repo.Get(ctx, id)
	if e != nil {
		return e
	}
	if !validWebReadBinding(run.WebRead) {
		return sandboxError("WEB_READ_RUN_REQUIRED", "不是浏览任务")
	}
	var count int
	var hash, profile string
	if e = w.Repo.Pool.QueryRow(ctx, `SELECT dispatch_count,exec_hash,profile_digest FROM sandbox_web_reads WHERE run_id=$1`, id).Scan(&count, &hash, &profile); e != nil {
		return e
	}
	if count == 0 {
		return w.observation(ctx, id, "cancelled", "", true)
	}
	if w.Available() {
		op, err := w.Client.Cancel(ctx, run.WebRead.OperationID)
		if err == nil && op.OperationID == run.WebRead.OperationID && op.RequestHash == hash && op.ProfileDigest == profile && op.Terminal() && op.TerminationProven {
			return w.observation(ctx, id, "cancelled", "", true)
		}
	}
	_ = w.observation(ctx, id, "stopping", "termination_unconfirmed", false)
	return sandboxError("WEB_READ_TERMINATION_UNCONFIRMED", "浏览容器终止尚未证实；保留原操作核对")
}
func (w *WebReadRuntime) StopRecoveryLoop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if !w.Available() {
			continue
		}
		rows, e := w.Repo.Pool.Query(ctx, `SELECT run_id FROM sandbox_web_reads WHERE state='stopping' ORDER BY updated_at,run_id LIMIT 10`)
		if e != nil {
			continue
		}
		ids := []string{}
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil {
				ids = append(ids, id)
			}
		}
		rows.Close()
		for _, id := range ids {
			c, cancel := context.WithTimeout(ctx, 5*time.Second)
			_ = w.Stop(c, id)
			cancel()
		}
	}
}
