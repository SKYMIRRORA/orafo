package harness

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"reflect"
	"time"
)

type CreateSeriesTranslationV1 struct {
	Preview SeriesTranslationPreviewV1 `json:"preview"`
}

func (v *CreateSeriesTranslationV1) UnmarshalJSON(raw []byte) error {
	type plain CreateSeriesTranslationV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"preview"}, nil); e != nil {
		return e
	}
	*v = CreateSeriesTranslationV1(p)
	return validateSeriesTranslationPreview(v.Preview)
}

type SeriesTranslationReceiptV1 struct {
	SchemaVersion    int                        `json:"schemaVersion"`
	Kind             string                     `json:"kind"`
	State            string                     `json:"state"`
	Scope            SkillInvocationScopeV1     `json:"scope"`
	InvocationID     string                     `json:"invocationId"`
	OperationID      string                     `json:"operationId"`
	Request          *CreateSeriesTranslationV1 `json:"request"`
	CanonicalRequest string                     `json:"canonicalRequest"`
	RequestHash      string                     `json:"requestHash"`
	RunID            string                     `json:"runId"`
	ItemID           string                     `json:"itemId"`
	Revision         int64                      `json:"revision"`
	Code             string                     `json:"code"`
	Message          string                     `json:"message"`
	RecordedAt       *time.Time                 `json:"recordedAt"`
}

func seriesTranslationCanonical(scope SkillInvocationScopeV1, in CreateSeriesTranslationV1) (string, string) {
	b := marshal(struct {
		Scope   SkillInvocationScopeV1    `json:"scope"`
		Request CreateSeriesTranslationV1 `json:"request"`
	}{scope, in})
	return string(b), imageHash(b)
}
func scanSeriesTranslationReceipt(row rowScanner) (out SeriesTranslationReceiptV1, e error) {
	var id, parent, kind, state, canonical, hash string
	var raw []byte
	var at time.Time
	if e = row.Scan(&id, &parent, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return
	}
	bad := func() (SeriesTranslationReceiptV1, error) {
		return SeriesTranslationReceiptV1{}, invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿受理证明无法完整核验")
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "series-translation-receipt" || kind != "translation" || out.OperationID != id || out.InvocationID != parent || out.State != state || out.Request == nil || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.CanonicalRequest != canonical || out.RequestHash != hash || out.Message == "" {
		return bad()
	}
	v := out.Request.Preview
	if validateSeriesTranslationPreview(v) != nil || v.Scope != out.Scope || v.Request.InvocationID != parent || v.Request.OperationID != id {
		return bad()
	}
	c, h := seriesTranslationCanonical(out.Scope, *out.Request)
	if c != canonical || h != hash {
		return bad()
	}
	if state == "applied" {
		run := seriesTranslationRun(v)
		if out.Code != "SERIES_TRANSLATION_ACCEPTED" || out.RunID != run.ID || out.ItemID != run.ProductionDomain.ItemID || out.Revision != v.Request.ExpectedRevision+1 {
			return bad()
		}
	} else if state != "rejected" || out.Code != "SERIES_TRANSLATION_REJECTED" || out.RunID != "" || out.ItemID != "" || out.Revision != 0 {
		return bad()
	}
	return out, nil
}
func (r *Repository) SeriesTranslationReceipt(ctx context.Context, scope Scope, parent, id string) (SeriesTranslationReceiptV1, error) {
	out := SeriesTranslationReceiptV1{SchemaVersion: 1, Kind: "series-translation-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: parent, OperationID: id, Code: "SERIES_TRANSLATION_NOT_FOUND", Message: "尚未读到原译稿任务，请保留原身份核对"}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(id) {
		return out, invocationError("SERIES_TRANSLATION_INVALID", "原译稿身份无效")
	}
	tx, e := r.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = readStoryOutlineAuthority(ctx, tx, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e = tx.QueryRow(ctx, `SELECT actor_id::text FROM series_adaptation_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	receipt, e := scanSeriesTranslationReceipt(tx.QueryRow(ctx, "SELECT "+seriesActionColumns+" FROM series_adaptation_actions WHERE operation_id=$1", id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if receipt.Scope != out.Scope || receipt.InvocationID != parent {
		return out, pgx.ErrNoRows
	}
	return receipt, nil
}
func (s *Service) CreateSeriesTranslation(ctx context.Context, scope Scope, in CreateSeriesTranslationV1) (out SeriesTranslationReceiptV1, e error) {
	if e = validateSeriesTranslationPreview(in.Preview); e != nil {
		return
	}
	if in.Preview.Scope != invocationIdentity(scope) {
		return out, pgx.ErrNoRows
	}
	req := in.Preview.Request
	c, h := seriesTranslationCanonical(in.Preview.Scope, in)
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, req.InvocationID); e != nil {
		return
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "series-action:"+req.OperationID); e != nil {
		return
	}
	old, e := scanSeriesTranslationReceipt(tx.QueryRow(ctx, "SELECT "+seriesActionColumns+" FROM series_adaptation_actions WHERE operation_id=$1", req.OperationID))
	if e == nil {
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != c || old.RequestHash != h {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原译稿身份不能换用另一份内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	preview, cause := s.prepareSeriesTranslationTx(ctx, tx, scope, req)
	if cause == nil && !reflect.DeepEqual(preview, in.Preview) {
		cause = invocationError("SERIES_TRANSLATION_CONFLICT", "当前完整预览与原输入不一致")
	}
	if cause != nil {
		var re *RuntimeError
		if !errors.As(cause, &re) || re.Code != "SERIES_TRANSLATION_CONFLICT" {
			return out, cause
		}
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return
	}
	at = at.UTC()
	out = SeriesTranslationReceiptV1{SchemaVersion: 1, Kind: "series-translation-receipt", State: "applied", Scope: invocationIdentity(scope), InvocationID: req.InvocationID, OperationID: req.OperationID, Request: &in, CanonicalRequest: c, RequestHash: h, Revision: req.ExpectedRevision + 1, Code: "SERIES_TRANSLATION_ACCEPTED", Message: "原译稿任务已受理，生成后仍须逐组核对", RecordedAt: &at}
	if cause != nil {
		out.State = "rejected"
		out.Code = "SERIES_TRANSLATION_REJECTED"
		out.Message = cause.Error()
		out.Revision = 0
	} else {
		run := seriesTranslationRun(preview)
		if e = validateSeriesTranslationRun(run); e != nil {
			return out, e
		}
		if e = insertProductionRun(ctx, tx, run); e != nil {
			return out, e
		}
		out.RunID = run.ID
		out.ItemID = run.ProductionDomain.ItemID
		if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_generations(operation_id,invocation_id,variant_key,item_id,generation,kind,run_id,state,source_digest,pin) VALUES($1,$2,$3,$4,$5,'translation',$6,'queued',$7,$8)`, req.OperationID, req.InvocationID, req.VariantKey, out.ItemID, req.Generation, run.ID, preview.Digest, marshal(preview)); e != nil {
			return out, e
		}
		v, err := seriesInvocationTx(ctx, tx, req.InvocationID)
		if err != nil {
			return out, err
		}
		v.Usage.TextRequests++
		v.Usage.OutputTokens += req.Budget.MaxOutputTokens
		if _, e = tx.Exec(ctx, `UPDATE series_adaptation_invocations SET revision=revision+1,spent=$2,updated_at=now() WHERE invocation_id=$1`, req.InvocationID, marshal(v.Usage)); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_revisions(invocation_id,revision,snapshot,actor_id,operation_id) SELECT invocation_id,revision,to_jsonb(n),actor_id,$2 FROM series_adaptation_invocations n WHERE invocation_id=$1`, req.InvocationID, req.OperationID); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, req.InvocationID, "orafo-plan-"+req.InvocationID, req.OperationID); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_actions(operation_id,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,'translation',$3,$4,$5,$6,$7)`, req.OperationID, req.InvocationID, out.State, c, h, marshal(out), at); e != nil {
		return out, e
	}
	out, e = scanSeriesTranslationReceipt(tx.QueryRow(ctx, "SELECT "+seriesActionColumns+" FROM series_adaptation_actions WHERE operation_id=$1", req.OperationID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
