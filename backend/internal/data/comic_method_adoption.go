package data

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
)

type ComicMethodAdoptionPlanV1 struct {
	SchemaVersion int                        `json:"schemaVersion"`
	Kind          string                     `json:"kind"`
	Scope         ComicMethodScopeV1         `json:"scope"`
	Action        domain.ComicMethodActionV1 `json:"action"`
	SourceDigest  string                     `json:"sourceDigest"`
	Comic         domain.ComicPlanV1         `json:"comic"`
	Digest        string                     `json:"digest"`
}

func (v *ComicMethodAdoptionPlanV1) UnmarshalJSON(b []byte) error {
	type p ComicMethodAdoptionPlanV1
	return domain.StrictFilmJSON(b, (*p)(v), []string{"schemaVersion", "kind", "scope", "action", "sourceDigest", "comic", "digest"})
}
func comicReceiptCanonical(scope ComicMethodScopeV1, a domain.ComicMethodActionV1, plan *ComicMethodAdoptionPlanV1) (string, string) {
	if plan == nil {
		return comicActionCanonical(scope, a)
	}
	copy := *plan
	if raw, e := domain.CanonicalComicPayload(copy.Comic.Command.Payload); e == nil {
		copy.Comic.Command.Payload = raw
	}
	plan = &copy
	b := marshalJSON(struct {
		Scope   ComicMethodScopeV1         `json:"scope"`
		Request domain.ComicMethodActionV1 `json:"request"`
		Plan    *ComicMethodAdoptionPlanV1 `json:"plan"`
	}{scope, a, plan})
	return string(b), Hash(string(b))
}
func comicAdoptionDigest(plan ComicMethodAdoptionPlanV1) string {
	plan.Digest = ""
	if raw, e := domain.CanonicalComicPayload(plan.Comic.Command.Payload); e == nil {
		plan.Comic.Command.Payload = raw
	}
	return domain.ComicMethodHash(plan)
}
func comicAdoptionCommand(ctx context.Context, tx pgx.Tx, p Principal, project string, a domain.ComicMethodActionV1) (domain.Command, comicFrozen, error) {
	var out domain.Command
	r, f, e := comicRecordTx(ctx, tx, p, project, a.BranchID, a.InvocationID, true)
	if e != nil {
		return out, f, e
	}
	if e = comicLiveMethodTx(ctx, tx, f); e != nil {
		return out, f, e
	}
	if e = comicActionIssue(r, a); e != nil {
		return out, f, e
	}
	var unresolved bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE run_id=$1 AND status IN('dispatching','accepted_pending','unknown_outcome'))`, r.RunID).Scan(&unresolved); e != nil {
		return out, f, e
	}
	if unresolved || r.RunState != "succeeded" && r.RunState != "failed" && r.RunState != "cancelled" {
		return out, f, domain.E("comic_candidate_pending", "原提案仍未决，不能采用或再发模型请求")
	}
	var board string
	var xpos float64
	if e = tx.QueryRow(ctx, `SELECT board_id::text FROM branches WHERE id=$1 AND project_id=$2`, a.BranchID, project).Scan(&board); e != nil {
		return out, f, e
	}
	if e = tx.QueryRow(ctx, `SELECT GREATEST(0,COALESCE(MAX(x+width)+48,0)) FROM board_items WHERE workspace_id=$1 AND project_id=$2 AND branch_id=$3 AND board_id=$4`, p.WorkspaceID, project, a.BranchID, board).Scan(&xpos); e != nil {
		return out, f, e
	}
	request, e := domain.CompileComicMethodDocumentV1(a.InvocationID, f.Request.Input, *r.Draft, xpos)
	if e != nil {
		return out, f, e
	}
	out = domain.Command{SchemaVersion: 1, CommandID: r.CommandID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: domain.ComicCommand, Scope: domain.Scope{EntityIDs: []string{}, BoardItemIDs: []string{}}, ExpectedRevisions: map[string]int64{}, CorrelationID: a.InvocationID}
	for _, edit := range request.Edits {
		out.Scope.EntityIDs = append(out.Scope.EntityIDs, edit.EntityID)
		out.Scope.BoardItemIDs = append(out.Scope.BoardItemIDs, edit.Create.BoardItemID)
		out.ExpectedRevisions[edit.EntityID] = 0
		out.ExpectedRevisions[edit.Create.BoardItemID] = 0
	}
	out.Payload = marshalJSON(domain.ComicPayloadV1{Request: request})
	return out, f, nil
}

type comicAdoptionBridge struct {
	action  domain.ComicMethodActionV1
	plan    *ComicMethodAdoptionPlanV1
	preview bool
	comic   domain.ComicPlanV1
}

func (b *comicAdoptionBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	if e := comicParentLock(ctx, tx, b.action.InvocationID); e != nil {
		return e
	}
	var id, ws, project, branch, actor string
	e := tx.QueryRow(ctx, `SELECT i.command_id::text,a.workspace_id::text,a.project_id::text,a.branch_id::text,a.actor_id::text FROM comic_method_invocations i JOIN comic_method_admissions a ON a.invocation_id=i.invocation_id WHERE i.invocation_id=$1`, b.action.InvocationID).Scan(&id, &ws, &project, &branch, &actor)
	if e != nil {
		return e
	}
	if c.CommandID != id || c.ProjectID != project || c.BranchID != branch || c.WorkspaceID != ws || p.UserID != actor || p.WorkspaceID != ws {
		return domain.E("forbidden", "采用入口只能写本次原漫画结构")
	}
	// Execute can recover the fixed command before before() runs. A competing
	// message must never borrow that success and produce a not_found receipt.
	var adopted bool
	if e = tx.QueryRow(ctx, `SELECT adopted_result IS NOT NULL FROM comic_method_invocations WHERE invocation_id=$1`, b.action.InvocationID).Scan(&adopted); e != nil {
		return e
	}
	if adopted {
		old, err := scanComicAction(tx.QueryRow(ctx, `SELECT `+comicActionColumns+` FROM comic_method_actions WHERE message_id=$1`, b.action.MessageID))
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.E("comic_method_adopted", "本次结构已由原动作采用；请读取该原回执")
		}
		if err != nil {
			return err
		}
		canonical, digest := comicReceiptCanonical(comicScope(p, project, branch), b.action, b.plan)
		if old.State != "applied" || old.InvocationID != b.action.InvocationID || old.CanonicalRequest != canonical || old.RequestHash != digest {
			return domain.E("idempotency_conflict", "原采用动作不能更换完整预览")
		}
	}
	_, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "comic-message:"+b.action.MessageID)
	return e
}
func (b *comicAdoptionBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	expected, f, e := comicAdoptionCommand(ctx, tx, p, c.ProjectID, b.action)
	if e != nil {
		return e
	}
	actual := c
	actual.EditLeases = nil
	payload, e := domain.DecodeComicPayload(c.Payload)
	if e != nil {
		return e
	}
	payload.PlanDigest = ""
	actual.Payload = marshalJSON(payload)
	if !reflect.DeepEqual(expected, actual) {
		return domain.E("comic_adoption_changed", "实际命令与原作者稿编译不同")
	}
	if !b.preview {
		plan := b.plan
		if plan == nil || plan.SchemaVersion != 1 || plan.Kind != "comic-structure-adoption-preview" || plan.Scope != comicScope(p, c.ProjectID, c.BranchID) || !reflect.DeepEqual(plan.Action, b.action) || plan.SourceDigest != f.Source.Digest {
			return domain.E("comic_adoption_changed", "原采用预览范围或来源不同")
		}
		cp := plan.Comic
		cp.Digest = ""
		payload, e := domain.DecodeComicPayload(cp.Command.Payload)
		if e != nil {
			return e
		}
		payload.PlanDigest = ""
		cp.Command.Payload = marshalJSON(payload)
		cp.Command.EditLeases = nil
		if domain.ComicMethodHash(cp) != plan.Comic.Digest {
			return domain.E("comic_adoption_changed", "原漫画全量变更预览摘要不同")
		}
		if comicAdoptionDigest(*plan) != plan.Digest {
			return domain.E("comic_adoption_changed", "原完整采用预览摘要不同")
		}
		original := plan.Comic.Command
		original.EditLeases = nil
		supplied := c
		supplied.EditLeases = nil
		if !reflect.DeepEqual(original, supplied) {
			return domain.E("comic_adoption_changed", "实际命令与原预览不同")
		}
	}
	return nil
}
func (b *comicAdoptionBridge) prepare(*commandTx)             {}
func (b *comicAdoptionBridge) verifyChanges(*commandTx) error { return nil }
func (b *comicAdoptionBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	if b.preview {
		return domain.E("comic_adoption_changed", "只读预览不得提交")
	}
	at, e := comicActionTime(ctx, tx)
	if e != nil {
		return e
	}
	scope := comicScope(p, c.ProjectID, c.BranchID)
	cc, h := comicReceiptCanonical(scope, b.action, b.plan)
	out := ComicMethodReceiptV1{SchemaVersion: 1, Kind: "comic-structure-receipt", State: "applied", Scope: scope, InvocationID: b.action.InvocationID, MessageID: b.action.MessageID, Request: &b.action, CanonicalRequest: cc, RequestHash: h, Revision: b.action.ExpectedRevision + 1, DraftRevision: b.action.DraftRevision, DraftDigest: b.action.DraftDigest, Command: &c, Plan: b.plan, Result: &result, Code: "comic_structure_adopted", Message: "六格可编辑结构已写入原漫画文档；画面尚待制作", RecordedAt: at}
	if e = comicWriteReceipt(ctx, tx, out); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE comic_method_invocations SET adopted_result=$2,revision=revision+1 WHERE invocation_id=$1`, b.action.InvocationID, marshalJSON(result)); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id)VALUES($1,$2,'signal',$3)`, b.action.InvocationID, "orafo-plan-"+b.action.InvocationID, b.action.MessageID)
	return e
}
func (b *comicAdoptionBridge) permanent(e error) bool {
	if b.preview {
		return false
	}
	var de *domain.Error
	if !errors.As(e, &de) {
		return false
	}
	switch de.Code {
	case "comic_draft_changed", "comic_review_required", "comic_method_adopted", "comic_method_expired", "comic_source_changed", "comic_source_invalid", "comic_method_changed", "comic_adoption_changed", "comic_method_stopped", "comic_candidate_pending", "revision_conflict", "idempotency_conflict", "revision_required", "scope_mismatch", "comic_invalid":
		return true
	}
	return false
}
func (b *comicAdoptionBridge) reject(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, issue error) error {
	if _, e := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT reference_video_command`); e != nil {
		return e
	}
	at, e := comicActionTime(ctx, tx)
	if e != nil {
		return e
	}
	scope := comicScope(p, c.ProjectID, c.BranchID)
	cc, h := comicReceiptCanonical(scope, b.action, b.plan)
	var de *domain.Error
	if !errors.As(issue, &de) {
		return issue
	}
	out := ComicMethodReceiptV1{SchemaVersion: 1, Kind: "comic-structure-receipt", State: "rejected", Scope: scope, InvocationID: b.action.InvocationID, MessageID: b.action.MessageID, Request: &b.action, CanonicalRequest: cc, RequestHash: h, Plan: b.plan, Code: de.Code, Message: de.Message, RecordedAt: at}
	if e = comicWriteReceipt(ctx, tx, out); e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return issue
}
func (s *Store) PreviewComicMethodAdoption(ctx context.Context, p Principal, project string, a domain.ComicMethodActionV1) (ComicMethodAdoptionPlanV1, error) {
	var out ComicMethodAdoptionPlanV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	if a.Kind != "adopt" {
		return out, domain.E("comic_method_invalid", "需明确采用动作")
	}
	// Compile under the same parent/project locks. Original Execute repeats this
	// compilation in its rollback-only trial, fencing any intervening mutation.
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	cmd, f, e := comicAdoptionCommand(ctx, tx, p, project, a)
	tx.Rollback(ctx)
	if e != nil {
		return out, e
	}
	state := &comicPreview{}
	ctx = context.WithValue(ctx, comicPreviewKey{}, state)
	ctx = context.WithValue(ctx, leaseInspectionKey{}, &leaseInspection{})
	_, e = s.execute(ctx, p, cmd, &comicAdoptionBridge{action: a, preview: true})
	if e != nil {
		return out, e
	}
	out = ComicMethodAdoptionPlanV1{SchemaVersion: 1, Kind: "comic-structure-adoption-preview", Scope: comicScope(p, project, a.BranchID), Action: a, SourceDigest: f.Source.Digest, Comic: state.Plan}
	out.Digest = comicAdoptionDigest(out)
	return out, nil
}
func (s *Store) AdoptComicMethod(ctx context.Context, p Principal, project string, plan ComicMethodAdoptionPlanV1, leases []domain.EditLeaseProof) (ComicMethodReceiptV1, error) {
	var out ComicMethodReceiptV1
	a := plan.Action
	if e := a.Validate(); e != nil {
		return out, e
	}
	if a.Kind != "adopt" || plan.Scope != comicScope(p, project, a.BranchID) {
		return out, domain.E("scope_mismatch", "原采用预览范围不同")
	}
	// Original receipt recovery precedes freshness checks, while current source
	// read authority is rechecked. The complete reviewed plan remains immutable.
	old, e := s.ComicMethodReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
	if e != nil {
		return out, e
	}
	if old.State != "not_found" {
		c, h := comicReceiptCanonical(plan.Scope, a, &plan)
		if old.CanonicalRequest != c || old.RequestHash != h {
			return out, domain.E("idempotency_conflict", "原采用身份不能更换完整预览")
		}
		return old, nil
	}
	cmd := plan.Comic.Command
	cmd.EditLeases = leases
	_, e = s.execute(ctx, p, cmd, &comicAdoptionBridge{action: a, plan: &plan})
	if e != nil {
		receipt, re := s.ComicMethodReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
		if re == nil && receipt.State == "rejected" {
			return receipt, nil
		}
		return out, e
	}
	return s.ComicMethodReceipt(ctx, p, project, a.BranchID, a.InvocationID, a.MessageID)
}
func rejectReservedComicCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var exists bool
	e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM comic_method_invocations WHERE command_id=$1::uuid)`, id).Scan(&exists)
	if e != nil {
		return e
	}
	if exists {
		return domain.E("comic_adoption_required", "原漫画方法命令只能经过作者核对与专用采用入口")
	}
	return nil
}
