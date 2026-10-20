package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type interviewProductionAdapter struct{ a *Activities }

func (s interviewProductionAdapter) reconcile(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	ctx = s.a.Repo.interviewSourceContext(ctx)
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.InterviewMethodProfileV1 || p.DomainProfile.InvocationID != p.ID {
		return out, invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "原节目父计划标记不同")
	}
	if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return out, e
	}
	completed, e := data.CompletedInterviewPackageTx(ctx, tx, interviewCoverScope(p.Scope), p.ID)
	if e != nil {
		return out, e
	}
	if completed != nil {
		var state State
		if e = tx.QueryRow(ctx, `SELECT state FROM runtime_runs WHERE id=$1`, p.RunID).Scan(&state); e != nil {
			return out, e
		}
		if state != Succeeded {
			return out, invocationError("INTERVIEW_RECORD_UNVERIFIABLE", "固定包与原父任务完成记录不同")
		}
		out.Done = true
		out.Reason = "完整节目和独立片段交付包已保存，原声音、封面、字幕与源工程均保留"
		return out, tx.Commit(ctx)
	}
	var child string
	var adopted bool
	var control string
	if e := tx.QueryRow(ctx, `SELECT run_id,adopted_result IS NOT NULL,control FROM interview_method_invocations WHERE invocation_id=$1`, p.ID).Scan(&child, &adopted, &control); e != nil {
		return out, e
	}
	run, e := applyRuntimeInputsTx(ctx, tx, child)
	if e != nil {
		return out, e
	}
	if e = validateInterviewMethodRun(run); e != nil {
		return out, e
	}
	unknown, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return out, e
	}
	active := false
	for _, id := range in.ActiveRuns {
		if id == child || adopted {
			active = true
		}
	}
	var covers []InterviewCoverReceiptV1
	rows, e := tx.Query(ctx, `SELECT `+interviewCoverColumns+` FROM interview_method_cover_jobs j WHERE j.invocation_id=$1 AND j.state IN('queued','running','unknown') ORDER BY j.recorded_at,j.operation_id`, p.ID)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		v, err := scanInterviewCover(rows)
		if err != nil {
			rows.Close()
			return out, err
		}
		covers = append(covers, v)
		unknown = unknown || v.JobState == "unknown"
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	reason := "等待作者保存章节与删改，并逐项核对原语境"
	state := WaitingInput
	if control == "cancel" || p.Control == "cancel" {
		for _, cover := range covers {
			if cover.JobState == "queued" {
				if _, e = tx.Exec(ctx, `UPDATE interview_method_cover_jobs SET state='cancelled' WHERE operation_id=$1`, cover.OperationID); e != nil {
					return out, e
				}
				if e = productionRunState(ctx, tx, cover.RunID, Cancelled, "原制作已结束，未派发封面"); e != nil {
					return out, e
				}
			}
		}
		state = CancelRequested
		reason = "已停止新提案；原未决请求保留"
		if !unknown && !active {
			state = Cancelled
			reason = "本次节目制作已结束，原录音、候选、草稿与回执保留"
			out.Done = true
		}
	} else if control == "pause" || p.Control == "pause" {
		state = Paused
		reason = "本次节目已暂停，已发出结果继续保留"
	} else if adopted {
		reason = "节目已写入独立分支，继续制作声音与交付"
		for _, cover := range covers {
			if len(out.Dispatch)+len(in.ActiveRuns) >= p.Spec.MaxConcurrent {
				break
			}
			attached := false
			for _, id := range in.ActiveRuns {
				attached = attached || id == cover.RunID
			}
			if attached || cover.JobState == "unknown" {
				continue
			}
			if s.a.InterviewLocal == nil {
				reason = "固定封面渲染环境尚未配置"
				continue
			}
			d := interviewCoverDispatch(*cover.Plan)
			if _, _, err := s.a.InterviewLocal.coverGateTx(ctx, tx, p, d); err != nil {
				reason = err.Error()
				continue
			}
			if _, e = tx.Exec(ctx, `UPDATE interview_method_cover_jobs SET state='running' WHERE operation_id=$1`, cover.OperationID); e != nil {
				return out, e
			}
			if e = productionRunState(ctx, tx, cover.RunID, Running, ""); e != nil {
				return out, e
			}
			out.Dispatch = append(out.Dispatch, d)
			state = Running
			reason = "原封面任务正在制作实际图片"
		}
		if unknown && len(out.Dispatch) == 0 && !active {
			state = WaitingExternal
			reason = "原封面或提案结果待核对，请查询原记录"
		}
	} else if unknown || run.State == WaitingExternal || run.State == Interrupted {
		reason = "原模型结果尚未决；只核对原 Run，不重发"
	} else if active {
		state = Running
		reason = "原 Run 正在产生唯一章节与逐句删改候选"
	} else if run.State == Queued || run.State == Running {
		cause := lockInterviewMethodAttempt(ctx, tx, run)
		if cause == nil {
			cause = s.a.checkInterviewMethodConfiguration(ctx, run)
		}
		if cause != nil {
			reason = cause.Error()
		} else {
			d := ProductionDispatch{ExecutionKind: "creative-run", RunID: child, TaskID: run.ProductionDomain.ItemID, Generation: 1, Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.InterviewMethodProfileV1, InvocationID: p.ID, OperationID: run.ProductionDomain.OperationID, ItemID: run.ProductionDomain.ItemID}}
			out.Dispatch = append(out.Dispatch, d)
			state = Running
			reason = "唯一节目语义提案进入原 Creative Run/Attempt"
		}
	}
	if e = productionRunState(ctx, tx, p.RunID, state, reason); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE interview_method_invocations SET reason=$2 WHERE invocation_id=$1 AND reason<>$2`, p.ID, reason); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, tx.Commit(ctx)
}
func (s interviewProductionAdapter) finish(ctx context.Context, d ProductionDispatch) (ProductionTick, error) {
	if d.ExecutionKind == "local-recipe" {
		if s.a.InterviewLocal == nil {
			return ProductionTick{}, invocationError("INTERVIEW_COVER_UNAVAILABLE", "原封面服务尚未配置")
		}
		if e := validateProductionDomainDispatch(d); e != nil {
			return ProductionTick{}, e
		}
		cover, _, e := s.a.InterviewLocal.coverGate(ctx, d)
		if e != nil {
			return ProductionTick{}, e
		}
		if cover.JobState != "delivered" {
			return ProductionTick{}, invocationError("INTERVIEW_COVER_UNKNOWN", "原封面尚未保存完整结果")
		}
		return ProductionTick{Done: true, Dispatch: []ProductionDispatch{}}, nil
	}
	return s.finishRun(ctx, d, false)
}
func (s interviewProductionAdapter) childFailed(ctx context.Context, d ProductionDispatch) error {
	if d.ExecutionKind == "local-recipe" {
		return s.a.interviewCoverFailed(ctx, d)
	}
	_, e := s.finishRun(ctx, d, true)
	return e
}
func (s interviewProductionAdapter) finishRun(ctx context.Context, d ProductionDispatch, failed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if e := validateProductionDomainDispatch(d); e != nil {
		return out, e
	}
	if d.Domain.Kind != domain.InterviewMethodProfileV1 {
		return out, invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "原节目派发类型不同")
	}
	tx, e := s.a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, d.Domain.InvocationID)
	if e != nil {
		return out, e
	}
	if p.DomainProfile == nil || p.DomainProfile.Kind != d.Domain.Kind || p.DomainProfile.InvocationID != p.ID {
		return out, invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "原节目父计划不同")
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, d.RunID))
	if e != nil {
		return out, e
	}
	if e = validateInterviewMethodRun(run); e != nil {
		return out, e
	}
	actual := run.ProductionDomain
	if actual.InvocationID != p.ID || actual.OperationID != d.Domain.OperationID || actual.ItemID != d.TaskID || actual.Generation != d.Generation {
		return out, invocationError("INTERVIEW_MODEL_UNVERIFIABLE", "原派发身份不同")
	}
	if run.State == Succeeded {
		if e = interviewMethodCompletionTx(ctx, tx, run); e != nil {
			return out, e
		}
	}
	out.Reason = "原候选或失败保留，等待作者明确动作"
	return out, tx.Commit(ctx)
}
