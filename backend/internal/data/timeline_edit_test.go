package data

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

type timelineFixture struct {
	store                     *Store
	actor                     Principal
	project                   domain.Project
	entity, take, track, a, b string
}

func newTimelineFixture(t *testing.T) timelineFixture {
	t.Helper()
	s, p, proj := fixture(t)
	ctx := context.Background()
	entity := createEntity(t, s, p, proj)
	asset, take := domain.ID(), domain.ID()
	// Domain fixture metadata only; real decoded files are exercised separately by browser acceptance.
	_, err := executeWithEditLeases(t, s, ctx, p, envelope(p, proj, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "timeline-domain-fixture.mp4", "mime_type": "video/mp4", "size": 1, "sha256": strings.Repeat("0", 64), "storage_key": "domain-fixture/" + asset, "duration_ms": 12000}, "take": domain.Row{"id": take, "entity_id": entity, "asset_id": asset, "label": "domain metadata fixture"}}, []string{entity}, nil))
	if err != nil {
		t.Fatal(err)
	}
	snap, _ := s.Snapshot(ctx, p, proj.ID)
	track := ""
	for _, row := range snap.Tracks {
		if row["kind"] == "video" {
			track = domain.String(row, "id")
		}
	}
	f := timelineFixture{s, p, proj, entity, take, track, domain.ID(), domain.ID()}
	for _, clip := range []domain.Row{f.clip(f.a, 0, 1000, 4000), f.clip(f.b, 6000, 0, 2000)} {
		if _, err = executeWithEditLeases(t, s, ctx, p, envelope(p, proj, "clip.upsert", clip, []string{entity}, nil)); err != nil {
			t.Fatal(err)
		}
	}
	return f
}
func (f timelineFixture) clip(id string, start, source, duration int) domain.Row {
	return domain.Row{"id": id, "entityId": f.entity, "takeId": f.take, "kind": "media", "trackId": f.track, "startTick": start, "sourceInTick": source, "durationTick": duration, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1}
}
func (f timelineFixture) snapshot(t *testing.T) domain.Snapshot {
	t.Helper()
	s, e := f.store.Snapshot(context.Background(), f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func (f timelineFixture) command(t *testing.T, body domain.Row) domain.Command {
	t.Helper()
	snap := f.snapshot(t)
	revs := map[string]int64{}
	ids := []string{}
	for _, row := range snap.Clips {
		revs[domain.String(row, "id")] = int64(domain.Number(row, "revision"))
		ids = append(ids, domain.String(row, "id"))
	}
	for _, row := range snap.Tracks {
		revs[domain.String(row, "id")] = int64(domain.Number(row, "revision"))
	}
	c := envelope(f.actor, f.project, "timeline.edit", body, []string{f.entity}, revs)
	c.Scope.UsageIDs = ids
	return c
}
func (f timelineFixture) execute(t *testing.T, body domain.Row) domain.Result {
	t.Helper()
	result, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, f.command(t, body))
	if e != nil {
		t.Fatal(e)
	}
	return result
}
func findTimelineClip(t *testing.T, s domain.Snapshot, id string) domain.Row {
	t.Helper()
	for _, row := range s.Clips {
		if row["id"] == id {
			return row
		}
	}
	t.Fatalf("clip %s not found", id)
	return nil
}
func TestTimelineAtomicSplitReplayAndFieldSafeUndo(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	before := f.snapshot(t)
	cmd := f.command(t, domain.Row{"operation": "split", "usageId": f.a, "atTick": 2000})
	result, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd)
	if e != nil {
		t.Fatal(e)
	}
	if len(result.Changes) != 2 {
		t.Fatalf("split must record two clips atomically: %+v", result.Changes)
	}
	after := f.snapshot(t)
	if len(after.Clips) != 3 {
		t.Fatal("split did not create exactly one right usage")
	}
	left := findTimelineClip(t, after, f.a)
	if domain.Number(left, "durationTick") != 2000 {
		t.Fatal("left range not split")
	}
	var right domain.Row
	for _, clip := range after.Clips {
		if clip["id"] != f.a && clip["id"] != f.b {
			right = clip
		}
	}
	if domain.Number(right, "sourceInTick") != 3000 || domain.Number(right, "startTick") != 2000 || domain.Number(right, "durationTick") != 2000 {
		t.Fatalf("source mapping wrong: %+v", right)
	}
	retry, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd)
	if e != nil || !retry.Replayed || retry.EventID != result.EventID {
		t.Fatal("atomic split retry did not replay")
	}
	if len(f.snapshot(t).Clips) != 3 {
		t.Fatal("retry duplicated usage")
	}
	current := f.clip(f.a, 0, 1000, 2000)
	current["volume"] = .25
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "clip.upsert", current, []string{f.entity}, map[string]int64{f.a: 2})); e != nil {
		t.Fatal(e)
	}
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": cmd.CommandID}, []string{f.entity}, nil)); e != nil {
		t.Fatal(e)
	}
	restored := f.snapshot(t)
	a := findTimelineClip(t, restored, f.a)
	if len(restored.Clips) != 2 || domain.Number(a, "durationTick") != 4000 || domain.Number(a, "volume") != .25 {
		t.Fatalf("undo overwrote unrelated volume or split restoration: %+v", a)
	}
	if !reflect.DeepEqual(findTimelineClip(t, before, f.b), findTimelineClip(t, restored, f.b)) {
		t.Fatal("unrelated usage changed")
	}
}
func TestTimelineEditSixActions(t *testing.T) {
	for _, operation := range []string{"trim", "slip", "move", "rippleDelete", "insert", "overwrite"} {
		t.Run(operation, func(t *testing.T) {
			f := newTimelineFixture(t)
			body := domain.Row{"operation": operation}
			incoming := domain.ID()
			switch operation {
			case "trim":
				body["usageId"] = f.a
				body["startTick"] = 500
				body["endTick"] = 3500
			case "slip":
				body["usageId"] = f.a
				body["sourceInTick"] = 3000
			case "move":
				body["usageId"] = f.a
				body["startTick"] = 2000
			case "rippleDelete":
				body["startTick"] = 1000
				body["endTick"] = 3000
				body["trackIds"] = []string{f.track}
			case "insert":
				body["clip"] = f.clip(incoming, 1000, 0, 1000)
			case "overwrite":
				body["clip"] = f.clip(incoming, 1000, 0, 2000)
			}
			f.execute(t, body)
			snap := f.snapshot(t)
			a := findTimelineClip(t, snap, f.a)
			b := findTimelineClip(t, snap, f.b)
			switch operation {
			case "trim":
				if domain.Number(a, "startTick") != 500 || domain.Number(a, "sourceInTick") != 1500 || domain.Number(a, "durationTick") != 3000 {
					t.Fatal(a)
				}
			case "slip":
				if domain.Number(a, "sourceInTick") != 3000 || domain.Number(a, "startTick") != 0 || domain.Number(a, "durationTick") != 4000 {
					t.Fatal(a)
				}
			case "move":
				if domain.Number(a, "startTick") != 2000 || domain.Number(a, "sourceInTick") != 1000 {
					t.Fatal(a)
				}
			case "rippleDelete":
				if len(snap.Clips) != 3 || domain.Number(b, "startTick") != 4000 || domain.Number(a, "durationTick") != 1000 {
					t.Fatal(snap.Clips)
				}
			case "insert":
				if len(snap.Clips) != 4 || domain.Number(b, "startTick") != 7000 || domain.Number(a, "durationTick") != 1000 {
					t.Fatal(snap.Clips)
				}
			case "overwrite":
				if len(snap.Clips) != 4 || domain.Number(b, "startTick") != 6000 || domain.Number(a, "durationTick") != 1000 {
					t.Fatal(snap.Clips)
				}
			}
		})
	}
}
func TestTimelineLocksOverlapScopePrecisionAndSourceBounds(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	cases := []struct {
		name string
		body domain.Row
		code string
	}{{"overlap", domain.Row{"operation": "move", "usageId": f.a, "startTick": 3000}, "timeline_overlap"}, {"source bounds", domain.Row{"operation": "slip", "usageId": f.a, "sourceInTick": 10000}, "source_range_exceeded"}, {"extra fields", domain.Row{"operation": "move", "usageId": f.a, "startTick": 1000, "endTick": 5000}, "invalid_argument"}, {"invalid range", domain.Row{"operation": "trim", "usageId": f.a, "startTick": 4000, "endTick": 3000}, "invalid_argument"}}
	initial := f.snapshot(t)
	for _, c := range cases {
		if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, f.command(t, c.body)); errorCode(e) != c.code {
			t.Fatalf("%s: %v", c.name, e)
		}
	}
	stale := f.command(t, domain.Row{"operation": "rippleDelete", "startTick": 1000, "endTick": 3000, "trackIds": []string{f.track}})
	delete(stale.ExpectedRevisions, f.b)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, stale); errorCode(e) != "revision_required" {
		t.Fatalf("missing downstream base accepted: %v", e)
	}
	scoped := f.command(t, domain.Row{"operation": "split", "usageId": f.a, "atTick": 2000})
	scoped.Scope.UsageIDs = []string{f.b}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, scoped); errorCode(e) != "scope_mismatch" {
		t.Fatalf("wrong usage scope accepted: %v", e)
	}
	if !reflect.DeepEqual(initial.Clips, f.snapshot(t).Clips) {
		t.Fatal("rejected operation partially changed timeline")
	}
	rate := f.clip(f.a, 0, 1000, 4000)
	rate["playbackRate"] = domain.Row{"numerator": 1, "denominator": 3}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "clip.upsert", rate, []string{f.entity}, map[string]int64{f.a: 1})); e != nil {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, f.command(t, domain.Row{"operation": "split", "usageId": f.a, "atTick": 1000})); errorCode(e) != "source_precision" {
		t.Fatalf("lossy rational split accepted: %v", e)
	}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "track.update", domain.Row{"id": f.track, "locked": true}, nil, map[string]int64{f.track: 1})); e != nil {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, f.command(t, domain.Row{"operation": "move", "usageId": f.a, "startTick": 1000})); errorCode(e) != "track_locked" {
		t.Fatalf("locked track edited: %v", e)
	}
}
func TestTimelineConcurrentChangedNeighborAndCaptionDelete(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	planned := f.command(t, domain.Row{"operation": "insert", "clip": f.clip(domain.ID(), 1000, 0, 1000)})
	changed := f.clip(f.b, 6500, 0, 2000)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "clip.upsert", changed, []string{f.entity}, map[string]int64{f.b: 1})); e != nil {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, planned); errorCode(e) != "revision_conflict" {
		t.Fatalf("changed downstream clip was overwritten: %v", e)
	}
	cap := domain.ID()
	created := envelope(f.actor, f.project, "caption.upsert", domain.Row{"id": cap, "startTick": 0, "endTick": 1000, "timebase": 1000, "text": "字幕原文"}, nil, nil)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, created); e != nil {
		t.Fatal(e)
	}
	deleted := envelope(f.actor, f.project, "caption.delete", domain.Row{"id": cap}, nil, map[string]int64{cap: 1})
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, deleted); e != nil {
		t.Fatal(e)
	}
	if len(f.snapshot(t).Captions) != 0 {
		t.Fatal("caption not deleted")
	}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": deleted.CommandID}, nil, nil)); e != nil {
		t.Fatal(e)
	}
	snapshot := f.snapshot(t)
	if len(snapshot.Captions) != 1 || snapshot.Captions[0]["text"] != "字幕原文" {
		encoded, _ := json.Marshal(snapshot.Captions)
		t.Fatal(string(encoded))
	}
}

func TestTimelineUndoProtectsLaterTrackLockAndNeighbor(t *testing.T) {
	for _, scenario := range []string{"locked", "neighbor"} {
		t.Run(scenario, func(t *testing.T) {
			f := newTimelineFixture(t)
			ctx := context.Background()
			move := f.command(t, domain.Row{"operation": "move", "usageId": f.a, "startTick": 2000})
			if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, move); e != nil {
				t.Fatal(e)
			}
			if scenario == "locked" {
				if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "track.update", domain.Row{"id": f.track, "locked": true}, nil, map[string]int64{f.track: 1})); e != nil {
					t.Fatal(e)
				}
			} else {
				if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "clip.upsert", f.clip(domain.ID(), 0, 0, 1000), []string{f.entity}, nil)); e != nil {
					t.Fatal(e)
				}
			}
			before := f.snapshot(t)
			_, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": move.CommandID}, []string{f.entity}, nil))
			expected := "undo_conflict"
			if scenario == "locked" {
				expected = "track_locked"
			}
			if errorCode(e) != expected {
				t.Fatalf("undo did not protect %s: %v", scenario, e)
			}
			if !reflect.DeepEqual(before.Clips, f.snapshot(t).Clips) {
				t.Fatal("rejected undo changed clips")
			}
		})
	}
}

func TestTimelinePlaceholderCannotBypassTrackAndTakeValidation(t *testing.T) {
	f := newTimelineFixture(t)
	body := f.clip(domain.ID(), 8000, 0, 1000)
	body["kind"] = "placeholder"
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, f.command(t, domain.Row{"operation": "insert", "clip": body})); errorCode(e) != "invalid_argument" {
		t.Fatalf("placeholder silently discarded supplied Take: %v", e)
	}
	body["takeId"] = nil
	for _, track := range f.snapshot(t).Tracks {
		if track["kind"] == "caption" {
			body["trackId"] = track["id"]
		}
	}
	if body["trackId"] == f.track {
		t.Fatal("fixture caption track missing")
	}
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, f.command(t, domain.Row{"operation": "insert", "clip": body})); errorCode(e) != "track_media_mismatch" {
		t.Fatalf("placeholder bypassed caption track guard: %v", e)
	}
	if len(f.snapshot(t).Clips) != 2 {
		t.Fatal("rejected placeholder partially inserted")
	}
}
