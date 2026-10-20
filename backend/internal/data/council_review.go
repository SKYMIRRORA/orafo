package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"time"
)

// Review rejects the semantics of a published repair within its existing frozen
// authorization. It never changes that authorization or retries an unknown Run.
func (s *Store) ReviewCouncilRepair(ctx context.Context, p Principal, reportID string, in CouncilRepairInput, now time.Time) (CouncilReport, bool, error) {
	out := CouncilReport{}
	if !domain.ValidID(reportID) || in.ReviewRunID == "" || len(in.ReviewNotes) == 0 {
		return out, false, councilInvalid("语义驳回须指定原综合运行并填写评议")
	}
	if e := validateCouncilRepairInput(in); e != nil {
		return out, false, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, false, e
	}
	defer tx.Rollback(ctx)
	if e = councilAccess(ctx, tx, p, true); e != nil {
		return out, false, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,93210))`, p.WorkspaceID); e != nil {
		return out, false, e
	}
	out, e = councilReport(ctx, tx, p, reportID, true)
	if e != nil {
		return out, false, e
	}
	for _, review := range out.RepairReviews {
		if review.RequestID != in.ID {
			continue
		}
		notes, _ := json.Marshal(in.ReviewNotes)
		frozen, _ := json.Marshal(review.ReviewNotes)
		if review.TargetRunID != in.ReviewRunID || string(notes) != string(frozen) {
			return out, false, domain.E("conflict", "同一语义评阅请求不能更换目标或评议")
		}
		return out, false, tx.Commit(ctx)
	}
	if out.RepairAuthorization == nil || out.RepairAuthorization.RequestID == in.ID || out.Revision != in.ExpectedRevision {
		return out, false, domain.E("conflict", "修订授权或报告修订号不匹配")
	}
	cfg, e := councilConfig(ctx, tx, p)
	if e != nil {
		return out, false, e
	}
	day, _ := CouncilDay(cfg, now)
	if !cfg.AIEnabled {
		return out, false, domain.E("forbidden", "模型讨论已关闭，不能派发语义修订")
	}
	if out.Day != day || out.Engine != "ai" || out.State != "succeeded" || len(out.Discussion) != 15 || out.RepairAuthorization.MaxRepairs < 2 || len(out.RepairReviews) != 0 {
		return out, false, domain.E("conflict", "只能在当日原授权剩余额度内驳回最新已发布的首次综合修订")
	}
	for _, action := range out.Actions {
		if action.Status != "proposed" || action.Revision != 1 || len(action.History) != 0 {
			return out, false, domain.E("conflict", "已有行动处置，不能用新综合覆盖")
		}
	}
	for _, d := range out.Discussion {
		if d.State != "succeeded" || strings.TrimSpace(d.Text) == "" {
			return out, false, domain.E("conflict", "原任务仍未确认成功，未知结果不能触发语义修订")
		}
	}
	target := out.Discussion[14]
	if target.RunID != in.ReviewRunID || target.Phase != "synthesis_repair_1" || target.AgentID != "moderator" {
		return out, false, domain.E("conflict", "评议目标必须为当前已发布的首次综合修订")
	}
	var settled bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs r WHERE r.id=$1 AND r.workspace_id=$2 AND r.actor_id=$3 AND r.state='succeeded' AND r.data->>'councilReportId'=$4 AND r.data->'scope'->>'projectId'=$5 AND r.data->'scope'->>'branchId'=$6 AND r.result->>'text'=$7 AND EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=r.id AND a.step=1 AND a.status='succeeded') AND NOT EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=r.id AND a.status IN('dispatching','accepted_pending','unknown_outcome')))`, target.RunID, p.WorkspaceID, p.UserID, out.ID, out.ProjectID, out.BranchID, target.Text).Scan(&settled); e != nil {
		return out, false, e
	}
	if !settled {
		return out, false, domain.E("conflict", "综合原运行或成功回执无法核对，不能开启下一修订")
	}
	stamp := now.UTC().Format(time.RFC3339Nano)
	out.RepairReviews = append(out.RepairReviews, CouncilRepairReview{RequestID: in.ID, TargetRunID: in.ReviewRunID, ActorID: p.UserID, ReviewedAt: stamp, ReviewNotes: append([]string{}, in.ReviewNotes...), PreviousActions: append([]CouncilAction{}, out.Actions...)})
	out.ValidationErrors = append(out.ValidationErrors, CouncilValidationError{RunID: in.ReviewRunID, Phase: target.Phase, Code: "owner_review_rejected", Message: "所有者语义评阅明确驳回；原因保留在独立评阅记录中，不属于JSON格式错误。", RecordedAt: stamp})
	out.State, out.Summary = "running", "所有者已驳回上一综合的语义，沿原授权剩余额度修订；原讨论、综合与评议均保留。"
	out.Revision++
	out.UpdatedAt, out.LeaseToken, out.RepairEligibility = stamp, domain.ID(), nil
	raw, e := json.Marshal(out)
	if e != nil {
		return out, false, e
	}
	if _, e = tx.Exec(ctx, `UPDATE council_reports SET revision=$3,document=$4,updated_at=$5,lease_token=$6,lease_until=$5::timestamptz+interval '120 seconds' WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, out.ID, out.Revision, raw, now, out.LeaseToken); e != nil {
		return out, false, e
	}
	if e = councilBindRequest(ctx, tx, p, in.ID, out.ID); e != nil {
		return out, false, e
	}
	return out, true, tx.Commit(ctx)
}
