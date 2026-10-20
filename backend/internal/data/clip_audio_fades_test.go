package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"testing"
)

func TestClipAudioFadesCopyArchiveMergeAndUpsertBypass(t *testing.T) {
	f := newFadesFixture(t)
	ctx := context.Background()
	saveFades(t, f, f.a, 1000, 1000)
	f.execute(t, domain.Row{"operation": "trim", "usageId": f.a, "startTick": 500, "endTick": 3500})
	v := readFades(t, findTimelineClip(t, f.snapshot(t), f.a))
	newID := domain.ID()
	input := f.clip(newID, 8500, 1500, 3000)
	input["audioFades"] = v
	f.execute(t, domain.Row{"operation": "insert", "clip": input})
	if !reflect.DeepEqual(v, readFades(t, findTimelineClip(t, f.snapshot(t), newID))) {
		t.Fatal("copy lost window")
	}
	for _, edit := range []domain.Row{{"durationTick": 2000}, {"sourceInTick": 1200}, {"audioFades": nil}, {"audioFades": domain.ClipAudioFades{SchemaVersion: 1, Curve: "linear-amplitude", BasisDurationTick: 3000, OffsetTick: 0, FadeInTick: 1000, FadeOutTick: 1000}}} {
		before := visualSnapshotBytes(t, f)
		current := findTimelineClip(t, f.snapshot(t), f.a)
		body := f.clip(f.a, 500, 1500, 3000)
		for k, v := range edit {
			body[k] = v
		}
		c := envelope(f.actor, f.project, "clip.upsert", body, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(current, "revision"))})
		c.Scope.UsageIDs = []string{f.a}
		if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, c); e == nil {
			t.Fatal("upsert bypass accepted", edit)
		}
		if string(before) != string(visualSnapshotBytes(t, f)) {
			t.Fatal("upsert reject wrote")
		}
	}
	source, audit, e := f.store.ArchiveSnapshot(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	prepared := map[string]domain.Row{}
	for _, a := range source.Assets {
		row := fromAPI(a)
		row["storage_key"] = "audio-fades-metadata-archive"
		prepared[domain.String(a, "id")] = row
	}
	raw, _ := json.Marshal(audit)
	restored, e := f.store.ImportProject(ctx, f.actor, domain.ID(), Hash("fades archive"), "包络往返", source, prepared, raw)
	if e != nil {
		t.Fatal(e)
	}
	snap, e := f.store.Snapshot(ctx, f.actor, restored.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(v, readFades(t, findTimelineClip(t, snap, restored.IDMap[f.a]))) {
		t.Fatal("archive dropped window")
	}
	bad := source
	bad.Clips = append([]domain.Row{}, source.Clips...)
	bad.Clips[0] = cloneTimelineRow(bad.Clips[0])
	bad.Clips[0]["audioFades"] = domain.ClipAudioFades{SchemaVersion: 1, Curve: "linear-amplitude", BasisDurationTick: 10, OffsetTick: 0, FadeInTick: 5, FadeOutTick: 5}
	if _, e = ValidateArchiveGraph(bad); e == nil {
		t.Fatal("archive accepted incompatible window")
	}
	fork, _ := forkFixture(t, f.store, f.actor, f.project)
	var target domain.Row
	for _, r := range fork.Clips {
		if r["startTick"] == float64(500) {
			target = r
		}
	}
	if target == nil || !reflect.DeepEqual(v, readFades(t, target)) {
		t.Fatal("fork dropped window")
	}
	revs := map[string]int64{domain.String(target, "id"): int64(domain.Number(target, "revision"))}
	for _, tr := range fork.Tracks {
		if tr["id"] == target["trackId"] {
			revs[domain.String(tr, "id")] = int64(domain.Number(tr, "revision"))
		}
	}
	c := envelope(f.actor, fork.Project, "clip.audio.fades.set", domain.Row{"usageId": target["id"], "audioFades": domain.Row{"fadeInTick": 500, "fadeOutTick": 500}}, []string{domain.String(target, "entityId")}, revs)
	c.Scope.UsageIDs = []string{domain.String(target, "id")}
	if _, e = executeWithEditLeases(t, f.store, fadesContext(), f.actor, c); e != nil {
		t.Fatal(e)
	}
	merge := mergeFixture(t, f.store, f.actor, f.project, fork.Project.BranchID, allFields)
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, merge); e != nil {
		t.Fatal(e)
	}
	got := readFades(t, findTimelineClip(t, f.snapshot(t), f.a))
	if got.OffsetTick != 0 || got.BasisDurationTick != 3000 || got.FadeInTick != 500 {
		t.Fatal("merge lost reauthored intent", got)
	}
}

func TestClipAudioFadesReplaceRetainsWindowAndRequiresRealAudio(t *testing.T) {
	f := newFadesFixture(t)
	saveFades(t, f, f.a, 1000, 1000)
	f.execute(t, domain.Row{"operation": "trim", "usageId": f.a, "startTick": 500, "endTick": 3500})
	original := findTimelineClip(t, f.snapshot(t), f.a)
	want := readFades(t, original)
	aid, tid := domain.ID(), domain.ID()
	cmd := envelope(f.actor, f.project, "asset.import", domain.Row{"asset": domain.Row{"id": aid, "name": "replacement-video", "mime_type": "video/mp4", "size": 1, "sha256": strings.Repeat("1", 64), "storage_key": "fades-fixture/" + aid, "duration_ms": 12000}, "take": domain.Row{"id": tid, "entity_id": f.entity, "asset_id": aid, "label": "source mapped replacement"}}, []string{f.entity}, nil)
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	cmd = envelope(f.actor, f.project, "clip.replaceTake", domain.Row{"usageId": f.a, "oldTakeId": f.take, "newTakeId": tid, "sourceMap": domain.Row{"oldStartTick": 0, "oldEndTick": 12000, "newStartTick": 0, "newEndTick": 6000, "evidence": "独立测试明确两倍源时间对应"}}, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(original, "revision"))})
	cmd.Scope.UsageIDs = []string{f.a}
	before := visualSnapshotBytes(t, f)
	bad := WithClipAudioFadesProbe(context.Background(), func(context.Context, Principal, domain.Row, domain.Row) (domain.RenderStream, error) {
		return domain.RenderStream{}, domain.E("audio_fades_no_audio", "no audio")
	})
	if _, e := executeWithEditLeases(t, f.store, bad, f.actor, cmd); errorCode(e) != "audio_fades_no_audio" {
		t.Fatal(e)
	}
	if string(before) != string(visualSnapshotBytes(t, f)) {
		t.Fatal("failed replace wrote")
	}
	if _, e := executeWithEditLeases(t, f.store, fadesContext(), f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	got := findTimelineClip(t, f.snapshot(t), f.a)
	if !reflect.DeepEqual(want, readFades(t, got)) || got["durationTick"] != original["durationTick"] {
		t.Fatal("source mapping changed program envelope")
	}
}

func TestClipAudioFadesUndoOlderRetimeAndTrackMuteZeroVolume(t *testing.T) {
	f := newFadesFixture(t)
	rate := rateCommand(t, f, f.a, 2, 1)
	executeRate(t, f, rate)
	saveFades(t, f, f.a, 500, 500)
	before := visualSnapshotBytes(t, f)
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, rateUndo(f, rate.CommandID)); errorCode(e) != "undo_conflict" {
		t.Fatal(e)
	}
	if string(before) != string(visualSnapshotBytes(t, f)) {
		t.Fatal("old rate undo resized new envelope")
	}
	clear := fadesCommand(t, f, f.a, nil)
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, clear); e != nil {
		t.Fatal(e)
	}
	clip := findTimelineClip(t, f.snapshot(t), f.a)
	input := f.clip(f.a, 0, 1000, 2000)
	input["playbackRate"] = domain.Row{"numerator": 2, "denominator": 1}
	input["volume"] = 0
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, envelope(f.actor, f.project, "clip.upsert", input, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(clip, "revision"))})); e != nil {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, envelope(f.actor, f.project, "track.update", domain.Row{"id": f.track, "muted": true}, nil, map[string]int64{f.track: 1})); e != nil {
		t.Fatal(e)
	}
	c := saveFades(t, f, f.a, 500, 500)
	check, e := f.store.ClipAudioFadesCheck(fadesContext(), f.actor, f.project.ID, f.project.BranchID, f.a)
	if e != nil || check["volume"] != float64(0) || check["trackMuted"] != true {
		t.Fatal(check, e)
	}
	if _, e = executeWithEditLeases(t, f.store, context.Background(), f.actor, envelope(f.actor, f.project, "track.update", domain.Row{"id": f.track, "locked": true}, nil, map[string]int64{f.track: 2})); e != nil {
		t.Fatal(e)
	}
	if _, e = executeWithEditLeases(t, f.store, context.Background(), f.actor, undoFades(f, c.CommandID)); errorCode(e) != "track_locked" {
		t.Fatal(e)
	}
}

func fadesContext() context.Context {
	return WithClipAudioFadesProbe(context.Background(), func(context.Context, Principal, domain.Row, domain.Row) (domain.RenderStream, error) {
		return domain.RenderStream{Index: 1, Type: "audio", SampleRate: 48000, Channels: 2}, nil
	})
}
func newFadesFixture(t *testing.T) timelineFixture {
	f := newTimelineFixture(t)
	var audio string
	for _, r := range f.snapshot(t).Tracks {
		if r["kind"] == "audio" {
			audio = domain.String(r, "id")
			break
		}
	}
	if audio == "" {
		t.Fatal("no audio fixture track")
	}
	for _, id := range []string{f.a, f.b} {
		f.execute(t, domain.Row{"operation": "move", "usageId": id, "startTick": domain.Number(findTimelineClip(t, f.snapshot(t), id), "startTick"), "trackId": audio})
	}
	f.track = audio
	return f
}
func fadesCommand(t *testing.T, f timelineFixture, id string, v any) domain.Command {
	snap := f.snapshot(t)
	clip := findTimelineClip(t, snap, id)
	revs := map[string]int64{id: int64(domain.Number(clip, "revision"))}
	for _, r := range snap.Tracks {
		if r["id"] == clip["trackId"] {
			revs[domain.String(r, "id")] = int64(domain.Number(r, "revision"))
		}
	}
	c := envelope(f.actor, f.project, "clip.audio.fades.set", domain.Row{"usageId": id, "audioFades": v}, []string{domain.String(clip, "entityId")}, revs)
	c.Scope.UsageIDs = []string{id}
	return c
}
func saveFades(t *testing.T, f timelineFixture, id string, in, out int64) domain.Command {
	t.Helper()
	c := fadesCommand(t, f, id, domain.Row{"fadeInTick": in, "fadeOutTick": out})
	if _, e := executeWithEditLeases(t, f.store, fadesContext(), f.actor, c); e != nil {
		t.Fatal(e)
	}
	return c
}
func readFades(t *testing.T, row domain.Row) *domain.ClipAudioFades {
	t.Helper()
	v, e := domain.ClipAudioFadesFrom(row["audioFades"])
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func undoFades(f timelineFixture, id string) domain.Command {
	c := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": id}, []string{f.entity}, nil)
	c.Scope.UsageIDs = []string{f.a, f.b}
	return c
}
func TestClipAudioFadesPersistReplayReceiptAndFieldSafeUndo(t *testing.T) {
	f := newFadesFixture(t)
	addRateCaption(t, f)
	before := f.snapshot(t)
	for _, r := range before.Clips {
		if _, ok := r["audioFades"]; ok {
			t.Fatal("legacy null changes API bytes")
		}
	}
	c := saveFades(t, f, f.a, 1000, 1000)
	after := f.snapshot(t)
	v := readFades(t, findTimelineClip(t, after, f.a))
	if v == nil || v.BasisDurationTick != 4000 || v.OffsetTick != 0 {
		t.Fatal(v)
	}
	if readFades(t, findTimelineClip(t, after, f.b)) != nil || !reflect.DeepEqual(before.Captions, after.Captions) || !reflect.DeepEqual(before.Assets, after.Assets) {
		t.Fatal("unrelated content changed")
	}
	result, e := executeWithEditLeases(t, f.store, fadesContext(), f.actor, c)
	if e != nil || !result.Replayed {
		t.Fatal(result, e)
	}
	input := f.clip(f.a, 100, 1000, 4000)
	input["volume"] = 0.4
	cmd := envelope(f.actor, f.project, "clip.upsert", input, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(findTimelineClip(t, after, f.a), "revision"))})
	cmd.Scope.UsageIDs = []string{f.a}
	if _, e = executeWithEditLeases(t, f.store, context.Background(), f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	if _, e = executeWithEditLeases(t, f.store, context.Background(), f.actor, undoFades(f, c.CommandID)); e != nil {
		t.Fatal(e)
	}
	got := findTimelineClip(t, f.snapshot(t), f.a)
	if readFades(t, got) != nil || domain.Number(got, "volume") != 0.4 || domain.Number(got, "startTick") != 100 {
		t.Fatal(got)
	}
	receipt, e := f.store.ClipAudioFadesCommandReceipt(context.Background(), f.actor, f.project.ID, f.project.BranchID, f.a, c.CommandID)
	if e != nil || receipt["durationTick"] != int64(4000) || receipt["audioFades"] == nil {
		t.Fatal(receipt, e)
	}
	f.execute(t, domain.Row{"operation": "delete", "usageId": f.a})
	if _, e = f.store.ClipAudioFadesCommandReceipt(context.Background(), f.actor, f.project.ID, f.project.BranchID, f.a, c.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.ClipAudioFadesCommandReceipt(context.Background(), f.actor, f.project.ID, f.project.BranchID, f.b, c.CommandID); errorCode(e) != "not_found" {
		t.Fatal(e)
	}
}
func TestClipAudioFadesGuardsAndProbeAreAtomic(t *testing.T) {
	f := newFadesFixture(t)
	for name, mutate := range map[string]func(*domain.Command){"usage-cas": func(c *domain.Command) { delete(c.ExpectedRevisions, f.a) }, "track-cas": func(c *domain.Command) { delete(c.ExpectedRevisions, f.track) }, "stale": func(c *domain.Command) { c.ExpectedRevisions[f.a] = 999 }, "scope": func(c *domain.Command) { c.Scope.UsageIDs = nil }, "entity": func(c *domain.Command) { c.Scope.EntityIDs = nil }, "bad-duration": func(c *domain.Command) {
		c.Payload, _ = json.Marshal(domain.Row{"usageId": f.a, "audioFades": domain.Row{"fadeInTick": 4001, "fadeOutTick": 0}})
	}, "client-window": func(c *domain.Command) {
		c.Payload, _ = json.Marshal(domain.Row{"usageId": f.a, "audioFades": domain.ClipAudioFades{SchemaVersion: 1, Curve: "linear-amplitude", BasisDurationTick: 4000, OffsetTick: 0, FadeInTick: 1000, FadeOutTick: 0}})
	}} {
		t.Run(name, func(t *testing.T) {
			before := visualSnapshotBytes(t, f)
			c := fadesCommand(t, f, f.a, domain.Row{"fadeInTick": 1000, "fadeOutTick": 0})
			mutate(&c)
			if _, e := executeWithEditLeases(t, f.store, fadesContext(), f.actor, c); e == nil {
				t.Fatal("accepted")
			}
			if string(before) != string(visualSnapshotBytes(t, f)) {
				t.Fatal("rejection wrote")
			}
		})
	}
	c := fadesCommand(t, f, f.a, domain.Row{"fadeInTick": 1000, "fadeOutTick": 0})
	before := visualSnapshotBytes(t, f)
	ctx := WithClipAudioFadesProbe(context.Background(), func(context.Context, Principal, domain.Row, domain.Row) (domain.RenderStream, error) {
		return domain.RenderStream{}, domain.E("audio_fades_no_audio", "no audio")
	})
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, c); errorCode(e) != "audio_fades_no_audio" {
		t.Fatal(e)
	}
	if string(before) != string(visualSnapshotBytes(t, f)) {
		t.Fatal("probe failure wrote")
	}
	saveFades(t, f, f.a, 1000, 0)
	clear := fadesCommand(t, f, f.a, nil)
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, clear); e != nil {
		t.Fatal("clear depended on probe", e)
	}
	check, e := f.store.ClipAudioFadesCheck(fadesContext(), f.actor, f.project.ID, f.project.BranchID, f.a)
	if e != nil || check["sourceSize"] == nil || check["audioFades"] != nil {
		t.Fatal(check, e)
	}
}
func TestClipAudioFadesCausalUndoABAAndRateExtension(t *testing.T) {
	f := newFadesFixture(t)
	a := saveFades(t, f, f.a, 1000, 1000)
	saveFades(t, f, f.a, 500, 500)
	saveFades(t, f, f.a, 1000, 1000)
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, undoFades(f, a.CommandID)); errorCode(e) != "undo_conflict" {
		t.Fatal(e)
	}
	before := visualSnapshotBytes(t, f)
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, rateCommand(t, f, f.a, 2, 1)); errorCode(e) != "audio_fades_retime_required" {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, f.command(t, domain.Row{"operation": "trim", "usageId": f.a, "startTick": 0, "endTick": 4500})); errorCode(e) != "audio_fades_extend_required" {
		t.Fatal(e)
	}
	if string(before) != string(visualSnapshotBytes(t, f)) {
		t.Fatal("refused retime/extend wrote")
	}
}
func TestClipAudioFadesSplitTrimRippleAndUndo(t *testing.T) {
	for _, op := range []string{"split", "trim", "rippleDelete"} {
		t.Run(op, func(t *testing.T) {
			f := newFadesFixture(t)
			saveFades(t, f, f.a, 1000, 1000)
			body := domain.Row{"operation": op, "usageId": f.a, "atTick": 500, "startTick": 500, "endTick": 3500}
			if op == "rippleDelete" {
				body = domain.Row{"operation": op, "startTick": 500, "endTick": 3500, "trackIds": []string{f.track}}
			} else if op == "split" {
				body = domain.Row{"operation": op, "usageId": f.a, "atTick": 500}
			} else {
				delete(body, "atTick")
			}
			c := f.command(t, body)
			r, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, c)
			if e != nil {
				t.Fatal(e)
			}
			found := 0
			for _, clip := range f.snapshot(t).Clips {
				v := readFades(t, clip)
				if v == nil {
					continue
				}
				found++
				if v.BasisDurationTick != 4000 || v.FadeInTick != 1000 || v.FadeOutTick != 1000 {
					t.Fatal("lost basis", v)
				}
				if op == "trim" && v.OffsetTick != 500 {
					t.Fatal(v)
				}
				if op == "split" && domain.Number(clip, "startTick") == 500 && v.OffsetTick != 500 {
					t.Fatal(v)
				}
				if op == "rippleDelete" && domain.Number(clip, "startTick") == 500 && v.OffsetTick != 3500 {
					t.Fatal(v)
				}
			}
			want := 2
			if op == "trim" {
				want = 1
			}
			if found != want {
				t.Fatal(found, want)
			}
			undo := undoFades(f, c.CommandID)
			for id := range r.Revisions {
				undo.Scope.UsageIDs = append(undo.Scope.UsageIDs, id)
			}
			if _, e = executeWithEditLeases(t, f.store, context.Background(), f.actor, undo); e != nil {
				t.Fatal(e)
			}
			v := readFades(t, findTimelineClip(t, f.snapshot(t), f.a))
			if v.OffsetTick != 0 {
				t.Fatal("undo lost original", v)
			}
		})
	}
}

func TestClipAudioFadesInsertOverwriteCutsSlopesWithoutRestart(t *testing.T) {
	for _, operation := range []string{"insert", "overwrite"} {
		t.Run(operation, func(t *testing.T) {
			f := newFadesFixture(t)
			saveFades(t, f, f.a, 1000, 1000)
			length := 500
			if operation == "overwrite" {
				length = 3000
			}
			incoming := f.clip(domain.ID(), 500, 0, length)
			f.execute(t, domain.Row{"operation": operation, "clip": incoming})
			retained := 0
			for _, c := range f.snapshot(t).Clips {
				v := readFades(t, c)
				if v == nil {
					continue
				}
				retained++
				if v.BasisDurationTick != 4000 {
					t.Fatal(v)
				}
				if c["id"] == f.a {
					if v.OffsetTick != 0 || domain.Number(c, "durationTick") != 500 {
						t.Fatal(c)
					}
				} else {
					wantOffset, wantStart := int64(500), 1000.0
					if operation == "overwrite" {
						wantOffset, wantStart = 3500, 3500
					}
					if v.OffsetTick != wantOffset || domain.Number(c, "startTick") != wantStart {
						t.Fatal("timeline shift corrupted source envelope window", c)
					}
				}
			}
			if retained != 2 {
				t.Fatal(retained)
			}
		})
	}
}
func TestClipAudioFadesSaveLeaseRoleTrackAndReadonlyRevocation(t *testing.T) {
	f := newFadesFixture(t)
	c := fadesCommand(t, f, f.a, domain.Row{"fadeInTick": 500, "fadeOutTick": 500})
	before := visualSnapshotBytes(t, f)
	if _, e := f.store.Execute(fadesContext(), f.actor, c); errorCode(e) != "lease_required" {
		t.Fatal(e)
	}
	reader := f.actor
	reader.TokenScope = "read"
	if _, e := f.store.Execute(fadesContext(), reader, c); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if string(before) != string(visualSnapshotBytes(t, f)) {
		t.Fatal("lease/role denial wrote")
	}
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, envelope(f.actor, f.project, "track.update", domain.Row{"id": f.track, "locked": true}, nil, map[string]int64{f.track: 1})); e != nil {
		t.Fatal(e)
	}
	c = fadesCommand(t, f, f.a, domain.Row{"fadeInTick": 500, "fadeOutTick": 500})
	if _, e := executeWithEditLeases(t, f.store, fadesContext(), f.actor, c); errorCode(e) != "track_locked" {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, envelope(f.actor, f.project, "track.update", domain.Row{"id": f.track, "locked": false}, nil, map[string]int64{f.track: 2})); e != nil {
		t.Fatal(e)
	}
	ctx := WithClipAudioFadesProbe(context.Background(), func(ctx context.Context, p Principal, asset, clip domain.Row) (domain.RenderStream, error) {
		_, e := f.store.Pool.Exec(ctx, "UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2", p.WorkspaceID, p.UserID)
		return domain.RenderStream{Index: 1, Type: "audio", SampleRate: 48000, Channels: 2}, e
	})
	if v, e := f.store.ClipAudioFadesCheck(ctx, f.actor, f.project.ID, f.project.BranchID, f.a); errorCode(e) != "not_found" || v != nil {
		t.Fatal("late source result escaped revocation", v, e)
	}
}
func TestClipAudioFadesMergeRejectsIncompatibleDurationAtomically(t *testing.T) {
	f := newFadesFixture(t)
	saveFades(t, f, f.a, 1000, 1000)
	fork, _ := forkFixture(t, f.store, f.actor, f.project)
	var target domain.Row
	for _, r := range fork.Clips {
		if domain.Number(r, "startTick") == 0 {
			target = r
		}
	}
	ff := f
	ff.project = fork.Project
	ff.a = domain.String(target, "id")
	ff.entity = domain.String(target, "entityId")
	ff.track = domain.String(target, "trackId")
	// f.snapshot intentionally reads the default branch, so prepare this branch's
	// exact CAS and scope from the actual fork instead of reusing its convenience helper.
	revs := map[string]int64{}
	ids := []string{}
	for _, r := range fork.Clips {
		revs[domain.String(r, "id")] = int64(domain.Number(r, "revision"))
		ids = append(ids, domain.String(r, "id"))
	}
	for _, r := range fork.Tracks {
		revs[domain.String(r, "id")] = int64(domain.Number(r, "revision"))
	}
	trim := envelope(f.actor, fork.Project, "timeline.edit", domain.Row{"operation": "trim", "usageId": ff.a, "startTick": 0, "endTick": 2000}, []string{ff.entity}, revs)
	trim.Scope.UsageIDs = ids
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, trim); e != nil {
		t.Fatal(e)
	}
	snap, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, fork.Project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range snap.Clips {
		if r["id"] == ff.a {
			revs[ff.a] = int64(domain.Number(r, "revision"))
		}
	}
	set := envelope(f.actor, fork.Project, "clip.audio.fades.set", domain.Row{"usageId": ff.a, "audioFades": domain.Row{"fadeInTick": 500, "fadeOutTick": 500}}, []string{ff.entity}, revs)
	set.Scope.UsageIDs = []string{ff.a}
	if _, e = executeWithEditLeases(t, f.store, fadesContext(), f.actor, set); e != nil {
		t.Fatal(e)
	}
	merge := mergeFixture(t, f.store, f.actor, f.project, fork.Project.BranchID, func(d BranchDifference) []string {
		if d.ResourceType == "clip" {
			for _, field := range d.Fields {
				if field.Path == "audioFades" {
					return []string{"audioFades"}
				}
			}
		}
		return nil
	})
	before := visualSnapshotBytes(t, f)
	if _, e = executeWithEditLeases(t, f.store, context.Background(), f.actor, merge); e == nil {
		t.Fatal("merge combined incompatible window and duration")
	}
	if string(before) != string(visualSnapshotBytes(t, f)) {
		t.Fatal("failed merge changed branch")
	}
}

func TestClipAudioFadesUndoClearRejectsFasterRateAndEndTrimCausality(t *testing.T) {
	for _, mode := range []string{"clear-then-faster", "clear-then-rate-ABA", "end-trim-same-json"} {
		t.Run(mode, func(t *testing.T) {
			f := newFadesFixture(t)
			original := saveFades(t, f, f.a, 1000, 1000)
			undoID := original.CommandID
			if mode == "end-trim-same-json" {
				old := readFades(t, findTimelineClip(t, f.snapshot(t), f.a))
				f.execute(t, domain.Row{"operation": "trim", "usageId": f.a, "startTick": 0, "endTick": 2000})
				now := readFades(t, findTimelineClip(t, f.snapshot(t), f.a))
				if !reflect.DeepEqual(old, now) {
					t.Fatal("fixture must retain byte-equivalent envelope with changed window length")
				}
			} else {
				clear := fadesCommand(t, f, f.a, nil)
				if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, clear); e != nil {
					t.Fatal(e)
				}
				undoID = clear.CommandID
				rate := rateCommand(t, f, f.a, 2, 1)
				executeRate(t, f, rate)
				if mode == "clear-then-rate-ABA" {
					executeRate(t, f, rateUndo(f, rate.CommandID))
				}
			}
			before := visualSnapshotBytes(t, f)
			if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, undoFades(f, undoID)); errorCode(e) != "undo_conflict" {
				t.Fatal("late timing write must own window, even when original envelope fits", e)
			}
			if string(before) != string(visualSnapshotBytes(t, f)) {
				t.Fatal("refused undo wrote")
			}
		})
	}
}
func TestClipAudioFadesUndoClearAllowsMoveVolumeSlipAndMappedTake(t *testing.T) {
	f := newFadesFixture(t)
	saveFades(t, f, f.a, 1000, 1000)
	clear := fadesCommand(t, f, f.a, nil)
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, clear); e != nil {
		t.Fatal(e)
	}
	f.execute(t, domain.Row{"operation": "move", "usageId": f.a, "startTick": 100})
	f.execute(t, domain.Row{"operation": "slip", "usageId": f.a, "sourceInTick": 1200})
	current := findTimelineClip(t, f.snapshot(t), f.a)
	input := f.clip(f.a, 100, 1200, 4000)
	input["volume"] = 0.35
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, envelope(f.actor, f.project, "clip.upsert", input, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(current, "revision"))})); e != nil {
		t.Fatal(e)
	}
	aid, tid := domain.ID(), domain.ID()
	imported := envelope(f.actor, f.project, "asset.import", domain.Row{"asset": domain.Row{"id": aid, "name": "mapped", "mime_type": "video/mp4", "size": 1, "sha256": strings.Repeat("2", 64), "storage_key": "fades-mapped/" + aid, "duration_ms": 12000}, "take": domain.Row{"id": tid, "entity_id": f.entity, "asset_id": aid, "label": "mapped"}}, []string{f.entity}, nil)
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, imported); e != nil {
		t.Fatal(e)
	}
	current = findTimelineClip(t, f.snapshot(t), f.a)
	replace := envelope(f.actor, f.project, "clip.replaceTake", domain.Row{"usageId": f.a, "oldTakeId": f.take, "newTakeId": tid, "sourceMap": domain.Row{"oldStartTick": 0, "oldEndTick": 12000, "newStartTick": 0, "newEndTick": 6000, "evidence": "programme duration preserved by explicit source map"}}, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(current, "revision"))})
	replace.Scope.UsageIDs = []string{f.a}
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, replace); e != nil {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, undoFades(f, clear.CommandID)); e != nil {
		t.Fatal("unrelated local-time-preserving edits blocked restore", e)
	}
	got := findTimelineClip(t, f.snapshot(t), f.a)
	v := readFades(t, got)
	if v == nil || v.BasisDurationTick != 4000 || domain.Number(got, "volume") != 0.35 || domain.Number(got, "startTick") != 100 || domain.Number(got, "sourceInTick") != 600 || got["takeId"] != tid {
		t.Fatal(got)
	}
}
