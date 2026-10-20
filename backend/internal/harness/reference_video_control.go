package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func referenceVideoControlCanonical(scope Scope, id string, in ReferenceVideoControlV1) string {
	return string(marshal(struct {
		Scope       ReferenceVideoScopeV1   `json:"scope"`
		OperationID string                  `json:"operationId"`
		Request     ReferenceVideoControlV1 `json:"request"`
	}{referenceVideoScope(scope), id, in}))
}
func readReferenceVideoControl(ctx context.Context, q branchQuery, scope Scope, id, message string) (ReferenceVideoControlReceiptV1, error) {
	out := ReferenceVideoControlReceiptV1{Kind: "reference-video-control-receipt", SchemaVersion: 1, State: "not_found", Scope: referenceVideoScope(scope), OperationID: id, MessageID: message}
	var plan, actor, canonical, hash string
	var raw []byte
	e := q.QueryRow(ctx, `SELECT plan_id::text,actor_id::text,canonical_request,request_hash,receipt FROM reference_video_controls WHERE message_id=$1`, message).Scan(&plan, &actor, &canonical, &hash, &raw)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if plan != id || actor != scope.ActorID {
		return out, referenceVideoError("REFERENCE_VIDEO_ID_OCCUPIED", "原控制身份不属于当前范围")
	}
	if json.Unmarshal(raw, &out) != nil || out.State != "accepted" || out.Kind != "reference-video-control-receipt" || out.SchemaVersion != 1 || out.OperationID != id || out.MessageID != message || out.Scope != referenceVideoScope(scope) || out.Request == nil || out.Request.MessageID != message || out.Request.BranchID != scope.BranchID || out.ProductionInput == nil || out.ProductionInput.MessageID != message || out.ProductionInput.PlanID != id || out.ProductionInput.ActorID != scope.ActorID || out.CanonicalRequest != canonical || out.RequestHash != hash || imageHash([]byte(canonical)) != hash || canonical != referenceVideoControlCanonical(scope, id, *out.Request) {
		return out, referenceVideoError("REFERENCE_VIDEO_RECEIPT_CORRUPT", "原控制回执不能完整核验")
	}
	b, e := readReferenceVideoBinding(ctx, q, scope, id)
	if e != nil {
		return out, e
	}
	input := out.ProductionInput
	if input.Kind != out.Request.Kind || input.ExpectedPlanRevision != out.Request.ExpectedPlanRevision || len(input.TaskIDs) != 1 || input.TaskIDs[0] != b.TaskID || len(input.ExpectedTaskRevisions) != 1 || input.ExpectedTaskRevisions[b.TaskID] != out.Request.ExpectedTaskRevision || input.Receipt != "received" || input.ReceivedAt.IsZero() || input.AppliedAt != nil || input.Text != "" || len(input.Changes) != 0 || len(input.Returns) != 0 {
		return out, referenceVideoError("REFERENCE_VIDEO_RECEIPT_CORRUPT", "原控制语义与固定任务不一致")
	}
	return out, nil
}
func (s *ReferenceVideoLocal) ControlReceipt(ctx context.Context, scope Scope, id, message string) (ReferenceVideoControlReceiptV1, error) {
	var out ReferenceVideoControlReceiptV1
	if !domain.ValidID(message) {
		return out, referenceVideoError("REFERENCE_VIDEO_INVALID", "原控制身份无效")
	}
	ad, e := s.Admission(ctx, scope, id)
	if e != nil {
		return out, e
	}
	if ad.State != "accepted" {
		return out, pgx.ErrNoRows
	}
	out, e = readReferenceVideoControl(ctx, s.Repo.Pool, scope, id, message)
	if e != nil {
		return out, e
	}
	return out, s.readAuthority(ctx, scope)
}
func (s *ReferenceVideoLocal) Control(ctx context.Context, scope Scope, id string, in ReferenceVideoControlV1) (ReferenceVideoControlReceiptV1, error) {
	var out ReferenceVideoControlReceiptV1
	if e := in.Validate(); e != nil {
		return out, e
	}
	if in.BranchID != scope.BranchID || !domain.ValidID(id) {
		return out, referenceVideoError("REFERENCE_VIDEO_INVALID", "原控制范围不一致")
	}
	if e := s.ready(); e != nil {
		return out, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	p, e := lockProduction(ctx, tx, id)
	if e != nil {
		return out, e
	}
	if referenceVideoScope(p.Scope) != referenceVideoScope(scope) {
		return out, pgx.ErrNoRows
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	b, e := readReferenceVideoBinding(ctx, tx, scope, id)
	if e != nil {
		return out, e
	}
	canonical := referenceVideoControlCanonical(scope, id, in)
	out, e = readReferenceVideoControl(ctx, tx, scope, id, in.MessageID)
	if e != nil {
		return out, e
	}
	if out.State != "not_found" {
		if out.CanonicalRequest != canonical {
			return out, referenceVideoError("IDEMPOTENCY_CONFLICT", "原控制身份不能改变内容")
		}
		return out, nil
	}
	input := ProductionInput{MessageID: in.MessageID, PlanID: id, ActorID: scope.ActorID, Kind: in.Kind, TaskIDs: []string{b.TaskID}, ExpectedPlanRevision: in.ExpectedPlanRevision, ExpectedTaskRevisions: map[string]int64{b.TaskID: in.ExpectedTaskRevision}}
	if _, e = s.Repo.acceptProductionInputTx(ctx, tx, input, false); e != nil {
		return out, e
	}
	var raw []byte
	if e = tx.QueryRow(ctx, `SELECT payload FROM production_inputs WHERE message_id=$1`, in.MessageID).Scan(&raw); e != nil {
		return out, e
	}
	if e = json.Unmarshal(raw, &input); e != nil {
		return out, e
	}
	var result []byte
	if e = tx.QueryRow(ctx, `SELECT receipt,result,received_at FROM production_inputs WHERE message_id=$1`, in.MessageID).Scan(&input.Receipt, &result, &input.ReceivedAt); e != nil {
		return out, e
	}
	input.ReceivedAt = input.ReceivedAt.UTC()
	if e = json.Unmarshal(result, &input.Result); e != nil {
		return out, e
	}
	out = ReferenceVideoControlReceiptV1{Kind: "reference-video-control-receipt", SchemaVersion: 1, State: "accepted", Scope: referenceVideoScope(scope), OperationID: id, MessageID: in.MessageID, Request: &in, CanonicalRequest: canonical, RequestHash: imageHash([]byte(canonical)), ProductionInput: &input}
	if _, e = tx.Exec(ctx, `INSERT INTO reference_video_controls(message_id,plan_id,actor_id,canonical_request,request_hash,receipt) VALUES($1,$2,$3,$4,$5,$6)`, in.MessageID, id, scope.ActorID, canonical, out.RequestHash, marshal(out)); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
