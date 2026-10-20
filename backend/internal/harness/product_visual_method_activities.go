package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
)

type productVisualProductionAdapter struct{ a *Activities }

func (s productVisualProductionAdapter) reconcile(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	return s.a.reconcileProductVisualMethodTx(ctx, tx, p, in)
}
func (s productVisualProductionAdapter) finish(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	return s.a.finishProductVisualBackground(ctx, in, false)
}
func (s productVisualProductionAdapter) childFailed(ctx context.Context, in ProductionDispatch) error {
	_, e := s.a.finishProductVisualBackground(ctx, in, true)
	return e
}

func (a *Activities) reconcileProductVisualMethodTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if p.DomainProfile == nil || p.DomainProfile.SchemaVersion != 1 || p.DomainProfile.Kind != domain.ProductVisualMethodProfileV1 || p.DomainProfile.InvocationID != p.ID {
		return out, invocationError("PRODUCT_VISUAL_METHOD_UNVERIFIABLE", "原商品计划无法核对")
	}
	if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return out, e
	}
	if _, e := data.ProductVisualMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID}, p.Scope.ProjectID, p.Scope.BranchID, p.ID); e != nil {
		return out, e
	}
	active := map[string]bool{}
	for _, id := range in.ActiveRuns {
		active[id] = true
	}
	capacity := 1 - len(active)
	rows, e := tx.Query(ctx, `SELECT b.item_id,b.generation,b.operation_id,b.run_id FROM product_visual_method_backgrounds b WHERE b.invocation_id=$1 AND b.state IN('queued','running','waiting_external') ORDER BY b.created_at,b.item_id`, p.ID)
	if e != nil {
		return out, e
	}
	pending := []ProductionDispatch{}
	for rows.Next() {
		d := ProductionDispatch{ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.ProductVisualMethodProfileV1, InvocationID: p.ID}}
		if e = rows.Scan(&d.TaskID, &d.Generation, &d.Domain.OperationID, &d.RunID); e != nil {
			rows.Close()
			return out, e
		}
		d.Domain.ItemID = d.TaskID
		pending = append(pending, d)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for _, d := range pending {
		if active[d.RunID] {
			continue
		}
		run, err := applyRuntimeInputsTx(ctx, tx, d.RunID)
		if err != nil {
			return out, err
		}
		if p.Control != "" && !run.State.Terminal() {
			var empty bool
			if e = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1) AND NOT EXISTS(SELECT 1 FROM runtime_budget WHERE run_id=$1)`, run.ID).Scan(&empty); e != nil {
				return out, e
			}
			if empty && run.Step == 0 && (run.State == Queued || run.State == Paused) {
				state := Paused
				if p.Control == "cancel" {
					state = Cancelled
				}
				if e = productionRunState(ctx, tx, run.ID, state, "原方法"+p.Control+"，未登记任何外部尝试"); e != nil {
					return out, e
				}
				run.State = state
			}
		}
		if run.State.Terminal() || run.State == WaitingExternal || run.State == Interrupted {
			if _, e = a.settleProductVisualBackgroundTx(ctx, tx, p, d, false); e != nil {
				return out, e
			}
			continue
		}
		if p.Control != "" || run.Control != "" || capacity <= 0 || run.State == Paused || run.State == WaitingInput {
			continue
		}
		cause := lockProductVisualBackground(a.Repo.characterMethodSourceContext(ctx), tx, run)
		if cause == nil {
			cause = productVisualMethodLiveTx(ctx, tx, p.Scope, p.ID, a.Gateway)
		}
		if cause == nil {
			if a.Gateway == nil {
				cause = invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "图片服务暂不可用")
			} else {
				_, config, err := a.Gateway.MethodConfiguration("image.generate")
				cause = err
				if err == nil && config != run.ProductVisualBackground.ConfigurationID {
					cause = invocationError("METHOD_CONFIGURATION_CONFLICT", "原背景服务配置已变化")
				}
			}
		}
		if cause != nil {
			if _, e = tx.Exec(ctx, `UPDATE product_visual_method_backgrounds SET reason=$2 WHERE operation_id=$1`, d.Domain.OperationID, cause.Error()); e != nil {
				return out, e
			}
			continue
		}
		if _, e = tx.Exec(ctx, `UPDATE product_visual_method_backgrounds SET state='running',reason='',updated_at=now() WHERE operation_id=$1`, d.Domain.OperationID); e != nil {
			return out, e
		}
		out.Dispatch = append(out.Dispatch, d)
		capacity--
	}
	var open, registered, unresolved, localPending int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM product_visual_method_backgrounds WHERE invocation_id=$1 AND state IN('queued','running','waiting_external')`, p.ID).Scan(&open); e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM product_visual_method_packages WHERE invocation_id=$1 AND registered_at IS NOT NULL`, p.ID).Scan(&registered); e != nil {
		return out, e
	}
	// A terminal Run does not resolve a dispatched provider Attempt. Local
	// child workflows also settle their own tasks before this parent can finish.
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts a JOIN product_visual_method_backgrounds b ON b.run_id=a.run_id WHERE b.invocation_id=$1 AND a.status IN('dispatching','unknown_outcome','accepted_pending')`, p.ID).Scan(&unresolved); e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM product_visual_method_renders m JOIN production_plans c ON c.id=m.render_id JOIN runtime_runs r ON r.id=c.run_id WHERE m.invocation_id=$1 AND r.state NOT IN('succeeded','failed','cancelled')`, p.ID).Scan(&localPending); e != nil {
		return out, e
	}
	state, reason := WaitingInput, "等待明确背景选择、设计保存、实际PNG核对或成包"
	if len(out.Dispatch) > 0 || len(active) > 0 {
		state, reason = Running, "背景使用原制作工作流执行"
	}
	if open > 0 && len(out.Dispatch) == 0 && len(active) == 0 {
		reason = "核对原执行结果或来源；未知不会自动重做"
	}
	if p.Control == "pause" {
		state, reason = Paused, "原方法已暂停，已发出的请求仍需核对"
	}
	if p.Control == "cancel" {
		state, reason = CancelRequested, "已停止新制作，仍需核对原请求"
		if open == 0 && unresolved == 0 && localPending == 0 && len(active) == 0 {
			state, reason = Cancelled, "取消已生效，已有产物和历史保留"
			out.Done = true
		}
	}
	if registered > 0 && open == 0 && unresolved == 0 && localPending == 0 && len(active) == 0 && p.Control == "" {
		state, reason = Succeeded, "实际PNG和源工程包已登记"
		out.Done = true
	}
	if e = productionRunState(ctx, tx, p.RunID, state, reason); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, tx.Commit(ctx)
}
func (a *Activities) finishProductVisualBackground(ctx context.Context, in ProductionDispatch, childFailed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if e := validateProductionDomainDispatch(in); e != nil {
		return out, e
	}
	if in.Domain.Kind != domain.ProductVisualMethodProfileV1 {
		return out, invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原派发类型不一致")
	}
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, in.Domain.InvocationID)
	if e != nil {
		return out, e
	}
	out, e = a.settleProductVisualBackgroundTx(ctx, tx, p, in, childFailed)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (a *Activities) settleProductVisualBackgroundTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch, childFailed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	d := in.Domain
	if p.DomainProfile == nil || p.DomainProfile.Kind != d.Kind || p.ID != d.InvocationID {
		return out, invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原背景不属于此计划")
	}
	if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return out, e
	}
	var old string
	var frozen []byte
	e := tx.QueryRow(ctx, `SELECT state,request FROM product_visual_method_backgrounds WHERE invocation_id=$1 AND item_id=$2 AND generation=$3 AND operation_id=$4 AND run_id=$5`, p.ID, d.ItemID, in.Generation, d.OperationID, in.RunID).Scan(&old, &frozen)
	if e != nil {
		return out, e
	}
	if old == "succeeded" || old == "failed" || old == "cancelled" || old == "rejected" {
		return out, nil
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, in.RunID))
	if e != nil {
		return out, e
	}
	if e = validateProductVisualBackgroundRun(run); e != nil {
		return out, e
	}
	var selection ProductVisualBackgroundSelectionV1
	if json.Unmarshal(frozen, &selection) != nil || domain.ProductVisualHash(selection) != domain.ProductVisualHash(run.ProductVisualBackground) || selection.InvocationID != p.ID || selection.OperationID != d.OperationID || selection.DirectionID != d.ItemID || selection.Generation != in.Generation {
		return out, invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原派发与完整背景输入不一致")
	}
	unresolved, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return out, e
	}
	next, reason := "waiting_external", "原请求结果不明，继续核对原记录"
	var candidate *domain.ProductVisualCandidateV1
	if !unresolved && run.State != WaitingExternal && run.State != Interrupted {
		switch run.State {
		case Succeeded:
			var status string
			var raw []byte
			if e = tx.QueryRow(ctx, `SELECT status,result FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2 AND step=1`, run.ID+"-step-0001", run.ID).Scan(&status, &raw); e != nil {
				return out, e
			}
			var receipt gateway.Result
			if json.Unmarshal(raw, &receipt) != nil || status != "succeeded" || string(marshal(publicProviderResult(receipt))) != string(marshal(run.Result)) {
				return out, invocationError("PRODUCT_VISUAL_IMAGE_UNVERIFIABLE", "原图像结果与外部回执不一致")
			}
			if run.Result.Outcome != "confirmed_succeeded" || len(run.Result.ArtifactRefs) != 1 || !strings.HasPrefix(run.Result.ArtifactRefs[0], "take:") {
				next, reason = "failed", "原图像未形成一个完整可核对候选"
				break
			}
			pin := domain.ProductVisualCandidateV1{ItemID: d.ItemID, Generation: in.Generation, OperationID: d.OperationID, RunID: run.ID, TakeID: strings.TrimPrefix(run.Result.ArtifactRefs[0], "take:")}
			e = tx.QueryRow(ctx, `SELECT a.id::text,a.sha256,a.size,a.width,a.height FROM takes t JOIN assets a ON a.id=t.asset_id WHERE t.id=$1 AND t.entity_id=$2 AND t.project_id=$3 AND t.branch_id=$4`, pin.TakeID, selection.Source.Selection.Product.EntityID, p.Scope.ProjectID, p.Scope.BranchID).Scan(&pin.AssetID, &pin.SHA256, &pin.Bytes, &pin.Width, &pin.Height)
			if e != nil {
				return out, e
			}
			if pin.Width != 1024 || pin.Height != 1024 || pin.AssetID == selection.Source.Selection.Original.AssetID {
				next, reason = "failed", "实际原图尺寸或来源不符合背景候选合同"
				break
			}
			e = data.VerifyProductVisualCandidateTx(ctx, tx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID}, selection.Source.Scope, pin, selection.Source.Selection.Product.EntityID, run.ID+"-step-0001-output-0", a.Repo.ProductVisualAssetVerifier)
			if e != nil {
				return out, e
			}
			candidate = &pin
			next, reason = "succeeded", "背景候选已登记，等待人工选择；未采用到商品对象"
		case Failed:
			next, reason = "failed", run.Reason
		case Cancelled:
			next, reason = "cancelled", run.Reason
		default:
			if !childFailed {
				return out, invocationError("PRODUCT_VISUAL_IMAGE_PENDING", "原背景运行尚未结束")
			}
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE product_visual_method_backgrounds SET state=$2,reason=$3,candidate=$4,updated_at=now() WHERE operation_id=$1`, d.OperationID, next, reason, func() any {
		if candidate == nil {
			return nil
		}
		return marshal(candidate)
	}()); e != nil {
		return out, e
	}
	if next != old {
		if _, e = tx.Exec(ctx, `UPDATE product_visual_method_invocations SET revision=revision+1,updated_at=now() WHERE invocation_id=$1`, p.ID); e != nil {
			return out, e
		}
	}
	out.Reason = reason
	return out, nil
}

// Used by every existing Run-admission family before insert, including durable
// rejected background operations. No GET revalidates or replaces this record.
func rejectProductVisualRunID(ctx context.Context, tx pgx.Tx, id string) error {
	var used bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM product_visual_method_run_admissions WHERE run_id=$1)`, id).Scan(&used); e != nil {
		return e
	}
	if used {
		return invocationError("IDEMPOTENCY_CONFLICT", "原Run身份已有商品方法受理或拒绝，请核对原回执")
	}
	return nil
}
