package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"time"
)

type ReferenceVideoAdoptionReceiptV1 struct {
	Kind             string                                 `json:"kind"`
	SchemaVersion    int                                    `json:"schemaVersion"`
	State            string                                 `json:"state"`
	Scope            ReferenceVideoReviewScopeV1            `json:"scope"`
	AnalysisID       string                                 `json:"analysisId"`
	CommandID        string                                 `json:"commandId"`
	Request          *domain.ReferenceVideoAdoptionSubmitV1 `json:"request"`
	CanonicalRequest string                                 `json:"canonicalRequest"`
	RequestHash      string                                 `json:"requestHash"`
	CanonicalCommand string                                 `json:"canonicalCommand"`
	CommandHash      string                                 `json:"commandHash"`
	Plan             *domain.ReferenceVideoAdoptionPlanV1   `json:"plan"`
	Result           *domain.Result                         `json:"result"`
	Code             string                                 `json:"code"`
	Message          string                                 `json:"message"`
	RecordedAt       *time.Time                             `json:"recordedAt"`
}

func referenceAdoptionCanonical(scope ReferenceVideoReviewScopeV1, id string, v domain.ReferenceVideoAdoptionSubmitV1) string {
	v.EditLeases = nil
	return string(marshalJSON(struct {
		Scope      ReferenceVideoReviewScopeV1           `json:"scope"`
		AnalysisID string                                `json:"analysisId"`
		Request    domain.ReferenceVideoAdoptionSubmitV1 `json:"request"`
	}{scope, id, v}))
}
func readReferenceAdoptionReceipt(ctx context.Context, q querier, scope ReferenceVideoReviewScopeV1, id, command string) (ReferenceVideoAdoptionReceiptV1, error) {
	out := ReferenceVideoAdoptionReceiptV1{Kind: "reference-video-adoption-receipt", SchemaVersion: 1, State: "not_found", Scope: scope, AnalysisID: id, CommandID: command}
	var plan, w, p, b, a, state, canonical, hash, cc, ch string
	var raw []byte
	var at time.Time
	e := q.QueryRow(ctx, `SELECT plan_id,workspace_id::text,project_id::text,branch_id::text,actor_id::text,state,canonical_request,request_hash,canonical_command,command_hash,receipt,created_at FROM reference_video_adoptions WHERE command_id=$1`, command).Scan(&plan, &w, &p, &b, &a, &state, &canonical, &hash, &cc, &ch, &raw, &at)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if plan != id || (ReferenceVideoReviewScopeV1{w, p, b, a}) != scope {
		return out, domain.E("reference_video_id_occupied", "此原命令属于其他范围")
	}
	if json.Unmarshal(raw, &out) != nil || out.Kind != "reference-video-adoption-receipt" || out.SchemaVersion != 1 || out.Scope != scope || out.AnalysisID != id || out.CommandID != command || out.State != state || out.Request == nil || out.Request.Validate() != nil || out.Request.Request.CommandID != command || out.Request.Request.BranchID != scope.BranchID || len(out.Request.EditLeases) != 0 || out.CanonicalRequest != canonical || out.RequestHash != hash || Hash(canonical) != hash || canonical != referenceAdoptionCanonical(scope, id, *out.Request) || out.CanonicalCommand != cc || out.CommandHash != ch || Hash(cc) != ch || out.RecordedAt == nil || !out.RecordedAt.Equal(at) {
		return out, referenceReviewCorrupt()
	}
	var c domain.Command
	if json.Unmarshal([]byte(cc), &c) != nil || string(marshalJSON(c)) != cc || c.CommandID != command || c.WorkspaceID != w || c.ProjectID != p || c.BranchID != b || c.Actor.ID != a || c.Actor.Kind != "user" || len(c.EditLeases) != 0 || !sameTextRevisionJSON(c.Payload, marshalJSON(out.Request)) {
		return out, referenceReviewCorrupt()
	}
	expectedType := domain.ReferenceVideoAdoptCommand
	if out.Request.Request.Kind == "undo" {
		expectedType = domain.ReferenceVideoUndoCommand
	}
	if c.Type != expectedType {
		return out, referenceReviewCorrupt()
	}
	if state == "accepted" {
		if out.Plan == nil || out.Result == nil || out.Code != "" || out.Message != "" || out.Plan.AnalysisID != id || out.Plan.Digest != out.Request.PlanDigest || out.Plan.Digest != referenceAdoptionPlanHash(*out.Plan) || !sameTextRevisionJSON(marshalJSON(out.Plan.Request), marshalJSON(out.Request.Request)) || out.Result.CommandID != command || out.Result.BranchID != b || out.Result.EventID < 1 || out.Result.Replayed {
			return out, referenceReviewCorrupt()
		}
		var storedHash string
		var rawResult []byte
		if e = q.QueryRow(ctx, `SELECT request_hash,result FROM commands WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND actor_id=$5 AND type=$6`, command, w, p, b, a, c.Type).Scan(&storedHash, &rawResult); e != nil {
			return out, e
		}
		var result domain.Result
		if storedHash != ch || json.Unmarshal(rawResult, &result) != nil || !sameTextRevisionJSON(marshalJSON(referenceAdoptionResult(result)), marshalJSON(out.Result)) || !sameTextRevisionJSON(marshalJSON(out.Result.Changes), marshalJSON(out.Plan.Changes)) {
			return out, referenceReviewCorrupt()
		}
	} else if state == "rejected" {
		if out.Plan != nil || out.Result != nil || !permanentReferenceAdoptionError(domain.E(out.Code, out.Message)) {
			return out, referenceReviewCorrupt()
		}
	} else {
		return out, referenceReviewCorrupt()
	}
	return out, nil
}
func (s *Store) ReferenceVideoAdoptionReceipt(ctx context.Context, p Principal, project, branch, id, command string) (ReferenceVideoAdoptionReceiptV1, error) {
	var out ReferenceVideoAdoptionReceiptV1
	if !domain.ValidID(id) || !domain.ValidID(command) {
		return out, domain.E("invalid_argument", "原分析与命令身份无效")
	}
	if e := s.CheckProject(ctx, p, project); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = ReferenceVideoReviewAuthorityTx(ctx, tx, p, project, branch, id, false); e != nil {
		return out, e
	}
	out, e = readReferenceAdoptionReceipt(ctx, tx, referenceReviewScope(p, project, branch), id, command)
	if e != nil {
		return out, e
	}
	return out, s.CheckProject(ctx, p, project)
}

type referenceVideoAdoptionBridge struct {
	analysis string
	submit   domain.ReferenceVideoAdoptionSubmitV1
	plan     domain.ReferenceVideoAdoptionPlanV1
	media    ReferenceVideoAdoptionMediaV1
}

func (b *referenceVideoAdoptionBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	return LockReferenceVideoReviewTx(ctx, tx, b.analysis)
}
func (b *referenceVideoAdoptionBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	prior, e := readReferenceAdoptionReceipt(ctx, tx, referenceReviewScope(p, c.ProjectID, c.BranchID), b.analysis, c.CommandID)
	if e != nil {
		return e
	}
	if prior.State != "not_found" {
		if prior.CanonicalRequest != referenceAdoptionCanonical(prior.Scope, b.analysis, b.submit) {
			return domain.E("idempotency_conflict", "同一原命令不能改用其他采用内容")
		}
		if prior.State == "rejected" {
			return domain.E(prior.Code, prior.Message)
		}
		return referenceReviewCorrupt()
	}
	plan, e := compileReferenceAdoption(ctx, tx, p, project, b.analysis, b.submit.Request, b.media)
	if e != nil {
		return e
	}
	if plan.Digest != b.submit.PlanDigest {
		return domain.E("reference_video_plan_changed", "完整预览已变化，请保留原稿重新核对")
	}
	b.plan = plan
	return nil
}
func (b *referenceVideoAdoptionBridge) prepare(x *commandTx) {
	x.referenceVideoAdoption = b
	x.c.Scope = b.plan.CommandScope
	x.c.ExpectedRevisions = b.plan.ExpectedRevisions
	x.film = newFilmExecution("reference-video-shot-adopt")
	x.film.collect = false
}
func (b *referenceVideoAdoptionBridge) verifyChanges(x *commandTx) error {
	if !sameTextRevisionJSON(marshalJSON(referenceAdoptionSemantic(x.changes)), marshalJSON(b.plan.Changes)) {
		return domain.E("reference_video_plan_changed", "实际完整变更与采用预览不一致，整次未写入")
	}
	return nil
}
func (b *referenceVideoAdoptionBridge) writeReceipt(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result *domain.Result, de *domain.Error) error {
	v := b.submit
	v.EditLeases = nil
	scope := referenceReviewScope(p, c.ProjectID, c.BranchID)
	var at time.Time
	if e := tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return e
	}
	at = at.UTC()
	request := referenceAdoptionCanonical(scope, b.analysis, v)
	out := ReferenceVideoAdoptionReceiptV1{Kind: "reference-video-adoption-receipt", SchemaVersion: 1, State: "accepted", Scope: scope, AnalysisID: b.analysis, CommandID: c.CommandID, Request: &v, CanonicalRequest: request, RequestHash: Hash(request), CanonicalCommand: string(canonical), CommandHash: Hash(string(canonical)), RecordedAt: &at}
	if de != nil {
		out.State = "rejected"
		out.Code = de.Code
		out.Message = de.Message
	} else {
		out.Plan = &b.plan
		value := referenceAdoptionResult(*result)
		out.Result = &value
	}
	_, e := tx.Exec(ctx, `INSERT INTO reference_video_adoptions(command_id,plan_id,workspace_id,project_id,branch_id,actor_id,state,canonical_request,request_hash,canonical_command,command_hash,receipt,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`, c.CommandID, b.analysis, p.WorkspaceID, c.ProjectID, c.BranchID, p.UserID, out.State, request, out.RequestHash, string(canonical), out.CommandHash, marshalJSON(out), at)
	return e
}
func (b *referenceVideoAdoptionBridge) finish(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, canonical []byte, result domain.Result) error {
	if b.plan.Request.Kind == "adopt" {
		for _, i := range b.plan.Items {
			if _, e := tx.Exec(ctx, `INSERT INTO reference_video_shot_sources(entity_id,take_id,asset_id,command_id,plan_id,review_revision,review_digest,segment_id,source_record) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, i.EntityID, i.TakeID, i.AssetID, c.CommandID, b.analysis, b.plan.Request.ExpectedReviewRevision, b.plan.Request.ExpectedReviewDigest, i.Segment.ID, marshalJSON(i)); e != nil {
				return e
			}
		}
	}
	return b.writeReceipt(ctx, tx, p, c, canonical, &result, nil)
}
func (b *referenceVideoAdoptionBridge) reject(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, cause error) error {
	if _, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT reference_video_command"); e != nil {
		return e
	}
	prior, e := readReferenceAdoptionReceipt(ctx, tx, referenceReviewScope(p, c.ProjectID, c.BranchID), b.analysis, c.CommandID)
	if e != nil {
		return e
	}
	if prior.State == "not_found" {
		var de *domain.Error
		if !errors.As(cause, &de) {
			return cause
		}
		semantic := c
		semantic.EditLeases = nil
		if e = b.writeReceipt(ctx, tx, p, c, marshalJSON(semantic), nil, de); e != nil {
			return e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return cause
}
