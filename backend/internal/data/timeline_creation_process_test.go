package data

import (
	"context"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func creationTimelineAudio(t *testing.T, f timelineFixture) string {
	t.Helper()
	track := ""
	for _, row := range f.snapshot(t).Tracks {
		if row["kind"] == "audio" {
			track = domain.String(row, "id")
			break
		}
	}
	if track == "" {
		t.Fatal("audio track missing")
	}
	id := domain.ID()
	body := f.clip(id, 6500, 0, 1000)
	body["trackId"] = track
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, envelope(f.actor, f.project, "clip.upsert", body, []string{f.entity}, nil)); e != nil {
		t.Fatal(e)
	}
	return id
}

func TestCreationTimelineOverwriteOneUsageAndUndo(t *testing.T) {
	f := newTimelineFixture(t)
	audio := creationTimelineAudio(t, f)
	before := f.snapshot(t)
	incoming := domain.ID()
	cmd := f.command(t, domain.Row{"operation": "overwrite", "clip": f.clip(incoming, 1000, 500, 2000)})
	result, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, cmd)
	if e != nil {
		t.Fatal(e)
	}
	after := f.snapshot(t)
	if !reflect.DeepEqual(findTimelineClip(t, before, f.b), findTimelineClip(t, after, f.b)) || !reflect.DeepEqual(findTimelineClip(t, before, audio), findTimelineClip(t, after, audio)) {
		t.Fatal("overwriting one use changed the second use or another track")
	}
	left := findTimelineClip(t, after, f.a)
	if domain.Number(left, "startTick") != 0 || domain.Number(left, "durationTick") != 1000 || domain.Number(left, "sourceInTick") != 1000 {
		t.Fatalf("left source section changed: %+v", left)
	}
	var right domain.Row
	for _, row := range after.Clips {
		if row["trackId"] == f.track && row["id"] != f.a && row["id"] != f.b && row["id"] != incoming {
			right = row
		}
	}
	if right == nil || domain.Number(right, "startTick") != 3000 || domain.Number(right, "sourceInTick") != 4000 || domain.Number(right, "durationTick") != 1000 {
		t.Fatalf("right section lost its source mapping: %+v", right)
	}
	if len(result.Changes) != 3 {
		t.Fatalf("overwrite should have one change receipt covering three usages: %+v", result.Changes)
	}
	again, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, cmd)
	if e != nil || !again.Replayed || len(f.snapshot(t).Clips) != len(after.Clips) {
		t.Fatalf("replaying overwrite duplicated usages: %v", e)
	}
	undo := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": cmd.CommandID}, []string{f.entity}, nil)
	if _, e = executeWithEditLeases(t, f.store, context.Background(), f.actor, undo); e != nil {
		t.Fatal(e)
	}
	restored := f.snapshot(t)
	if len(restored.Clips) != len(before.Clips) {
		t.Fatal("undo left a split or incoming usage")
	}
	a := findTimelineClip(t, restored, f.a)
	if domain.Number(a, "durationTick") != 4000 || domain.Number(a, "sourceInTick") != 1000 || a["takeId"] != f.take {
		t.Fatalf("undo did not restore exact source span: %+v", a)
	}
}

func TestCreationTimelineRippleStaysOnExplicitTrack(t *testing.T) {
	f := newTimelineFixture(t)
	audio := creationTimelineAudio(t, f)
	caption := domain.ID()
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, envelope(f.actor, f.project, "caption.upsert", domain.Row{"id": caption, "startTick": 6500, "endTick": 7500, "timebase": 1000, "text": "字幕独立保留"}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	before := f.snapshot(t)
	cmd := f.command(t, domain.Row{"operation": "rippleDelete", "startTick": 0, "endTick": 1000, "trackIds": []string{f.track}})
	// This mirrors the UI: only media usages on the chosen track enter scope.
	cmd.Scope.UsageIDs = []string{f.a, f.b}
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	after := f.snapshot(t)
	if domain.Number(findTimelineClip(t, after, f.b), "startTick") != 5000 {
		t.Fatal("downstream picture did not ripple")
	}
	if !reflect.DeepEqual(findTimelineClip(t, before, audio), findTimelineClip(t, after, audio)) || !reflect.DeepEqual(before.Captions, after.Captions) {
		t.Fatal("single-track ripple moved independent sound or subtitles")
	}
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": cmd.CommandID}, []string{f.entity}, nil)); e != nil {
		t.Fatal(e)
	}
	restored := f.snapshot(t)
	if domain.Number(findTimelineClip(t, restored, f.a), "sourceInTick") != 1000 || domain.Number(findTimelineClip(t, restored, f.b), "startTick") != 6000 {
		t.Fatal("ripple undo did not restore original source and timeline positions")
	}
}

func TestCreationTimelinePreviewRejectsNewPassiveNeighbor(t *testing.T) {
	f := newTimelineFixture(t)
	planned := f.command(t, domain.Row{"operation": "insert", "clip": f.clip(domain.ID(), 1000, 0, 1000)})
	late := f.clip(domain.ID(), 4000, 0, 1000)
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, envelope(f.actor, f.project, "clip.upsert", late, []string{f.entity}, nil)); e != nil {
		t.Fatal(e)
	}
	before := f.snapshot(t)
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, planned); errorCode(e) != "scope_mismatch" {
		t.Fatalf("late neighbor was modified outside the frozen preview scope: %v", e)
	}
	if !reflect.DeepEqual(before.Clips, f.snapshot(t).Clips) {
		t.Fatal("rejected stale preview partially changed the sequence")
	}
}
