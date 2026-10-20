package harness

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
	"time"
)

func TestSeriesHistoryPGScopedPagesAndPinnedOriginalIndex(t *testing.T) {
	f, v := seriesAdmittedFixture(t)
	ctx := context.Background()
	in := v.Admission.Request.Request
	for n := 0; n < 3; n++ {
		in.InvocationID = domain.ID()
		p, e := f.a.Repo.PreviewSeriesAdaptationInvocation(ctx, f.scope, in, f.a.Gateway)
		if e != nil {
			t.Fatal(e)
		}
		got, e := f.a.Repo.CreateSeriesAdaptationInvocation(ctx, f.scope, CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, f.a.Gateway)
		if e != nil || got.State != "accepted" {
			t.Fatal(got, e)
		}
	}
	if _, e := f.s.Pool.Exec(ctx, `UPDATE series_adaptation_invocations SET created_at=$1`, time.Date(2026, 10, 8, 0, 0, 0, 0, time.UTC)); e != nil {
		t.Fatal(e)
	}
	first, e := f.a.Repo.SeriesAdaptationHistory(ctx, f.scope, "", 2)
	if e != nil || len(first.Items) != 2 || first.NextCursor == "" {
		t.Fatal(first, e)
	}
	next, e := f.a.Repo.SeriesAdaptationHistory(ctx, f.scope, first.NextCursor, 2)
	if e != nil || len(next.Items) != 2 || next.NextCursor != "" {
		t.Fatal(next, e)
	}
	seen := map[string]bool{}
	for _, i := range append(first.Items, next.Items...) {
		if seen[i.InvocationID] || i.TotalVariants != 2 || i.AdoptedVariants != 0 || i.HasCompletePackage || !i.IsOriginalActor || i.SkillRef != in.SkillRef {
			t.Fatal(i)
		}
		seen[i.InvocationID] = true
	}
	other := f.scope
	other.BranchID = domain.ID()
	if _, e = f.a.Repo.SeriesAdaptationHistory(ctx, other, first.NextCursor, 2); e == nil {
		t.Fatal("history cursor crossed branch")
	}
	v = seriesApplyTest(t, f, seriesTestAction(v, "source-confirm"))
	index, e := f.a.Repo.SeriesAdaptationHistoryRecords(ctx, f.scope, v.InvocationID, "", "", 1)
	if e != nil || len(index.Records) != 1 || index.NextCursor == "" || !domain.ValidSHA256(index.RecordsDigest) {
		t.Fatal(index, e)
	}
	rest, e := f.a.Repo.SeriesAdaptationHistoryRecords(ctx, f.scope, v.InvocationID, index.NextCursor, index.RecordsDigest, 1)
	if e != nil || len(rest.Records) != 1 || rest.NextCursor != "" {
		t.Fatal(rest, e)
	}
	if _, e = f.a.Repo.SeriesAdaptationHistoryRecords(ctx, f.scope, v.InvocationID, index.NextCursor, "", 1); e == nil {
		t.Fatal("unfrozen continuation accepted")
	}
	raw, _ := json.Marshal(first)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	if m["canonicalRequest"] != nil || m["request"] != nil {
		t.Fatal("history exposed actor proofs")
	}
	stopped := seriesControlTest(t, f, v.InvocationID, "pause", "")
	if stopped.State != "applied" {
		t.Fatal(stopped)
	}
	if _, e = f.a.Repo.SeriesAdaptationHistoryRecords(ctx, f.scope, v.InvocationID, index.NextCursor, index.RecordsDigest, 1); e == nil {
		t.Fatal("mixed proof set accepted")
	}
	current, e := f.a.Repo.SeriesAdaptationHistoryRecords(ctx, f.scope, v.InvocationID, "", "", 50)
	if e != nil || len(current.Records) != 3 || current.RecordsDigest == index.RecordsDigest {
		t.Fatal(current, e)
	}
	for _, r := range current.Records {
		if r.Kind == "control" {
			got, e := f.a.Repo.SeriesControlReceipt(ctx, f.scope, v.InvocationID, r.ID)
			if e != nil || !reflect.DeepEqual(got, stopped) || r.RequestHash != got.RequestHash {
				t.Fatal("indexed original full proof differs", e)
			}
			seriesSpeechWire(t, "history-control", got)
		}
	}
	projection, e := f.a.Repo.SeriesAdaptationInvocation(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	admission, e := f.a.Repo.SeriesAdaptationAdmission(ctx, f.scope, v.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	action, e := f.a.Repo.SeriesAdaptationActionReceipt(ctx, f.scope, v.InvocationID, index.Records[0].ID)
	if e != nil {
		t.Fatal(e)
	}
	seriesSpeechWire(t, "history-page", first)
	seriesSpeechWire(t, "history-next", next)
	seriesSpeechWire(t, "history-index", current)
	seriesSpeechWire(t, "history-projection", projection)
	seriesSpeechWire(t, "history-admission", admission)
	seriesSpeechWire(t, "history-action", action)
	if f.calls.Load() != 0 {
		t.Fatal("history dispatched provider")
	}
}
func TestSeriesHistoryPGCollaboratorAndRevocation(t *testing.T) {
	f, v := seriesAdmittedFixture(t)
	ctx := context.Background()
	if e := f.s.GrantTier(ctx, f.p.WorkspaceID, "yuhua"); e != nil {
		t.Fatal(e)
	}
	inv, e := f.s.CreateInvitation(ctx, f.p, "viewer", 1)
	if e != nil {
		t.Fatal(e)
	}
	viewer, e := f.s.AcceptInvitation(ctx, domain.String(inv, "token"), "series-viewer-"+domain.ID()[:8], "synthetic-viewer-password")
	if e != nil {
		t.Fatal(e)
	}
	scope := f.scope
	scope.ActorID = viewer.Principal.UserID
	page, e := f.a.Repo.SeriesAdaptationHistory(ctx, scope, "", 20)
	if e != nil || len(page.Items) != 1 || page.Items[0].IsOriginalActor {
		t.Fatal(page, e)
	}
	projection, e := f.a.Repo.SeriesAdaptationInvocation(ctx, scope, v.InvocationID)
	if e != nil || projection.Admission != nil || !projection.ReadOnly {
		t.Fatal("collaborator proof leaked", e)
	}
	if _, e = f.a.Repo.SeriesAdaptationHistoryRecords(ctx, scope, v.InvocationID, "", "", 20); e == nil {
		t.Fatal("foreign actor read canonical index")
	}
	seriesSpeechWire(t, "viewer-history", page)
	seriesSpeechWire(t, "viewer-projection", projection)
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, scope.ActorID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.SeriesAdaptationHistory(ctx, scope, "", 20); e == nil {
		t.Fatal("revoked actor read history")
	}
	if _, e = f.a.Repo.SeriesAdaptationHistoryRecords(ctx, scope, v.InvocationID, "", "", 20); e == nil {
		t.Fatal("revoked actor read index")
	}
	if f.calls.Load() != 0 {
		t.Fatal("read dispatched")
	}
}
