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

type characterProductionAdapter struct{ a *Activities }

func (s characterProductionAdapter) reconcile(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	return s.a.reconcileCharacterMethodTx(ctx, tx, p, in)
}
func (s characterProductionAdapter) finish(ctx context.Context, in ProductionDispatch) (ProductionTick, error) {
	return s.a.finishCharacterMethodRun(ctx, in, false)
}
func (s characterProductionAdapter) childFailed(ctx context.Context, in ProductionDispatch) error {
	_, e := s.a.finishCharacterMethodRun(ctx, in, true)
	return e
}
func (a *Activities) reconcileCharacterMethodTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionTickInput) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if p.DomainProfile == nil || p.DomainProfile.Kind != domain.CharacterMethodProfileV1 || p.DomainProfile.InvocationID != p.ID {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原角色父计划无法核对")
	}
	record, e := data.CharacterMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID}, p.Scope.ProjectID, p.Scope.BranchID, p.ID, false)
	if e != nil {
		return out, e
	}
	active := map[string]bool{}
	for _, id := range in.ActiveRuns {
		active[id] = true
	}
	capacity := p.Spec.MaxConcurrent - len(active)
	rows, e := tx.Query(ctx, `SELECT g.item_id,g.generation,g.operation_id,g.run_id FROM character_method_generations g JOIN character_method_items i ON i.id=g.item_id WHERE g.invocation_id=$1 AND g.state IN('queued','running','unknown') AND i.generation=g.generation ORDER BY g.created_at,g.item_id`, p.ID)
	if e != nil {
		return out, e
	}
	pending := []ProductionDispatch{}
	for rows.Next() {
		d := ProductionDispatch{ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: domain.CharacterMethodProfileV1, InvocationID: p.ID}}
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
			var attempts int
			if e = tx.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&attempts); e != nil {
				return out, e
			}
			// Only a never-dispatched placeholder can be settled locally. A sent
			// request remains its original Run/Attempt and may still be unknown.
			if attempts == 0 && (run.State == Queued || run.State == Paused) {
				state := Paused
				if p.Control == "cancel" {
					state = Cancelled
				}
				if e = productionRunState(ctx, tx, run.ID, state, "原方法"+p.Control+"；本候选尚未派发"); e != nil {
					return out, e
				}
				run.State = state
			}
		}
		if run.State.Terminal() || run.State == WaitingExternal || run.State == Interrupted {
			if _, e = a.settleCharacterMethodRunTx(ctx, tx, p, d, false); e != nil {
				return out, e
			}
			continue
		}
		if p.Control != "" || capacity <= 0 || run.State == Paused || run.State == WaitingInput || run.Control != "" {
			continue
		}
		cause := lockProductionDomainAttempt(a.Repo.characterMethodSourceContext(ctx), tx, run)
		if cause == nil {
			cause = a.checkCharacterMethodConfiguration(run)
		}
		if cause != nil {
			if _, e = tx.Exec(ctx, `UPDATE character_method_items SET reason=$2 WHERE id=$1`, d.TaskID, cause.Error()); e != nil {
				return out, e
			}
			continue
		}
		if _, e = tx.Exec(ctx, `UPDATE character_method_generations SET state='running' WHERE operation_id=$1`, d.Domain.OperationID); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE character_method_items SET state='running',reason='',revision=revision+1 WHERE id=$1 AND state<>'running'`, d.TaskID); e != nil {
			return out, e
		}
		out.Dispatch = append(out.Dispatch, d)
		capacity--
	}
	var open, packages int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM character_method_generations WHERE invocation_id=$1 AND state IN('queued','running','unknown')`, p.ID).Scan(&open); e != nil {
		return out, e
	}
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM character_method_packages WHERE invocation_id=$1`, p.ID).Scan(&packages); e != nil {
		return out, e
	}
	state, reason := WaitingInput, "待明确阶段操作、原候选核对或逐图人工检查"
	if len(out.Dispatch) > 0 || len(active) > 0 {
		state, reason = Running, "角色候选使用原制作工作流执行"
	}
	if open > 0 && len(out.Dispatch) == 0 && len(active) == 0 {
		reason = "原候选尚需核对；未知结果不会自动重做"
	}
	if p.Control == "pause" {
		state, reason = Paused, "原方法已暂停；已发出的请求仍需核对"
	}
	if p.Control == "cancel" {
		state, reason = CancelRequested, "已停止新制作；原已发出请求仍需核对"
		if open == 0 && len(active) == 0 {
			state, reason = Cancelled, "原方法已取消，已有产物和检查保留"
			out.Done = true
		}
	}
	if record.Stage == "complete" && packages == 1 && open == 0 && len(active) == 0 {
		state, reason = Succeeded, "原图、逐图人工检查和固定包已登记"
		out.Done = true
	}
	if e = productionRunState(ctx, tx, p.RunID, state, reason); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE character_method_invocations SET state=$2,reason=$3,updated_at=now() WHERE invocation_id=$1 AND (state<>$2 OR reason<>$3)`, p.ID, string(state), reason); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, tx.Commit(ctx)
}

type CharacterMethodMediaResultV1 struct {
	RunID          string                             `json:"runId"`
	RunRevision    int64                              `json:"runRevision"`
	RunState       State                              `json:"runState"`
	OriginalResult gateway.Result                     `json:"originalResult"`
	Image          *domain.CharacterMethodImagePinV1  `json:"image,omitempty"`
	Candidate      *domain.CharacterMethodCandidateV1 `json:"candidate,omitempty"`
}

func (a *Activities) finishCharacterMethodRun(ctx context.Context, in ProductionDispatch, childFailed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	if e := validateProductionDomainDispatch(in); e != nil {
		return out, e
	}
	if in.Domain.Kind != domain.CharacterMethodProfileV1 {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原角色派发类型不一致")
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
	out, e = a.settleCharacterMethodRunTx(ctx, tx, p, in, childFailed)
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (a *Activities) settleCharacterMethodRunTx(ctx context.Context, tx pgx.Tx, p ProductionPlan, in ProductionDispatch, childFailed bool) (ProductionTick, error) {
	out := ProductionTick{Dispatch: []ProductionDispatch{}}
	d := in.Domain
	if p.DomainProfile == nil || p.DomainProfile.Kind != d.Kind || p.ID != d.InvocationID {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原父计划不匹配")
	}
	if e := projectAuthoringAuthority(ctx, tx, p.Scope); e != nil {
		return out, e
	}
	var generation int
	var state, source string
	var frozen []byte
	var registered bool
	e := tx.QueryRow(ctx, `SELECT i.generation,g.state,g.source_digest,g.frozen,g.local_registered FROM character_method_generations g JOIN character_method_items i ON i.id=g.item_id WHERE g.invocation_id=$1 AND g.item_id=$2 AND g.generation=$3 AND g.operation_id=$4 AND g.run_id=$5`, p.ID, d.ItemID, in.Generation, d.OperationID, in.RunID).Scan(&generation, &state, &source, &frozen, &registered)
	if e != nil {
		return out, e
	}
	if generation != in.Generation || state == "candidate" || state == "failed" || state == "cancelled" || state == "rejected" || state == "accepted" {
		return out, nil
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, in.RunID))
	if e != nil {
		return out, e
	}
	if e = validateCharacterMethodMediaRun(run); e != nil {
		return out, e
	}
	r := run.ProductionDomain
	var pin CharacterMethodMediaSelectionV1
	if e = json.Unmarshal(frozen, &pin); e != nil {
		return out, e
	}
	if r.OperationID != d.OperationID || r.ItemID != d.ItemID || r.Generation != in.Generation || r.SourceDigest != source || r.InvocationID != p.ID || invocationIdentity(run.Scope) != invocationIdentity(p.Scope) || pin.Digest != run.CharacterMethodMedia.Digest {
		return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原候选执行与固定输入不一致")
	}
	unresolved, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return out, e
	}
	next, reason := "unknown", "原外部请求仍需核对；不能重做"
	proof := CharacterMethodMediaResultV1{RunID: run.ID, RunRevision: run.Revision, RunState: run.State, OriginalResult: run.Result}
	if !unresolved && run.State != WaitingExternal && run.State != Interrupted {
		switch run.State {
		case Succeeded:
			var attemptStatus string
			var original []byte
			if e = tx.QueryRow(ctx, `SELECT status,result FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2 AND step=1`, run.ID+"-step-0001", run.ID).Scan(&attemptStatus, &original); e != nil {
				return out, e
			}
			var receipt gateway.Result
			if e = json.Unmarshal(original, &receipt); e != nil {
				return out, e
			}
			if attemptStatus != "succeeded" || string(marshal(publicProviderResult(receipt))) != string(marshal(run.Result)) {
				return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "原成功候选与原外部执行回执不一致")
			}
			next, reason = "candidate", "原候选已登记，等待人工核对；未自动通过一致性检查"
			if run.Modality == "text" {
				if strings.TrimSpace(run.Result.Text) == "" || run.Result.Outcome != "confirmed_succeeded" {
					next, reason = "failed", "原身份文字没有完整正文，不作为已确认身份"
				}
			}
			if run.Modality == "image" {
				if len(run.Result.ArtifactRefs) != 1 || !strings.HasPrefix(run.Result.ArtifactRefs[0], "take:") {
					next, reason = "failed", "原图像未形成一张可核对候选"
				} else {
					take := strings.TrimPrefix(run.Result.ArtifactRefs[0], "take:")
					var provenance string
					if e = tx.QueryRow(ctx, `SELECT provenance->>'operationId' FROM takes WHERE id=$1`, take).Scan(&provenance); e != nil {
						return out, e
					}
					if provenance != run.ID+"-step-0001-output-0" {
						return out, invocationError("CHARACTER_METHOD_UNVERIFIABLE", "候选原图不属于此原执行结果")
					}
					image, err := data.CharacterMethodOriginalImageTx(a.Repo.characterMethodSourceContext(ctx), tx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID}, run.CharacterMethodMedia.Source.Source.Scope, take)
					if err != nil {
						return out, err
					}
					if image.EntityID != run.CharacterMethodMedia.Source.Source.Character.ID || image.Width != 1024 || image.Height != 1024 {
						next, reason = "failed", "实际原图不符合所选角色和1024×1024尺寸"
					} else {
						proof.Image = &image
						if plan := run.CharacterMethodMedia.Source.Plan; plan != nil {
							proof.Candidate = &domain.CharacterMethodCandidateV1{InvocationID: p.ID, SlotID: run.CharacterMethodMedia.Source.Slot.ID, Generation: in.Generation, OperationID: d.OperationID, PlanDigest: plan.Digest, SourceDigest: source, BaselineSHA256: plan.Request.Direction.Candidate.SHA256, Image: image}
						}
					}
				}
			}
		case Failed:
			next, reason = "failed", run.Reason
		case Cancelled:
			next, reason = "cancelled", run.Reason
		default:
			if !childFailed {
				return out, invocationError("CHARACTER_METHOD_RUN_PENDING", "原运行尚未结束")
			}
		}
	}
	if next == "candidate" && !registered {
		record, err := data.CharacterMethodRecordTx(ctx, tx, data.Principal{WorkspaceID: p.Scope.WorkspaceID, UserID: p.Scope.ActorID}, p.Scope.ProjectID, p.Scope.BranchID, p.ID, true)
		if err != nil {
			return out, err
		}
		if e = data.ConsumeCharacterMethodBudgetTx(ctx, tx, &record, "candidate.register"); e != nil {
			return out, e
		}
		registered = true
	}
	if _, e = tx.Exec(ctx, `UPDATE character_method_generations SET state=$2,reason=$3,candidate=$4,local_registered=$5,finished_at=now() WHERE operation_id=$1`, d.OperationID, next, reason, marshal(proof), registered); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `UPDATE character_method_items SET state=$2,reason=$3,revision=revision+1 WHERE id=$1`, d.ItemID, next, reason); e != nil {
		return out, e
	}
	out.Reason = reason
	return out, nil
}
