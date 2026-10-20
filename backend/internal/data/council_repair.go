package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"time"
	"unicode/utf8"
)

type CouncilValidationError struct {
	RunID      string `json:"runId"`
	Phase      string `json:"phase"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	RecordedAt string `json:"recordedAt"`
}
type CouncilRepairAuthorization struct {
	RequestID             string   `json:"requestId"`
	ActorID               string   `json:"actorId"`
	ApprovedAt            string   `json:"approvedAt"`
	ConfigRevision        int64    `json:"configRevision"`
	OriginalMaxModelCalls int      `json:"originalMaxModelCalls"`
	MaxRepairs            int      `json:"maxRepairs"`
	MaxOutputTokens       int      `json:"maxOutputTokens"`
	ReviewNotes           []string `json:"reviewNotes"`
}
type CouncilRepairEligibility struct {
	Allowed                bool   `json:"allowed"`
	Reason                 string `json:"reason"`
	Remaining              int    `json:"remaining"`
	RequiresBudgetApproval bool   `json:"requiresBudgetApproval"`
}
type CouncilRepairInput struct {
	ID               string   `json:"id"`
	ExpectedRevision int64    `json:"expectedRevision"`
	ReviewNotes      []string `json:"reviewNotes,omitempty"`
	ReviewRunID      string   `json:"reviewRunId,omitempty"`
}

type CouncilRepairReview struct {
	RequestID       string          `json:"requestId"`
	TargetRunID     string          `json:"targetRunId"`
	ActorID         string          `json:"actorId"`
	ReviewedAt      string          `json:"reviewedAt"`
	ReviewNotes     []string        `json:"reviewNotes"`
	PreviousActions []CouncilAction `json:"previousActions"`
}

func validateCouncilRepairInput(in CouncilRepairInput) error {
	if !domain.ValidID(in.ID) || in.ExpectedRevision < 1 || len(in.ReviewNotes) > 12 || (in.ReviewRunID != "" && !domain.ValidID(in.ReviewRunID)) {
		return councilInvalid("修订请求编号、修订号或评议条数无效")
	}
	total := 0
	for _, note := range in.ReviewNotes {
		n := utf8.RuneCountInString(note)
		total += n
		if strings.TrimSpace(note) == "" || n > 800 || !utf8.ValidString(note) {
			return councilInvalid("每条评议须为1至800字")
		}
	}
	if total > 6000 {
		return councilInvalid("本次修订评议合计最多6000字")
	}
	return nil
}

// A separate owner admission adds bounded calls without changing the original
// Config, member opinions, invalid synthesis text, or original Runtime IDs.
func (s *Store) AuthorizeCouncilRepair(ctx context.Context, p Principal, reportID string, in CouncilRepairInput, validation CouncilValidationError, now time.Time) (CouncilReport, bool, error) {
	out := CouncilReport{}
	if !domain.ValidID(reportID) {
		return out, false, councilInvalid("报告编号无效")
	}
	if in.ReviewRunID != "" {
		return out, false, councilInvalid("语义评阅须沿独立评阅准入")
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
	if out.RepairAuthorization != nil {
		if out.RepairAuthorization.RequestID == in.ID {
			before, _ := json.Marshal(out.RepairAuthorization.ReviewNotes)
			after, _ := json.Marshal(append([]string{}, in.ReviewNotes...))
			if string(before) != string(after) {
				return out, false, domain.E("conflict", "同一修订请求编号不能更换冻结评议")
			}
			return out, false, tx.Commit(ctx)
		}
		return out, false, domain.E("conflict", "原日报已有独立修订授权，请读取原授权与原任务")
	}
	if out.Revision != in.ExpectedRevision {
		return out, false, domain.E("conflict", "报告已更新，请刷新后再接纳修订预算")
	}
	cfg, e := councilConfig(ctx, tx, p)
	if e != nil {
		return out, false, e
	}
	day, _ := CouncilDay(cfg, now)
	if !cfg.AIEnabled {
		return out, false, domain.E("forbidden", "模型讨论已关闭，不能接纳新的修订")
	}
	if out.Day != day {
		return out, false, domain.E("conflict", "旧日报不能在过日后新开修订授权")
	}
	if out.State != "failed" || len(out.Discussion) != 14 || validation.Code != "invalid_synthesis" || validation.Phase != "synthesis" || validation.RunID != out.Discussion[13].RunID || strings.TrimSpace(validation.Message) == "" {
		return out, false, domain.E("conflict", "只有原14轮全部完成且综合严格校验失败的日报可接纳修订")
	}
	for i, d := range out.Discussion {
		phase := "independent"
		if i >= 7 {
			phase = "challenge"
		}
		if i == 13 {
			phase = "synthesis"
		}
		if d.State != "succeeded" || d.Phase != phase || strings.TrimSpace(d.Text) == "" {
			return out, false, domain.E("conflict", "原成员任务尚未全部完成，不能补派修订")
		}
		var settled bool
		if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_runs r WHERE r.id=$1 AND r.workspace_id=$2 AND r.actor_id=$3 AND r.state='succeeded' AND r.data->>'councilReportId'=$4 AND r.data->'scope'->>'projectId'=$5 AND r.data->'scope'->>'branchId'=$6 AND r.result->>'text'=$7 AND EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=r.id AND a.step=1 AND a.status='succeeded') AND NOT EXISTS(SELECT 1 FROM runtime_attempts a WHERE a.run_id=r.id AND a.status IN('dispatching','accepted_pending','unknown_outcome')))`, d.RunID, p.WorkspaceID, p.UserID, out.ID, out.ProjectID, out.BranchID, d.Text).Scan(&settled); e != nil {
			return out, false, e
		}
		if !settled {
			return out, false, domain.E("conflict", "原运行成功回执无法核对，未知结果不得触发修订")
		}
	}
	extra := cfg.MaxModelCalls - 14
	if extra > 2 {
		extra = 2
	}
	if extra < 1 {
		return out, false, domain.E("conflict", "请先明确增加1至2次独立修订预算；原14次上限保持不变")
	}
	out.RepairAuthorization = &CouncilRepairAuthorization{RequestID: in.ID, ActorID: p.UserID, ApprovedAt: now.UTC().Format(time.RFC3339Nano), ConfigRevision: cfg.Revision, OriginalMaxModelCalls: out.Config.MaxModelCalls, MaxRepairs: extra, MaxOutputTokens: cfg.MaxOutputTokens, ReviewNotes: append([]string{}, in.ReviewNotes...)}
	found := false
	for _, v := range out.ValidationErrors {
		if v.RunID == validation.RunID {
			found = true
		}
	}
	if !found {
		out.ValidationErrors = append(out.ValidationErrors, validation)
	}
	out.State = "running"
	out.Summary = "已明确接纳独立综合修订预算；原14轮和无效综合保持原样。"
	out.Revision++
	out.UpdatedAt = now.UTC().Format(time.RFC3339Nano)
	out.LeaseToken = domain.ID()
	out.RepairEligibility = nil
	raw, _ := json.Marshal(out)
	_, e = tx.Exec(ctx, `UPDATE council_reports SET revision=$3,document=$4,updated_at=$5,lease_token=$6,lease_until=$5::timestamptz+interval '120 seconds' WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, out.ID, out.Revision, raw, now, out.LeaseToken)
	if e != nil {
		return out, false, e
	}
	if e = councilBindRequest(ctx, tx, p, in.ID, out.ID); e != nil {
		return out, false, e
	}
	return out, true, tx.Commit(ctx)
}
