package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func rateCommand(t *testing.T, f timelineFixture, usage string, n, d int) domain.Command {
	t.Helper()
	snap := f.snapshot(t)
	clip := findTimelineClip(t, snap, usage)
	revs := map[string]int64{usage: int64(domain.Number(clip, "revision"))}
	for _, c := range snap.Captions {
		if asRow(c["sourceAnchor"])["usageId"] == usage {
			revs[domain.String(c, "id")] = int64(domain.Number(c, "revision"))
		}
	}
	c := envelope(f.actor, f.project, "clip.rate.set", domain.Row{"usageId": usage, "playbackRate": domain.Row{"numerator": n, "denominator": d}}, []string{domain.String(clip, "entityId")}, revs)
	c.Scope.UsageIDs = []string{usage}
	return c
}
func executeRate(t *testing.T, f timelineFixture, c domain.Command) domain.Result {
	t.Helper()
	r, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, c)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func rejectRate(t *testing.T, f timelineFixture, c domain.Command, code string) {
	t.Helper()
	before := visualSnapshotBytes(t, f)
	_, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, c)
	if errorCode(e) != code {
		t.Fatalf("want %s got %v", code, e)
	}
	if !reflect.DeepEqual(before, visualSnapshotBytes(t, f)) {
		t.Fatal("rejection mutated project")
	}
}
func rateUndo(f timelineFixture, id string) domain.Command {
	c := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": id}, []string{f.entity}, nil)
	c.Scope.UsageIDs = []string{f.a}
	return c
}

func TestClipRatePreservesSourceUsageVisualReplayReceiptAndUndo(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	v := domain.DefaultClipVisual()
	v.ScaleBP = 8000
	setTestClipVisual(t, f, f.a, v)
	before := f.snapshot(t)
	c := rateCommand(t, f, f.a, 200, 100)
	r := executeRate(t, f, c)
	if len(r.Changes) != 1 || !reflect.DeepEqual(r.Changes[0].Fields, []string{"duration_tick", "playback_rate"}) {
		t.Fatal("unexpected writes", r.Changes)
	}
	after := f.snapshot(t)
	got := findTimelineClip(t, after, f.a)
	if domain.Number(got, "durationTick") != 2000 || !reflect.DeepEqual(got["playbackRate"], map[string]any{"numerator": float64(2), "denominator": float64(1)}) {
		t.Fatal(got)
	}
	for _, key := range []string{"startTick", "sourceInTick", "takeId", "trackId", "volume", "visual"} {
		if !reflect.DeepEqual(got[key], findTimelineClip(t, before, f.a)[key]) {
			t.Fatal("changed unrelated", key)
		}
	}
	if !reflect.DeepEqual(before.Assets, after.Assets) || !reflect.DeepEqual(before.Takes, after.Takes) || !reflect.DeepEqual(findTimelineClip(t, before, f.b), findTimelineClip(t, after, f.b)) {
		t.Fatal("modified other usage/original")
	}
	replay := executeRate(t, f, c)
	if !replay.Replayed || replay.ProjectRevision != r.ProjectRevision {
		t.Fatal("lost original command identity")
	}
	receipt, e := f.store.ClipRateCommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, f.a, c.CommandID)
	if e != nil || receipt["durationTick"] != int64(2000) || receipt["playbackRate"] != (domain.ClipRate{Numerator: 2, Denominator: 1}) {
		t.Fatal(receipt, e)
	}
	input := f.clip(f.a, 0, 1000, 2000)
	input["playbackRate"] = domain.Row{"numerator": 2, "denominator": 1}
	input["volume"] = 0.4
	executeRate(t, f, envelope(f.actor, f.project, "clip.upsert", input, []string{f.entity}, map[string]int64{f.a: 3}))
	executeRate(t, f, rateUndo(f, c.CommandID))
	restored := findTimelineClip(t, f.snapshot(t), f.a)
	if domain.Number(restored, "durationTick") != 4000 || domain.Number(restored, "volume") != 0.4 {
		t.Fatal("undo lost original duration or later volume", restored)
	}
	assertVisual(t, restored, &v)
	// Receipt remains the original committed result after undo and deletion.
	snap := f.snapshot(t)
	del := envelope(f.actor, f.project, "clip.delete", domain.Row{"id": f.a}, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(findTimelineClip(t, snap, f.a), "revision"))})
	executeRate(t, f, del)
	if _, e = f.store.ClipRateCommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, f.a, c.CommandID); e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		actor             Principal
		branch, usage, id string
	}{{f.actor, domain.ID(), f.a, c.CommandID}, {f.actor, f.project.BranchID, f.b, c.CommandID}, {f.actor, f.project.BranchID, f.a, domain.ID()}} {
		if _, e = f.store.ClipRateCommandReceipt(ctx, tc.actor, f.project.ID, tc.branch, tc.usage, tc.id); errorCode(e) != "not_found" {
			t.Fatal(e)
		}
	}
}

func TestClipRateRejectsAtomicallyAndRequiresLease(t *testing.T) {
	f := newTimelineFixture(t)
	for _, tc := range []struct {
		name string
		edit func(*domain.Command)
		code string
	}{
		{"scope", func(c *domain.Command) { c.Scope.UsageIDs = nil }, "scope_mismatch"},
		{"entity", func(c *domain.Command) { c.Scope.EntityIDs = nil }, "scope_mismatch"},
		{"CAS missing", func(c *domain.Command) { c.ExpectedRevisions = nil }, "revision_required"},
		{"CAS stale", func(c *domain.Command) { c.ExpectedRevisions[f.a] = 0 }, "revision_conflict"},
		{"branch", func(c *domain.Command) { c.BranchID = domain.ID() }, "not_found"},
		{"unknown payload", func(c *domain.Command) {
			c.Payload = json.RawMessage(`{"usageId":"` + f.a + `","playbackRate":{"numerator":2,"denominator":1},"durationTick":1}`)
		}, "invalid_argument"},
	} {
		t.Run(tc.name, func(t *testing.T) { c := rateCommand(t, f, f.a, 2, 1); tc.edit(&c); rejectRate(t, f, c, tc.code) })
	}
	rejectRate(t, f, rateCommand(t, f, f.a, 100, 100), "no_change")
	rejectRate(t, f, rateCommand(t, f, f.a, 3, 1), "rate_precision")
	rejectRate(t, f, rateCommand(t, f, f.a, 1, 2), "clip_overlap")
	rejectRate(t, f, rateCommand(t, f, f.a, 1, 3), "invalid_clip_rate")
	c := rateCommand(t, f, f.a, 2, 1)
	before := visualSnapshotBytes(t, f)
	if _, e := f.store.Execute(context.Background(), f.actor, c); errorCode(e) != "lease_required" {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, visualSnapshotBytes(t, f)) {
		t.Fatal("lease failure wrote state")
	}
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE tracks SET locked=true WHERE id=$1`, f.track); e != nil {
		t.Fatal(e)
	}
	rejectRate(t, f, rateCommand(t, f, f.a, 2, 1), "track_locked")
}

func TestClipRateExactOldRatioAndStrictSameTrackIntersections(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	// Existing 1/3 rates remain exact; editing to .25 keeps source span 1000ms.
	if _, e := f.store.Pool.Exec(ctx, `UPDATE clips SET duration_tick=3000,playback_rate='{"numerator":1,"denominator":3}' WHERE id=$1`, f.a); e != nil {
		t.Fatal(e)
	}
	executeRate(t, f, rateCommand(t, f, f.a, 25, 100))
	if domain.Number(findTimelineClip(t, f.snapshot(t), f.a), "durationTick") != 4000 {
		t.Fatal("old rational rounded")
	}
	// Even a pre-existing overlap that shrinks is refused under the same-track policy.
	if _, e := f.store.Pool.Exec(ctx, `UPDATE clips SET start_tick=500 WHERE id=$1`, f.b); e != nil {
		t.Fatal(e)
	}
	rejectRate(t, f, rateCommand(t, f, f.a, 1, 1), "clip_overlap")
}

func addRateCaption(t *testing.T, f timelineFixture) string {
	t.Helper()
	ctx := context.Background()
	id, segment, caption := domain.ID(), domain.ID(), domain.ID()
	source := domain.TranscriptSource{EntityID: f.entity, TakeID: f.take, AssetID: "test-asset", Timebase: 1000, StartTick: 0, EndTick: 5000}
	doc := domain.TranscriptDocument{SchemaVersion: 1, Segments: []domain.TranscriptSegment{{ID: segment, StartTick: 2000, EndTick: 3000, Text: "fixed caption", SpeakerID: "s", Alignment: "provider"}}, Speakers: []domain.TranscriptSpeaker{{ID: "s", Label: "speaker"}}}
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document) VALUES($1,$2,$3,$4,$5,$6)`, id, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, sqlValue(asRow(source)), sqlValue(asRow(doc))); e != nil {
		t.Fatal(e)
	}
	a := domain.Row{"transcriptId": id, "segmentId": segment, "usageId": f.a, "takeId": f.take, "assetId": source.AssetID, "sourceStartTick": 2000, "sourceEndTick": 3000, "needsReview": false}
	if _, e := f.store.Pool.Exec(ctx, `INSERT INTO captions(id,workspace_id,project_id,branch_id,timeline_id,start_tick,end_tick,text,source_anchor) VALUES($1,$2,$3,$4,$5,1000,2000,'fixed caption',$6)`, caption, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, f.project.TimelineID, sqlValue(a)); e != nil {
		t.Fatal(e)
	}
	return caption
}

func TestClipRateCaptionCASLockAtomicReviewAndFieldSafeUndo(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	caption := addRateCaption(t, f)
	c := rateCommand(t, f, f.a, 2, 1)
	delete(c.ExpectedRevisions, caption)
	rejectRate(t, f, c, "revision_required")
	c = rateCommand(t, f, f.a, 2, 1)
	c.ExpectedRevisions[caption] = 0
	rejectRate(t, f, c, "revision_conflict")
	if _, e := f.store.Pool.Exec(ctx, `UPDATE tracks SET locked=true WHERE timeline_id=$1 AND kind='caption'`, f.project.TimelineID); e != nil {
		t.Fatal(e)
	}
	rejectRate(t, f, rateCommand(t, f, f.a, 2, 1), "track_locked")
	if _, e := f.store.Pool.Exec(ctx, `UPDATE tracks SET locked=false WHERE timeline_id=$1 AND kind='caption'`, f.project.TimelineID); e != nil {
		t.Fatal(e)
	}
	before := f.snapshot(t)
	c = rateCommand(t, f, f.a, 2, 1)
	r := executeRate(t, f, c)
	if len(r.Changes) != 2 || r.Revisions[caption] != 2 {
		t.Fatal("caption mutation not atomic/versioned", r)
	}
	after := f.snapshot(t)
	cap := after.Captions[0]
	if domain.Number(cap, "startTick") != 1000 || domain.Number(cap, "endTick") != 2000 || asRow(cap["sourceAnchor"])["needsReview"] != true {
		t.Fatal("silently moved caption", cap)
	}
	if errorCode(ValidateCaptionSources(after)) != "caption_review_required" {
		t.Fatal("stale caption export allowed")
	}
	// Later text change must survive undo; only the original source-anchor field restores.
	if _, e := f.store.Pool.Exec(ctx, `UPDATE captions SET text='later text',revision=revision+1 WHERE id=$1`, caption); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE tracks SET locked=true WHERE timeline_id=$1 AND kind='caption'`, f.project.TimelineID); e != nil {
		t.Fatal(e)
	}
	rejectRate(t, f, rateUndo(f, c.CommandID), "track_locked")
	if _, e := f.store.Pool.Exec(ctx, `UPDATE tracks SET locked=false WHERE timeline_id=$1 AND kind='caption'`, f.project.TimelineID); e != nil {
		t.Fatal(e)
	}
	executeRate(t, f, rateUndo(f, c.CommandID))
	restored := f.snapshot(t)
	if !reflect.DeepEqual(restored.Captions[0]["sourceAnchor"], before.Captions[0]["sourceAnchor"]) || restored.Captions[0]["text"] != "later text" {
		t.Fatal("incorrect caption undo", restored.Captions)
	}
	if e := ValidateCaptionSources(restored); e != nil {
		t.Fatal(e)
	}
}

func TestClipRateUndoRejectsNewOverlapAndLaterAnchorChanges(t *testing.T) {
	t.Run("overlap", func(t *testing.T) {
		f := newTimelineFixture(t)
		c := rateCommand(t, f, f.a, 2, 1)
		executeRate(t, f, c)
		if _, e := f.store.Pool.Exec(context.Background(), `UPDATE clips SET start_tick=3000 WHERE id=$1`, f.b); e != nil {
			t.Fatal(e)
		}
		rejectRate(t, f, rateUndo(f, c.CommandID), "clip_overlap")
	})
	t.Run("anchor", func(t *testing.T) {
		f := newTimelineFixture(t)
		id := addRateCaption(t, f)
		c := rateCommand(t, f, f.a, 2, 1)
		executeRate(t, f, c)
		if _, e := f.store.Pool.Exec(context.Background(), `UPDATE captions SET source_anchor=source_anchor || '{"reviewNote":"later"}'::jsonb WHERE id=$1`, id); e != nil {
			t.Fatal(e)
		}
		rejectRate(t, f, rateUndo(f, c.CommandID), "undo_conflict")
	})
}

func TestClipRateRejectsStillAndPlaceholderAcceptsAudio(t *testing.T) {
	for _, kind := range []string{"image/png", "placeholder", "audio/wav"} {
		t.Run(kind, func(t *testing.T) {
			f := newTimelineFixture(t)
			ctx := context.Background()
			code := "unsupported_rate_media"
			if kind == "placeholder" {
				if _, e := f.store.Pool.Exec(ctx, `UPDATE clips SET kind='placeholder',take_id=NULL WHERE id=$1`, f.a); e != nil {
					t.Fatal(e)
				}
			} else {
				if _, e := f.store.Pool.Exec(ctx, `UPDATE assets SET mime_type=$2 WHERE id=(SELECT asset_id FROM takes WHERE id=$1)`, f.take, kind); e != nil {
					t.Fatal(e)
				}
			}
			if kind == "audio/wav" {
				if _, e := f.store.Pool.Exec(ctx, `UPDATE clips SET track_id=(SELECT id FROM tracks WHERE timeline_id=$2 AND kind='audio' LIMIT 1) WHERE id=$1`, f.a, f.project.TimelineID); e != nil {
					t.Fatal(e)
				}
				executeRate(t, f, rateCommand(t, f, f.a, 2, 1))
			} else {
				rejectRate(t, f, rateCommand(t, f, f.a, 2, 1), code)
			}
		})
	}
}

func TestClipRateUndoChecksCaptionsCreatedAfterOriginalCommand(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	c := rateCommand(t, f, f.a, 2, 1)
	executeRate(t, f, c)
	caption := addRateCaption(t, f)
	if _, e := f.store.Pool.Exec(ctx, `UPDATE captions SET start_tick=500,end_tick=1000 WHERE id=$1`, caption); e != nil {
		t.Fatal(e)
	}
	if e := ValidateCaptionSources(f.snapshot(t)); e != nil {
		t.Fatal(e)
	}
	undo := rateUndo(f, c.CommandID)
	rejectRate(t, f, undo, "revision_required")
	undo.ExpectedRevisions = map[string]int64{caption: 1}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE tracks SET locked=true WHERE timeline_id=$1 AND kind='caption'`, f.project.TimelineID); e != nil {
		t.Fatal(e)
	}
	rejectRate(t, f, undo, "track_locked")
	if _, e := f.store.Pool.Exec(ctx, `UPDATE tracks SET locked=false WHERE timeline_id=$1 AND kind='caption'`, f.project.TimelineID); e != nil {
		t.Fatal(e)
	}
	executeRate(t, f, undo)
	if errorCode(ValidateCaptionSources(f.snapshot(t))) != "caption_review_required" {
		t.Fatal("undo failed to invalidate later caption")
	}
}

func TestClipRateAlreadyStaleCaptionNeedsNoExtraRevisionOrLock(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	caption := addRateCaption(t, f)
	if _, e := f.store.Pool.Exec(ctx, `UPDATE captions SET source_anchor=source_anchor || '{"needsReview":true}'::jsonb WHERE id=$1`, caption); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE tracks SET locked=true WHERE timeline_id=$1 AND kind='caption'`, f.project.TimelineID); e != nil {
		t.Fatal(e)
	}
	c := rateCommand(t, f, f.a, 2, 1)
	delete(c.ExpectedRevisions, caption)
	r := executeRate(t, f, c)
	if len(r.Changes) != 1 {
		t.Fatal("already stale caption was rewritten", r.Changes)
	}
}
