package data

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

type LongVideoMethodAdoptionPlanV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	Kind          string                         `json:"kind"`
	Scope         LongVideoMethodScopeV1         `json:"scope"`
	Action        domain.LongVideoMethodActionV1 `json:"action"`
	SourceDigest  string                         `json:"sourceDigest"`
	LongVideo     domain.LongVideoPlanV1         `json:"longVideo"`
	Digest        string                         `json:"digest"`
}

func (v *LongVideoMethodAdoptionPlanV1) UnmarshalJSON(b []byte) error {
	type p LongVideoMethodAdoptionPlanV1
	return domain.StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "kind", "scope", "action", "sourceDigest", "longVideo", "digest"})
}
func longVideoReceiptCanonical(scope LongVideoMethodScopeV1, a domain.LongVideoMethodActionV1, plan *LongVideoMethodAdoptionPlanV1) (string, string) {
	if plan == nil {
		return longVideoActionCanonical(scope, a)
	}
	copy := *plan
	if raw, e := domain.CanonicalLongVideoPayload(copy.LongVideo.Command.Payload); e == nil {
		copy.LongVideo.Command.Payload = raw
	}
	plan = &copy
	b := marshalJSON(struct {
		Scope   LongVideoMethodScopeV1         `json:"scope"`
		Request domain.LongVideoMethodActionV1 `json:"request"`
		Plan    *LongVideoMethodAdoptionPlanV1 `json:"plan"`
	}{scope, a, plan})
	return string(b), Hash(string(b))
}
func longVideoAdoptionDigest(plan LongVideoMethodAdoptionPlanV1) string {
	plan.Digest = ""
	if raw, e := domain.CanonicalLongVideoPayload(plan.LongVideo.Command.Payload); e == nil {
		plan.LongVideo.Command.Payload = raw
	}
	return domain.LongVideoMethodHash(plan)
}
func longVideoAdoptionCommand(ctx context.Context, tx pgx.Tx, p Principal, project string, a domain.LongVideoMethodActionV1) (domain.Command, longVideoFrozen, error) {
	var out domain.Command
	r, f, e := longVideoRecordTx(ctx, tx, p, project, a.BranchID, a.InvocationID, true)
	if e != nil {
		return out, f, e
	}
	if e = longVideoLiveMethodTx(ctx, tx, f); e != nil {
		return out, f, e
	}
	if e = longVideoActionIssue(r, a); e != nil {
		return out, f, e
	}
	var unresolved bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1 AND status IN('dispatching','accepted_pending','unknown_outcome'))`, r.RunID).Scan(&unresolved); e != nil {
		return out, f, e
	}
	if unresolved || r.RunState != "succeeded" && r.RunState != "failed" && r.RunState != "cancelled" {
		return out, f, domain.E("long_video_candidate_pending", "原提案仍未决，不能采用或再发模型请求")
	}
	request, e := domain.CompileLongVideoMethodDocumentV1(a.InvocationID, f.Request.Input, f.Source, *r.Draft)
	if e != nil {
		return out, f, e
	}
	out = domain.Command{SchemaVersion: 1, CommandID: r.CommandID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: domain.LongVideoCommand, Scope: domain.Scope{EntityIDs: []string{f.Source.Media.EntityID}, BoardItemIDs: []string{}}, ExpectedRevisions: map[string]int64{}, CorrelationID: a.InvocationID}
	for _, v := range []struct{ table, id string }{{"projects", project}, {"branches", a.BranchID}, {"creative_entities", f.Source.Media.EntityID}, {"takes", f.Source.Media.TakeID}} {
		row, e := one(ctx, tx, v.table, v.id, project, false)
		if e != nil {
			return out, f, e
		}
		out.ExpectedRevisions[v.id] = int64(domain.Number(row, "revision"))
	}
	for _, part := range f.Source.Parts {
		out.ExpectedRevisions[part.Selection.TranscriptID] = part.Selection.Revision
	}
	for _, short := range r.Draft.Shorts {
		for _, variant := range short.Variants {
			prefix := short.Key + ":" + variant.Format + ":"
			entity := domain.LongVideoMethodID(a.InvocationID, prefix+"source-entity")
			placement := domain.LongVideoMethodID(a.InvocationID, prefix+"source-placement")
			out.Scope.EntityIDs = append(out.Scope.EntityIDs, entity)
			out.Scope.BoardItemIDs = append(out.Scope.BoardItemIDs, placement)
			for _, kind := range []string{"branch", "board", "timeline", "brief", "source-entity", "source-take", "source-placement", "transcript", "paper-edit"} {
				out.ExpectedRevisions[domain.LongVideoMethodID(a.InvocationID, prefix+kind)] = 0
			}
		}
	}
	out.Payload = marshalJSON(domain.LongVideoPayloadV1{Request: request})
	return out, f, nil
}

type longVideoAdoptionBridge struct {
	action    domain.LongVideoMethodActionV1
	plan      *LongVideoMethodAdoptionPlanV1
	preview   bool
	longVideo domain.LongVideoPlanV1
}

func (b *longVideoAdoptionBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	if e := longVideoParentLock(ctx, tx, b.action.InvocationID); e != nil {
		return e
	}
	var id, ws, project, branch, actor string
	e := tx.QueryRow(ctx, `SELECT i.command_id::text,a.workspace_id::text,a.project_id::text,a.branch_id::text,a.actor_id::text FROM long_video_method_invocations i JOIN long_video_method_admissions a ON a.invocation_id=i.invocation_id WHERE i.invocation_id=$1`, b.action.InvocationID).Scan(&id, &ws, &project, &branch, &actor)
	if e != nil {
		return e
	}
	if c.CommandID != id || c.ProjectID != project || c.BranchID != branch || c.WorkspaceID != ws || p.UserID != actor || p.WorkspaceID != ws {
		return domain.E("forbidden", "采用入口只能写本次原视频结构")
	}
	// Execute can recover the fixed command before before() runs. A competing
	// message must never borrow that success and produce a not_found receipt.
	var adopted bool
	if e = tx.QueryRow(ctx, `SELECT adopted_result IS NOT NULL FROM long_video_method_invocations WHERE invocation_id=$1`, b.action.InvocationID).Scan(&adopted); e != nil {
		return e
	}
	if adopted {
		old, err := scanLongVideoAction(tx.QueryRow(ctx, `SELECT `+longVideoActionColumns+` FROM long_video_method_actions WHERE message_id=$1`, b.action.MessageID))
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.E("long_video_method_adopted", "本次结构已由原动作采用；请读取该原回执")
		}
		if err != nil {
			return err
		}
		canonical, digest := longVideoReceiptCanonical(longVideoScope(p, project, branch), b.action, b.plan)
		if old.State != "applied" || old.InvocationID != b.action.InvocationID || old.CanonicalRequest != canonical || old.RequestHash != digest {
			return domain.E("idempotency_conflict", "原采用动作不能更换完整预览")
		}
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "longVideo-message:"+b.action.MessageID)
	return e
}
func (b *longVideoAdoptionBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	expected, f, e := longVideoAdoptionCommand(ctx, tx, p, c.ProjectID, b.action)
	if e != nil {
		return e
	}
	actual := c
	actual.EditLeases = nil
	payload, e := domain.DecodeLongVideoPayload(c.Payload)
	if e != nil {
		return e
	}
	payload.PlanDigest = ""
	actual.Payload = marshalJSON(payload)
	if !sameTextRevisionJSON(marshalJSON(expected), marshalJSON(actual)) {
		return domain.E("long_video_adoption_changed", "实际命令与原作者稿编译不同")
	}
	if !b.preview {
		plan := b.plan
		if plan == nil || plan.SchemaVersion != 1 || plan.Kind != "long-video-recut-adoption-preview" || plan.Scope != longVideoScope(p, c.ProjectID, c.BranchID) || !reflect.DeepEqual(plan.Action, b.action) || plan.SourceDigest != f.Source.Digest {
			return domain.E("long_video_adoption_changed", "原采用预览范围或来源不同")
		}
		cp := plan.LongVideo
		cp.Digest = ""
		payload, e := domain.DecodeLongVideoPayload(cp.Command.Payload)
		if e != nil {
			return e
		}
		payload.PlanDigest = ""
		cp.Command.Payload = marshalJSON(payload)
		cp.Command.EditLeases = nil
		if domain.LongVideoMethodHash(cp) != plan.LongVideo.Digest {
			return domain.E("long_video_adoption_changed", "原视频全量变更预览摘要不同")
		}
		if longVideoAdoptionDigest(*plan) != plan.Digest {
			return domain.E("long_video_adoption_changed", "原完整采用预览摘要不同")
		}
		original := plan.LongVideo.Command
		original.EditLeases = nil
		supplied := c
		supplied.EditLeases = nil
		if !sameTextRevisionJSON(marshalJSON(original), marshalJSON(supplied)) {
			return domain.E("long_video_adoption_changed", "实际命令与原预览不同")
		}
	}
	return nil
}
func (b *longVideoAdoptionBridge) prepare(x *commandTx) {
	x.ctx = context.WithValue(x.ctx, longVideoApplyKey{}, b.action.InvocationID)
	if _, ok := x.ctx.Value(longVideoPreviewKey{}).(*longVideoPreview); !ok {
		x.ctx = context.WithValue(x.ctx, longVideoPreviewKey{}, &longVideoPreview{ReadOnly: b.preview})
	}
}
func (b *longVideoAdoptionBridge) verifyChanges(x *commandTx) error {
	return x.finishLongVideoProgramPlan()
}
func (b *longVideoAdoptionBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	if b.preview {
		return domain.E("long_video_adoption_changed", "只读预览不得提交")
	}
	at, e := longVideoActionTime(ctx, tx)
	if e != nil {
		return e
	}
	scope := longVideoScope(p, c.ProjectID, c.BranchID)
	cc, h := longVideoReceiptCanonical(scope, b.action, b.plan)
	out := LongVideoMethodReceiptV1{SchemaVersion: 1, Kind: "long-video-recut-receipt", State: "applied", Scope: scope, InvocationID: b.action.InvocationID, MessageID: b.action.MessageID, Request: &b.action, CanonicalRequest: cc, RequestHash: h, Revision: b.action.ExpectedRevision + 1, DraftRevision: b.action.DraftRevision, DraftDigest: b.action.DraftDigest, Command: &c, Plan: b.plan, Result: &result, Code: "long_video_recut_adopted", Message: "短片可编辑结构已写入原视频文档；成片、封面与交付文件尚待制作", RecordedAt: at}
	if e = longVideoWriteReceipt(ctx, tx, out); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE long_video_method_invocations SET adopted_result=$2,revision=revision+1 WHERE invocation_id=$1`, b.action.InvocationID, marshalJSON(result)); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, b.action.InvocationID, "orafo-plan-"+b.action.InvocationID, b.action.MessageID)
	return e
}
func (b *longVideoAdoptionBridge) permanent(e error) bool {
	if b.preview {
		return false
	}
	var de *domain.Error
	if !errors.As(e, &de) {
		return false
	}
	switch de.Code {
	case "long_video_draft_changed", "long_video_review_required", "long_video_method_adopted", "long_video_method_expired", "long_video_source_changed", "long_video_source_invalid", "long_video_method_changed", "long_video_adoption_changed", "long_video_method_stopped", "long_video_candidate_pending", "revision_conflict", "idempotency_conflict", "revision_required", "scope_mismatch", "long_video_invalid":
		return true
	}
	return false
}
func (b *longVideoAdoptionBridge) reject(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, issue error) error {
	if _, e := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT reference_video_command`); e != nil {
		return e
	}
	at, e := longVideoActionTime(ctx, tx)
	if e != nil {
		return e
	}
	scope := longVideoScope(p, c.ProjectID, c.BranchID)
	cc, h := longVideoReceiptCanonical(scope, b.action, b.plan)
	var de *domain.Error
	if !errors.As(issue, &de) {
		return issue
	}
	out := LongVideoMethodReceiptV1{SchemaVersion: 1, Kind: "long-video-recut-receipt", State: "rejected", Scope: scope, InvocationID: b.action.InvocationID, MessageID: b.action.MessageID, Request: &b.action, CanonicalRequest: cc, RequestHash: h, Plan: b.plan, Code: de.Code, Message: de.Message, RecordedAt: at}
	if e = longVideoWriteReceipt(ctx, tx, out); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return issue
}
func (s *Store) PreviewLongVideoMethodAdoption(ctx context.Context, p Principal, project string, a domain.LongVideoMethodActionV1) (LongVideoMethodAdoptionPlanV1, error) {
	var out LongVideoMethodAdoptionPlanV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	if a.Kind != "adopt" {
		return out, domain.E("long_video_method_invalid", "需明确采用动作")
	}
	// Compile under the same parent/project locks. Original Execute repeats this
	// compilation in its rollback-only trial, fencing any intervening mutation.
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	cmd, f, e := longVideoAdoptionCommand(ctx, tx, p, project, a)
	tx.Rollback(ctx)
	if e != nil {
		return out, e
	}
	state := &longVideoPreview{ReadOnly: true}
	ctx = context.WithValue(ctx, longVideoPreviewKey{}, state)
	ctx = context.WithValue(ctx, leaseInspectionKey{}, &leaseInspection{})
	_, e = s.execute(ctx, p, cmd, &longVideoAdoptionBridge{action: a, preview: true})
	if e != nil {
		return out, e
	}
	out = LongVideoMethodAdoptionPlanV1{SchemaVersion: 1, Kind: "long-video-recut-adoption-preview", Scope: longVideoScope(p, project, a.BranchID), Action: a, SourceDigest: f.Source.Digest, LongVideo: state.Plan}
	out.Digest = longVideoAdoptionDigest(out)
	return out, nil
}
func (s *Store) AdoptLongVideoMethod(ctx context.Context, p Principal, project string, plan LongVideoMethodAdoptionPlanV1, leases []domain.EditLeaseProof) (LongVideoMethodReceiptV1, error) {
	var out LongVideoMethodReceiptV1
	a := plan.Action
	if e := a.Validate(); e != nil {
		return out, e
	}
	if a.Kind != "adopt" || plan.Scope != longVideoScope(p, project, a.BranchID) {
		return out, domain.E("scope_mismatch", "原采用预览范围不同")
	}
	// Original receipt recovery precedes freshness checks, while current source
	// read authority is rechecked. The complete reviewed plan remains immutable.
	old, e := s.LongVideoMethodReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
	if e != nil {
		return out, e
	}
	if old.State != "not_found" {
		c, h := longVideoReceiptCanonical(plan.Scope, a, &plan)
		if old.CanonicalRequest != c || old.RequestHash != h {
			return out, domain.E("idempotency_conflict", "原采用身份不能更换完整预览")
		}
		return old, nil
	}
	cmd := plan.LongVideo.Command
	cmd.EditLeases = leases
	_, e = s.execute(ctx, p, cmd, &longVideoAdoptionBridge{action: a, plan: &plan})
	if e != nil {
		receipt, re := s.LongVideoMethodReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
		if re == nil && receipt.State == "rejected" {
			return receipt, nil
		}
		return out, e
	}
	return s.LongVideoMethodReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
}
func rejectReservedLongVideoCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var exists bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM long_video_method_invocations WHERE command_id=$1::uuid OR package_command_id=$1::uuid)`, id).Scan(&exists)
	if e != nil {
		return e
	}
	if exists {
		return domain.E("long_video_adoption_required", "原视频方法命令只能经过作者核对与专用采用入口")
	}
	return nil
}
