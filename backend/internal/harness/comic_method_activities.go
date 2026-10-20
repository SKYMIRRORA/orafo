package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type comicProductionAdapter struct{ a *Activities }

func (s comicProductionAdapter) reconcile(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.ComicMethodProfileV1 || p.DomainProfile.InvocationID != p.ID {
		return out, invocationError("COMIC_MODEL_UNVERIFIABLE", "原漫画父计划标记不同")
	}
	if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return out, e
	}
	var child string
	var adopted bool
	var control string
	if e := tx.QueryRow(ctx, `SELECT run_id,adopted_result IS NOT NULL,control FROM comic_method_invocations WHERE invocation_id=$1`, p.ID).Scan(&child, &adopted, &control); e != nil {
		return out, e
	}
	run, e := applyRuntimeInputsTx(ctx, tx, child)
	if e != nil {
		return out, e
	}
	if e = validateComicMethodRun(run); e != nil {
		return out, e
	}
	unknown, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return out, e
	}
	active := false
	for _, id := range in.ActiveRuns {
		if id == child {
			active = true
		}
	}
	reason := "等待作者保存并独立核对完整六格结构；画面尚待制作"
	state := WaitingInput
	if adopted {
		state = Succeeded
		reason = "六格待图结构已经采用，继续编辑以实际漫画文档为准"
		out.Done = true
	} else if control == "cancel" || p.Control == "cancel" {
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
	} else if unknown || run.State == WaitingExternal || run.State == Interrupted {
		reason = "原模型结果尚未决；只核对原 Run，不重发"
	} else if active {
		state = Running
		reason = "原 Run 正在产生唯一六格结构候选"
	} else if run.State == Queued || run.State == Running {
		cause := lockComicMethodAttempt(ctx, tx, run)
		if cause == nil {
			cause = s.a.checkComicMethodConfiguration(run)
		}
		if cause != nil {
			reason = cause.Error()
		} else {
			d := ProductionDispatch{ExecutionKind: "creative-run", RunID: child, TaskID: run.ProductionDomain.ItemID, Generation: 1, Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.ComicMethodProfileV1, InvocationID: p.ID, OperationID: run.ProductionDomain.OperationID, ItemID: run.ProductionDomain.ItemID}}
			out.Dispatch = append(out.Dispatch, d)
			state = Running
			reason = "唯一原六格结构提案进入现有 Creative Run/Attempt"
		}
	}
	if e = productionRunState(ctx, tx, p.RunID, state, reason); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE comic_method_invocations SET reason=$2 WHERE invocation_id=$1 AND reason<>$2`, p.ID, reason); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, tx.Commit(ctx)
}
func (s comicProductionAdapter) finish(ctx context.Context, d ProductionDispatch) (ProductionTick, error) {
	return s.finishRun(ctx, d, false)
}
func (s comicProductionAdapter) childFailed(ctx context.Context, d ProductionDispatch) error {
	_, e := s.finishRun(ctx, d, true)
	return e
}
func (s comicProductionAdapter) finishRun(ctx context.Context, d ProductionDispatch, failed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if e := validateProductionDomainDispatch(d); e != nil {
		return out, e
	}
	if d.Domain.Kind != domain.ComicMethodProfileV1 {
		return out, invocationError("COMIC_MODEL_UNVERIFIABLE", "原漫画派发类型不同")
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
		return out, invocationError("COMIC_MODEL_UNVERIFIABLE", "原漫画父计划不同")
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, d.RunID))
	if e != nil {
		return out, e
	}
	if e = validateComicMethodRun(run); e != nil {
		return out, e
	}
	actual := run.ProductionDomain
	if actual.InvocationID != p.ID || actual.OperationID != d.Domain.OperationID || actual.ItemID != d.TaskID || actual.Generation != d.Generation {
		return out, invocationError("COMIC_MODEL_UNVERIFIABLE", "原派发身份不同")
	}
	if run.State == Succeeded {
		if e = comicMethodCompletionTx(ctx, tx, run); e != nil {
			return out, e
		}
	}
	out.Reason = "原候选或失败保留，等待作者明确动作"
	return out, tx.Commit(ctx)
}
