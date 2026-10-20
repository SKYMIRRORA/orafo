package harness

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"testing"
)

func TestLongVideoPGCoverMaterialBindsOriginalAdoptionCurrentUsageAndIndependentBranch(t *testing.T) {
	v := newLongVideoFixture(t)
	plan := longVideoAdoptFixture(t, v)
	f, ctx := v.f, v.ctx
	for _, output := range plan.LongVideo.Outputs {
		tx, e := f.s.Pool.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		material, e := data.ResolveLongVideoVariantTx(ctx, tx, f.p, f.project.ID, f.scope.BranchID, v.input.InvocationID, output.BranchID, true)
		if e != nil {
			tx.Rollback(ctx)
			t.Fatal(e)
		}
		if material.AdoptionDigest != plan.Digest || material.Output.BranchID != output.BranchID || material.Snapshot.Project.TimelineID != output.TimelineID || material.Source.Proof.Width != 320 {
			t.Fatal("cover original material changed")
		}
		clip, _, start, end, e := data.LongVideoCoverUsage(material, output.UsageIDs[1], output.CoverSourceTick)
		if e != nil || domain.String(clip, "id") != output.UsageIDs[1] || start != 4000 || end != 6000 {
			t.Fatal("cover lost exact current cut", e, start, end)
		}
		if _, _, _, _, e = data.LongVideoCoverUsage(material, output.UsageIDs[0], output.CoverSourceTick); e == nil {
			t.Fatal("borrowed a cover time outside chosen actual cut")
		}
		other := plan.LongVideo.Outputs[0]
		if other.BranchID == output.BranchID {
			other = plan.LongVideo.Outputs[1]
		}
		if _, _, _, _, e = data.LongVideoCoverUsage(material, other.UsageIDs[1], output.CoverSourceTick); e == nil {
			t.Fatal("borrowed another independent branch cut")
		}
		longVideoWire(t, "material-"+output.Format, material)
		if e = tx.Rollback(ctx); e != nil {
			t.Fatal(e)
		}
	}
	tx, e := f.s.Pool.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	if _, e = data.ResolveLongVideoVariantTx(ctx, tx, f.p, f.project.ID, f.scope.BranchID, v.input.InvocationID, f.scope.BranchID, true); e == nil {
		t.Fatal("original branch treated as an adopted short")
	}
}
