package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// Human decisions are durable scoped operations. They never dispatch a model
// or renderer; each later generation consumes an explicitly confirmed draft.
type SeriesAdaptationActionV1 struct {
	CandidateReview         *domain.SeriesCandidateDecisionV1 `json:"candidateReview,omitempty"`
	SchemaVersion           int                               `json:"schemaVersion"`
	InvocationID            string                            `json:"invocationId"`
	OperationID             string                            `json:"operationId"`
	BranchID                string                            `json:"branchId"`
	ExpectedRevision        int64                             `json:"expectedRevision"`
	MasterDigest            string                            `json:"masterDigest"`
	Kind                    string                            `json:"kind"`
	MatrixDigest            string                            `json:"matrixDigest,omitempty"`
	Protections             *[]domain.SeriesProtectionV1      `json:"protections,omitempty"`
	VariantKey              string                            `json:"variantKey,omitempty"`
	ExpectedVariantRevision int64                             `json:"expectedVariantRevision,omitempty"`
	Draft                   *domain.SeriesVariantDraftV1      `json:"draft,omitempty"`
	ExpectedDraftDigest     string                            `json:"expectedDraftDigest,omitempty"`
	Confirmed               bool                              `json:"confirmed"`
}

func (v *SeriesAdaptationActionV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAdaptationActionV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"schemaVersion", "invocationId", "operationId", "branchId", "expectedRevision", "masterDigest", "kind", "confirmed"}, []string{"matrixDigest", "protections", "variantKey", "expectedVariantRevision", "draft", "expectedDraftDigest", "candidateReview"}); e != nil {
		return e
	}
	*v = SeriesAdaptationActionV1(p)
	return v.validate()
}
func (v SeriesAdaptationActionV1) validate() error {
	bad := func() error {
		return invocationError("SERIES_ACTION_INVALID", "请保持原制作身份，并明确核对本次完整操作")
	}
	if v.SchemaVersion != 1 || !domain.ValidProjectRecipeID(v.InvocationID) || !domain.ValidProjectRecipeID(v.OperationID) || !domain.ValidProjectRecipeID(v.BranchID) || v.ExpectedRevision < 1 || !domain.ValidSHA256(v.MasterDigest) {
		return bad()
	}
	if v.Kind != "candidate-review" && v.CandidateReview != nil {
		return bad()
	}
	switch v.Kind {
	case "candidate-review":
		if !v.Confirmed || v.CandidateReview == nil || v.CandidateReview.Validate() != nil || !domain.ValidProjectRecipeID(v.VariantKey) || v.ExpectedVariantRevision < 1 || v.MatrixDigest != "" || v.Protections != nil || v.Draft != nil || v.ExpectedDraftDigest != "" {
			return bad()
		}
	case "source-confirm":
		if !v.Confirmed || v.MatrixDigest != "" || v.Protections != nil || v.VariantKey != "" || v.ExpectedVariantRevision != 0 || v.Draft != nil || v.ExpectedDraftDigest != "" {
			return bad()
		}
	case "matrix-confirm":
		if !v.Confirmed || !domain.ValidSHA256(v.MatrixDigest) || v.Protections == nil || *v.Protections == nil || v.VariantKey != "" || v.ExpectedVariantRevision != 0 || v.Draft != nil || v.ExpectedDraftDigest != "" {
			return bad()
		}
	case "variant-save", "variant-confirm":
		if !domain.ValidProjectRecipeID(v.VariantKey) || v.ExpectedVariantRevision < 1 || v.MatrixDigest != "" || v.Protections != nil {
			return bad()
		}
		if v.Kind == "variant-save" && (v.Draft == nil || v.Draft.VariantKey != v.VariantKey || v.Draft.MasterDigest != v.MasterDigest || v.ExpectedDraftDigest != "" || v.Confirmed) {
			return bad()
		}
		if v.Kind == "variant-confirm" && (!v.Confirmed || v.Draft != nil || !domain.ValidSHA256(v.ExpectedDraftDigest)) {
			return bad()
		}
	default:
		return bad()
	}
	return nil
}

type SeriesAdaptationActionResultV1 struct {
	Revision  int64                       `json:"revision"`
	Stage     string                      `json:"stage"`
	Workspace SeriesAdaptationWorkspaceV1 `json:"workspace"`
	Variant   *SeriesAdaptationVariantV1  `json:"variant"`
	Digest    string                      `json:"digest"`
}
type SeriesAdaptationActionReceiptV1 struct {
	SchemaVersion    int                             `json:"schemaVersion"`
	Kind             string                          `json:"kind"`
	State            string                          `json:"state"`
	InvocationID     string                          `json:"invocationId"`
	OperationID      string                          `json:"operationId"`
	Scope            SkillInvocationScopeV1          `json:"scope"`
	Request          *SeriesAdaptationActionV1       `json:"request"`
	CanonicalRequest string                          `json:"canonicalRequest"`
	RequestHash      string                          `json:"requestHash"`
	Result           *SeriesAdaptationActionResultV1 `json:"result"`
	Code             string                          `json:"code"`
	Message          string                          `json:"message"`
	RecordedAt       *time.Time                      `json:"recordedAt"`
}

func seriesActionCanonical(scope SkillInvocationScopeV1, in SeriesAdaptationActionV1) (string, string, error) {
	b, e := json.Marshal(struct {
		Scope   SkillInvocationScopeV1   `json:"scope"`
		Request SeriesAdaptationActionV1 `json:"request"`
	}{scope, in})
	return string(b), imageHash(b), e
}
func seriesActionResultDigest(v SeriesAdaptationActionResultV1) string {
	v.Digest = ""
	return imageHash(marshal(v))
}

const seriesActionColumns = `operation_id::text,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at`

func seriesActionDurable(code string) bool {
	switch code {
	case "SERIES_ACTION_CONFLICT", "SERIES_INPUT_INVALID", "SERIES_ADAPTATION_INVALID", "SERIES_PROTECTION_CONFLICT", "SERIES_SAFE_AREA_CONFLICT", "SERIES_SOURCE_CHANGED", "SERIES_ADAPTATION_SOURCE_CHANGED", "SERIES_REVIEW_REQUIRED":
		return true
	}
	return false
}
func scanSeriesAction(row rowScanner) (SeriesAdaptationActionReceiptV1, error) {
	var v SeriesAdaptationActionReceiptV1
	var id, parent, kind, state, canonical, hash string
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &parent, &kind, &state, &canonical, &hash, &raw, &at); e != nil {
		return v, e
	}
	invalid := func() (SeriesAdaptationActionReceiptV1, error) {
		return SeriesAdaptationActionReceiptV1{}, invocationError("SERIES_ACTION_UNVERIFIABLE", "原人工确认记录无法完整核验，请保留原操作")
	}
	if json.Unmarshal(raw, &v) != nil || v.SchemaVersion != 1 || v.Kind != "series-adaptation-action" || v.OperationID != id || v.InvocationID != parent || v.State != state || v.CanonicalRequest != canonical || v.RequestHash != hash || v.Request == nil || v.Request.validate() != nil || v.Request.OperationID != id || v.Request.InvocationID != parent || v.Request.BranchID != v.Scope.BranchID || v.Request.Kind != kind || v.RecordedAt == nil || !v.RecordedAt.Equal(at) || v.Message == "" {
		return invalid()
	}
	for _, id := range []string{v.Scope.WorkspaceID, v.Scope.ProjectID, v.Scope.BranchID, v.Scope.ActorID} {
		if !domain.ValidProjectRecipeID(id) {
			return invalid()
		}
	}
	c, h, e := seriesActionCanonical(v.Scope, *v.Request)
	if e != nil || c != canonical || h != hash {
		return invalid()
	}
	if state == "rejected" {
		if v.Result != nil || !seriesActionDurable(v.Code) {
			return invalid()
		}
		return v, nil
	}
	if state != "applied" || v.Code != "SERIES_ACTION_APPLIED" || v.Result == nil || v.Result.Revision != v.Request.ExpectedRevision+1 || v.Result.Digest != seriesActionResultDigest(*v.Result) || v.Result.Workspace.Protections == nil {
		return invalid()
	}
	r := v.Result
	switch kind {
	case "candidate-review":
		if r.Stage != "adaptation" || r.Variant == nil || r.Variant.Key != v.Request.VariantKey || r.Variant.Revision != v.Request.ExpectedVariantRevision || r.Variant.Candidate == nil || r.Variant.Review == nil || r.Variant.Review.OperationID != v.OperationID || r.Variant.Review.ActorID != v.Scope.ActorID || !reflect.DeepEqual(r.Variant.Review.Decision, *v.Request.CandidateReview) {
			return invalid()
		}
	case "source-confirm":
		if r.Stage != "matrix" || r.Workspace.SourceConfirmedDigest != v.Request.MasterDigest || r.Workspace.MatrixConfirmedDigest != "" || r.Variant != nil {
			return invalid()
		}
	case "matrix-confirm":
		if r.Stage != "adaptation" || r.Workspace.SourceConfirmedDigest != v.Request.MasterDigest || r.Workspace.MatrixConfirmedDigest != v.Request.MatrixDigest || !reflect.DeepEqual(r.Workspace.Protections, *v.Request.Protections) || r.Variant != nil {
			return invalid()
		}
	case "variant-save", "variant-confirm":
		if r.Stage != "adaptation" || r.Variant == nil || r.Variant.Key != v.Request.VariantKey || r.Variant.Revision != v.Request.ExpectedVariantRevision+1 || r.Variant.Draft == nil || r.Variant.Check == nil || r.Workspace.SourceConfirmedDigest != v.Request.MasterDigest {
			return invalid()
		}
		if kind == "variant-save" && (!reflect.DeepEqual(r.Variant.Draft, v.Request.Draft) || r.Variant.AcceptedPlanDigest != "") {
			return invalid()
		}
		if kind == "variant-confirm" && (!r.Variant.Check.ReadyForSample || r.Variant.Check.PlanDigest != v.Request.ExpectedDraftDigest || r.Variant.AcceptedPlanDigest != v.Request.ExpectedDraftDigest) {
			return invalid()
		}
	}
	return v, nil
}
func (r *Repository) SeriesAdaptationActionReceipt(ctx context.Context, scope Scope, parent, id string) (SeriesAdaptationActionReceiptV1, error) {
	out := SeriesAdaptationActionReceiptV1{SchemaVersion: 1, Kind: "series-adaptation-action", State: "not_found", InvocationID: parent, OperationID: id, Scope: invocationIdentity(scope), Code: "SERIES_ACTION_NOT_FOUND", Message: "尚未读取到原操作，请保留原身份核对"}
	if !domain.ValidProjectRecipeID(parent) || !domain.ValidProjectRecipeID(id) {
		return out, invocationError("SERIES_ACTION_INVALID", "原操作身份无效")
	}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return out, e
	}
	var owner SkillInvocationScopeV1
	if e := r.Pool.QueryRow(ctx, `SELECT workspace_id::text,project_id::text,branch_id::text,actor_id::text FROM series_adaptation_invocations WHERE invocation_id=$1`, parent).Scan(&owner.WorkspaceID, &owner.ProjectID, &owner.BranchID, &owner.ActorID); e != nil {
		return out, e
	}
	if owner != out.Scope {
		return out, pgx.ErrNoRows
	}
	v, e := scanSeriesAction(r.Pool.QueryRow(ctx, `SELECT `+seriesActionColumns+` FROM series_adaptation_actions WHERE operation_id=$1`, id))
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
func (r *Repository) seriesApplyHumanActionTx(ctx context.Context, tx pgx.Tx, scope Scope, in SeriesAdaptationActionV1, v seriesInvocationRecord) (SeriesAdaptationActionResultV1, error) {
	out := SeriesAdaptationActionResultV1{}
	conflict := func() error {
		return invocationError("SERIES_ACTION_CONFLICT", "原阶段或当前编辑稿已经变化，请读取原记录后重新核对")
	}
	if v.Scope != invocationIdentity(scope) || in.ExpectedRevision != v.Revision || in.MasterDigest != v.Plan.MasterDigest || v.Control != "" {
		return out, conflict()
	}
	if e := data.VerifyFrozenSeriesMasterTx(r.seriesSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, v.Plan.Master); e != nil {
		return out, runtimeDomainError(e)
	}
	variants, e := seriesVariantsTx(ctx, tx, v)
	if e != nil {
		return out, e
	}
	var active bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM series_adaptation_generations WHERE invocation_id=$1 AND state IN('queued','running','unknown') AND ($2='' OR variant_key::text=$2))`, in.InvocationID, in.VariantKey).Scan(&active); e != nil {
		return out, e
	}
	if active {
		return out, conflict()
	}
	stage := v.Stage
	workspace := v.Workspace
	var variant *SeriesAdaptationVariantV1
	switch in.Kind {
	case "candidate-review":
		variant, e = r.seriesReviewCandidateTx(ctx, tx, scope, in, v, variants)
		if e != nil {
			return out, e
		}
	case "source-confirm":
		if stage != "source" || workspace.SourceConfirmedDigest != "" {
			return out, conflict()
		}
		workspace.SourceConfirmedDigest = v.Plan.MasterDigest
		stage = "matrix"
	case "matrix-confirm":
		if stage != "matrix" || workspace.SourceConfirmedDigest != v.Plan.MasterDigest || in.MatrixDigest != v.Plan.MatrixDigest || workspace.MatrixConfirmedDigest != "" {
			return out, conflict()
		}
		if e = domain.ValidateSeriesProtectionsV1(v.Plan, *in.Protections); e != nil {
			return out, runtimeDomainError(e)
		}
		workspace.MatrixConfirmedDigest = v.Plan.MatrixDigest
		workspace.Protections = *in.Protections
		stage = "adaptation"
	case "variant-save", "variant-confirm":
		if stage != "adaptation" || workspace.MatrixConfirmedDigest != v.Plan.MatrixDigest {
			return out, conflict()
		}
		for i := range variants {
			if variants[i].Key == in.VariantKey {
				variant = &variants[i]
				break
			}
		}
		if variant == nil || variant.Revision != in.ExpectedVariantRevision {
			return out, conflict()
		}
		if in.Kind == "variant-save" {
			check, e := domain.CheckSeriesVariantPlanV1(v.Plan, workspace.Protections, *in.Draft)
			if e != nil {
				return out, runtimeDomainError(e)
			}
			variant.Draft = in.Draft
			variant.Check = &check
			variant.AcceptedPlanDigest = ""
			variant.Review = nil
		} else {
			if variant.Check == nil || !variant.Check.ReadyForSample || variant.Check.PlanDigest != in.ExpectedDraftDigest {
				return out, invocationError("SERIES_REVIEW_REQUIRED", "逐项核对本版改动、取舍与内容保护后，才能制作试样")
			}
			if variant.AcceptedPlanDigest != "" {
				return out, conflict()
			}
			variant.AcceptedPlanDigest = in.ExpectedDraftDigest
		}
		variant.Revision++
	}
	if variant != nil {
		if _, e = tx.Exec(ctx, `UPDATE series_adaptation_variants SET revision=$3,adaptation=$4,accepted_plan_digest=NULLIF($5,''),review=$6 WHERE invocation_id=$1 AND variant_key=$2`, in.InvocationID, in.VariantKey, variant.Revision, marshal(variant.Draft), variant.AcceptedPlanDigest, marshal(variant.Review)); e != nil {
			return out, e
		}
	}
	if _, e = tx.Exec(ctx, `UPDATE series_adaptation_invocations SET revision=revision+1,stage=$2,draft=$3,updated_at=now() WHERE invocation_id=$1`, in.InvocationID, stage, marshal(workspace)); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_revisions(invocation_id,revision,snapshot,actor_id,operation_id) SELECT invocation_id,revision,jsonb_build_object('invocation',to_jsonb(n),'variants',(SELECT jsonb_agg(to_jsonb(v) ORDER BY variant_key) FROM series_adaptation_variants v WHERE v.invocation_id=n.invocation_id)),actor_id,$2 FROM series_adaptation_invocations n WHERE invocation_id=$1`, in.InvocationID, in.OperationID); e != nil {
		return out, e
	}
	out = SeriesAdaptationActionResultV1{Revision: v.Revision + 1, Stage: stage, Workspace: workspace, Variant: variant}
	out.Digest = seriesActionResultDigest(out)
	return out, nil
}
func (r *Repository) ApplySeriesAdaptationAction(ctx context.Context, scope Scope, in SeriesAdaptationActionV1) (SeriesAdaptationActionReceiptV1, error) {
	var out SeriesAdaptationActionReceiptV1
	if e := in.validate(); e != nil {
		return out, e
	}
	if in.BranchID != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	canonical, hash, e := seriesActionCanonical(invocationIdentity(scope), in)
	if e != nil {
		return out, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "series-action:"+in.OperationID); e != nil {
		return out, e
	}
	old, e := scanSeriesAction(tx.QueryRow(ctx, `SELECT `+seriesActionColumns+` FROM series_adaptation_actions WHERE operation_id=$1`, in.OperationID))
	if e == nil {
		if old.Scope != invocationIdentity(scope) || old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("SERIES_ACTION_ID_CONFLICT", "原操作身份已用于另一份完整内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	v, e := seriesInvocationTx(ctx, tx, in.InvocationID)
	if e != nil {
		return out, e
	}
	if v.Scope != invocationIdentity(scope) {
		return out, pgx.ErrNoRows
	}
	result, applyError := r.seriesApplyHumanActionTx(ctx, tx, scope, in, v)
	state, code, message := "applied", "SERIES_ACTION_APPLIED", "本次人工确认已保存；后续试样与制作仍需明确操作"
	if applyError != nil {
		var re *RuntimeError
		if !errors.As(applyError, &re) || !seriesActionDurable(re.Code) {
			return out, applyError
		}
		state, code, message = "rejected", re.Code, re.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	at = at.UTC()
	out = SeriesAdaptationActionReceiptV1{SchemaVersion: 1, Kind: "series-adaptation-action", State: state, InvocationID: in.InvocationID, OperationID: in.OperationID, Scope: invocationIdentity(scope), Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "applied" {
		out.Result = &result
	}
	if _, e = tx.Exec(ctx, `INSERT INTO series_adaptation_actions(operation_id,invocation_id,kind,state,canonical_request,request_hash,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, in.OperationID, in.InvocationID, in.Kind, state, canonical, hash, marshal(out), at); e != nil {
		return SeriesAdaptationActionReceiptV1{}, e
	}
	out, e = scanSeriesAction(tx.QueryRow(ctx, `SELECT `+seriesActionColumns+` FROM series_adaptation_actions WHERE operation_id=$1`, in.OperationID))
	if e != nil {
		return out, e
	}
	if e = tx.Commit(ctx); e != nil {
		return SeriesAdaptationActionReceiptV1{}, e
	}
	return out, nil
}
