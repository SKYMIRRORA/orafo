package data

import (
	"context"
	"orafo/internal/domain"
	"testing"
)

func TestMovingUsageInvalidatesOnlyRelatedCaptionAndUndoRestores(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	id, segment, caption := domain.ID(), domain.ID(), domain.ID()
	source := domain.TranscriptSource{EntityID: f.entity, TakeID: f.take, AssetID: "test-asset", Timebase: 1000, StartTick: 0, EndTick: 5000}
	doc := domain.TranscriptDocument{SchemaVersion: 1, Segments: []domain.TranscriptSegment{{ID: segment, StartTick: 2000, EndTick: 3000, Text: "固定源字幕", SpeakerID: "s", Alignment: "provider"}}, Speakers: []domain.TranscriptSpeaker{{ID: "s", Label: "说话人"}}}
	_, err := f.store.Pool.Exec(ctx, `INSERT INTO transcripts(id,workspace_id,project_id,branch_id,source,document) VALUES($1,$2,$3,$4,$5,$6)`, id, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, sqlValue(asRow(source)), sqlValue(asRow(doc)))
	if err != nil {
		t.Fatal(err)
	}
	a := domain.Row{"transcriptId": id, "segmentId": segment, "usageId": f.a, "takeId": f.take, "assetId": source.AssetID, "sourceStartTick": 2000, "sourceEndTick": 3000, "needsReview": false}
	_, err = f.store.Pool.Exec(ctx, `INSERT INTO captions(id,workspace_id,project_id,branch_id,timeline_id,start_tick,end_tick,text,source_anchor) VALUES($1,$2,$3,$4,$5,1000,2000,'固定源字幕',$6)`, caption, f.actor.WorkspaceID, f.project.ID, f.project.BranchID, f.project.TimelineID, sqlValue(a))
	if err != nil {
		t.Fatal(err)
	}
	if err = ValidateCaptionSources(f.snapshot(t)); err != nil {
		t.Fatal(err)
	}
	volume := f.clip(f.a, 0, 1000, 4000)
	volume["volume"] = 0.5
	if _, err = executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "clip.upsert", volume, []string{f.entity}, map[string]int64{f.a: 1})); err != nil {
		t.Fatal(err)
	}
	if err = ValidateCaptionSources(f.snapshot(t)); err != nil {
		t.Fatalf("volume dirtied timing: %v", err)
	}
	move := f.command(t, domain.Row{"operation": "move", "usageId": f.a, "startTick": 1000})
	if _, err = executeWithEditLeases(t, f.store, ctx, f.actor, move); err != nil {
		t.Fatal(err)
	}
	s := f.snapshot(t)
	if len(s.Captions) != 1 || domain.Number(s.Captions[0], "startTick") != 1000 || domain.String(s.Captions[0], "text") != "固定源字幕" || asRow(s.Captions[0]["sourceAnchor"])["needsReview"] != true {
		t.Fatal("caption silently retimed or not invalidated")
	}
	if _, err = executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": move.CommandID}, []string{f.entity}, nil)); err != nil {
		t.Fatal(err)
	}
	if err = ValidateCaptionSources(f.snapshot(t)); err != nil {
		t.Fatalf("atomic undo did not restore matching caption: %v", err)
	}
}

func captionGuardFixture() domain.Snapshot {
	a := domain.Row{"transcriptId": "t", "segmentId": "s", "usageId": "u", "assetId": "a", "takeId": "take", "sourceStartTick": 1200, "sourceEndTick": 2000, "needsReview": false}
	return domain.Snapshot{Captions: []domain.Row{{"id": "c", "startTick": 2200, "endTick": 3000, "sourceAnchor": a}}, Clips: []domain.Row{{"id": "u", "takeId": "take", "startTick": 2000, "durationTick": 3000, "sourceInTick": 1000, "timebase": 1000, "sourceTimebase": 1000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}}}, Transcripts: []domain.Row{{"id": "t", "source": asRow(domain.TranscriptSource{TakeID: "take", AssetID: "a"}), "document": asRow(domain.TranscriptDocument{Segments: []domain.TranscriptSegment{{ID: "s", StartTick: 1200, EndTick: 2000}}})}}}
}
func TestCaptionExportRequiresCurrentSourceMapping(t *testing.T) {
	for _, test := range []struct {
		name    string
		change  func(*domain.Snapshot)
		blocked bool
	}{
		{"original", func(*domain.Snapshot) {}, false},
		{"volume unrelated", func(s *domain.Snapshot) { s.Clips[0]["volume"] = 0.5 }, false},
		{"explicit review", func(s *domain.Snapshot) { s.Captions[0]["sourceAnchor"].(domain.Row)["needsReview"] = true }, true},
		{"moved usage", func(s *domain.Snapshot) { s.Clips[0]["startTick"] = 2200 }, true},
		{"changed take", func(s *domain.Snapshot) { s.Clips[0]["takeId"] = "other" }, true},
		{"deleted usage", func(s *domain.Snapshot) { s.Clips = nil }, true},
		{"missing transcript", func(s *domain.Snapshot) { s.Transcripts = nil }, true},
		{"manual caption", func(s *domain.Snapshot) { s.Transcripts = nil; s.Clips = nil; delete(s.Captions[0], "sourceAnchor") }, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			s := captionGuardFixture()
			test.change(&s)
			err := ValidateCaptionSources(s)
			if (err != nil) != test.blocked {
				t.Fatalf("blocked=%v err=%v", test.blocked, err)
			}
			if err != nil && errorCode(err) != "caption_review_required" {
				t.Fatal(err)
			}
		})
	}
}

func TestTranscriptRationalMappingAvoidsIntermediateOverflow(t *testing.T) {
	// Equal large numerator/denominator is exactly 1x. The former duration*n*1000
	// calculation overflowed int64 before constructing the rational.
	clip := domain.Row{"take_id": "take", "source_in_tick": 0, "start_tick": 0, "duration_tick": 9007199254740, "timebase": 1000, "source_timebase": 1000, "playback_rate": domain.Row{"numerator": 1000000, "denominator": 1000000}}
	out, err := MapTranscriptCaptions(domain.TranscriptDocument{Segments: []domain.TranscriptSegment{{ID: "s", StartTick: 1000, EndTick: 2000, Text: "check"}}}, domain.TranscriptSource{TakeID: "take"}, clip, nil)
	if err != nil || len(out) != 1 || out[0].StartTick != 1000 || out[0].EndTick != 2000 {
		t.Fatalf("%+v %v", out, err)
	}
}
