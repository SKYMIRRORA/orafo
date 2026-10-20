package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"time"
)

func (r *Repository) seriesReviewCandidateTx(ctx context.Context, tx pgx.Tx, scope Scope, in SeriesAdaptationActionV1, v seriesInvocationRecord, variants []SeriesAdaptationVariantV1) (*SeriesAdaptationVariantV1, error) {
	var out *SeriesAdaptationVariantV1
	conflict := func() (*SeriesAdaptationVariantV1, error) {
		return nil, invocationError("SERIES_ACTION_CONFLICT", "原候选、当前版本或人工核对已变化，请读取原记录")
	}
	if v.Stage != "adaptation" || in.CandidateReview == nil {
		return conflict()
	}
	for i := range variants {
		if variants[i].Key == in.VariantKey {
			out = &variants[i]
		}
	}
	if out == nil || out.Revision != in.ExpectedVariantRevision || out.Candidate == nil || out.Review != nil || out.Check == nil || !out.Check.ReadyForSample || out.AcceptedPlanDigest != out.Check.PlanDigest {
		return conflict()
	}
	digest, e := domain.SeriesBoardCandidateDigestV1(*out.Candidate)
	if e != nil {
		return nil, e
	}
	if digest != in.CandidateReview.CandidateDigest {
		return conflict()
	}
	if e = in.CandidateReview.ValidateForCandidate(*out.Candidate); e != nil {
		return nil, runtimeDomainError(e)
	}
	target := ""
	for _, p := range v.Plan.Variants {
		if p.Key == out.Key {
			target = p.OutputEntityID
		}
	}
	if e = data.VerifySeriesBoardCandidateTx(r.seriesSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, v.Plan.InvocationID, out.Key, target, out.AcceptedPlanDigest, *out.Candidate); e != nil {
		return nil, runtimeDomainError(e)
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return nil, e
	}
	out.Review = &domain.SeriesCandidateReviewV1{OperationID: in.OperationID, ActorID: scope.ActorID, Decision: *in.CandidateReview, RecordedAt: at.UTC()}
	return out, nil
}
