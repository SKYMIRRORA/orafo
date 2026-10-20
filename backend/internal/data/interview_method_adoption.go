package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

type InterviewMethodAdoptionPlanV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Kind          string                         `json:"kind"`
	Scope         InterviewMethodScopeV1         `json:"scope"`
	Action        domain.InterviewMethodActionV1 `json:"action"`
	SourceDigest  string                         `json:"sourceDigest"`
	Interview     domain.InterviewPlanV1         `json:"interview"`
	Digest        string                         `json:"digest"`
}

func (v *InterviewMethodAdoptionPlanV1) UnmarshalJSON(b []byte) error {
	type p InterviewMethodAdoptionPlanV1
	return domain.StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "kind", "scope", "action", "sourceDigest", "interview", "digest"})
}
func interviewReceiptCanonical(scope InterviewMethodScopeV1, a domain.InterviewMethodActionV1, plan *InterviewMethodAdoptionPlanV1) (string, string) {
	if plan == nil {
		return interviewActionCanonical(scope, a)
	}
	copy := *plan
	if raw, e := domain.CanonicalInterviewPayload(copy.Interview.Command.Payload); e == nil {
		copy.Interview.Command.Payload = raw
	}
	plan = &copy
	b := marshalJSON(struct {
		Scope   InterviewMethodScopeV1         `json:"scope"`
		Request domain.InterviewMethodActionV1 `json:"request"`
		Plan    *InterviewMethodAdoptionPlanV1 `json:"plan"`
	}{scope, a, plan})
	return string(b), Hash(string(b))
}
func interviewAdoptionDigest(plan InterviewMethodAdoptionPlanV1) string {
	plan.Digest = ""
	if raw, e := domain.CanonicalInterviewPayload(plan.Interview.Command.Payload); e == nil {
		plan.Interview.Command.Payload = raw
	}
	return domain.InterviewMethodHash(plan)
}
func interviewAdoptionCommand(ctx context.Context, tx pgx.Tx, p Principal, project string, a domain.InterviewMethodActionV1) (domain.Command, interviewFrozen, error) {
	var out domain.Command
	r, f, e := interviewRecordTx(ctx, tx, p, project, a.BranchID, a.InvocationID, true)
	if e != nil {
		return out, f, e
	}
	if e = interviewLiveMethodTx(ctx, tx, f); e != nil {
		return out, f, e
	}
	if e = interviewActionIssue(r, a); e != nil {
		return out, f, e
	}
	var unresolved bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1 AND status IN('dispatching','accepted_pending','unknown_outcome'))`, r.RunID).Scan(&unresolved); e != nil {
		return out, f, e
	}
	if unresolved || r.RunState != "succeeded" && r.RunState != "failed" && r.RunState != "cancelled" {
		return out, f, domain.E("interview_candidate_pending", "原提案仍未决，不能采用或再发模型请求")
	}
	request, e := domain.CompileInterviewMethodDocumentV1(a.InvocationID, f.Request.Input, *r.Draft, f.Source)
	if e != nil {
		return out, f, e
	}
	out = domain.Command{SchemaVersion: 1, CommandID: r.CommandID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: domain.InterviewProgramCommandV1, Scope: domain.Scope{EntityIDs: []string{f.Source.Media.EntityID}, BoardItemIDs: []string{}}, ExpectedRevisions: map[string]int64{}, CorrelationID: a.InvocationID}
	prefixes := []string{""}
	for _, excerpt := range request.Proposal.Excerpts {
		prefixes = append(prefixes, "excerpt:"+excerpt.Key+":")
	}
	for _, prefix := range prefixes {
		for _, key := range []string{"source-entity", "program-note", "program-sequence", "program-cover"} {
			out.Scope.EntityIDs = append(out.Scope.EntityIDs, domain.InterviewMethodID(a.InvocationID, prefix+key))
		}
		for _, key := range []string{"board:source", "board:note", "board:sequence", "board:cover"} {
			out.Scope.BoardItemIDs = append(out.Scope.BoardItemIDs, domain.InterviewMethodID(a.InvocationID, prefix+key))
		}
		for _, id := range interviewProgramIDs(a.InvocationID, prefix) {
			out.ExpectedRevisions[id] = 0
		}
	}
	for id, rev := range map[string]int64{f.Source.Media.EntityID: f.Source.EntityRevision, f.Source.Media.TakeID: f.Source.TakeRevision, f.Source.Selection.TranscriptID: f.Source.Selection.Revision} {
		out.ExpectedRevisions[id] = rev
	}
	for _, v := range []struct{ table, id string }{{"projects", project}, {"branches", a.BranchID}} {
		row, e := one(ctx, tx, v.table, v.id, project, false)
		if e != nil {
			return out, f, e
		}
		out.ExpectedRevisions[v.id] = int64(domain.Number(row, "revision"))
	}
	out.Payload = marshalJSON(domain.InterviewPayloadV1{Request: request})
	return out, f, nil
}

type interviewAdoptionBridge struct {
	action    domain.InterviewMethodActionV1
	plan      *InterviewMethodAdoptionPlanV1
	preview   bool
	interview domain.InterviewPlanV1
}

func (b *interviewAdoptionBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	if e := interviewParentLock(ctx, tx, b.action.InvocationID); e != nil {
		return e
	}
	var id, ws, project, branch, actor string
	e := tx.QueryRow(ctx, `SELECT i.command_id::text,a.workspace_id::text,a.project_id::text,a.branch_id::text,a.actor_id::text FROM interview_method_invocations i JOIN interview_method_admissions a ON a.invocation_id=i.invocation_id WHERE i.invocation_id=$1`, b.action.InvocationID).Scan(&id, &ws, &project, &branch, &actor)
	if e != nil {
		return e
	}
	if c.CommandID != id || c.ProjectID != project || c.BranchID != branch || c.WorkspaceID != ws || p.UserID != actor || p.WorkspaceID != ws {
		return domain.E("forbidden", "采用入口只能写本次原独立节目")
	}
	// Execute can recover the fixed command before before() runs. A competing
	// message must never borrow that success and produce a not_found receipt.
	var adopted bool
	if e = tx.QueryRow(ctx, `SELECT adopted_result IS NOT NULL FROM interview_method_invocations WHERE invocation_id=$1`, b.action.InvocationID).Scan(&adopted); e != nil {
		return e
	}
	if adopted {
		old, err := scanInterviewAction(tx.QueryRow(ctx, `SELECT `+interviewActionColumns+` FROM interview_method_actions WHERE message_id=$1`, b.action.MessageID))
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.E("interview_method_adopted", "本次节目已由原动作采用；请读取该原回执")
		}
		if err != nil {
			return err
		}
		canonical, digest := interviewReceiptCanonical(interviewScope(p, project, branch), b.action, b.plan)
		if old.State != "applied" || old.InvocationID != b.action.InvocationID || old.CanonicalRequest != canonical || old.RequestHash != digest {
			return domain.E("idempotency_conflict", "原采用动作不能更换完整预览")
		}
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "interview-message:"+b.action.MessageID)
	return e
}
func (b *interviewAdoptionBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	expected, f, e := interviewAdoptionCommand(ctx, tx, p, c.ProjectID, b.action)
	if e != nil {
		return e
	}
	actual := c
	actual.EditLeases = nil
	payload, e := domain.DecodeInterviewPayload(c.Payload)
	if e != nil {
		return e
	}
	payload.PlanDigest = ""
	actual.Payload = marshalJSON(payload)
	if !reflect.DeepEqual(expected, actual) {
		return domain.E("interview_adoption_changed", "实际命令与原作者稿编译不同")
	}
	if !b.preview {
		plan := b.plan
		if plan == nil || plan.SchemaVersion != 1 || plan.Kind != "interview-program-adoption-preview" || plan.Scope != interviewScope(p, c.ProjectID, c.BranchID) || !reflect.DeepEqual(plan.Action, b.action) || plan.SourceDigest != f.Source.Digest {
			return domain.E("interview_adoption_changed", "原采用预览范围或来源不同")
		}
		cp := plan.Interview
		cp.Digest = ""
		payload, e := domain.DecodeInterviewPayload(cp.Command.Payload)
		if e != nil {
			return e
		}
		payload.PlanDigest = ""
		cp.Command.Payload = marshalJSON(payload)
		cp.Command.EditLeases = nil
		if domain.InterviewMethodHash(cp) != plan.Interview.Digest {
			return domain.E("interview_adoption_changed", "独立节目全量变更预览摘要不同")
		}
		if interviewAdoptionDigest(*plan) != plan.Digest {
			return domain.E("interview_adoption_changed", "原完整采用预览摘要不同")
		}
		original := plan.Interview.Command
		original.EditLeases = nil
		supplied := c
		supplied.EditLeases = nil
		if !reflect.DeepEqual(original, supplied) {
			return domain.E("interview_adoption_changed", "实际命令与原预览不同")
		}
	}
	return nil
}
func (b *interviewAdoptionBridge) prepare(x *commandTx) { x.interviewAdoption = b }
func (b *interviewAdoptionBridge) verifyChanges(x *commandTx) error {
	if b.preview {
		return nil
	}
	if b.plan == nil || !sameTextRevisionJSON(marshalJSON(b.interview), marshalJSON(b.plan.Interview)) || !sameFilmChanges(normalizedFilmChanges(x.changes), b.plan.Interview.Changes) {
		return domain.E("interview_adoption_changed", "独立节目、实际纸剪或原资源变更与采用预览不同")
	}
	return nil
}
func (b *interviewAdoptionBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	if b.preview {
		return domain.E("interview_adoption_changed", "只读预览不得提交")
	}
	at, e := interviewActionTime(ctx, tx)
	if e != nil {
		return e
	}
	scope := interviewScope(p, c.ProjectID, c.BranchID)
	cc, h := interviewReceiptCanonical(scope, b.action, b.plan)
	out := InterviewMethodReceiptV1{SchemaVersion: 1, Kind: "interview-program-receipt", State: "applied", Scope: scope, InvocationID: b.action.InvocationID, MessageID: b.action.MessageID, Request: &b.action, CanonicalRequest: cc, RequestHash: h, Revision: b.action.ExpectedRevision + 1, DraftRevision: b.action.DraftRevision, DraftDigest: b.action.DraftDigest, Command: &c, Plan: b.plan, Result: &result, Code: "interview_program_adopted", Message: "章节、原区间粗剪和可编辑封面已写入独立节目分支；音频制作与交付仍待完成", RecordedAt: at}
	if e = interviewWriteReceipt(ctx, tx, out); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE interview_method_invocations SET adopted_result=$2,program_branch_id=$3,revision=revision+1 WHERE invocation_id=$1`, b.action.InvocationID, marshalJSON(result), b.plan.Interview.ProgramBranchID); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, b.action.InvocationID, "orafo-plan-"+b.action.InvocationID, b.action.MessageID)
	return e
}
func (b *interviewAdoptionBridge) permanent(e error) bool {
	if b.preview {
		return false
	}
	var de *domain.Error
	if !errors.As(e, &de) {
		return false
	}
	switch de.Code {
	case "interview_draft_changed", "interview_review_required", "interview_method_adopted", "interview_method_expired", "interview_source_changed", "interview_source_invalid", "interview_method_changed", "interview_adoption_changed", "interview_method_stopped", "interview_candidate_pending", "revision_conflict", "idempotency_conflict", "revision_required", "scope_mismatch", "interview_invalid":
		return true
	}
	return false
}
func (b *interviewAdoptionBridge) reject(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, issue error) error {
	if _, e := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT reference_video_command`); e != nil {
		return e
	}
	at, e := interviewActionTime(ctx, tx)
	if e != nil {
		return e
	}
	scope := interviewScope(p, c.ProjectID, c.BranchID)
	cc, h := interviewReceiptCanonical(scope, b.action, b.plan)
	var de *domain.Error
	if !errors.As(issue, &de) {
		return issue
	}
	out := InterviewMethodReceiptV1{SchemaVersion: 1, Kind: "interview-program-receipt", State: "rejected", Scope: scope, InvocationID: b.action.InvocationID, MessageID: b.action.MessageID, Request: &b.action, CanonicalRequest: cc, RequestHash: h, Plan: b.plan, Code: de.Code, Message: de.Message, RecordedAt: at}
	if e = interviewWriteReceipt(ctx, tx, out); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return issue
}
func (s *Store) PreviewInterviewMethodAdoption(ctx context.Context, p Principal, project string, a domain.InterviewMethodActionV1) (InterviewMethodAdoptionPlanV1, error) {
	var out InterviewMethodAdoptionPlanV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	if a.Kind != "adopt" {
		return out, domain.E("interview_method_invalid", "需明确采用动作")
	}
	// Compile under the same parent/project locks. Original Execute repeats this
	// compilation in its rollback-only trial, fencing any intervening mutation.
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	cmd, f, e := interviewAdoptionCommand(ctx, tx, p, project, a)
	tx.Rollback(ctx)
	if e != nil {
		return out, e
	}
	state := &interviewProgramPreview{}
	ctx = context.WithValue(ctx, interviewProgramPreviewKey{}, state)
	ctx = context.WithValue(ctx, leaseInspectionKey{}, &leaseInspection{})
	_, e = s.execute(ctx, p, cmd, &interviewAdoptionBridge{action: a, preview: true})
	if e != nil {
		return out, e
	}
	out = InterviewMethodAdoptionPlanV1{SchemaVersion: 1, Kind: "interview-program-adoption-preview", Scope: interviewScope(p, project, a.BranchID), Action: a, SourceDigest: f.Source.Digest, Interview: state.Plan}
	out.Digest = interviewAdoptionDigest(out)
	if e = validateInterviewAdoptionSize(out); e != nil {
		return InterviewMethodAdoptionPlanV1{}, e
	}
	return out, nil
}

// The complete source is repeated in each independent editable branch. Bound
// the actual complete plan before returning it, leaving envelope/lease space
// below the original strict JSON decoder limit. Never truncate editorial rows.
func validateInterviewAdoptionSize(plan InterviewMethodAdoptionPlanV1) error {
	raw, e := json.Marshal(plan)
	if e != nil {
		return domain.E("interview_method_invalid", "完整采用计划无法编码")
	}
	if len(raw) > 1536*1024 {
		return domain.E("interview_method_limit", "完整节目与片段采用计划超出当前接口范围，请明确分集或减少独立片段；原稿未截断")
	}
	return nil
}
func (s *Store) AdoptInterviewMethod(ctx context.Context, p Principal, project string, plan InterviewMethodAdoptionPlanV1, leases []domain.EditLeaseProof) (InterviewMethodReceiptV1, error) {
	var out InterviewMethodReceiptV1
	a := plan.Action
	if e := a.Validate(); e != nil {
		return out, e
	}
	if a.Kind != "adopt" || plan.Scope != interviewScope(p, project, a.BranchID) {
		return out, domain.E("scope_mismatch", "原采用预览范围不同")
	}
	// Original receipt recovery precedes freshness checks, while current source
	// read authority is rechecked. The complete reviewed plan remains immutable.
	old, e := s.InterviewMethodReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
	if e != nil {
		return out, e
	}
	if old.State != "not_found" {
		c, h := interviewReceiptCanonical(plan.Scope, a, &plan)
		if old.CanonicalRequest != c || old.RequestHash != h {
			return out, domain.E("idempotency_conflict", "原采用身份不能更换完整预览")
		}
		return old, nil
	}
	if e = validateInterviewAdoptionSize(plan); e != nil {
		return out, e
	}
	cmd := plan.Interview.Command
	cmd.EditLeases = leases
	_, e = s.execute(ctx, p, cmd, &interviewAdoptionBridge{action: a, plan: &plan})
	if e != nil {
		receipt, re := s.InterviewMethodReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
		if re == nil && receipt.State == "rejected" {
			return receipt, nil
		}
		return out, e
	}
	return s.InterviewMethodReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
}
func rejectReservedInterviewCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var exists bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM interview_method_invocations WHERE command_id=$1::uuid OR package_command_id=$1::uuid)`, id).Scan(&exists)
	if e != nil {
		return e
	}
	if exists {
		return domain.E("interview_adoption_required", "原访谈方法命令只能经过作者核对与专用采用入口")
	}
	return nil
}
