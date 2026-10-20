package data

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func clipVisualCommand(t *testing.T, f timelineFixture, usage string, visual any) domain.Command {
	t.Helper()
	clip := findTimelineClip(t, f.snapshot(t), usage)
	c := envelope(f.actor, f.project, "clip.visual.set", domain.Row{"usageId": usage, "visual": visual}, []string{domain.String(clip, "entityId")}, map[string]int64{usage: int64(domain.Number(clip, "revision"))})
	c.Scope.UsageIDs = []string{usage}
	return c
}
func setTestClipVisual(t *testing.T, f timelineFixture, usage string, visual any) domain.Command {
	t.Helper()
	c := clipVisualCommand(t, f, usage, visual)
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, c); e != nil {
		t.Fatal(e)
	}
	return c
}
func assertVisual(t *testing.T, row domain.Row, want *domain.ClipVisual) {
	t.Helper()
	got, e := domain.ClipVisualFrom(row["visual"])
	if e != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("visual mismatch: %+v, want %+v; %v", got, want, e)
	}
}
func visualSnapshotBytes(t *testing.T, f timelineFixture) []byte {
	t.Helper()
	b, e := json.Marshal(f.snapshot(t))
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestClipVisualPerUsageUpsertOmissionAndFieldSafeUndo(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	before := f.snapshot(t)
	for _, c := range before.Clips {
		if _, exists := c["visual"]; exists {
			t.Fatal("legacy API acquired a null field")
		}
	}
	v := domain.DefaultClipVisual()
	v.Crop.LeftBP = 1700
	v.Position.YBP = -750
	v.ScaleBP = 12500
	v.OpacityBP = 5500
	c := clipVisualCommand(t, f, f.a, v)
	r, e := executeWithEditLeases(t, f.store, ctx, f.actor, c)
	if e != nil || len(r.Changes) != 1 || !reflect.DeepEqual(r.Changes[0].Fields, []string{"visual"}) {
		t.Fatalf("only visual may change: %+v %v", r, e)
	}
	after := f.snapshot(t)
	assertVisual(t, findTimelineClip(t, after, f.a), &v)
	assertVisual(t, findTimelineClip(t, after, f.b), nil)
	for _, field := range []string{"startTick", "durationTick", "sourceInTick", "takeId", "trackId", "volume", "playbackRate"} {
		if !reflect.DeepEqual(findTimelineClip(t, before, f.a)[field], findTimelineClip(t, after, f.a)[field]) {
			t.Fatal("unrelated field changed", field)
		}
	}
	if !reflect.DeepEqual(before.Assets, after.Assets) || !reflect.DeepEqual(before.Takes, after.Takes) {
		t.Fatal("visual wrote source media")
	}
	replayed, e := executeWithEditLeases(t, f.store, ctx, f.actor, c)
	if e != nil || !replayed.Replayed {
		t.Fatal("exact identity did not replay", e)
	}
	input := f.clip(f.a, 200, 1000, 3500)
	input["volume"] = 0.4
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "clip.upsert", input, []string{f.entity}, map[string]int64{f.a: 2})); e != nil {
		t.Fatal(e)
	}
	assertVisual(t, findTimelineClip(t, f.snapshot(t), f.a), &v)
	undo := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": c.CommandID}, []string{f.entity}, nil)
	if _, e = executeWithEditLeases(t, f.store, ctx, f.actor, undo); e != nil {
		t.Fatal(e)
	}
	final := findTimelineClip(t, f.snapshot(t), f.a)
	assertVisual(t, final, nil)
	if domain.Number(final, "volume") != 0.4 || domain.Number(final, "startTick") != 200 || domain.Number(final, "durationTick") != 3500 {
		t.Fatal("visual undo reverted later independent edits")
	}
	if _, exists := final["visual"]; exists {
		t.Fatal("reset legacy API must omit visual")
	}
}

func TestClipVisualGuardsLeaveSnapshotUnchanged(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	v := domain.DefaultClipVisual()
	for name, mutate := range map[string]func(*domain.Command){
		"revision-missing": func(c *domain.Command) { c.ExpectedRevisions = nil },
		"revision-stale":   func(c *domain.Command) { c.ExpectedRevisions[f.a] = 5 },
		"usage-scope":      func(c *domain.Command) { c.Scope.UsageIDs = []string{f.b} },
		"entity-scope":     func(c *domain.Command) { c.Scope.EntityIDs = nil },
		"missing-visual":   func(c *domain.Command) { c.Payload, _ = json.Marshal(domain.Row{"usageId": f.a}) },
		"unknown": func(c *domain.Command) {
			c.Payload, _ = json.Marshal(domain.Row{"usageId": f.a, "visual": v, "rotate": 0})
		},
		"empty-crop": func(c *domain.Command) {
			bad := v
			bad.Crop.LeftBP, bad.Crop.RightBP = 5000, 5000
			c.Payload, _ = json.Marshal(domain.Row{"usageId": f.a, "visual": bad})
		},
		"partial": func(c *domain.Command) {
			c.Payload, _ = json.Marshal(domain.Row{"usageId": f.a, "visual": domain.Row{"opacityBP": 5000}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			before := visualSnapshotBytes(t, f)
			c := clipVisualCommand(t, f, f.a, v)
			mutate(&c)
			if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, c); e == nil {
				t.Fatal("invalid command accepted")
			}
			if string(before) != string(visualSnapshotBytes(t, f)) {
				t.Fatal("rejected command wrote domain state")
			}
		})
	}
	c := clipVisualCommand(t, f, f.a, v)
	if _, e := f.store.Execute(ctx, f.actor, c); errorCode(e) != "lease_required" {
		t.Fatalf("missing lease: %v", e)
	}
	reader := f.actor
	reader.TokenScope = "read"
	if _, e := f.store.Execute(ctx, reader, c); errorCode(e) != "forbidden" {
		t.Fatal("read token wrote", e)
	}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "track.update", domain.Row{"id": f.track, "locked": true}, nil, map[string]int64{f.track: 1})); e != nil {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, c); errorCode(e) != "track_locked" {
		t.Fatal("locked track wrote", e)
	}
}

func TestClipVisualResetUndoConflictAndLockedUndo(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	v := domain.DefaultClipVisual()
	v.OpacityBP = 1000
	first := setTestClipVisual(t, f, f.a, v)
	reset := setTestClipVisual(t, f, f.a, nil)
	assertVisual(t, findTimelineClip(t, f.snapshot(t), f.a), nil)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": reset.CommandID}, []string{f.entity}, nil)); e != nil {
		t.Fatal(e)
	}
	assertVisual(t, findTimelineClip(t, f.snapshot(t), f.a), &v)
	v.OpacityBP = 2000
	setTestClipVisual(t, f, f.a, v)
	undo := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": first.CommandID}, []string{f.entity}, nil)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, undo); errorCode(e) != "undo_conflict" {
		t.Fatal("later visual edit overwritten", e)
	}
	latest := setTestClipVisual(t, f, f.a, nil)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "track.update", domain.Row{"id": f.track, "locked": true}, nil, map[string]int64{f.track: 1})); e != nil {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": latest.CommandID}, []string{f.entity}, nil)); errorCode(e) != "track_locked" {
		t.Fatal("locked undo succeeded", e)
	}
	assertVisual(t, findTimelineClip(t, f.snapshot(t), f.a), nil)
}

func TestClipVisualReceiptExactScopeSurvivesDeleteAndNoWrites(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	v := domain.DefaultClipVisual()
	c := setTestClipVisual(t, f, f.a, v)
	other := collabMember(t, f.store, f.actor, "editor")
	before := visualSnapshotBytes(t, f)
	r, e := f.store.ClipVisualCommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, f.a, c.CommandID)
	if e != nil || r["actorId"] != f.actor.UserID || r["usageId"] != f.a || r["type"] != "clip.visual.set" || r["branchId"] != f.project.BranchID || r["commandId"] != c.CommandID {
		t.Fatal("wrong receipt", r, e)
	}
	assertVisual(t, r, &v)
	for _, tc := range []struct {
		actor             Principal
		branch, usage, id string
	}{{other, f.project.BranchID, f.a, c.CommandID}, {f.actor, domain.ID(), f.a, c.CommandID}, {f.actor, f.project.BranchID, f.b, c.CommandID}, {f.actor, f.project.BranchID, f.a, domain.ID()}} {
		if _, e := f.store.ClipVisualCommandReceipt(ctx, tc.actor, f.project.ID, tc.branch, tc.usage, tc.id); errorCode(e) != "not_found" {
			t.Fatal("foreign/missing receipt exposed", e)
		}
	}
	if string(before) != string(visualSnapshotBytes(t, f)) {
		t.Fatal("GET receipt changed domain state")
	}
	f.execute(t, domain.Row{"operation": "delete", "usageId": f.a})
	if _, e = f.store.ClipVisualCommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, f.a, c.CommandID); e != nil {
		t.Fatal("later deletion hid committed receipt", e)
	}
}

func TestClipVisualTimelineEditsAndCopyPreserveIntent(t *testing.T) {
	f := newTimelineFixture(t)
	v := domain.DefaultClipVisual()
	v.Crop.TopBP = 1700
	v.ScaleBP = 2500
	setTestClipVisual(t, f, f.a, v)
	f.execute(t, domain.Row{"operation": "split", "usageId": f.a, "atTick": 2000})
	for _, c := range f.snapshot(t).Clips {
		if c["id"] != f.b {
			assertVisual(t, c, &v)
		}
	}
	f.execute(t, domain.Row{"operation": "trim", "usageId": f.a, "startTick": 200, "endTick": 1800})
	f.execute(t, domain.Row{"operation": "slip", "usageId": f.a, "sourceInTick": 500})
	f.execute(t, domain.Row{"operation": "move", "usageId": f.a, "startTick": 300})
	assertVisual(t, findTimelineClip(t, f.snapshot(t), f.a), &v)
	for _, operation := range []string{"insert", "overwrite"} {
		id := domain.ID()
		incoming := f.clip(id, 10000, 0, 1000)
		incoming["visual"] = v
		f.execute(t, domain.Row{"operation": operation, "clip": incoming})
		assertVisual(t, findTimelineClip(t, f.snapshot(t), id), &v)
	}
	var audio string
	for _, tr := range f.snapshot(t).Tracks {
		if tr["kind"] == "audio" {
			audio = domain.String(tr, "id")
		}
	}
	if _, e := executeWithEditLeases(t, f.store, context.Background(), f.actor, f.command(t, domain.Row{"operation": "move", "usageId": f.a, "startTick": 300, "trackId": audio})); errorCode(e) != "invalid_clip_visual" {
		t.Fatal("visual silently ignored on audio track", e)
	}
}

func TestClipVisualArchiveRoundtripAndValidation(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	v := domain.DefaultClipVisual()
	v.Crop.BottomBP = 2900
	v.OpacityBP = 0
	setTestClipVisual(t, f, f.a, v)
	source, audit, e := f.store.ArchiveSnapshot(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	prepared := map[string]domain.Row{}
	for _, asset := range source.Assets {
		row := fromAPI(asset)
		row["storage_key"] = "metadata-only-visual-archive"
		prepared[domain.String(asset, "id")] = row
	}
	auditJSON, _ := json.Marshal(audit)
	r, e := f.store.ImportProject(ctx, f.actor, domain.ID(), Hash("clip-visual-archive"), "片段画面往返", source, prepared, auditJSON)
	if e != nil {
		t.Fatal(e)
	}
	restored, e := f.store.Snapshot(ctx, f.actor, r.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	assertVisual(t, findTimelineClip(t, restored, r.IDMap[f.a]), &v)
	assertVisual(t, findTimelineClip(t, restored, r.IDMap[f.b]), nil)
	for _, bad := range []any{domain.Row{"version": 1}, "ignored", []any{}, domain.Row{"version": 1, "crop": domain.Row{}, "position": domain.Row{}, "scaleBP": 10000, "opacityBP": 10000}} {
		copy := source
		copy.Clips = append([]domain.Row{}, source.Clips...)
		copy.Clips[0] = cloneTimelineRow(source.Clips[0])
		copy.Clips[0]["visual"] = bad
		if _, e = ValidateArchiveGraph(copy); e == nil {
			t.Fatal("archive silently dropped invalid visual")
		}
	}
}

func TestClipVisualBranchForkAndMerge(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	v := domain.DefaultClipVisual()
	v.Position.XBP = 950
	setTestClipVisual(t, f, f.a, v)
	fork, _ := forkFixture(t, f.store, f.actor, f.project)
	var target domain.Row
	for _, clip := range fork.Clips {
		if domain.Number(clip, "startTick") == 0 {
			target = clip
		}
	}
	assertVisual(t, target, &v)
	v.Crop.RightBP = 2500
	c := envelope(f.actor, fork.Project, "clip.visual.set", domain.Row{"usageId": target["id"], "visual": v}, []string{domain.String(target, "entityId")}, map[string]int64{domain.String(target, "id"): int64(domain.Number(target, "revision"))})
	c.Scope.UsageIDs = []string{domain.String(target, "id")}
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, c); e != nil {
		t.Fatal(e)
	}
	merge := mergeFixture(t, f.store, f.actor, f.project, fork.Project.BranchID, allFields)
	if _, e := executeWithEditLeases(t, f.store, ctx, f.actor, merge); e != nil {
		t.Fatal(e)
	}
	assertVisual(t, findTimelineClip(t, f.snapshot(t), f.a), &v)
	assertVisual(t, findTimelineClip(t, f.snapshot(t), f.b), nil)
}

func TestClipVisualTakeReplacementPreservesNormalizedIntent(t *testing.T) {
	f := newTimelineFixture(t)
	ctx := context.Background()
	v := domain.DefaultClipVisual()
	v.Crop.LeftBP = 1250
	setTestClipVisual(t, f, f.a, v)
	makeTake := func(mime string) string {
		aid, tid := domain.ID(), domain.ID()
		_, e := executeWithEditLeases(t, f.store, ctx, f.actor, envelope(f.actor, f.project, "asset.import", domain.Row{"asset": domain.Row{"id": aid, "name": "metadata replacement", "mime_type": mime, "size": 1, "sha256": strings.Repeat("1", 64), "storage_key": "metadata/" + aid, "duration_ms": 12000, "width": 600, "height": 400}, "take": domain.Row{"id": tid, "entity_id": f.entity, "asset_id": aid, "label": "replacement metadata"}}, []string{f.entity}, nil))
		if e != nil {
			t.Fatal(e)
		}
		return tid
	}
	for _, mime := range []string{"audio/wav", "video/mp4"} {
		tid := makeTake(mime)
		clip := findTimelineClip(t, f.snapshot(t), f.a)
		cmd := envelope(f.actor, f.project, "clip.replaceTake", domain.Row{"usageId": f.a, "oldTakeId": f.take, "newTakeId": tid, "sourceMap": domain.Row{"oldStartTick": 0, "oldEndTick": 12000, "newStartTick": 0, "newEndTick": 12000, "evidence": "明确的完整同速源时间映射"}}, []string{f.entity}, map[string]int64{f.a: int64(domain.Number(clip, "revision"))})
		cmd.Scope.UsageIDs = []string{f.a}
		_, e := executeWithEditLeases(t, f.store, ctx, f.actor, cmd)
		if mime == "audio/wav" {
			if errorCode(e) != "invalid_clip_visual" {
				t.Fatal("replacement lost picture semantics", e)
			}
		} else if e != nil {
			t.Fatal(e)
		}
		assertVisual(t, findTimelineClip(t, f.snapshot(t), f.a), &v)
	}
}
