package harness

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"

	"orafo/internal/domain"
)

func seriesAdmittedFixture(t *testing.T) (*promptFixture, SeriesAdaptationInvocationV1) {
	t.Helper()
	f, in := seriesAdaptationPGFixture(t)
	ctx := context.Background()
	p, e := f.a.Repo.PreviewSeriesAdaptationInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway); e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	return f, v
}
func seriesTestAction(v SeriesAdaptationInvocationV1, kind string) SeriesAdaptationActionV1 {
	return SeriesAdaptationActionV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: v.Plan.Master.Scope.BranchID, ExpectedRevision: v.Revision, MasterDigest: v.Plan.MasterDigest, Kind: kind, Confirmed: kind != "variant-save"}
}
func seriesApplyTest(t *testing.T, f *promptFixture, in SeriesAdaptationActionV1) SeriesAdaptationInvocationV1 {
	t.Helper()
	ctx := context.Background()
	r, e := f.a.Repo.ApplySeriesAdaptationAction(ctx, f.scope, in)
	if e != nil || r.State != "applied" {
		t.Fatal(r, e)
	}
	get, e := f.a.Repo.SeriesAdaptationActionReceipt(ctx, f.scope, in.InvocationID, in.OperationID)
	if e != nil || !reflect.DeepEqual(get, r) {
		t.Fatal("first POST/GET not exact", e)
	}
	v, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func seriesTestDraft(v SeriesAdaptationInvocationV1, index int) domain.SeriesVariantDraftV1 {
	spec := v.Variants[index].Spec
	board := v.Plan.Master.Design.Properties
	board.Width = spec.Width
	board.Height = spec.Height
	board.Elements = append([]domain.SeriesDesignLayerV1{}, board.Elements...)
	board.Elements[0].Width = float64(spec.Width - 40)
	board.Elements[0].Height = 150
	d := domain.SeriesVariantDraftV1{SchemaVersion: 1, VariantKey: spec.Key, MasterDigest: v.Plan.MasterDigest, TargetText: []domain.SeriesTextUnitV1{}, Alignment: []domain.SeriesAlignmentLinkV1{}, Omitted: []domain.SeriesOmittedUnitV1{}, Pieces: []domain.SeriesTimePieceV1{}, Visuals: []domain.SeriesPieceVisualV1{}, Captions: []domain.SeriesCaptionPlacementV1{}, Board: &board, EmbeddedText: "editable-only", EmbeddedTextConfirmed: true}
	for _, s := range v.Plan.TextUnits {
		u := s.Unit
		d.TargetText = append(d.TargetText, u)
		d.Alignment = append(d.Alignment, domain.SeriesAlignmentLinkV1{ID: domain.ID(), Source: []domain.SeriesUnitRefV1{{ID: u.ID, Revision: u.Revision, TextSHA256: u.TextSHA256}}, Target: []domain.SeriesUnitRefV1{{ID: u.ID, Revision: u.Revision, TextSHA256: u.TextSHA256}}, MeaningConfirmed: true})
	}
	return d
}
func seriesMatrixTest(t *testing.T, f *promptFixture, v SeriesAdaptationInvocationV1, rules []domain.SeriesProtectionV1) SeriesAdaptationInvocationV1 {
	t.Helper()
	v = seriesApplyTest(t, f, seriesTestAction(v, "source-confirm"))
	a := seriesTestAction(v, "matrix-confirm")
	a.MatrixDigest = v.Plan.MatrixDigest
	a.Protections = &rules
	return seriesApplyTest(t, f, a)
}
func TestSeriesAdaptationPGHumanActionsConcurrentSameIDExactGETAndNoDispatch(t *testing.T) {
	f, v := seriesAdmittedFixture(t)
	ctx := context.Background()
	var originalCommands int
	if e := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands`).Scan(&originalCommands); e != nil {
		t.Fatal(e)
	}
	in := seriesTestAction(v, "source-confirm")
	var wg sync.WaitGroup
	receipts := make([]SeriesAdaptationActionReceiptV1, 5)
	errs := make([]error, 5)
	for i := range receipts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			receipts[i], errs[i] = f.a.Repo.ApplySeriesAdaptationAction(ctx, f.scope, in)
		}(i)
	}
	wg.Wait()
	got, e := f.a.Repo.SeriesAdaptationActionReceipt(ctx, f.scope, v.InvocationID, in.OperationID)
	if e != nil {
		t.Fatal(e)
	}
	for i, r := range receipts {
		if errs[i] != nil || r.State != "applied" || !reflect.DeepEqual(r, got) {
			t.Fatal(i, r, errs[i])
		}
	}
	next, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || next.Revision != 2 || next.Stage != "matrix" || next.Workspace.SourceConfirmedDigest != v.Plan.MasterDigest {
		t.Fatal(next, e)
	}
	altered := in
	altered.MasterDigest = strings.Repeat("a", 64)
	if _, e = f.a.Repo.ApplySeriesAdaptationAction(ctx, f.scope, altered); e == nil {
		t.Fatal("same operation accepted another input")
	}
	for q, want := range map[string]int{`SELECT count(*) FROM series_adaptation_actions`: 1, `SELECT count(*) FROM series_adaptation_revisions`: 2, `SELECT count(*) FROM series_adaptation_generations`: 0, `SELECT count(*) FROM runtime_attempts`: 0, `SELECT count(*) FROM commands`: originalCommands} {
		var n int
		if e = f.s.Pool.QueryRow(ctx, q).Scan(&n); e != nil || n != want {
			t.Fatal(q, n, e)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("human action called provider")
	}
}
func TestSeriesAdaptationPGEditOnlyOneVariantInvalidatesItsHumanConfirmation(t *testing.T) {
	f, v := seriesAdmittedFixture(t)
	v = seriesMatrixTest(t, f, v, []domain.SeriesProtectionV1{})
	master := marshal(v.Plan.Master)
	for i := range v.Variants {
		d := seriesTestDraft(v, i)
		a := seriesTestAction(v, "variant-save")
		a.VariantKey = d.VariantKey
		a.ExpectedVariantRevision = v.Variants[i].Revision
		a.Draft = &d
		v = seriesApplyTest(t, f, a)
		a = seriesTestAction(v, "variant-confirm")
		a.VariantKey = d.VariantKey
		a.ExpectedVariantRevision = v.Variants[i].Revision
		a.ExpectedDraftDigest = v.Variants[i].Check.PlanDigest
		v = seriesApplyTest(t, f, a)
	}
	other := marshal(v.Variants[1])
	d := *v.Variants[0].Draft
	d.TargetText[0].Text = "作者明确改写的一版"
	d.TargetText[0].Revision++
	d.TargetText[0].TextSHA256 = domain.ScriptHash(d.TargetText[0].Text)
	d.Board.Elements[0].Text = d.TargetText[0].Text
	a := seriesTestAction(v, "variant-save")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.Draft = &d
	v = seriesApplyTest(t, f, a)
	if v.Variants[0].AcceptedPlanDigest != "" || v.Variants[0].Check.ReadyForSample || len(v.Variants[0].Check.HumanReviewRequired) != 1 || string(marshal(v.Variants[1])) != string(other) || string(marshal(v.Plan.Master)) != string(master) {
		t.Fatal("single edit changed master/other or retained old approval")
	}
	a = seriesTestAction(v, "variant-confirm")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.ExpectedDraftDigest = v.Variants[0].Check.PlanDigest
	r, e := f.a.Repo.ApplySeriesAdaptationAction(context.Background(), f.scope, a)
	if e != nil || r.State != "rejected" || r.Code != "SERIES_REVIEW_REQUIRED" {
		t.Fatal(r, e)
	}
	got, e := f.a.Repo.SeriesAdaptationActionReceipt(context.Background(), f.scope, v.InvocationID, a.OperationID)
	if e != nil || !reflect.DeepEqual(got, r) {
		t.Fatal("rejected original changed", e)
	}
	d.Alignment[0].Target[0].Revision = d.TargetText[0].Revision
	d.Alignment[0].Target[0].TextSHA256 = d.TargetText[0].TextSHA256
	a = seriesTestAction(v, "variant-save")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.Draft = &d
	v = seriesApplyTest(t, f, a)
	if !v.Variants[0].Check.ReadyForSample || !v.Variants[0].Check.TextMeasurementRequired {
		t.Fatal("approval pretended actual font measurement")
	}
	if f.calls.Load() != 0 {
		t.Fatal("editor dispatched")
	}
}
func TestSeriesAdaptationPGProtectionIsEnforcedAndNewMasterHeadDoesNotReplaceFrozenSource(t *testing.T) {
	f, v := seriesAdmittedFixture(t)
	ctx := context.Background()
	id := domain.ID()
	rules := []domain.SeriesProtectionV1{{ID: id, Kind: "literal-text", VariantKeys: []string{v.Variants[0].Key}, Reason: "作者明确保留名称", Literal: &domain.SeriesLiteralProtectionV1{ID: id, SourceUnitID: v.Plan.TextUnits[0].Unit.ID, Literal: "ORAFO"}}}
	v = seriesMatrixTest(t, f, v, rules)
	if _, e := f.s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1,title='新标题',properties=jsonb_set(properties,'{elements,0,text}','"新头部内容，不影响已固定原稿"') WHERE id=$1`, v.Plan.Master.Design.EntityID); e != nil {
		t.Fatal(e)
	}
	d := seriesTestDraft(v, 0)
	a := seriesTestAction(v, "variant-save")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.Draft = &d
	v = seriesApplyTest(t, f, a)
	d.TargetText[0].Text = "删除受保护名称"
	d.TargetText[0].TextSHA256 = domain.ScriptHash(d.TargetText[0].Text)
	d.TargetText[0].Revision++
	d.Board.Elements[0].Text = d.TargetText[0].Text
	d.Alignment[0].Target[0] = domain.SeriesUnitRefV1{ID: d.TargetText[0].ID, Revision: d.TargetText[0].Revision, TextSHA256: d.TargetText[0].TextSHA256}
	a = seriesTestAction(v, "variant-save")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.Draft = &d
	r, e := f.a.Repo.ApplySeriesAdaptationAction(ctx, f.scope, a)
	if e != nil || r.State != "rejected" || r.Code != "SERIES_PROTECTION_CONFLICT" {
		t.Fatal(r, e)
	}
	after, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || !reflect.DeepEqual(after, v) {
		t.Fatal("rejected edit mutated current project", e)
	}
}
func TestSeriesAdaptationPGUnknownBlocksOnlyItsVariantAndViewerGETKeepsOriginalReceipt(t *testing.T) {
	f, v := seriesAdmittedFixture(t)
	ctx := context.Background()
	v = seriesMatrixTest(t, f, v, []domain.SeriesProtectionV1{})
	if _, e := f.s.Pool.Exec(ctx, `INSERT INTO series_adaptation_generations(operation_id,invocation_id,variant_key,item_id,generation,kind,run_id,state,source_digest,pin) VALUES($1,$2,$3,$4,1,'board',$5,'unknown',$6,'{}')`, domain.ID(), v.InvocationID, v.Variants[0].Key, domain.ID(), domain.ID(), v.Plan.MasterDigest); e != nil {
		t.Fatal(e)
	}
	d := seriesTestDraft(v, 0)
	a := seriesTestAction(v, "variant-save")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.Draft = &d
	r, e := f.a.Repo.ApplySeriesAdaptationAction(ctx, f.scope, a)
	if e != nil || r.State != "rejected" || r.Code != "SERIES_ACTION_CONFLICT" {
		t.Fatal(r, e)
	}
	d = seriesTestDraft(v, 1)
	a = seriesTestAction(v, "variant-save")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[1].Revision
	a.Draft = &d
	v = seriesApplyTest(t, f, a)
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	get, e := f.a.Repo.SeriesAdaptationActionReceipt(ctx, f.scope, v.InvocationID, a.OperationID)
	if e != nil || get.State != "applied" {
		t.Fatal(get, e)
	}
	if _, e = f.a.Repo.ApplySeriesAdaptationAction(ctx, f.scope, a); e == nil {
		t.Fatal("viewer wrote")
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM series_adaptation_generations WHERE state='unknown'`).Scan(&count); e != nil || count != 1 {
		t.Fatal("unknown erased", count, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.SeriesAdaptationActionReceipt(ctx, f.scope, v.InvocationID, a.OperationID); e == nil {
		t.Fatal("revoked actor read proof")
	}
}
func TestSeriesAdaptationActionJSONRejectsMixedKindsAndPreservesFalseReview(t *testing.T) {
	a := SeriesAdaptationActionV1{SchemaVersion: 1, InvocationID: domain.ID(), OperationID: domain.ID(), BranchID: domain.ID(), ExpectedRevision: 1, MasterDigest: strings.Repeat("a", 64), Kind: "source-confirm", Confirmed: true}
	raw := marshal(a)
	var r SeriesAdaptationActionV1
	if e := json.Unmarshal(raw, &r); e != nil || !reflect.DeepEqual(a, r) {
		t.Fatal(r, e)
	}
	var mixed map[string]any
	_ = json.Unmarshal(raw, &mixed)
	mixed["matrixDigest"] = strings.Repeat("b", 64)
	if e := json.Unmarshal(marshal(mixed), &r); e == nil {
		t.Fatal("mixed branch")
	}
	delete(mixed, "matrixDigest")
	mixed["confirmed"] = false
	if e := json.Unmarshal(marshal(mixed), &r); e == nil {
		t.Fatal("unconfirmed action")
	}
}
