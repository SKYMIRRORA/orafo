package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type longVideoProductionAdapter struct{ a *Activities }

func (s longVideoProductionAdapter) reconcile(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	ctx = data.WithLongVideoMethodMediaVerifier(ctx, s.a.Repo.LongVideoMediaVerifier)
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.LongVideoMethodProfileV1 || p.DomainProfile.InvocationID != p.ID {
		return out, invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "原视频父计划标记不同")
	}
	if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return out, e
	}
	completed, completeErr := data.CompletedLongVideoPackageTx(ctx, tx, longVideoCoverScope(p.Scope), p.ID)
	if completeErr != nil {
		return out, completeErr
	}
	if completed != nil {
		var state State
		if e := tx.QueryRow(ctx, `SELECT state FROM runtime_runs WHERE id=$1`, p.RunID).Scan(&state); e != nil {
			return out, e
		}
		if state != Succeeded {
			return out, invocationError("LONG_VIDEO_RECORD_UNVERIFIABLE", "完整包与原父制作完成状态不同")
		}
		out.Done = true
		return out, nil
	}
	var child string
	var adopted bool
	var control string
	if e := tx.QueryRow(ctx, `SELECT run_id,adopted_result IS NOT NULL,control FROM long_video_method_invocations WHERE invocation_id=$1`, p.ID).Scan(&child, &adopted, &control); e != nil {
		return out, e
	}
	run, e := applyRuntimeInputsTx(ctx, tx, child)
	if e != nil {
		return out, e
	}
	if e = validateLongVideoMethodRun(run); e != nil {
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
	var covers []LongVideoCoverReceiptV1
	rows, e := tx.Query(ctx, `SELECT `+longVideoCoverColumns+` FROM long_video_method_cover_jobs j WHERE j.invocation_id=$1 AND j.state IN('queued','running','unknown') ORDER BY j.recorded_at,j.operation_id`, p.ID)
	if e != nil {
		return out, e
	}
	for rows.Next() {
		v, err := scanLongVideoCover(rows)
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
	reason := "等待作者保存并独立核对完整短片结构；成片、封面与交付文件尚待制作"
	state := WaitingInput
	if control == "cancel" || p.Control == "cancel" {
		for _, cover := range covers {
			if cover.JobState == "queued" {
				if _, e = tx.Exec(ctx, `UPDATE long_video_method_cover_jobs SET state='cancelled' WHERE operation_id=$1`, cover.OperationID); e != nil {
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
			reason = "本次结构制作已结束，原候选、草稿与回执保留"
			out.Done = true
		}
	} else if control == "pause" || p.Control == "pause" {
		state = Paused
		reason = "本次结构已暂停，已发出结果继续保留"
	} else if adopted {
		reason = "独立短片剪辑结构已采用；等待实际成片、字幕、封面与可编辑结果包，尚未完成交付"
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
			if s.a.LongVideoLocal == nil {
				reason = "固定封面渲染环境尚未配置"
				continue
			}
			d := longVideoCoverDispatch(*cover.Plan)
			if _, _, err := s.a.LongVideoLocal.coverGateTx(ctx, tx, p, d); err != nil {
				reason = err.Error()
				continue
			}
			if _, e = tx.Exec(ctx, `UPDATE long_video_method_cover_jobs SET state='running' WHERE operation_id=$1`, cover.OperationID); e != nil {
				return out, e
			}
			if e = productionRunState(ctx, tx, cover.RunID, Running, ""); e != nil {
				return out, e
			}
			out.Dispatch = append(out.Dispatch, d)
			state = Running
			reason = "原片选帧封面正在制作实际图片"
		}
		if unknown && len(out.Dispatch) == 0 && !active {
			state = WaitingExternal
			reason = "原封面结果待核对，请保留原操作身份"
		}
	} else if unknown || run.State == WaitingExternal || run.State == Interrupted {
		reason = "原模型结果尚未决；只核对原 Run，不重发"
	} else if active {
		state = Running
		reason = "原 Run 正在产生唯一短片结构候选"
	} else if run.State == Queued || run.State == Running {
		cause := lockLongVideoMethodAttempt(ctx, tx, run)
		if cause == nil {
			cause = s.a.checkLongVideoMethodConfiguration(run)
		}
		if cause != nil {
			reason = cause.Error()
		} else {
			d := ProductionDispatch{ExecutionKind: "creative-run", RunID: child, TaskID: run.ProductionDomain.ItemID, Generation: 1, Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.LongVideoMethodProfileV1, InvocationID: p.ID, OperationID: run.ProductionDomain.OperationID, ItemID: run.ProductionDomain.ItemID}}
			out.Dispatch = append(out.Dispatch, d)
			state = Running
			reason = "唯一原短片结构提案进入现有 Creative Run/Attempt"
		}
	}
	if e = productionRunState(ctx, tx, p.RunID, state, reason); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE long_video_method_invocations SET reason=$2 WHERE invocation_id=$1 AND reason<>$2`, p.ID, reason); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, tx.Commit(ctx)
}
func (s longVideoProductionAdapter) finish(ctx context.Context, d ProductionDispatch) (ProductionTick, error) {
	if d.ExecutionKind == "local-recipe" {
		if s.a.LongVideoLocal == nil {
			return ProductionTick{}, invocationError("LONG_VIDEO_COVER_UNAVAILABLE", "封面服务不可用")
		}
		cover, _, e := s.a.LongVideoLocal.coverGate(ctx, d)
		if e != nil {
			return ProductionTick{}, e
		}
		if cover.JobState != "delivered" {
			return ProductionTick{}, invocationError("LONG_VIDEO_COVER_PENDING", "实际封面尚未完成")
		}
		return ProductionTick{Done: true}, nil
	}
	return s.finishRun(ctx, d, false)
}
func (s longVideoProductionAdapter) childFailed(ctx context.Context, d ProductionDispatch) error {
	if d.ExecutionKind == "local-recipe" {
		return s.a.longVideoCoverFailed(ctx, d)
	}
	_, e := s.finishRun(ctx, d, true)
	return e
}
func (s longVideoProductionAdapter) finishRun(ctx context.Context, d ProductionDispatch, failed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if e := validateProductionDomainDispatch(d); e != nil {
		return out, e
	}
	if d.Domain.Kind != domain.LongVideoMethodProfileV1 {
		return out, invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "原视频派发类型不同")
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
		return out, invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "原视频父计划不同")
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, d.RunID))
	if e != nil {
		return out, e
	}
	if e = validateLongVideoMethodRun(run); e != nil {
		return out, e
	}
	actual := run.ProductionDomain
	if actual.InvocationID != p.ID || actual.OperationID != d.Domain.OperationID || actual.ItemID != d.TaskID || actual.Generation != d.Generation {
		return out, invocationError("LONG_VIDEO_MODEL_UNVERIFIABLE", "原派发身份不同")
	}
	if run.State == Succeeded {
		if e = longVideoMethodCompletionTx(ctx, tx, run); e != nil {
			return out, e
		}
	}
	out.Reason = "原候选或失败保留，等待作者明确动作"
	return out, tx.Commit(ctx)
}
