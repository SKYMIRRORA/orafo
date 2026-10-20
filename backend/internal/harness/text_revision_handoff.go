package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

type TextRevisionBindRequest struct {
	ExpectedPlanRevision int64          `json:"expectedPlanRevision"`
	SelectionDigest      string         `json:"selectionDigest"`
	Command              domain.Command `json:"command"`
}

func (v *TextRevisionBindRequest) UnmarshalJSON(raw []byte) error {
	var w struct {
		ExpectedPlanRevision int64           `json:"expectedPlanRevision"`
		SelectionDigest      string          `json:"selectionDigest"`
		Command              json.RawMessage `json:"command"`
	}
	if err := domain.DecodeTextRevisionObjectStrict(raw, &w, []string{"expectedPlanRevision", "selectionDigest", "command"}, nil); err != nil {
		return err
	}
	command, err := domain.DecodeTextRevisionCommand(w.Command)
	if err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(w.Command, &fields)
	if _, present := fields["editLeases"]; present {
		return &RuntimeError{"TEXT_REVISION_BIND_CONFLICT", "绑定只接受无 lease 的原完整语义命令"}
	}
	*v = TextRevisionBindRequest{ExpectedPlanRevision: w.ExpectedPlanRevision, SelectionDigest: w.SelectionDigest, Command: command}
	return nil
}

type TextRevisionResultRequest struct {
	MessageID            string `json:"messageId"`
	ExpectedPlanRevision int64  `json:"expectedPlanRevision"`
	SelectionDigest      string `json:"selectionDigest"`
	CommandID            string `json:"commandId"`
}

func (v *TextRevisionResultRequest) UnmarshalJSON(raw []byte) error {
	type plain TextRevisionResultRequest
	return domain.DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"messageId", "expectedPlanRevision", "selectionDigest", "commandId"}, nil)
}

type TextRevisionReceiptProof struct {
	Accepted *data.TextRevisionAcceptedReceipt
	Rejected *data.TextRevisionRejectedReceipt
}
type TextRevisionReceiptReader func(context.Context, Scope, string) (TextRevisionReceiptProof, error)
type TextRevisionResultReceipt struct {
	Kind            string `json:"kind"`
	SchemaVersion   int    `json:"schemaVersion"`
	RunID           string `json:"runId"`
	ProposalID      string `json:"proposalId"`
	PlanRevision    int64  `json:"planRevision"`
	SelectionDigest string `json:"selectionDigest"`
	CommandID       string `json:"commandId"`
	Input           Input  `json:"input"`
	Decision        string `json:"decision"`
	Receipt         any    `json:"receipt"`
	RunState        State  `json:"runState"`
}

// Canonicalize only the typed plan's JSON representation. Every command field,
// including scope/revisions/correlation/causation, is part of the comparison.
func canonicalTextRevisionSemantic(command domain.Command) (domain.Command, error) {
	if command.Type != "content.revision.apply" || len(command.EditLeases) != 0 {
		return command, &RuntimeError{"TEXT_REVISION_BIND_CONFLICT", "需要原完整文字 apply 语义命令"}
	}
	plan, err := domain.DecodeTextRevisionApplyPayload(command.Payload)
	if err != nil {
		return command, err
	}
	command.Payload = marshal(map[string]any{"plan": plan})
	command.EditLeases = nil
	return command, nil
}
func sameTextRevisionSemantic(a, b domain.Command) bool {
	a, e := canonicalTextRevisionSemantic(a)
	if e != nil {
		return false
	}
	b, e = canonicalTextRevisionSemantic(b)
	return e == nil && reflect.DeepEqual(a, b)
}
func validateTextProposalHandoff(run Run, p TextRevisionProposal, revision int64, digest string) error {
	if run.TextRevisionSelection == nil || revision < 1 || revision != p.PlanRevision || digest != p.SelectionDigest || digest != run.TextRevisionSelection.Digest {
		return &RuntimeError{"TEXT_REVISION_SCOPE_CONFLICT", "交接必须使用原提案、方案版本与固定选择"}
	}
	if err := run.TextRevisionSelection.validate(); err != nil {
		return err
	}
	return nil
}
func (r *Repository) BindTextRevisionProposal(ctx context.Context, runID, proposalID string, in TextRevisionBindRequest) (TextRevisionProposal, error) {
	if !textRevisionUUID(proposalID) || !textRevisionUUID(runID) {
		return TextRevisionProposal{}, &RuntimeError{"TEXT_REVISION_BIND_CONFLICT", "交接身份无效"}
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return TextRevisionProposal{}, err
	}
	defer tx.Rollback(ctx)
	run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, runID))
	if err != nil {
		return TextRevisionProposal{}, err
	}
	if err = lockTextRevisionAuthority(ctx, tx, run.Scope); err != nil {
		return TextRevisionProposal{}, err
	}
	p, err := scanTextProposal(tx.QueryRow(ctx, `SELECT `+textProposalColumns+` FROM runtime_text_revision_proposals WHERE id=$1 AND run_id=$2 FOR UPDATE`, proposalID, runID))
	if err != nil {
		return p, err
	}
	if err = validateTextProposalHandoff(run, p, in.ExpectedPlanRevision, in.SelectionDigest); err != nil {
		return p, err
	}
	if !sameTextRevisionSemantic(in.Command, p.ProposedCommand) {
		return p, &RuntimeError{"TEXT_REVISION_BIND_CONFLICT", "命令与服务器固定的完整原提案不一致"}
	}
	if p.Binding.State == "bound" {
		return textProposalState(p, run), tx.Commit(ctx)
	}
	if run.PlanRevision != in.ExpectedPlanRevision {
		return p, &RuntimeError{"PLAN_SUPERSEDED", "当前 Run 已不属于原方案"}
	}
	if run.State.Terminal() || run.Control != "" || run.State == Paused || run.State == Pausing {
		return p, &RuntimeError{"CONTROL_PENDING", "取消或暂停先于确认，未批准此命令"}
	}
	var boundAt time.Time
	if err = tx.QueryRow(ctx, `UPDATE runtime_text_revision_proposals SET bound_at=now(),bound_by=$2 WHERE id=$1 RETURNING bound_at`, p.ID, run.Scope.ActorID).Scan(&boundAt); err != nil {
		return p, err
	}
	p.Binding = TextRevisionBinding{State: "bound", CommandID: &p.ProposedCommand.CommandID, BoundBy: &run.Scope.ActorID, BoundAt: &boundAt}
	if err = appendEvent(ctx, tx, runID, "text_revision.bound", map[string]any{"proposalId": p.ID, "commandId": p.ProposedCommand.CommandID, "selectionDigest": p.SelectionDigest, "planRevision": p.PlanRevision, "approvedBy": run.Scope.ActorID, "businessExecuted": false}); err != nil {
		return p, err
	}
	return textProposalState(p, run), tx.Commit(ctx)
}

func (r *Repository) RecordTextRevisionResult(ctx context.Context, runID, proposalID string, in TextRevisionResultRequest) (TextRevisionResultReceipt, error) {
	out := TextRevisionResultReceipt{Kind: "harness-text-revision-result", SchemaVersion: 1, RunID: runID, ProposalID: proposalID, PlanRevision: in.ExpectedPlanRevision, SelectionDigest: in.SelectionDigest, CommandID: in.CommandID}
	for _, id := range []string{runID, proposalID, in.MessageID, in.CommandID} {
		if !textRevisionUUID(id) {
			return out, &RuntimeError{"TEXT_REVISION_RESULT_CONFLICT", "需要完整原身份"}
		}
	}
	if r.ReadTextRevisionReceipt == nil {
		return out, &RuntimeError{"TEXT_REVISION_UNAVAILABLE", "原命令回执读取未配置"}
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "runtime-input:"+in.MessageID); err != nil {
		return out, err
	}
	run, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, runID))
	if err != nil {
		return out, err
	}
	if err = lockTextRevisionAuthority(ctx, tx, run.Scope); err != nil {
		return out, err
	}
	p, err := scanTextProposal(tx.QueryRow(ctx, `SELECT `+textProposalColumns+` FROM runtime_text_revision_proposals WHERE id=$1 AND run_id=$2 FOR UPDATE`, proposalID, runID))
	if err != nil {
		return out, err
	}
	if err = validateTextProposalHandoff(run, p, in.ExpectedPlanRevision, in.SelectionDigest); err != nil {
		return out, err
	}
	if p.Binding.State != "bound" || in.CommandID != p.ProposedCommand.CommandID {
		return out, &RuntimeError{"TEXT_REVISION_BIND_REQUIRED", "先核验本提案原完整命令的确认绑定"}
	}
	proof, err := r.ReadTextRevisionReceipt(ctx, run.Scope, in.CommandID)
	if err != nil {
		return out, err
	}
	requestHash := ""
	if proof.Accepted != nil && proof.Rejected == nil {
		accepted := proof.Accepted
		if accepted.Kind != "text-revision-command" || accepted.SchemaVersion != 1 || accepted.State != "accepted" || !sameTextRevisionSemantic(accepted.Request, p.ProposedCommand) {
			return out, &RuntimeError{"TEXT_REVISION_RESULT_CONFLICT", "成功回执与原完整命令不一致"}
		}
		out.Decision = "accepted"
		if accepted.UndoneBy != nil {
			if !textRevisionUUID(*accepted.UndoneBy) {
				return out, &RuntimeError{"TEXT_REVISION_RESULT_CONFLICT", "撤销回执身份无效"}
			}
			out.Decision = "accepted_then_undone"
		}
		out.Receipt = *accepted
		requestHash = accepted.RequestHash
	} else if proof.Rejected != nil && proof.Accepted == nil {
		rejected := proof.Rejected
		if rejected.Kind != "text-revision-command" || rejected.SchemaVersion != 1 || rejected.State != "rejected" || !sameTextRevisionSemantic(rejected.Request, p.ProposedCommand) {
			return out, &RuntimeError{"TEXT_REVISION_RESULT_CONFLICT", "拒绝回执与原完整命令不一致"}
		}
		out.Decision = "rejected"
		out.Receipt = *rejected
		requestHash = rejected.RequestHash
	} else {
		return out, &RuntimeError{"TEXT_REVISION_RESULT_UNKNOWN", "原命令回执没有单一明确结果"}
	}
	if len(requestHash) != 64 {
		return out, &RuntimeError{"TEXT_REVISION_RESULT_CONFLICT", "原命令回执指纹无效"}
	}
	requestText := string(marshal(struct {
		ProposalID string `json:"proposalId"`
		TextRevisionResultRequest
	}{proposalID, in}))
	var oldRun, oldKind, oldText string
	var oldRevision int64
	err = tx.QueryRow(ctx, `SELECT run_id,kind,text,expected_plan_revision FROM runtime_inputs WHERE message_id=$1`, in.MessageID).Scan(&oldRun, &oldKind, &oldText, &oldRevision)
	existing := err == nil
	if existing {
		if oldRun != runID || oldKind != "text_revision_result" || oldText != requestText || oldRevision != in.ExpectedPlanRevision {
			return out, &RuntimeError{"IDEMPOTENCY_CONFLICT", "输入身份已绑定其他完整交接请求"}
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return out, err
	}
	needsSignal := !run.State.Terminal()
	if !existing {
		_, err = tx.Exec(ctx, `INSERT INTO runtime_inputs(message_id,run_id,kind,text,expected_plan_revision,receipt,reason,applied_at) VALUES($1,$2,'text_revision_result',$3,$4,'applied',$5,now())`, in.MessageID, runID, requestText, in.ExpectedPlanRevision, "Original command receipt verified: "+out.Decision)
		if err != nil {
			return out, err
		}
		resolution := map[string]any{"commandId": in.CommandID, "requestHash": requestHash, "messageId": in.MessageID, "decisionAtObservation": out.Decision}
		if _, err = tx.Exec(ctx, `UPDATE runtime_text_revision_proposals SET resolution=COALESCE(resolution,$2::jsonb) WHERE id=$1`, p.ID, marshal(resolution)); err != nil {
			return out, err
		}
		if !run.State.Terminal() && run.Control != "cancel" {
			state := Succeeded
			if out.Decision == "rejected" {
				state = Failed
			}
			reason := "TEXT_REVISION_RESULT_VERIFIED: " + out.Decision + "; original business receipt remains authoritative"
			if _, err = tx.Exec(ctx, `UPDATE runtime_runs SET state=$2,control='',reason=$3,revision=revision+1,updated_at=now() WHERE id=$1`, runID, state, reason); err != nil {
				return out, err
			}
			run.State = state
		}
		if err = appendEvent(ctx, tx, runID, "text_revision.result_verified", resolution); err != nil {
			return out, err
		}
		if needsSignal {
			if _, err = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind,message_id) VALUES($1,'signal',$2)`, runID, in.MessageID); err != nil {
				return out, err
			}
		}
	}
	out.RunState = run.State
	if err = tx.Commit(ctx); err != nil {
		return out, err
	}
	out.Input, err = r.Input(ctx, in.MessageID)
	return out, err
}

func decodeTextRevisionBind(raw []byte) (TextRevisionBindRequest, error) {
	var in TextRevisionBindRequest
	err := json.Unmarshal(bytes.TrimSpace(raw), &in)
	return in, err
}
