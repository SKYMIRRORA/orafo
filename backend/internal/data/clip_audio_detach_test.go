package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func detachTestContext() context.Context {
	return WithClipAudioDetachProbe(context.Background(), func(context.Context, Principal, domain.Row, domain.Row) (domain.RenderStream, error) {
		return domain.RenderStream{Index: 1, Type: "audio", SampleRate: 48000, Channels: 2}, nil
	})
}
func detachCommand(t *testing.T, f timelineFixture) domain.Command {
	t.Helper()
	snap := f.snapshot(t)
	clip := findTimelineClip(t, snap, f.a)
	revs := map[string]int64{f.a: int64(domain.Number(clip, "revision"))}
	for _, tr := range snap.Tracks {
		if tr["id"] == clip["trackId"] {
			revs[domain.String(tr, "id")] = int64(domain.Number(tr, "revision"))
		}
	}
	for _, c := range snap.Captions {
		if asRow(c["sourceAnchor"])["usageId"] == f.a {
			revs[domain.String(c, "id")] = int64(domain.Number(c, "revision"))
		}
	}
	c := envelope(f.actor, f.project, "clip.audio.detach", domain.Row{"usageId": f.a}, []string{f.entity}, revs)
	c.Scope.UsageIDs = []string{f.a}
	return c
}
func executeDetach(t *testing.T, f timelineFixture, c domain.Command) domain.Result {
	t.Helper()
	r, e := executeWithEditLeases(t, f.store, detachTestContext(), f.actor, c)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func rejectDetach(t *testing.T, f timelineFixture, c domain.Command, code string) {
	t.Helper()
	before := visualSnapshotBytes(t, f)
	_, e := executeWithEditLeases(t, f.store, detachTestContext(), f.actor, c)
	if errorCode(e) != code {
		t.Fatalf("want %s, got %v", code, e)
	}
	if !reflect.DeepEqual(before, visualSnapshotBytes(t, f)) {
		t.Fatal("rejection changed durable snapshot")
	}
}
func detachedIDs(r domain.Result) (string, string) {
	var usage, track string
	for _, c := range r.Changes {
		if c.Before == nil && c.After != nil {
			if c.ResourceType == "clip" {
				usage = c.ResourceID
			}
			if c.ResourceType == "track" {
				track = c.ResourceID
			}
		}
	}
	return usage, track
}
func detachUndo(f timelineFixture, c domain.Command, audio string) domain.Command {
	u := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": c.CommandID}, []string{f.entity}, nil)
	u.Scope.UsageIDs = []string{f.a, audio}
	return u
}

func updateDetachVideo(t *testing.T, f timelineFixture, patch domain.Row) domain.Command {
	t.Helper()
	clip := findTimelineClip(t, f.snapshot(t), f.a)
	payload := domain.Row{}
	for _, key := range []string{"id", "timelineId", "entityId", "takeId", "kind", "trackId", "startTick", "sourceInTick", "durationTick", "sourceTimebase", "timebase", "playbackRate", "volume", "visual"} {
		if value, exists := clip[key]; exists {
			payload[key] = value
		}
	}
	for key, value := range patch {
		payload[key] = value
	}
	c := envelope(f.actor, f.project, "clip.upsert", payload, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(clip, "revision"))})
	c.Scope.UsageIDs = []string{f.a}
	executeDetach(t, f, c)
	return c
}

func TestClipAudioDetachUndoTracksVolumeWritesAcrossABAAndRepeatedDetach(t *testing.T) {
	for _, scenario := range []string{"volume-back-to-zero", "second-detach", "volume-command-undone", "later-timing-and-visual"} {
		t.Run(scenario, func(t *testing.T) {
			f := newTimelineFixture(t)
			updateDetachVideo(t, f, domain.Row{"volume": 0.5})
			first := detachCommand(t, f)
			audio, _ := detachedIDs(executeDetach(t, f, first))
			visual := domain.DefaultClipVisual()
			visual.OpacityBP = 6500
			switch scenario {
			case "volume-back-to-zero":
				updateDetachVideo(t, f, domain.Row{"volume": 0.5})
				updateDetachVideo(t, f, domain.Row{"volume": 0})
			case "second-detach":
				updateDetachVideo(t, f, domain.Row{"volume": 0.5})
				secondAudio, _ := detachedIDs(executeDetach(t, f, detachCommand(t, f)))
				if domain.Number(findTimelineClip(t, f.snapshot(t), secondAudio), "volume") != 0.5 {
					t.Fatal("second audio did not preserve its original gain")
				}
			case "volume-command-undone":
				volume := updateDetachVideo(t, f, domain.Row{"volume": 0.5})
				executeDetach(t, f, detachUndo(f, volume, audio))
			case "later-timing-and-visual":
				updateDetachVideo(t, f, domain.Row{"startTick": 250, "visual": visual})
			}
			if domain.Number(findTimelineClip(t, f.snapshot(t), f.a), "volume") != 0 {
				t.Fatal("fixture must return original volume to zero")
			}
			// Wall-clock ordering is not the causal history and must not decide undo.
			if _, err := f.store.Pool.Exec(context.Background(), `UPDATE commands SET created_at='2000-01-01T00:00:00Z' WHERE project_id=$1 AND id<>$2`, f.project.ID, first.CommandID); err != nil {
				t.Fatal(err)
			}
			if scenario != "later-timing-and-visual" {
				rejectDetach(t, f, detachUndo(f, first, audio), "undo_conflict")
				return
			}
			executeDetach(t, f, detachUndo(f, first, audio))
			restored := findTimelineClip(t, f.snapshot(t), f.a)
			if domain.Number(restored, "volume") != 0.5 || domain.Number(restored, "startTick") != 250 {
				t.Fatal("field-safe undo lost unrelated timing or volume", restored)
			}
			assertVisual(t, restored, &visual)
		})
	}
}

func TestClipAudioDetachAtomicIdentityVisualMuteCaptionReplayAndUndo(t *testing.T) {
	f := newTimelineFixture(t)
	caption := addRateCaption(t, f)
	v := domain.DefaultClipVisual()
	v.OpacityBP = 5000
	setTestClipVisual(t, f, f.a, v)
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE tracks SET muted=true WHERE id=$1`, f.track); e != nil {
		t.Fatal(e)
	}
	before := f.snapshot(t)
	c := detachCommand(t, f)
	r := executeDetach(t, f, c)
	audio, track := detachedIDs(r)
	if audio == "" || track == "" || len(r.Changes) != 4 {
		t.Fatal(r)
	}
	after := f.snapshot(t)
	old, newClip := findTimelineClip(t, after, f.a), findTimelineClip(t, after, audio)
	if domain.Number(old, "volume") != 0 || domain.Number(newClip, "volume") != 1 || newClip["trackId"] != track {
		t.Fatal(old, newClip)
	}
	assertVisual(t, old, &v)
	assertVisual(t, newClip, nil)
	for _, field := range []string{"entityId", "takeId", "startTick", "sourceInTick", "durationTick", "sourceTimebase", "timebase", "playbackRate"} {
		if !reflect.DeepEqual(newClip[field], findTimelineClip(t, before, f.a)[field]) {
			t.Fatal("lost range/rate", field)
		}
	}
	for _, tr := range after.Tracks {
		if tr["id"] == track && (tr["muted"] != true || tr["locked"] != false || tr["kind"] != "audio") {
			t.Fatal(tr)
		}
	}
	anchor := asRow(after.Captions[0]["sourceAnchor"])
	want := cloneTimelineRow(asRow(before.Captions[0]["sourceAnchor"]))
	want["usageId"] = audio
	want["usageRevision"] = float64(1)
	if !reflect.DeepEqual(anchor, want) {
		t.Fatal("caption anchor fields lost", anchor, want)
	}
	if !reflect.DeepEqual(before.Assets, after.Assets) || !reflect.DeepEqual(before.Takes, after.Takes) || !reflect.DeepEqual(findTimelineClip(t, before, f.b), findTimelineClip(t, after, f.b)) {
		t.Fatal("modified original or other usage")
	}
	// A durable replay must work even when no current source verifier is installed.
	replay, e := f.store.Execute(context.Background(), f.actor, c)
	if e != nil || !replay.Replayed || replay.EventID != r.EventID {
		t.Fatal(replay, e)
	}
	receipt, e := f.store.ClipAudioDetachCommandReceipt(context.Background(), f.actor, f.project.ID, f.project.BranchID, f.a, c.CommandID)
	if e != nil || receipt["audioUsageId"] != audio || receipt["audioTrackId"] != track || !reflect.DeepEqual(receipt["captionIds"], []string{caption}) {
		t.Fatal(receipt, e)
	}
	if _, e = f.store.Pool.Exec(context.Background(), `UPDATE captions SET text='later text',revision=revision+1 WHERE id=$1`, caption); e != nil {
		t.Fatal(e)
	}
	executeDetach(t, f, detachUndo(f, c, audio))
	restored := f.snapshot(t)
	if len(restored.Clips) != len(before.Clips) || len(restored.Tracks) != len(before.Tracks) || domain.Number(findTimelineClip(t, restored, f.a), "volume") != 1 || restored.Captions[0]["text"] != "later text" || !reflect.DeepEqual(restored.Captions[0]["sourceAnchor"], before.Captions[0]["sourceAnchor"]) {
		t.Fatal("unsafe inverse", restored.Captions)
	}
	later, e := f.store.ClipAudioDetachCommandReceipt(context.Background(), f.actor, f.project.ID, f.project.BranchID, f.a, c.CommandID)
	if e != nil || !reflect.DeepEqual(later, receipt) {
		t.Fatal("receipt rewritten by undo", e)
	}
}
func TestClipAudioDetachCASScopesLocksAndZeroVolumeRejectAtomically(t *testing.T) {
	cases := []struct {
		name, code string
		change     func(*testing.T, timelineFixture, *domain.Command)
	}{
		{"usage-cas", "revision_required", func(t *testing.T, f timelineFixture, c *domain.Command) { delete(c.ExpectedRevisions, f.a) }},
		{"track-cas", "revision_required", func(t *testing.T, f timelineFixture, c *domain.Command) { delete(c.ExpectedRevisions, f.track) }},
		{"caption-cas", "revision_required", func(t *testing.T, f timelineFixture, c *domain.Command) {
			for id := range c.ExpectedRevisions {
				if id != f.a && id != f.track {
					delete(c.ExpectedRevisions, id)
				}
			}
		}},
		{"stale-track", "revision_conflict", func(t *testing.T, f timelineFixture, c *domain.Command) { c.ExpectedRevisions[f.track] = 0 }},
		{"scope", "scope_mismatch", func(t *testing.T, f timelineFixture, c *domain.Command) { c.Scope.UsageIDs = nil }},
		{"extra-payload", "invalid_argument", func(t *testing.T, f timelineFixture, c *domain.Command) {
			c.Payload, _ = json.Marshal(domain.Row{"usageId": f.a, "newUsageId": domain.ID()})
		}},
		{"video-lock", "track_locked", func(t *testing.T, f timelineFixture, c *domain.Command) {
			if _, e := f.store.Pool.Exec(context.Background(), `UPDATE tracks SET locked=true WHERE id=$1`, f.track); e != nil {
				t.Fatal(e)
			}
		}},
		{"caption-lock", "track_locked", func(t *testing.T, f timelineFixture, c *domain.Command) {
			if _, e := f.store.Pool.Exec(context.Background(), `UPDATE tracks SET locked=true WHERE timeline_id=$1 AND kind='caption'`, f.project.TimelineID); e != nil {
				t.Fatal(e)
			}
		}},
		{"volume-zero", "audio_detach_silent", func(t *testing.T, f timelineFixture, c *domain.Command) {
			if _, e := f.store.Pool.Exec(context.Background(), `UPDATE clips SET volume=0 WHERE id=$1`, f.a); e != nil {
				t.Fatal(e)
			}
		}},
		{"still", "audio_detach_unsupported", func(t *testing.T, f timelineFixture, c *domain.Command) {
			if _, e := f.store.Pool.Exec(context.Background(), `UPDATE assets SET mime_type='image/png' WHERE id=(SELECT asset_id FROM takes WHERE id=$1)`, f.take); e != nil {
				t.Fatal(e)
			}
		}},
		{"placeholder", "audio_detach_unsupported", func(t *testing.T, f timelineFixture, c *domain.Command) {
			if _, e := f.store.Pool.Exec(context.Background(), `UPDATE clips SET kind='placeholder',take_id=NULL WHERE id=$1`, f.a); e != nil {
				t.Fatal(e)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newTimelineFixture(t)
			addRateCaption(t, f)
			c := detachCommand(t, f)
			tc.change(t, f, &c)
			rejectDetach(t, f, c, tc.code)
		})
	}
}
func TestClipAudioDetachRequiresTrustedProbeLeaseAndRealAudioFailure(t *testing.T) {
	f := newTimelineFixture(t)
	c := detachCommand(t, f)
	before := visualSnapshotBytes(t, f)
	if _, e := f.store.Execute(context.Background(), f.actor, c); errorCode(e) != "audio_detach_probe_required" {
		t.Fatal(e)
	}
	if _, e := f.store.Execute(detachTestContext(), f.actor, c); errorCode(e) != "lease_required" {
		t.Fatal(e)
	}
	missing := WithClipAudioDetachProbe(context.Background(), func(context.Context, Principal, domain.Row, domain.Row) (domain.RenderStream, error) {
		return domain.RenderStream{}, domain.E("audio_detach_no_audio", "no real stream")
	})
	if _, e := f.store.RequiredEditLeases(missing, f.actor, c); errorCode(e) != "audio_detach_no_audio" {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, visualSnapshotBytes(t, f)) {
		t.Fatal("preflight or missing lease leaked writes")
	}
}
func TestClipAudioDetachUndoProtectsLaterTrackUsageAndCaptions(t *testing.T) {
	for _, kind := range []string{"track-added-clip", "new-caption", "audio-edited-back", "track-edited-back", "anchor-edited", "video-volume", "audio-lock", "caption-lock", "missing-new-scope"} {
		t.Run(kind, func(t *testing.T) {
			f := newTimelineFixture(t)
			caption := addRateCaption(t, f)
			c := detachCommand(t, f)
			r := executeDetach(t, f, c)
			audio, track := detachedIDs(r)
			u := detachUndo(f, c, audio)
			code := "undo_conflict"
			var e error
			switch kind {
			case "track-added-clip":
				_, e = f.store.Pool.Exec(context.Background(), `UPDATE clips SET track_id=$2 WHERE id=$1`, f.b, track)
			case "new-caption":
				_, e = f.store.Pool.Exec(context.Background(), `INSERT INTO captions(id,workspace_id,project_id,branch_id,timeline_id,start_tick,end_tick,timebase,text,source_anchor) SELECT $1,workspace_id,project_id,branch_id,timeline_id,start_tick,end_tick,timebase,text,source_anchor FROM captions WHERE id=$2`, domain.ID(), caption)
			case "audio-edited-back":
				_, e = f.store.Pool.Exec(context.Background(), `UPDATE clips SET revision=revision+2 WHERE id=$1`, audio)
			case "track-edited-back":
				_, e = f.store.Pool.Exec(context.Background(), `UPDATE tracks SET revision=revision+2 WHERE id=$1`, track)
			case "anchor-edited":
				_, e = f.store.Pool.Exec(context.Background(), `UPDATE captions SET source_anchor=source_anchor||'{"needsReview":true}'::jsonb WHERE id=$1`, caption)
			case "video-volume":
				_, e = f.store.Pool.Exec(context.Background(), `UPDATE clips SET volume=.4 WHERE id=$1`, f.a)
			case "audio-lock":
				code = "track_locked"
				_, e = f.store.Pool.Exec(context.Background(), `UPDATE tracks SET locked=true WHERE id=$1`, track)
			case "caption-lock":
				code = "track_locked"
				_, e = f.store.Pool.Exec(context.Background(), `UPDATE tracks SET locked=true WHERE timeline_id=$1 AND kind='caption'`, f.project.TimelineID)
			case "missing-new-scope":
				code = "scope_mismatch"
				u.Scope.UsageIDs = []string{f.a}
			}
			if e != nil {
				t.Fatal(e)
			}
			rejectDetach(t, f, u, code)
		})
	}
}
func TestClipAudioDetachUndoLaterVideoTimingNeedsCaptionCASAndKeepsEdits(t *testing.T) {
	f := newTimelineFixture(t)
	caption := addRateCaption(t, f)
	c := detachCommand(t, f)
	r := executeDetach(t, f, c)
	audio, _ := detachedIDs(r)
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE clips SET start_tick=1000,revision=revision+1 WHERE id=$1`, f.a); e != nil {
		t.Fatal(e)
	}
	u := detachUndo(f, c, audio)
	rejectDetach(t, f, u, "revision_required")
	u.ExpectedRevisions = map[string]int64{caption: 2}
	executeDetach(t, f, u)
	snap := f.snapshot(t)
	if domain.Number(findTimelineClip(t, snap, f.a), "startTick") != 1000 || domain.Number(findTimelineClip(t, snap, f.a), "volume") != 1 || asRow(snap.Captions[0]["sourceAnchor"])["needsReview"] != true {
		t.Fatal("later timing lost or caption validity invented", snap.Captions)
	}
}
func TestClipAudioDetachPreflightIsReadOnlyAndDetectsSourceRevisionChange(t *testing.T) {
	f := newTimelineFixture(t)
	addRateCaption(t, f)
	before := visualSnapshotBytes(t, f)
	out, e := f.store.ClipAudioDetachCheck(detachTestContext(), f.actor, f.project.ID, f.project.BranchID, f.a)
	if e != nil || out["usageId"] != f.a || domain.Number(asRow(out["audio"]), "sampleRate") != 48000 {
		t.Fatal(out, e)
	}
	if !reflect.DeepEqual(before, visualSnapshotBytes(t, f)) {
		t.Fatal("GET preflight wrote")
	}
	changed := WithClipAudioDetachProbe(context.Background(), func(context.Context, Principal, domain.Row, domain.Row) (domain.RenderStream, error) {
		_, e := f.store.Pool.Exec(context.Background(), `UPDATE tracks SET muted=true,revision=revision+1 WHERE id=$1`, f.track)
		return domain.RenderStream{Index: 1, SampleRate: 48000, Channels: 2}, e
	})
	if _, e = f.store.ClipAudioDetachCheck(changed, f.actor, f.project.ID, f.project.BranchID, f.a); errorCode(e) != "audio_detach_changed" {
		t.Fatal(e)
	}
}
