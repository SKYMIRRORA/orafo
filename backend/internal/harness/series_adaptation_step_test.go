package harness

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"testing"
)

func seriesConfirmedStepFixture(t *testing.T) (*promptFixture, SeriesAdaptationInvocationV1, domain.SeriesStepRequestV1) {
	t.Helper()
	f, v := seriesAdmittedFixture(t)
	v = seriesMatrixTest(t, f, v, []domain.SeriesProtectionV1{})
	d := seriesTestDraft(v, 0)
	a := seriesTestAction(v, "variant-save")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.Draft = &d
	v = seriesApplyTest(t, f, a)
	a = seriesTestAction(v, "variant-confirm")
	a.VariantKey = d.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.ExpectedDraftDigest = v.Variants[0].Check.PlanDigest
	v = seriesApplyTest(t, f, a)
	return f, v, domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: f.scope.BranchID, ExpectedRevision: v.Revision, VariantKey: v.Variants[0].Key, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].AcceptedPlanDigest, Kind: "output-create"}
}
func TestSeriesAdaptationPGOriginalOutputCommandReservedGETOnlyAndAtomicApplied(t *testing.T) {
	f, v, in := seriesConfirmedStepFixture(t)
	ctx := f.a.Repo.seriesSourceContext(context.Background())
	master := marshal(v.Plan.Master)
	other := marshal(v.Variants[1])
	plan, e := f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	again, e := f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, in)
	if e != nil || !reflect.DeepEqual(plan, again) {
		t.Fatal("read-only preview unstable", e)
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM series_adaptation_steps`).Scan(&count); e != nil || count != 0 {
		t.Fatal("preview wrote", e, count)
	}
	received, e := f.s.ReserveSeriesAdaptationStep(ctx, f.p, f.project.ID, plan)
	if e != nil || received.State != "received" {
		t.Fatal(received, e)
	}
	for i := 0; i < 2; i++ {
		got, e := f.s.SeriesAdaptationStepReceipt(ctx, f.p, f.project.ID, in.BranchID, in.InvocationID, in.OperationID)
		if e != nil || !reflect.DeepEqual(got, received) {
			t.Fatal("GET changed received", e)
		}
	}
	if _, e = f.s.Execute(ctx, f.p, plan.Command); e == nil {
		t.Fatal("ordinary command bypassed original reservation")
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, plan.Command.CommandID).Scan(&count); e != nil || count != 0 {
		t.Fatal("GET or forbidden dispatch wrote", count, e)
	}
	applied, e := f.s.ExecuteSeriesAdaptationStep(ctx, f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: plan})
	if e != nil || applied.State != "applied" || applied.Result == nil || len(applied.Result.Changes) != 2 {
		t.Fatal(applied, e)
	}
	for i := 0; i < 2; i++ {
		got, e := f.s.ExecuteSeriesAdaptationStep(ctx, f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: plan})
		if e != nil || !reflect.DeepEqual(got, applied) {
			t.Fatal("explicit same request replay changed receipt", e)
		}
	}
	fresh, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil || fresh.Revision != v.Revision+1 || fresh.Usage.Commands != 1 || string(marshal(fresh.Plan.Master)) != string(master) || string(marshal(fresh.Variants[1])) != string(other) {
		t.Fatal("revision/usage/master or other variant changed", e, fresh.Usage)
	}
	for q, want := range map[string]int{`SELECT count(*) FROM series_adaptation_steps`: 1, `SELECT count(*) FROM series_adaptation_generations`: 0, `SELECT count(*) FROM runtime_attempts`: 0} {
		if e = f.s.Pool.QueryRow(ctx, q).Scan(&count); e != nil || count != want {
			t.Fatal(q, count, e)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("local step called provider")
	}
}
func TestSeriesAdaptationPGOutputCommandConcurrencyFullPlanAndSourceGuard(t *testing.T) {
	f, v, in := seriesConfirmedStepFixture(t)
	ctx := f.a.Repo.seriesSourceContext(context.Background())
	plan, e := f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, in)
	if e != nil {
		t.Fatal(e)
	}
	forged := plan
	forged.Changes = append([]domain.Change{}, plan.Changes...)
	forged.Changes = forged.Changes[:1]
	if _, e = f.s.ExecuteSeriesAdaptationStep(ctx, f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: forged}); e == nil {
		t.Fatal("incomplete changes accepted")
	}
	bad := in
	bad.ExpectedPlanDigest = domain.ScriptHash("other plan")
	if _, e = f.s.PreviewSeriesAdaptationStep(ctx, f.p, f.project.ID, bad); e == nil {
		t.Fatal("changed accepted plan accepted")
	}
	var wg sync.WaitGroup
	receipts := make([]domain.SeriesStepReceiptV1, 4)
	errs := make([]error, 4)
	for i := range receipts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			receipts[i], errs[i] = f.s.ExecuteSeriesAdaptationStep(ctx, f.p, f.project.ID, domain.SeriesExecuteStepV1{Plan: plan})
		}(i)
	}
	wg.Wait()
	for i, r := range receipts {
		if errs[i] != nil || r.State != "applied" || !reflect.DeepEqual(r, receipts[0]) {
			t.Fatal(i, errs[i], r)
		}
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM creative_entities WHERE id=$1`, v.Plan.Variants[0].OutputEntityID).Scan(&count); e != nil || count != 1 {
		t.Fatal("duplicate output", count, e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, plan.Command.CommandID).Scan(&count); e != nil || count != 1 {
		t.Fatal("duplicate command", count, e)
	}
}
