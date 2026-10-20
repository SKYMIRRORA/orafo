package data

import (
	"context"
	"encoding/json"
	"testing"

	"orafo/internal/domain"
)

func graphicDocumentFixture() domain.DesignDocumentV1 {
	title, subtitle, color, font := "观察这一变化", "实验片段", "#ffffff", "Microsoft YaHei"
	size1, size2 := float64(48), float64(28)
	return domain.DesignDocumentV1{Width: 1280, Height: 720, Background: "transparent", Elements: []domain.DesignLayerV1{
		{ID: "title", Type: "text", X: 70, Y: 500, Width: 1100, Height: 90, Opacity: 1, Text: &title, Color: &color, FontFamily: &font, FontSize: &size1},
		{ID: "subtitle", Type: "text", X: 70, Y: 600, Width: 1100, Height: 60, Opacity: 1, Text: &subtitle, Color: &color, FontFamily: &font, FontSize: &size2},
	}}
}
func graphicApplyFixture(t *testing.T, f timelineFixture, a domain.GraphicAnchorV1) (domain.Command, domain.GraphicClipApplyV1) {
	t.Helper()
	snap := f.snapshot(t)
	in := domain.GraphicClipApplyV1{Version: 1, ClipID: domain.ID(), DesignEntityID: domain.ID(), Title: "动态包装", TrackID: f.track, TitleLayerID: "title", SubtitleLayerID: "subtitle", Document: graphicDocumentFixture(), Timing: domain.GraphicTimingV1{Version: 1, Timebase: 1000, DurationTick: 6000, EntryTick: 400, ExitTick: 300, MinimumHoldTick: 1000}, Anchor: a}
	raw, _ := json.Marshal(in)
	c := envelope(f.actor, f.project, domain.GraphicClipApplyCommandV1, domain.DecodeRow(json.RawMessage(raw)), []string{in.DesignEntityID}, map[string]int64{in.ClipID: 0, in.DesignEntityID: 0, f.project.TimelineID: int64(domain.Number(snap.Timeline, "revision"))})
	c.Scope.UsageIDs = []string{in.ClipID}
	return c, in
}
func readGraphicFixture(t *testing.T, f timelineFixture, id string) (domain.Row, *domain.GraphicClipV1) {
	t.Helper()
	row := findTimelineClip(t, f.snapshot(t), id)
	g, e := domain.GraphicClipFrom(row["graphic"])
	if e != nil || g == nil {
		t.Fatalf("graphic %v %+v", e, row)
	}
	return row, g
}
func TestGraphicClipPGAtomicCreateReplayReceiptAndIndependentDesign(t *testing.T) {
	legacy := domain.Row{"id": "existing", "picture_motion": nil, "audio_fades": nil, "visual": nil}
	before := marshalJSON(API(legacy))
	legacy["graphic"] = nil
	if !sameTextRevisionJSON(before, marshalJSON(API(legacy))) {
		t.Fatal("077 NULL column changed old public clip representation")
	}

	f := newTimelineFixture(t)
	ctx := context.Background()
	cmd, in := graphicApplyFixture(t, f, domain.GraphicAnchorV1{Absolute: &domain.GraphicAbsoluteAnchorV1{Kind: "absolute", StartTick: 1000}})
	if _, e := f.store.Execute(ctx, f.actor, cmd); errorCode(e) != "lease_required" {
		t.Fatalf("missing lease: %v", e)
	}
	result, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd)
	if e != nil {
		t.Fatal(e)
	}
	if len(result.Changes) != 3 {
		t.Fatalf("atomic design/card/clip: %+v", result.Changes)
	}
	row, g := readGraphicFixture(t, f, in.ClipID)
	if row["kind"] != "graphic" || domain.Number(row, "revision") != 1 || g.Design.EntityID != in.DesignEntityID || g.Design.Revision != 1 {
		t.Fatalf("new reference %+v %+v", row, g)
	}
	if replay, e := f.store.Execute(ctx, f.actor, cmd); e != nil || !replay.Replayed {
		t.Fatalf("replay %v", e)
	}
	r, e := f.store.CommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, cmd.CommandID)
	if e != nil || r.State != "accepted" || r.Request == nil || r.Request.Type != domain.GraphicClipApplyCommandV1 {
		t.Fatalf("original receipt %+v %v", r, e)
	}
	other := f.actor
	other.UserID = domain.ID()
	if _, e = f.store.CommandReceipt(ctx, other, f.project.ID, f.project.BranchID, cmd.CommandID); e == nil {
		t.Fatal("foreign actor received receipt")
	}
	// Changing the current design through its original editor does not silently
	// rebind this clip's immutable document snapshot.
	board := graphicDocumentFixture()
	changed := "后续设计草稿"
	board.Elements[0].Text = &changed
	c := envelope(f.actor, f.project, "entity.update", domain.Row{"id": in.DesignEntityID, "properties": graphicRow(board)}, []string{in.DesignEntityID}, map[string]int64{in.DesignEntityID: 1})
	if _, e = f.store.Execute(ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	_, pinned := readGraphicFixture(t, f, in.ClipID)
	if pinned.Design.DocumentDigest != g.Design.DocumentDigest || *pinned.Design.Document.Elements[0].Text != *g.Design.Document.Elements[0].Text {
		t.Fatal("silently followed current design")
	}
}
func graphicTranscriptFixture(t *testing.T, f timelineFixture) domain.GraphicAnchorV1 {
	t.Helper()
	snap := f.snapshot(t)
	var asset string
	for _, take := range snap.Takes {
		if domain.String(take, "id") == f.take {
			asset = domain.String(take, "assetId")
		}
	}
	source := domain.TranscriptSource{EntityID: f.entity, EntityRevision: 1, TakeID: f.take, TakeRevision: 1, AssetID: asset, SHA256: "0000000000000000000000000000000000000000000000000000000000000000", Name: "fixture", MIME: "video/mp4", DurationTick: 12000, StartTick: 0, EndTick: 12000, Timebase: 1000}
	id, segment := domain.ID(), domain.ID()
	doc := domain.TranscriptDocument{SchemaVersion: 1, Language: "zh", Granularity: "sentence", Segments: []domain.TranscriptSegment{{ID: segment, SpeakerID: "speaker-1", StartTick: 1000, EndTick: 1800, Text: "观察这一变化", Alignment: "provider"}}, Speakers: []domain.TranscriptSpeaker{{ID: "speaker-1", Label: "测试旁白"}}}
	if err := validateTranscript(doc, source); err != nil {
		t.Fatalf("graphic source fixture must satisfy the original transcript contract: %v", err)
	}
	if _, e := f.store.Pool.Exec(context.Background(), `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document) VALUES($1,$2,$3,$4,$5,$6)`, id, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, sqlValue(graphicRow(source)), sqlValue(graphicRow(doc))); e != nil {
		t.Fatal(e)
	}
	return domain.GraphicAnchorV1{Source: &domain.GraphicSourceAnchorV1{Kind: "transcript-segment-usage", TranscriptID: id, TranscriptRevision: 1, SegmentID: segment, SegmentText: doc.Segments[0].Text, SourceStartTick: 1000, SourceEndTick: 1800, TakeID: f.take, AssetID: asset, AssetSHA256: source.SHA256, UsageID: f.b, UsageRevision: 1, OffsetTick: 0, LastResolvedStartTick: 7000}}
}
func TestGraphicClipPGExactSecondUsageMoveOrphanAndExplicitFreeze(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	anchor := graphicTranscriptFixture(t, f)
	cmd, in := graphicApplyFixture(t, f, anchor)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	fixedCmd, fixedInput := graphicApplyFixture(t, f, domain.GraphicAnchorV1{Absolute: &domain.GraphicAbsoluteAnchorV1{Kind: "absolute", StartTick: 7000}})
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, fixedCmd); e != nil {
		t.Fatal(e)
	}
	f.execute(t, domain.Row{"operation": "move", "usageId": f.b, "startTick": 8000})
	_, g := readGraphicFixture(t, f, in.ClipID)
	_, fixed := readGraphicFixture(t, f, fixedInput.ClipID)
	if g.Resolution.StartTick != 9000 || g.Anchor.Source.UsageID != f.b || fixed.Resolution.StartTick != 7000 {
		t.Fatalf("usage move %+v fixed %+v", g, fixed)
	}
	f.execute(t, domain.Row{"operation": "delete", "usageId": f.b})
	row, g := readGraphicFixture(t, f, in.ClipID)
	if g.Resolution.State != "orphaned" || g.Resolution.StartTick != 9000 || g.Anchor.Source == nil {
		t.Fatal("deletion rebound or moved graphic")
	}
	freeze, e := domain.FreezeGraphicAnchorV1(g.Anchor, g.Resolution)
	if e != nil {
		t.Fatal(e)
	}
	in.Anchor = freeze
	snap := f.snapshot(t)
	raw, _ := json.Marshal(in)
	c := envelope(f.actor, f.project, domain.GraphicClipApplyCommandV1, domain.DecodeRow(json.RawMessage(raw)), []string{in.DesignEntityID}, map[string]int64{in.ClipID: int64(domain.Number(row, "revision")), in.DesignEntityID: g.Design.Revision, f.project.TimelineID: int64(domain.Number(snap.Timeline, "revision"))})
	c.Scope.UsageIDs = []string{in.ClipID}
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	_, g = readGraphicFixture(t, f, in.ClipID)
	if g.Anchor.Absolute == nil || g.Anchor.Absolute.PreviousSource == nil || g.Resolution.StartTick != 9000 {
		t.Fatal("explicit freeze lost proof")
	}
}
func TestGraphicClipPGSourceCorrectionMarksOnlyDependentGraphicWithoutLease(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	anchor := graphicTranscriptFixture(t, f)
	cmd, in := graphicApplyFixture(t, f, anchor)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	changed := "修订后的原话"
	correction := envelope(f.actor, f.project, "transcript.correct", domain.Row{"id": anchor.Source.TranscriptID, "patches": []domain.TranscriptSegmentPatch{{ID: anchor.Source.SegmentID, Text: &changed}}, "reason": "人工修订"}, []string{f.entity}, map[string]int64{anchor.Source.TranscriptID: 1})
	if _, e := f.store.Execute(ctx, f.actor, correction); e != nil {
		t.Fatalf("review-only invalidation should not seize timeline: %v", e)
	}
	_, g := readGraphicFixture(t, f, in.ClipID)
	if g.Resolution.State != "needs-review" || g.Resolution.StartTick != 7000 || g.Anchor.Source.SegmentText == changed {
		t.Fatal("correction silently rebound the graphic")
	}
	// A forged refreshed text/revision alone cannot claim that the original
	// transcript's timing has been reviewed. Use the original review command.
	fresh := *anchor.Source
	fresh.TranscriptRevision, fresh.SegmentText = 2, changed
	attempt, _ := graphicApplyFixture(t, f, domain.GraphicAnchorV1{Source: &fresh})
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, attempt); errorCode(e) != "graphic_anchor_review_required" {
		t.Fatalf("unreviewed corrected transcript bypassed binding guard: %v", e)
	}
	confirm := envelope(f.actor, f.project, "transcript.correct", domain.Row{"id": anchor.Source.TranscriptID, "patches": []domain.TranscriptSegmentPatch{{ID: anchor.Source.SegmentID, ConfirmTiming: true}}, "reason": "测试原转录时点核对"}, []string{f.entity}, map[string]int64{anchor.Source.TranscriptID: 2})
	if _, e := f.store.Execute(ctx, f.actor, confirm); e != nil {
		t.Fatal(e)
	}
	fresh.TranscriptRevision = 3
	accepted, _ := graphicApplyFixture(t, f, domain.GraphicAnchorV1{Source: &fresh})
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, accepted); e != nil {
		t.Fatalf("explicitly reviewed original transcript cannot bind: %v", e)
	}
}
