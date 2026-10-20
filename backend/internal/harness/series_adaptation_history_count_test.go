package harness

import (
	"context"
	"orafo/internal/artboard"
	"orafo/internal/domain"
	"os"
	"reflect"
	"strings"
	"testing"
)

// Requires the fixed local Canvas profile, but dispatches no provider or render.
// Applied onto Root's joint source together with method_history.go's Series unions.
func TestSeriesMethodHistoryPGActualAdmissionsTranslationLocalQueuedAndReplays(t *testing.T) {
	dir := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed Canvas profile required")
	}
	ctx := context.Background()
	renderer := artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	profile, e := renderer.Profile(ctx)
	if e != nil {
		t.Fatal(e)
	}
	f, in := seriesAdaptationPGFixture(t)
	f.a.Repo.SeriesFontVerifier = func(_ context.Context, id string) (domain.SeriesFontProofV1, error) {
		for _, font := range profile.Fonts {
			if font.ID == id {
				return domain.SeriesFontProofV1{FontID: id, SHA256: font.SHA256}, nil
			}
		}
		return domain.SeriesFontProofV1{}, domain.E("font_missing", "fixed font not found")
	}
	in.Input.Budget.MaxTextRequests = 1
	in.Input.Budget.MaxOutputTokens = 1024
	skillID := strings.Split(in.SkillRef, "@")[0]
	methodHistoryCount(t, f, skillID, 0)
	preview, e := f.a.Repo.PreviewSeriesAdaptationInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	admit := CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	original, e := f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, admit, f.a.Gateway)
	if e != nil || original.State != "accepted" {
		t.Fatal(original, e)
	}
	methodHistoryCount(t, f, skillID, 1)
	for i := 0; i < 2; i++ {
		got, e := f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, admit, f.a.Gateway)
		if e != nil || !reflect.DeepEqual(got, original) {
			t.Fatal("admission replay differs", e)
		}
	}
	v, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	v = seriesMatrixTest(t, f, v, []domain.SeriesProtectionV1{})
	f.svc.Repo = f.a.Repo
	translation, e := f.svc.PreviewSeriesTranslation(ctx, f.scope, seriesTranslationRequest(v, 1))
	if e != nil {
		t.Fatal(e)
	}
	created, e := f.svc.CreateSeriesTranslation(ctx, f.scope, CreateSeriesTranslationV1{Preview: translation})
	if e != nil || created.State != "applied" {
		t.Fatal(created, e)
	}
	again, e := f.svc.CreateSeriesTranslation(ctx, f.scope, CreateSeriesTranslationV1{Preview: translation})
	if e != nil || !reflect.DeepEqual(created, again) {
		t.Fatal("translation replay differs", e)
	}
	methodHistoryCount(t, f, skillID, 1)
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	draft := seriesTestDraft(v, 1)
	save := seriesTestAction(v, "variant-save")
	save.VariantKey = draft.VariantKey
	save.ExpectedVariantRevision = v.Variants[1].Revision
	save.Draft = &draft
	v = seriesApplyTest(t, f, save)
	confirm := seriesTestAction(v, "variant-confirm")
	confirm.VariantKey = draft.VariantKey
	confirm.ExpectedVariantRevision = v.Variants[1].Revision
	confirm.ExpectedDraftDigest = v.Variants[1].Check.PlanDigest
	v = seriesApplyTest(t, f, confirm)
	step := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: draft.VariantKey, ExpectedVariantRevision: v.Variants[1].Revision, ExpectedPlanDigest: v.Variants[1].AcceptedPlanDigest, Kind: "output-create"}
	stepPlan, e := f.s.PreviewSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, step)
	if e != nil {
		t.Fatal(e)
	}
	stepReceipt, e := f.s.ExecuteSeriesAdaptationStep(f.a.Repo.seriesSourceContext(ctx), f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: stepPlan})
	if e != nil || stepReceipt.State != "applied" {
		t.Fatal(stepReceipt, e)
	}
	v, e = f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	local := SeriesLocal{Repo: f.a.Repo, Renderer: renderer, LoadImage: func(context.Context, domain.SeriesAssetPinV1) ([]byte, error) {
		return nil, domain.E("unexpected_image", "text-only original has no image source")
	}}
	render := SeriesBoardRenderRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: draft.VariantKey, ExpectedVariantRevision: v.Variants[1].Revision, ExpectedPlanDigest: v.Variants[1].AcceptedPlanDigest, Generation: 1}
	board, e := local.PreviewSeriesBoardRender(ctx, f.scope, render)
	if e != nil {
		t.Fatal(e)
	}
	queued, e := local.CreateSeriesBoardRender(ctx, f.scope, CreateSeriesBoardRenderV1{Preview: board})
	if e != nil || queued.State != "applied" {
		t.Fatal(queued, e)
	}
	methodHistoryCount(t, f, skillID, 1)
	// Historical attribution fixture: these are actual queued children, not fake
	// generation rows. A legacy skillRef on them still must not inflate history.
	if _, e = f.s.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{skillRef}',to_jsonb($1::text)) WHERE workspace_id=$2 AND project_id=$3`, in.SkillRef, f.p.WorkspaceID, f.project.ID); e != nil {
		t.Fatal(e)
	}
	methodHistoryCount(t, f, skillID, 1)
	rejected := admit
	rejected.Request.InvocationID = domain.ID()
	rejected.ExpectedPlanDigest = strings.Repeat("f", 64)
	refusal, e := f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, rejected, f.a.Gateway)
	if e != nil || refusal.State != "rejected" {
		t.Fatal(refusal, e)
	}
	methodHistoryCount(t, f, skillID, 1)
	second := in
	second.InvocationID = domain.ID()
	p2, e := f.a.Repo.PreviewSeriesAdaptationInvocation(ctx, f.scope, second, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	r2, e := f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, CreateSeriesAdaptationV1{Request: second, ExpectedPlanDigest: p2.PlanDigest}, f.a.Gateway)
	if e != nil || r2.State != "accepted" {
		t.Fatal(r2, e)
	}
	methodHistoryCount(t, f, skillID, 2)
	var generations int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM series_adaptation_generations WHERE invocation_id=$1 AND kind IN('translation','board') AND state='queued'`, in.InvocationID).Scan(&generations); e != nil || generations != 2 {
		t.Fatal("expected two original queued children", generations, e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("history check dispatched provider")
	}
}
