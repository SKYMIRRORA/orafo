package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// Controls change only this original item/Run. A redo opens a new item
// generation for explicit preparation; it never creates or sends a new Run.
type StoryMethodControlV1 struct {
	Action                domain.StoryMethodActionIdentityV1 `json:"action"`
	RunID                 string                             `json:"runId"`
	Kind                  string                             `json:"kind"`
	Reason                string                             `json:"reason"`
	CandidateTakeID       string                             `json:"candidateTakeId,omitempty"`
	ExpectedCheckerDigest string                             `json:"expectedCheckerDigest,omitempty"`
}
type StoryMethodControlReceiptV1 struct {
	SchemaVersion     int                          `json:"schemaVersion"`
	Kind              string                       `json:"kind"`
	ActionType        string                       `json:"actionType"`
	State             string                       `json:"state"`
	Scope             SkillInvocationScopeV1       `json:"scope"`
	InvocationID      string                       `json:"invocationId"`
	MessageID         string                       `json:"messageId"`
	Request           *StoryMethodControlV1        `json:"request"`
	CanonicalRequest  string                       `json:"canonicalRequest"`
	RequestHash       string                       `json:"requestHash"`
	Generation        int                          `json:"generation"`
	ItemState         string                       `json:"itemState"`
	Code              string                       `json:"code"`
	Message           string                       `json:"message"`
	RecordedAt        *time.Time                   `json:"recordedAt"`
	RejectedCandidate *StoryMethodCandidateCheckV1 `json:"rejectedCandidate,omitempty"`
}

func (in StoryMethodControlV1) validate(scope Scope) error {
	if e := in.Action.Validate(); e != nil {
		return e
	}
	if in.Action.BranchID != scope.BranchID || !domain.ValidProjectRecipeID(in.RunID) || strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 8000 {
		return invocationError("STORY_METHOD_CONTROL_INVALID", "请选择原任务并填写此次操作说明")
	}
	if in.Kind == "reject-candidate-redo" {
		if !domain.ValidProjectRecipeID(in.CandidateTakeID) || !domain.ValidSHA256(in.ExpectedCheckerDigest) {
			return invocationError("STORY_METHOD_CONTROL_INVALID", "请先核对这一份原候选，再填写拒绝原因")
		}
		return nil
	}
	if in.CandidateTakeID != "" || in.ExpectedCheckerDigest != "" {
		return invocationError("STORY_METHOD_CONTROL_INVALID", "此控制不能混入候选拒绝证明")
	}
	switch in.Kind {
	case "pause", "resume", "cancel", "redo-item":
		return nil
	}
	return invocationError("STORY_METHOD_CONTROL_INVALID", "此操作没有已实现的方法控制")
}
func (v *StoryMethodControlV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodControlV1
	var p plain
	if e := domain.StrictFilmJSON(raw, &p, []string{"action", "runId", "kind", "reason"}); e != nil {
		return e
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return e
	}
	for _, key := range []string{"candidateTakeId", "expectedCheckerDigest"} {
		value, ok := fields[key]
		if p.Kind == "reject-candidate-redo" {
			if !ok || string(value) == "null" {
				return invocationError("STORY_METHOD_CONTROL_INVALID", "质量拒绝必须绑定实际候选及完整检查摘要")
			}
		} else if ok {
			return invocationError("STORY_METHOD_CONTROL_INVALID", "原控制不能混入质量拒绝字段")
		}
	}
	*v = StoryMethodControlV1(p)
	return nil
}
func storyControlCanonical(scope Scope, in StoryMethodControlV1) (string, string) {
	raw := marshal(struct {
		Scope   SkillInvocationScopeV1 `json:"scope"`
		Request StoryMethodControlV1   `json:"request"`
	}{invocationIdentity(scope), in})
	return string(raw), imageHash(raw)
}
func scanStoryControl(row pgx.Row) (StoryMethodControlReceiptV1, error) {
	var out StoryMethodControlReceiptV1
	var canonical, hash, state string
	var raw []byte
	if e := row.Scan(&canonical, &hash, &state, &raw); e != nil {
		return out, e
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "story-method-action-receipt" || out.ActionType != "item-control" || out.Request == nil || out.RecordedAt == nil || out.State != state || (state != "applied" && state != "rejected") || out.CanonicalRequest != canonical || out.RequestHash != hash || imageHash([]byte(canonical)) != hash {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原控制回执无法核对")
	}
	scope := Scope{WorkspaceID: out.Scope.WorkspaceID, ProjectID: out.Scope.ProjectID, BranchID: out.Scope.BranchID, ActorID: out.Scope.ActorID}
	c, h := storyControlCanonical(scope, *out.Request)
	if out.Request.validate(scope) != nil || c != canonical || h != hash || out.InvocationID != out.Request.Action.InvocationID || out.MessageID != out.Request.Action.MessageID {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原控制请求与回执不一致")
	}
	if e := validateStoryQualityControlReceipt(out); e != nil {
		return out, e
	}
	return out, nil
}
func (r *Repository) StoryMethodControlReceipt(ctx context.Context, scope Scope, id, message string) (StoryMethodControlReceiptV1, error) {
	out := StoryMethodControlReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "item-control", State: "not_found", Scope: invocationIdentity(scope), InvocationID: id, MessageID: message}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(message) {
		return out, invocationError("STORY_METHOD_CONTROL_INVALID", "原控制身份不完整")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM production_plans WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, id, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	saved, e := scanStoryControl(tx.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM story_method_actions WHERE invocation_id=$1 AND message_id=$2 AND actor_id=$3`, id, message, scope.ActorID))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if saved.Scope != invocationIdentity(scope) || saved.InvocationID != id || saved.MessageID != message {
		return out, invocationError("STORY_METHOD_UNVERIFIABLE", "原控制范围无法核对")
	}
	return saved, nil
}

func (s *Service) controlStoryMethodItem(ctx context.Context, scope Scope, in StoryMethodControlV1, quality *StoryMethodCandidateCheckV1, qualityError error) (StoryMethodControlReceiptV1, error) {
	var out StoryMethodControlReceiptV1
	if e := in.validate(scope); e != nil {
		return out, e
	}
	a := in.Action
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, a.InvocationID)
	if e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if invocationIdentity(p.Scope) != invocationIdentity(scope) || p.DomainProfile == nil || p.DomainProfile.Kind != "story-short-v1" {
		return out, pgx.ErrNoRows
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "story-method-action:"+a.MessageID); e != nil {
		return out, e
	}
	c, h := storyControlCanonical(scope, in)
	prior, e := scanStoryControl(tx.QueryRow(ctx, `SELECT canonical_request,request_hash,state,receipt FROM story_method_actions WHERE message_id=$1`, a.MessageID))
	if e == nil {
		if prior.CanonicalRequest != c {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原控制身份已绑定其他内容")
		}
		return prior, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	at := time.Now().UTC()
	out = StoryMethodControlReceiptV1{SchemaVersion: 1, Kind: "story-method-action-receipt", ActionType: "item-control", State: "applied", Scope: invocationIdentity(scope), InvocationID: a.InvocationID, MessageID: a.MessageID, Request: &in, CanonicalRequest: c, RequestHash: h, RecordedAt: &at, Code: "STORY_METHOD_CONTROL_APPLIED", Message: "原阶段操作已保存；外部结果仍以原任务核对"}
	// All business checks precede mutation. Rejected controls also retain their
	// exact identity, so a stale tab cannot silently change the same request.
	gen, state, cause := s.checkStoryMethodControlTx(ctx, tx, scope, in)
	if cause == nil && in.Kind == "reject-candidate-redo" {
		cause = qualityError
		if cause == nil {
			cause = s.checkStoryQualityRedoTx(ctx, tx, scope, in, quality)
		}
	}
	if cause != nil {
		var r *RuntimeError
		var d *domain.Error
		if !errors.As(cause, &r) && !errors.As(cause, &d) {
			return out, cause
		}
		out.State = "rejected"
		out.Code = "STORY_METHOD_CONTROL_REJECTED"
		out.Message = cause.Error()
	} else {
		if in.Kind == "reject-candidate-redo" {
			out.RejectedCandidate = quality
			out.Message = "拒绝原因已保存，本项进入下一代待输入；未生成新媒体，原结果与已消费额度保留"
		}
		out.Generation = gen
		out.ItemState = state
		if e = s.applyStoryMethodControlTx(ctx, tx, scope, in, gen, state); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_actions(message_id,invocation_id,actor_id,canonical_request,request_hash,state,receipt,applied_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, a.MessageID, a.InvocationID, scope.ActorID, c, h, out.State, marshal(out), at); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
func (s *Service) checkStoryMethodControlTx(ctx context.Context, tx pgx.Tx, scope Scope, in StoryMethodControlV1) (int, string, error) {
	a := in.Action
	if e := storyMethodOpenTx(ctx, tx, a.InvocationID); e != nil {
		return 0, "", e
	}
	bad := func(msg string) (int, string, error) {
		return 0, "", invocationError("STORY_METHOD_CONTROL_CONFLICT", msg)
	}
	var iv, gv, tv int64
	var generation int
	var group, item, digest, operation string
	var runID *string
	e := tx.QueryRow(ctx, `SELECT i.revision,g.revision,t.revision,t.generation,g.state,t.state,t.run_id,COALESCE(s.snapshot_digest,i.initial_source_digest),COALESCE(o.state,'') FROM story_method_invocations i JOIN story_method_groups g ON g.invocation_id=i.invocation_id JOIN story_method_items t ON t.group_id=g.id LEFT JOIN story_method_source_lineage s ON s.id=i.source_head_id LEFT JOIN story_method_operations o ON o.item_id=t.id AND o.generation=t.generation AND o.run_id=t.run_id WHERE i.invocation_id=$1 AND g.id=$2 AND t.id=$3`, a.InvocationID, a.GroupID, a.ItemID).Scan(&iv, &gv, &tv, &generation, &group, &item, &runID, &digest, &operation)
	if e != nil {
		return 0, "", e
	}
	if iv != a.ExpectedInvocationRevision || gv != a.ExpectedGroupRevision || tv != a.ExpectedItemRevision || generation != a.Generation || digest != a.SourceDigest || runID == nil || *runID != in.RunID || group == "accepted" || item == "accepted" {
		return bad("原阶段、代次或来源已经变化；已接收内容不可被控制覆盖")
	}
	run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, in.RunID))
	if e != nil {
		return 0, "", e
	}
	d := run.ProductionDomain
	if d == nil || d.Kind != "story-short-v1" || d.InvocationID != a.InvocationID || d.ItemID != a.ItemID || d.Generation != generation || invocationIdentity(run.Scope) != invocationIdentity(scope) {
		return bad("原任务归属无法核对")
	}
	// Source/install locks precede the Run lock. Parent serialization keeps the
	// immutable Run input stable while these original dependencies are checked.
	if in.Kind == "resume" || in.Kind == "redo-item" || in.Kind == "reject-candidate-redo" {
		if e = storyMethodLiveTx(ctx, tx, scope, a.InvocationID, s.Gateway); e != nil {
			return 0, "", e
		}
		if run.StoryMethodIdea != nil {
			e = checkStoryMethodIdeaTx(ctx, tx, run)
		} else if run.StoryMethodSound != nil {
			e = s.Repo.checkStoryMethodSoundTx(ctx, tx, run)
		} else {
			e = s.Repo.checkStoryMethodMediaTx(ctx, tx, run)
		}
		if e != nil {
			return 0, "", e
		}
		if in.Kind == "resume" {
			activities := &Activities{Gateway: s.Gateway}
			if run.StoryMethodIdea != nil {
				e = activities.checkStoryMethodIdeaConfiguration(run)
			} else if run.StoryMethodSound != nil {
				e = activities.checkStoryMethodSoundConfiguration(run)
			} else {
				e = activities.checkStoryMethodMediaConfiguration(run)
			}
			if e != nil {
				return 0, "", e
			}
		}
	}
	run, e = scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, in.RunID))
	if e != nil {
		return 0, "", e
	}
	unresolved, e := invocationUnresolved(ctx, tx, run.ID)
	if e != nil {
		return 0, "", e
	}
	switch in.Kind {
	case "pause":
		if run.State.Terminal() || run.Control == "cancel" || item == "waiting_review" {
			return bad("原任务已结束或已要求停止，请核对原输出")
		}
		return generation, "paused", nil
	case "cancel":
		if run.State.Terminal() || item == "waiting_review" {
			return bad("原任务已经结束，请核对原输出")
		}
		// Cancellation only stops local advancement, never asserts cancellation of
		// a paid request. An unresolved original remains visible and blocks redo.
		if operation == "prepared" && !unresolved {
			return generation, "cancelled", nil
		}
		return generation, "unknown", nil
	case "resume":
		if unresolved || run.State == WaitingExternal || run.Control == "cancel" || run.State.Terminal() {
			return bad("原外部请求仍需核对或任务已结束，不能继续或重发")
		}
		if run.State != Paused && run.State != WaitingInput && run.State != Interrupted && run.Control != "pause" {
			return bad("只有已暂停或等待输入的原任务可以继续")
		}
		return generation, "queued", nil
	case "reject-candidate-redo":
		if unresolved || run.State != Succeeded || operation != "waiting_review" || item != "waiting_review" || run.StoryMethodMedia == nil {
			return bad("仅本代已成功、尚未人工接受的媒体候选可以拒绝并准备重做")
		}
		return generation + 1, "waiting_input", nil
	case "redo-item":
		if unresolved || run.State != Failed && run.State != Cancelled || operation != "failed" && operation != "cancelled" {
			return bad("仅已明确结束且没有未知请求的失败项可以重做")
		}
		return generation + 1, "waiting_input", nil
	}
	return bad("未实现的控制")
}
func (s *Service) applyStoryMethodControlTx(ctx context.Context, tx pgx.Tx, scope Scope, in StoryMethodControlV1, generation int, state string) error {
	a := in.Action
	if in.Kind == "redo-item" || in.Kind == "reject-candidate-redo" {
		if _, e := tx.Exec(ctx, `UPDATE story_method_items SET generation=$2,state=$3,run_id=NULL,selected_result_id=NULL,reason=$4,revision=revision+1 WHERE id=$1`, a.ItemID, generation, state, in.Reason); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `INSERT INTO story_method_item_generations(item_id,generation,source_digest) VALUES($1,$2,$3)`, a.ItemID, generation, a.SourceDigest); e != nil {
			return e
		}
	} else {
		control := in.Kind
		if control == "resume" {
			control = ""
		}
		if _, e := tx.Exec(ctx, `UPDATE runtime_runs SET control=$2,state=CASE WHEN $3='resume' THEN 'queued' WHEN $4='cancelled' THEN 'cancelled' ELSE state END,revision=revision+1,updated_at=now() WHERE id=$1`, in.RunID, control, in.Kind, state); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `UPDATE story_method_items SET state=$2,reason=$3,revision=revision+1 WHERE id=$1`, a.ItemID, state, in.Reason); e != nil {
			return e
		}
		if in.Kind == "resume" {
			if _, e := tx.Exec(ctx, `UPDATE story_method_operations SET state='running' WHERE run_id=$1 AND state='unknown'`, in.RunID); e != nil {
				return e
			}
		}
		// Original Creative child IDs are identical to ordinary Run workflow IDs.
		// A prepared (never-dispatched) operation has no child to signal yet.
		if _, e := tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) SELECT $1,'signal',$2 WHERE EXISTS(SELECT 1 FROM story_method_operations WHERE run_id=$1 AND state<>'prepared') ON CONFLICT DO NOTHING`, in.RunID, a.MessageID); e != nil {
			return e
		}
		if state == "cancelled" {
			if _, e := tx.Exec(ctx, `UPDATE story_method_operations SET state='cancelled' WHERE run_id=$1 AND state='prepared'`, in.RunID); e != nil {
				return e
			}
			if _, e := tx.Exec(ctx, `UPDATE story_method_budget_allocations SET state='confirmed_unused',actual=$2 WHERE operation_id IN(SELECT id FROM story_method_operations WHERE run_id=$1)`, in.RunID, marshal(map[string]any{"basis": "never-dispatched", "attempts": 0})); e != nil {
				return e
			}
		}
		if e := appendEvent(ctx, tx, in.RunID, "story_method.item_control", map[string]any{"messageId": a.MessageID, "kind": in.Kind, "generation": generation, "operationIdentity": "unchanged", "reason": in.Reason}); e != nil {
			return e
		}
	}
	if _, e := tx.Exec(ctx, `UPDATE story_method_groups SET revision=revision+1 WHERE id=$1`, a.GroupID); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `UPDATE story_method_invocations SET revision=revision+1 WHERE invocation_id=$1`, a.InvocationID); e != nil {
		return e
	}
	_, e := tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, a.InvocationID, "orafo-plan-"+a.InvocationID, a.MessageID)
	return e
}
