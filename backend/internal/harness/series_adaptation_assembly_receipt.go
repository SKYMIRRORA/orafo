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

type CreateSeriesAssemblyRenderV1 struct {
	Preview SeriesAssemblyRenderPreviewV1 `json:"preview"`
}
type SeriesAssemblyRenderReceiptV1 struct {
	SchemaVersion    int                           `json:"schemaVersion"`
	Kind             string                        `json:"kind"`
	State            string                        `json:"state"`
	Scope            SkillInvocationScopeV1        `json:"scope"`
	InvocationID     string                        `json:"invocationId"`
	OperationID      string                        `json:"operationId"`
	Request          *CreateSeriesAssemblyRenderV1 `json:"request"`
	CanonicalRequest string                        `json:"canonicalRequest"`
	RequestHash      string                        `json:"requestHash"`
	RunID            string                        `json:"runId"`
	ItemID           string                        `json:"itemId"`
	Revision         int64                         `json:"revision"`
	Code             string                        `json:"code"`
	Message          string                        `json:"message"`
	RecordedAt       *time.Time                    `json:"recordedAt"`
}

func seriesAssemblyCanonical(scope SkillInvocationScopeV1, in CreateSeriesAssemblyRenderV1) (string, string) {
	raw := marshal(struct {
		Scope   SkillInvocationScopeV1       `json:"scope"`
		Request CreateSeriesAssemblyRenderV1 `json:"request"`
	}{scope, in})
	return string(raw), imageHash(raw)
}
func scanSeriesAssemblyReceipt(row pgx.Row) (out SeriesAssemblyRenderReceiptV1, e error) {
	var id, parent, kind, state, canonical, hash string
	var raw []byte
	var at time.Time
	if e = row.Scan(&id, &parent, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return out, e
	}
	bad := func() (SeriesAssemblyRenderReceiptV1, error) {
		return SeriesAssemblyRenderReceiptV1{}, invocationError("SERIES_RENDER_UNVERIFIABLE", "原本地拼接制作回执无法核验")
	}
	if json.Unmarshal(raw, &out) != nil || out.SchemaVersion != 1 || out.Kind != "series-assembly-render-receipt" || out.OperationID != id || out.InvocationID != parent || out.State != state || kind != "assembly-render" || out.Request == nil || out.RecordedAt == nil || !out.RecordedAt.Equal(at) || out.CanonicalRequest != canonical || out.RequestHash != hash || out.Message == "" {
		return bad()
	}
	in := out.Request.Preview
	if validateSeriesAssemblyRenderPreview(in) != nil || in.Scope != out.Scope || in.Request.InvocationID != parent || in.Request.OperationID != id {
		return bad()
	}
	c, h := seriesAssemblyCanonical(out.Scope, *out.Request)
	if c != canonical || h != hash {
		return bad()
	}
	switch out.State {
	case "applied":
		if out.Code != "SERIES_RENDER_ACCEPTED" || out.RunID != domain.SeriesAdaptationDerivedIDV1(id, "run", "assembly") || out.ItemID != domain.SeriesAdaptationDerivedIDV1(parent, "assembly", in.Request.VariantKey) || out.Revision != in.Request.ExpectedRevision+1 {
			return bad()
		}
	case "rejected":
		if out.Code != "SERIES_RENDER_REJECTED" || out.RunID != "" || out.ItemID != "" || out.Revision != 0 {
			return bad()
		}
	default:
		return bad()
	}
	return out, nil
}

const seriesAssemblyReceiptColumns = `operation_id::text,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at`

func (r *Repository) SeriesAssemblyRenderReceipt(ctx context.Context, scope Scope, parent, id string) (SeriesAssemblyRenderReceiptV1, error) {
	out := SeriesAssemblyRenderReceiptV1{SchemaVersion: 1, Kind: "series-assembly-render-receipt", State: "not_found", Scope: invocationIdentity(scope), InvocationID: parent, OperationID: id, Code: "SERIES_RENDER_NOT_FOUND", Message: "尚未读到原本地拼接制作；请保留原身份核对"}
	if !domain.ValidProjectRecipeID(id) || !domain.ValidProjectRecipeID(parent) {
		return out, invocationError("SERIES_RENDER_INVALID", "原操作身份不完整")
	}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return out, e
	}
	var actor string
	if e := r.Pool.QueryRow(ctx, `SELECT actor_id::text FROM series_adaptation_invocations WHERE invocation_id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4`, parent, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&actor); e != nil {
		return out, e
	}
	if actor != scope.ActorID {
		return out, pgx.ErrNoRows
	}
	v, e := scanSeriesAssemblyReceipt(r.Pool.QueryRow(ctx, "SELECT "+seriesAssemblyReceiptColumns+" FROM series_adaptation_actions WHERE operation_id=$1", id))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	if v.Scope != out.Scope || v.InvocationID != parent {
		return out, pgx.ErrNoRows
	}
	return v, nil
}
func (s *SeriesLocal) CreateSeriesAssemblyRender(ctx context.Context, scope Scope, in CreateSeriesAssemblyRenderV1) (out SeriesAssemblyRenderReceiptV1, e error) {
	if e = validateSeriesAssemblyRenderPreview(in.Preview); e != nil {
		return out, e
	}
	if in.Preview.Scope != invocationIdentity(scope) {
		return out, pgx.ErrNoRows
	}
	r := in.Preview.Request
	canonical, hash := seriesAssemblyCanonical(invocationIdentity(scope), in)
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, r.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "series-action:"+r.OperationID); e != nil {
		return out, e
	}
	old, e := scanSeriesAssemblyReceipt(tx.QueryRow(ctx, "SELECT "+seriesAssemblyReceiptColumns+" FROM series_adaptation_actions WHERE operation_id=$1", r.OperationID))
	if e == nil {
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("IDEMPOTENCY_CONFLICT", "原制作身份不能换用另一份内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	bound, cause := s.prepareSeriesAssemblyTx(ctx, tx, scope, r)
	if cause == nil && !reflect.DeepEqual(bound.preview, in.Preview) {
		cause = invocationError("SERIES_RENDER_CONFLICT", "完整预览与当前固定输入不一致")
	}
	if cause == nil {
		var ready bool
		target := ""
		for _, v := range bound.record.Plan.Variants {
			if v.Key == r.VariantKey {
				target = domain.SeriesSpeechEntityIDV1(r.InvocationID, r.VariantKey)
			}
		}
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM creative_entities WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND branch_id=$4 AND type='audio')`, target, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&ready)
		if e != nil {
			return out, e
		}
		if !ready {
			cause = invocationError("SERIES_RENDER_CONFLICT", "本版实际输出位置尚未建立")
		}
	}
	if cause != nil {
		var re *RuntimeError
		if !errors.As(cause, &re) || re.Code != "SERIES_RENDER_CONFLICT" {
			return out, cause
		}
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = SeriesAssemblyRenderReceiptV1{SchemaVersion: 1, Kind: "series-assembly-render-receipt", State: "applied", Scope: invocationIdentity(scope), InvocationID: r.InvocationID, OperationID: r.OperationID, Request: &in, CanonicalRequest: canonical, RequestHash: hash, Revision: r.ExpectedRevision + 1, Code: "SERIES_RENDER_ACCEPTED", Message: "原本地拼接制作已受理，完成后仍须人工核对", RecordedAt: &at}
	if cause != nil {
		out.State = "rejected"
		out.Code = "SERIES_RENDER_REJECTED"
		out.Message = cause.Error()
		out.Revision = 0
	} else {
		out.RunID = domain.SeriesAdaptationDerivedIDV1(r.OperationID, "run", "assembly")
		out.ItemID = domain.SeriesAdaptationDerivedIDV1(r.InvocationID, "assembly", r.VariantKey)
		target := ""
		for _, v := range bound.record.Plan.Variants {
			if v.Key == r.VariantKey {
				target = domain.SeriesSpeechEntityIDV1(r.InvocationID, r.VariantKey)
			}
		}
		runScope := scope
		runScope.ObjectIDs = []string{target}
		run := Run{ID: out.RunID, SessionID: domain.SeriesAdaptationDerivedIDV1(r.InvocationID, "session", "assembly"), Scope: runScope, Goal: "制作本版已确认的声音", Mode: "delegate", Modality: "local", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: bound.record.Plan.Input.Budget.WallTimeSeconds}, ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.SeriesAdaptationProfileV1, InvocationID: r.InvocationID, OperationID: r.OperationID, ItemID: out.ItemID, Generation: r.Generation, SourceDigest: in.Preview.Digest}}
		if e = insertProductionRun(ctx, tx, run); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_generations(operation_id,invocation_id,variant_key,item_id,generation,kind,run_id,state,source_digest,pin) VALUES($1,$2,$3,$4,$5,'assembly',$6,'queued',$7,$8)`, r.OperationID, r.InvocationID, r.VariantKey, out.ItemID, r.Generation, out.RunID, in.Preview.Digest, marshal(in.Preview)); e != nil {
			return out, e
		}
		tag, err := tx.Exec(ctx, `UPDATE series_adaptation_invocations SET revision=revision+1,updated_at=now() WHERE invocation_id=$1 AND revision=$2`, r.InvocationID, r.ExpectedRevision)
		if err != nil {
			return out, err
		}
		if tag.RowsAffected() != 1 {
			return out, invocationError("SERIES_RENDER_CONFLICT", "原修订或制作额度已经改变")
		}
		if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_revisions(invocation_id,revision,snapshot,actor_id,operation_id) SELECT invocation_id,revision,to_jsonb(n),actor_id,$2 FROM series_adaptation_invocations n WHERE invocation_id=$1`, r.InvocationID, r.OperationID); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind,message_id) VALUES($1,$2,'signal',$3)`, r.InvocationID, "orafo-plan-"+r.InvocationID, r.OperationID); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_actions(operation_id,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,'assembly-render',$3,$4,$5,$6,$7)`, r.OperationID, r.InvocationID, out.State, canonical, hash, marshal(out), at); e != nil {
		return out, e
	}
	out, e = scanSeriesAssemblyReceipt(tx.QueryRow(ctx, "SELECT "+seriesAssemblyReceiptColumns+" FROM series_adaptation_actions WHERE operation_id=$1", r.OperationID))
	if e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
