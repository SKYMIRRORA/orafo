package harness

import (
	"context"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestResearchMethodHistoryPGStablePagesOriginalActorAndNoWrites(t *testing.T) {
	f, in := researchAdmissionFixture(t)
	ctx := context.Background()
	ids := map[string]bool{}
	for i := 0; i < 4; i++ {
		in.InvocationID = domain.ID()
		researchAdmit(t, f, in)
		ids[in.InvocationID] = true
	}
	// A permanently rejected original request remains discoverable too.
	in.InvocationID = domain.ID()
	p, e := f.a.Repo.PreviewResearchMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	in.Input.Goal += " revised after preview"
	reject, e := f.a.Repo.CreateResearchMethodInvocation(ctx, f.scope, CreateResearchMethodInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway)
	if e != nil || reject.State != "rejected" {
		t.Fatal(e, reject)
	}
	ids[in.InvocationID] = true
	first, e := f.a.Repo.ResearchMethodHistory(ctx, f.scope, 2, "")
	if e != nil || len(first.Items) != 2 || first.NextCursor == "" {
		t.Fatal(e, first)
	}
	// A later admitted request cannot shift this page boundary or appear midway.
	in.InvocationID = domain.ID()
	researchAdmit(t, f, in)
	late := in.InvocationID
	before := researchAdmissionTableHashes(t, f)
	seen := map[string]bool{}
	page := first
	for {
		for _, item := range page.Items {
			if seen[item.InvocationID] || !ids[item.InvocationID] || item.InvocationID == late {
				t.Fatal("duplicate or newer record crossed stable page", item)
			}
			seen[item.InvocationID] = true
		}
		if page.NextCursor == "" {
			break
		}
		page, e = f.a.Repo.ResearchMethodHistory(ctx, f.scope, 2, page.NextCursor)
		if e != nil {
			t.Fatal(e)
		}
	}
	if !reflect.DeepEqual(ids, seen) {
		t.Fatal("history omitted original requests", ids, seen)
	}
	latest, e := f.a.Repo.ResearchMethodHistory(ctx, f.scope, 1, "")
	if e != nil || len(latest.Items) != 1 || latest.Items[0].InvocationID != late {
		t.Fatal(e, latest)
	}
	other := f.scope
	other.BranchID = domain.ID()
	if _, e = f.a.Repo.ResearchMethodHistory(ctx, other, 2, first.NextCursor); e == nil {
		t.Fatal("cross-branch cursor accepted")
	}
	other = f.scope
	other.ActorID = domain.ID()
	if _, e = f.a.Repo.ResearchMethodHistory(ctx, other, 2, first.NextCursor); e == nil {
		t.Fatal("cross-actor cursor accepted")
	}
	for _, cursor := range []string{"not-a-cursor", first.NextCursor + "x"} {
		if _, e = f.a.Repo.ResearchMethodHistory(ctx, f.scope, 2, cursor); e == nil {
			t.Fatal("invalid cursor accepted")
		}
	}
	if !reflect.DeepEqual(before, researchAdmissionTableHashes(t, f)) || f.calls.Load() != 0 {
		t.Fatal("history made a mutation/provider call")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.ResearchMethodHistory(ctx, f.scope, 2, first.NextCursor); e == nil {
		t.Fatal("revoked author read old history")
	}
}

func TestResearchMethodHistoryPGIndexRestorationVersionAndOriginalReceipts(t *testing.T) {
	f, in := researchAdmissionFixture(t)
	ctx := context.Background()
	model := researchQueuedModel(t, f, in)
	originalPause := researchControlInput(t, f, in, "pause")
	pause, e := f.svc.ControlResearchMethod(ctx, f.scope, originalPause)
	if e != nil || pause.State != "applied" {
		t.Fatal(e, pause)
	}
	resumeInput := researchControlInput(t, f, in, "resume")
	resume, e := f.svc.ControlResearchMethod(ctx, f.scope, resumeInput)
	if e != nil || resume.State != "applied" {
		t.Fatal(e, resume)
	}
	before := researchAdmissionTableHashes(t, f)
	index, e := f.a.Repo.ResearchMethodRecordIndex(ctx, f.scope, in.InvocationID, 1, 0, "")
	if e != nil || len(index.Items) != 1 || index.NextCursor == "" {
		t.Fatal(e, index)
	}
	revision := index.RecordsRevision
	seen := map[string]bool{}
	for {
		for _, item := range index.Items {
			if seen[item.MessageID] {
				t.Fatal("duplicate index record")
			}
			seen[item.MessageID] = true
			switch item.Kind {
			case "model.create":
				v, e := f.a.Repo.ResearchMethodModelReceipt(ctx, f.scope, in.InvocationID, item.MessageID)
				if e != nil || v.RequestHash != item.RequestHash || v.State != item.State || item.RunID != model.RunID {
					t.Fatal("model recovery proof", e, v, item)
				}
			case "control.pause", "control.resume":
				v, e := f.a.Repo.ResearchMethodControlReceipt(ctx, f.scope, in.InvocationID, item.MessageID)
				if e != nil || v.RequestHash != item.RequestHash || v.State != item.State {
					t.Fatal("control recovery proof", e, v, item)
				}
			default:
				t.Fatal("unexpected kind", item.Kind)
			}
		}
		if index.NextCursor == "" {
			break
		}
		index, e = f.a.Repo.ResearchMethodRecordIndex(ctx, f.scope, in.InvocationID, 1, revision, index.NextCursor)
		if e != nil {
			t.Fatal(e)
		}
	}
	if len(seen) != 3 {
		t.Fatal("incomplete original operation index", seen)
	}
	projection, e := f.a.Repo.ResearchMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || projection.Record.RecordsRevision != revision || len(projection.Generations) != 1 || projection.Generations[0].RunID != model.RunID {
		t.Fatal(e, projection)
	}
	if _, e = f.a.Repo.ResearchMethodRecordIndex(ctx, f.scope, in.InvocationID, 1, revision, ""); e != nil {
		t.Fatal("final same-version proof", e)
	}
	if !reflect.DeepEqual(before, researchAdmissionTableHashes(t, f)) || f.calls.Load() != 0 {
		t.Fatal("restoration wrote data or dispatched")
	}
	// A concurrent operation after projection must invalidate the final index check.
	again := researchControlInput(t, f, in, "pause")
	v, e := f.svc.ControlResearchMethod(ctx, f.scope, again)
	if e != nil || v.State != "applied" {
		t.Fatal(e, v)
	}
	if _, e = f.a.Repo.ResearchMethodRecordIndex(ctx, f.scope, in.InvocationID, 1, revision, ""); e == nil {
		t.Fatal("stale restoration index accepted")
	}
	other := f.scope
	other.ActorID = domain.ID()
	if _, e = f.a.Repo.ResearchMethodRecordIndex(ctx, other, in.InvocationID, 1, 0, ""); e == nil {
		t.Fatal("another actor restored operations")
	}
	if _, e = f.a.Repo.ResearchMethodInvocation(ctx, other, in.InvocationID); e == nil {
		t.Fatal("another actor read original body")
	}
}
