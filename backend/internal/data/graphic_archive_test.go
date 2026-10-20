package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"sync"
	"testing"
)

func graphicArchivePrepared(s domain.Snapshot) map[string]domain.Row {
	out := map[string]domain.Row{}
	for _, a := range s.Assets {
		row := fromAPI(a)
		row["storage_key"] = "metadata-only-graphic-archive"
		out[domain.String(a, "id")] = row
	}
	return out
}

func TestGraphicClipPGHistoricalDesignImportReeditAndSecondArchive(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	cmd, in := graphicApplyFixture(t, f, graphicTranscriptFixture(t, f))
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	original := f.snapshot(t)
	_, pin := readGraphicFixture(t, f, in.ClipID)
	later := in.Document
	later.Elements = append([]domain.DesignLayerV1{}, in.Document.Elements...)
	text := "当前设计已另改，旧包装仍用原稿"
	later.Elements[0].Text = &text
	edit := envelope(f.actor, f.project, "entity.update", domain.Row{"id": in.DesignEntityID, "properties": graphicRow(later)}, []string{in.DesignEntityID}, map[string]int64{in.DesignEntityID: 1})
	if _, e := f.store.Execute(ctx, f.actor, edit); e != nil {
		t.Fatal(e)
	}
	source, audit, e := f.store.ArchiveSnapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ValidateArchiveGraph(source); e != nil {
		t.Fatal("graphic archive graph", e)
	}
	imported, e := f.store.ImportProject(ctx, f.actor, domain.ID(), Hash("graphic-historical-fixture"), "包装历史回开", source, graphicArchivePrepared(source), marshalJSON(audit))
	if e != nil {
		t.Fatal("import", e)
	}
	reopened, e := f.store.Snapshot(ctx, f.actor, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	clip := findTimelineClip(t, reopened, imported.IDMap[in.ClipID])
	g, e := domain.GraphicClipFrom(clip["graphic"])
	if e != nil {
		t.Fatal(e)
	}
	if g.Design.EntityID == imported.IDMap[in.DesignEntityID] || g.Design.Revision != 1 || *g.Design.Document.Elements[0].Text != *pin.Design.Document.Elements[0].Text {
		t.Fatal("historical design impersonated head", g)
	}
	if len(reopened.Entities) != len(source.Entities)+1 || len(imported.Warnings) == 0 {
		t.Fatal("historical materialization not explicit")
	}
	if e = ValidateGraphicSnapshot(reopened, clip); e != nil {
		t.Fatal("mapped anchor", e)
	}
	found := false
	for _, ent := range reopened.Entities {
		if domain.String(ent, "id") == imported.IDMap[in.DesignEntityID] {
			d, err := graphicArchiveDocument(ent["properties"])
			found = err == nil && *d.Elements[0].Text == text
		}
	}
	if !found {
		t.Fatal("current source design was overwritten")
	}
	change := "回开后的独立包装修改"
	doc := g.Design.Document
	doc.Elements[0].Text = &change
	payload := domain.GraphicClipApplyV1{Version: 1, ClipID: domain.String(clip, "id"), DesignEntityID: g.Design.EntityID, Title: "回开包装", TrackID: domain.String(clip, "trackId"), TitleLayerID: g.TitleLayerID, SubtitleLayerID: g.SubtitleLayerID, Document: doc, Timing: g.Timing, Anchor: g.Anchor}
	c := envelope(f.actor, imported.Project, domain.GraphicClipApplyCommandV1, graphicRow(payload), []string{g.Design.EntityID}, map[string]int64{payload.ClipID: 1, g.Design.EntityID: 1, imported.Project.TimelineID: 1})
	c.Scope.UsageIDs = []string{payload.ClipID}
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, c); e != nil {
		t.Fatal("reedit", e)
	}
	next, audit, e := f.store.ArchiveSnapshot(ctx, f.actor, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	twice, e := f.store.ImportProject(ctx, f.actor, domain.ID(), Hash("graphic-second-fixture"), "再次回开", next, graphicArchivePrepared(next), marshalJSON(audit))
	if e != nil {
		t.Fatal(e)
	}
	final, e := f.store.Snapshot(ctx, f.actor, twice.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if len(final.Entities) != len(next.Entities) {
		t.Fatal("reimport multiplied matching current design")
	}
	finalClip := findTimelineClip(t, final, twice.IDMap[payload.ClipID])
	if e = ValidateGraphicSnapshot(final, finalClip); e != nil {
		t.Fatal(e)
	}
	fg, _ := domain.GraphicClipFrom(finalClip["graphic"])
	if *fg.Design.Document.Elements[0].Text != change {
		t.Fatal("reedit lost")
	}
	_, still := readGraphicFixture(t, f, in.ClipID)
	if still.Design.DocumentDigest != pin.Design.DocumentDigest {
		t.Fatal("source clip mutated")
	}
	if len(original.Clips) != len(source.Clips) {
		t.Fatal("unexpected source usage change")
	}
}

func TestGraphicClipPGOrphanArchiveRetainsOriginalPosition(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	anchor := graphicTranscriptFixture(t, f)
	c, in := graphicApplyFixture(t, f, anchor)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	f.execute(t, domain.Row{"operation": "delete", "usageId": anchor.Source.UsageID})
	source, _, e := f.store.ArchiveSnapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	original, _ := domain.GraphicClipFrom(findTimelineClip(t, source, in.ClipID)["graphic"])
	if original.Resolution.State != "orphaned" {
		t.Fatal(original.Resolution)
	}
	imported, e := f.store.ImportProject(ctx, f.actor, domain.ID(), Hash("graphic-orphan-fixture"), "保留失去目标的包装", source, graphicArchivePrepared(source), json.RawMessage(`{}`))
	if e != nil {
		t.Fatal(e)
	}
	next, e := f.store.Snapshot(ctx, f.actor, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	row := findTimelineClip(t, next, imported.IDMap[in.ClipID])
	g, e := domain.GraphicClipFrom(row["graphic"])
	if e != nil {
		t.Fatal(e)
	}
	if g.Anchor.Source == nil || g.Resolution.State != "orphaned" || g.Resolution.StartTick != original.Resolution.StartTick || g.Anchor.Source.UsageID != original.Anchor.Source.UsageID {
		t.Fatal("orphan changed target or silently became absolute", g)
	}
	if ValidateGraphicSnapshot(next, row) == nil {
		t.Fatal("orphan became renderable without author review")
	}
}

func TestGraphicV6PGRejectionIdentityExcludesLegacyAndV5Race(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	r := RenderRequestIdentity{BranchID: f.project.BranchID, Mode: "final", Width: 160, Height: 160, ExpectedPlanDigest: Hash("graphic-plan")}
	id := domain.ID()
	if _, e := f.store.RejectRenderPlanV6(ctx, f.actor, f.project.ID, id, r, domain.E("render_plan_changed", "changed")); errorCode(e) != "render_plan_rejected" {
		t.Fatal(e)
	}
	for _, version := range []int{2, 3, 4, 5} {
		var e error
		switch version {
		case 2:
			_, e = f.store.FindRenderRequest(ctx, f.actor, f.project.ID, id, r)
		case 3:
			_, e = f.store.FindRenderRequestV3(ctx, f.actor, f.project.ID, id, r)
		case 4:
			_, e = f.store.FindRenderRequestV4(ctx, f.actor, f.project.ID, id, r)
		case 5:
			_, e = f.store.FindRenderRequestV5(ctx, f.actor, f.project.ID, id, r)
		}
		if errorCode(e) != "idempotency_conflict" {
			t.Fatalf("v%d crossed rejection %v", version, e)
		}
	}
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO media_exports(id,workspace_id,project_id,actor_id,request_hash,snapshot,options,state) VALUES($1,$2,$3,$4,$5,'{}','{}','queued')`, id, f.actor.WorkspaceID, f.project.ID, f.actor.UserID, Hash("legacy")); e == nil {
		t.Fatal("DB admitted legacy after V6 rejection")
	}
	race := domain.ID()
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for _, version := range []int{5, 6} {
		wg.Add(1)
		go func(v int) {
			defer wg.Done()
			var e error
			if v == 5 {
				_, e = f.store.RejectRenderPlanV5(ctx, f.actor, f.project.ID, race, r, domain.E("render_plan_changed", "changed"))
			} else {
				_, e = f.store.RejectRenderPlanV6(ctx, f.actor, f.project.ID, race, r, domain.E("render_plan_changed", "changed"))
			}
			errs <- e
		}(version)
	}
	wg.Wait()
	close(errs)
	rejected, conflicts := 0, 0
	for e := range errs {
		switch errorCode(e) {
		case "render_plan_rejected":
			rejected++
		case "idempotency_conflict":
			conflicts++
		default:
			t.Fatal(e)
		}
	}
	var n int
	if e := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM render_plan_v5_admissions WHERE id=$1)+(SELECT count(*) FROM render_plan_v6_admissions WHERE id=$1)`, race).Scan(&n); e != nil || n != 1 || rejected != 1 || conflicts != 1 {
		t.Fatal("ambiguous cross-version identity", e, n, rejected, conflicts)
	}
}
