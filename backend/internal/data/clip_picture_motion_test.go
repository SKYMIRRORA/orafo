package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func motionDataFixture(t *testing.T) timelineFixture {
	t.Helper()
	f := newTimelineFixture(t)
	if _, e := f.store.Pool.Exec(context.Background(), `UPDATE assets SET mime_type='image/png',width=160,height=160 WHERE id=(SELECT asset_id FROM takes WHERE id=$1)`, f.take); e != nil {
		t.Fatal(e)
	}
	return f
}
func motionValue(duration int64) domain.ClipPictureMotion {
	return domain.ClipPictureMotion{Version: 1, Timebase: 1000, Interpolation: "linear-bp-v1", BasisDurationTick: duration, OffsetTick: 0, End: domain.ClipPictureMotionEnd{Position: domain.ClipVisualPosition{XBP: 1200, YBP: -400}, ScaleBP: 12500}}
}
func motionCommand(t *testing.T, f timelineFixture, usage string, motion any) domain.Command {
	t.Helper()
	c := clipVisualCommand(t, f, usage, domain.DefaultClipVisual())
	c.Type = "clip.picture-motion.set"
	c.Payload, _ = json.Marshal(domain.Row{"usageId": usage, "visual": domain.DefaultClipVisual(), "pictureMotion": motion})
	return c
}
func setMotion(t *testing.T, f timelineFixture) domain.Command {
	t.Helper()
	c := motionCommand(t, f, f.a, motionValue(4000))
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, c); e != nil {
		t.Fatal(e)
	}
	return c
}
func motionFromClip(t *testing.T, row domain.Row) *domain.ClipPictureMotion {
	t.Helper()
	v, e := domain.ClipPictureMotionFrom(row["pictureMotion"])
	if e != nil {
		t.Fatal(e)
	}
	return v
}

func TestPictureMotionDataAtomicReceiptOmissionAndReplay(t *testing.T) {
	f := motionDataFixture(t)
	ctx := context.Background()
	c := setMotion(t, f)
	saved := f.snapshot(t)
	if _, ok := findTimelineClip(t, saved, f.b)["pictureMotion"]; ok {
		t.Fatal("nil field changed legacy snapshot")
	}
	r, e := f.store.ClipPictureMotionCommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, f.a, c.CommandID)
	if e != nil || r["usageRevision"] != int64(2) {
		t.Fatal(r, e)
	}
	replay, e := executeWithEditLeases(t, f.store, ctx, f.actor, c)
	if e != nil || !replay.Replayed {
		t.Fatal(e)
	}
	input := f.clip(f.a, 0, 1000, 4000)
	input["volume"] = 0.5
	u := envelope(f.actor, f.project, "clip.upsert", input, []string{f.entity}, map[string]int64{f.a: 2})
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, u); e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(motionFromClip(t, findTimelineClip(t, f.snapshot(t), f.a)), motionFromClip(t, findTimelineClip(t, saved, f.a))) {
		t.Fatal("omitted motion was changed")
	}
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, clipVisualCommand(t, f, f.a, nil)); errorCode(e) != "picture_motion_edit_required" {
		t.Fatal("legacy visual changed moving clip", e)
	}
	f.execute(t, domain.Row{"operation": "delete", "usageId": f.a})
	if _, e = f.store.ClipPictureMotionCommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, f.a, c.CommandID); e != nil {
		t.Fatal("deleted clip hid original receipt", e)
	}
}

func TestPictureMotionDataSplitTrimMoveAndUndo(t *testing.T) {
	f := motionDataFixture(t)
	ctx := context.Background()
	setMotion(t, f)
	split := f.command(t, domain.Row{"operation": "split", "usageId": f.a, "atTick": 1500})
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, split); e != nil {
		t.Fatal(e)
	}
	snap := f.snapshot(t)
	left := findTimelineClip(t, snap, f.a)
	if motionFromClip(t, left).OffsetTick != 0 || domain.Number(left, "durationTick") != 1500 {
		t.Fatal(left)
	}
	var right domain.Row
	for _, c := range snap.Clips {
		if domain.Number(c, "startTick") == 1500 {
			right = c
		}
	}
	if right == nil || motionFromClip(t, right).OffsetTick != 1500 || motionFromClip(t, right).BasisDurationTick != 4000 {
		t.Fatal(right)
	}
	undo := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": split.CommandID}, []string{f.entity}, nil)
	undo.Scope.UsageIDs = []string{f.a, domain.String(right, "id")}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, undo); e != nil {
		t.Fatal(e)
	}
	f.execute(t, domain.Row{"operation": "trim", "usageId": f.a, "startTick": 1000, "endTick": 3500})
	before := motionFromClip(t, findTimelineClip(t, f.snapshot(t), f.a))
	if before.OffsetTick != 1000 || before.BasisDurationTick != 4000 {
		t.Fatal(before)
	}
	f.execute(t, domain.Row{"operation": "move", "usageId": f.a, "startTick": 200})
	if !reflect.DeepEqual(before, motionFromClip(t, findTimelineClip(t, f.snapshot(t), f.a))) {
		t.Fatal("move reset trajectory")
	}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, f.command(t, domain.Row{"operation": "trim", "usageId": f.a, "startTick": 200, "endTick": 3000})); errorCode(e) != "picture_motion_extend_required" {
		t.Fatal("extended retained window", e)
	}
}

func TestPictureMotionDataGuardsAndReceiptMembership(t *testing.T) {
	f := motionDataFixture(t)
	ctx := context.Background()
	before := visualSnapshotBytes(t, f)
	for name, mutate := range map[string]func(*domain.Command){"scope": func(c *domain.Command) { c.Scope.UsageIDs = nil }, "revision": func(c *domain.Command) { c.ExpectedRevisions = nil }, "missing-visual": func(c *domain.Command) {
		c.Payload, _ = json.Marshal(domain.Row{"usageId": f.a, "pictureMotion": motionValue(4000)})
	}, "missing-motion": func(c *domain.Command) {
		c.Payload, _ = json.Marshal(domain.Row{"usageId": f.a, "visual": domain.DefaultClipVisual()})
	}, "null-start": func(c *domain.Command) {
		c.Payload, _ = json.Marshal(domain.Row{"usageId": f.a, "visual": nil, "pictureMotion": motionValue(4000)})
	}} {
		t.Run(name, func(t *testing.T) {
			c := motionCommand(t, f, f.a, motionValue(4000))
			mutate(&c)
			if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, c); e == nil {
				t.Fatal("invalid request committed")
			}
			if string(before) != string(visualSnapshotBytes(t, f)) {
				t.Fatal("rejection mutated snapshot")
			}
		})
	}
	c := setMotion(t, f)
	other := collabMember(t, f.store, f.actor, "viewer")
	if _, e := f.store.ClipPictureMotionCommandReceipt(ctx, other, f.project.ID, f.project.BranchID, f.a, c.CommandID); errorCode(e) != "not_found" {
		t.Fatal("other actor receipt", e)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	viewer := f.actor
	viewer.Role = "viewer"
	if _, e := f.store.ClipPictureMotionCommandReceipt(ctx, viewer, f.project.ID, f.project.BranchID, f.a, c.CommandID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, f.actor.WorkspaceID, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.ClipPictureMotionCommandReceipt(ctx, viewer, f.project.ID, f.project.BranchID, f.a, c.CommandID); e == nil {
		t.Fatal("revoked member read receipt")
	}
}

func TestPictureMotionDataArchiveBranchAndUnsupportedReplacement(t *testing.T) {
	f := motionDataFixture(t)
	ctx := context.Background()
	setMotion(t, f)
	fork, _ := forkFixture(t, f.store, f.actor, f.project)
	found := false
	for _, c := range fork.Clips {
		if domain.Number(c, "startTick") == 0 {
			found = motionFromClip(t, c) != nil
		}
	}
	if !found {
		t.Fatal("branch lost motion")
	}
	source, audit, e := f.store.ArchiveSnapshot(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	prepared := map[string]domain.Row{}
	for _, a := range source.Assets {
		row := fromAPI(a)
		row["storage_key"] = "metadata-only-motion-archive"
		prepared[domain.String(a, "id")] = row
	}
	raw, _ := json.Marshal(audit)
	imported, e := f.store.ImportProject(ctx, f.actor, domain.ID(), Hash("motion-archive"), "motion archive", source, prepared, raw)
	if e != nil {
		t.Fatal(e)
	}
	restored, e := f.store.Snapshot(ctx, f.actor, imported.Project.ID)
	if e != nil || motionFromClip(t, findTimelineClip(t, restored, imported.IDMap[f.a])) == nil {
		t.Fatal(e)
	}
	aid, tid := domain.ID(), domain.ID()
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "asset.import", domain.Row{"asset": domain.Row{"id": aid, "name": "unsupported video", "mime_type": "video/mp4", "size": 1, "sha256": Hash("video"), "storage_key": "metadata/" + aid, "duration_ms": 12000}, "take": domain.Row{"id": tid, "entity_id": f.entity, "asset_id": aid, "label": "unsupported"}}, []string{f.entity}, nil)); e != nil {
		t.Fatal(e)
	}
	c := envelope(f.actor, f.project, "clip.replaceTake", domain.Row{"usageId": f.a, "oldTakeId": f.take, "newTakeId": tid, "sourceMap": domain.Row{"oldStartTick": 0, "oldEndTick": 12000, "newStartTick": 0, "newEndTick": 12000, "evidence": "explicit complete source range"}}, []string{f.entity}, map[string]int64{f.a: 2})
	c.Scope.UsageIDs = []string{f.a}
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, c); errorCode(e) != "picture_motion_source_unsupported" {
		t.Fatal("replacement silently lost picture motion", e)
	}
}

func TestPictureMotionDataCutOperationsRetainWindows(t *testing.T) {
	for _, operation := range []string{"insert", "overwrite", "rippleDelete"} {
		t.Run(operation, func(t *testing.T) {
			f := motionDataFixture(t)
			setMotion(t, f)
			body := domain.Row{"operation": operation}
			if operation == "rippleDelete" {
				body["startTick"], body["endTick"], body["trackIds"] = 1000, 3000, []string{f.track}
			} else {
				duration := 1000
				if operation == "overwrite" {
					duration = 2000
				}
				body["clip"] = f.clip(domain.ID(), 1000, 0, duration)
			}
			f.execute(t, body)
			var windows [][3]int64
			for _, r := range f.snapshot(t).Clips {
				m := motionFromClip(t, r)
				if m != nil {
					if m.BasisDurationTick != 4000 || m.End != motionValue(4000).End {
						t.Fatal("cut changed trajectory endpoints", m)
					}
					windows = append(windows, [3]int64{int64(domain.Number(r, "startTick")), m.OffsetTick, int64(domain.Number(r, "durationTick"))})
				}
			}
			want := map[string][][3]int64{"insert": {{0, 0, 1000}, {2000, 1000, 3000}}, "overwrite": {{0, 0, 1000}, {3000, 3000, 1000}}, "rippleDelete": {{0, 0, 1000}, {1000, 3000, 1000}}}[operation]
			if len(windows) != 2 {
				t.Fatal(windows)
			}
			for _, expected := range want {
				found := false
				for _, actual := range windows {
					found = found || actual == expected
				}
				if !found {
					t.Fatal(windows, want)
				}
			}
		})
	}
}

func TestPictureMotionDataUndoCannotOverwriteLaterTrajectory(t *testing.T) {
	f := motionDataFixture(t)
	ctx := context.Background()
	first := setMotion(t, f)
	newMotion := motionValue(4000)
	newMotion.End.ScaleBP = 15000
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, motionCommand(t, f, f.a, newMotion)); e != nil {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, motionCommand(t, f, f.a, motionValue(4000))); e != nil {
		t.Fatal(e)
	}
	before := visualSnapshotBytes(t, f)
	undo := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": first.CommandID}, []string{f.entity}, nil)
	undo.Scope.UsageIDs = []string{f.a}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, undo); errorCode(e) != "undo_conflict" {
		t.Fatal("ABA overwrite", e)
	}
	if string(before) != string(visualSnapshotBytes(t, f)) {
		t.Fatal("rejected undo wrote")
	}
}
