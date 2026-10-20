package data

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"orafo/internal/domain"
)

func graphicFirstTrackFixture(t *testing.T) (timelineFixture, domain.Command, domain.GraphicClipApplyV1) {
	t.Helper()
	f := newTimelineFixture(t)
	// This is a domain metadata fixture. Actual decoded audio and rendering are
	// covered by the HTTP/Temporal workflow and the independent live project.
	if _, err := f.store.Pool.Exec(context.Background(), `UPDATE tracks SET kind='audio' WHERE id=$1`, f.track); err != nil {
		t.Fatal(err)
	}
	c, input := graphicApplyFixture(t, f, domain.GraphicAnchorV1{Absolute: &domain.GraphicAbsoluteAnchorV1{Kind: "absolute", StartTick: 0}})
	input.CreateTrack, input.TrackID = true, domain.ID()
	c.ExpectedRevisions[input.TrackID] = 0
	c.Payload, _ = json.Marshal(input)
	return f, c, input
}

func TestGraphicFirstVisualTrackPGAtomicCreateRecoveryRollback(t *testing.T) {
	f, c, input := graphicFirstTrackFixture(t)
	ctx := context.Background()
	before := f.snapshot(t)
	// Failed lease acquisition must leave no empty new track or partial design.
	if _, err := f.store.Execute(ctx, f.actor, c); errorCode(err) != "lease_required" {
		t.Fatalf("missing timeline lease: %v", err)
	}
	rolledBack := f.snapshot(t)
	if !reflect.DeepEqual(before.Tracks, rolledBack.Tracks) || !reflect.DeepEqual(before.Clips, rolledBack.Clips) || !reflect.DeepEqual(before.Entities, rolledBack.Entities) {
		t.Fatal("failed first graphic leaked creative data")
	}
	result, err := executeWithEditLeases(t, f.store, ctx, f.actor, c)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Changes) != 4 || result.Revisions[input.TrackID] != 1 {
		t.Fatal("track, design, card and clip must form one transaction", result)
	}
	after := f.snapshot(t)
	if len(after.Tracks) != len(before.Tracks)+1 || len(after.Clips) != len(before.Clips)+1 {
		t.Fatal("unexpected new timeline objects")
	}
	for _, clip := range before.Clips {
		if !reflect.DeepEqual(clip, findTimelineClip(t, after, domain.String(clip, "id"))) {
			t.Fatal("adding graphic changed original media clip")
		}
	}
	for _, track := range before.Tracks {
		found := false
		for _, current := range after.Tracks {
			if reflect.DeepEqual(track, current) {
				found = true
			}
		}
		if !found {
			t.Fatal("original track changed")
		}
	}
	var newTrack domain.Row
	for _, row := range after.Tracks {
		if domain.String(row, "id") == input.TrackID {
			newTrack = row
		}
	}
	if newTrack == nil || newTrack["kind"] != "video" || newTrack["name"] != "动态包装" || newTrack["locked"] != false || newTrack["muted"] != false {
		t.Fatal("first visual track not usable", newTrack)
	}
	if replay, err := f.store.Execute(ctx, f.actor, c); err != nil || !replay.Replayed || !reflect.DeepEqual(f.snapshot(t).Tracks, after.Tracks) {
		t.Fatal("same original request created a second track", err)
	}
	receipt, err := f.store.CommandReceipt(ctx, f.actor, f.project.ID, f.project.BranchID, c.CommandID)
	if err != nil || receipt.State != "accepted" || receipt.Request == nil || !reflect.DeepEqual(receipt.Request.Payload, c.Payload) {
		t.Fatal("full first-track request not recoverable", err)
	}
	if root := os.Getenv("ORAFO_GRAPHIC_HTTP_EVIDENCE"); root != "" {
		dir := filepath.Join(root, t.Name())
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		for name, value := range map[string]any{"command.json": c, "receipt.json": receipt, "snapshot.json": after} {
			raw, err := json.MarshalIndent(value, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, name), raw, 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// A later second graphic must reuse the now-existing visual track.
	second, next := graphicApplyFixture(t, f, input.Anchor)
	next.TrackID, next.CreateTrack = domain.ID(), true
	second.ExpectedRevisions[next.TrackID] = 0
	second.Payload, _ = json.Marshal(next)
	if _, err := executeWithEditLeases(t, f.store, ctx, f.actor, second); errorCode(err) != "revision_conflict" {
		t.Fatal("second visual track bypassed current timeline", err)
	}
	if !reflect.DeepEqual(f.snapshot(t).Tracks, after.Tracks) {
		t.Fatal("rejected duplicate changed tracks")
	}
	undo := envelope(f.actor, f.project, "command.undo", domain.Row{"commandId": c.CommandID}, []string{input.DesignEntityID}, nil)
	if _, err := executeWithEditLeases(t, f.store, ctx, f.actor, undo); err != nil {
		t.Fatal("first graphic cannot undo its own empty new track", err)
	}
	restored := f.snapshot(t)
	if !reflect.DeepEqual(before.Tracks, restored.Tracks) || !reflect.DeepEqual(before.Clips, restored.Clips) || !reflect.DeepEqual(before.Entities, restored.Entities) {
		t.Fatal("undo changed original media or retained the new visual track")
	}
}

func TestGraphicFirstVisualTrackStrictIntent(t *testing.T) {
	input := domain.GraphicClipApplyV1{Version: 1, ClipID: domain.ID(), DesignEntityID: domain.ID(), TrackID: domain.ID(), CreateTrack: true, Title: "包装", TitleLayerID: "title", SubtitleLayerID: "subtitle", Document: graphicDocumentFixture(), Timing: domain.GraphicTimingV1{Version: 1, Timebase: 1000, DurationTick: 4500, EntryTick: 400, ExitTick: 300, MinimumHoldTick: 1000}, Anchor: domain.GraphicAnchorV1{Absolute: &domain.GraphicAbsoluteAnchorV1{Kind: "absolute", StartTick: 0}}}
	raw, _ := json.Marshal(input)
	if _, err := domain.DecodeGraphicClipApplyV1(raw); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []any{false, nil, "true", 1} {
		row := graphicRow(input)
		row["createTrack"] = bad
		raw, _ = json.Marshal(row)
		if _, err := domain.DecodeGraphicClipApplyV1(raw); err == nil {
			t.Fatalf("invalid explicit track intent accepted: %v", bad)
		}
	}
	input.TrackID = input.DesignEntityID
	raw, _ = json.Marshal(input)
	if _, err := domain.DecodeGraphicClipApplyV1(raw); err == nil {
		t.Fatal("new track shares design identity")
	}
}

func TestGraphicFirstVisualTrackPGExplicitIntentAndExistingTrackGuard(t *testing.T) {
	for _, scenario := range []string{"missing-cas", "nonzero-cas", "missing-intent", "occupied-id", "existing-locked-visual", "missing-clip-cas", "missing-design-cas"} {
		t.Run(scenario, func(t *testing.T) {
			f, c, input := graphicFirstTrackFixture(t)
			ctx := context.Background()
			switch scenario {
			case "missing-cas":
				delete(c.ExpectedRevisions, input.TrackID)
			case "nonzero-cas":
				c.ExpectedRevisions[input.TrackID] = 2
			case "missing-intent":
				input.CreateTrack = false
			case "occupied-id":
				input.TrackID = f.track
				c.ExpectedRevisions[f.track] = 0
			case "existing-locked-visual":
				if _, err := f.store.Pool.Exec(ctx, `UPDATE tracks SET kind='video',locked=true WHERE id=$1`, f.track); err != nil {
					t.Fatal(err)
				}
			case "missing-clip-cas":
				delete(c.ExpectedRevisions, input.ClipID)
			case "missing-design-cas":
				delete(c.ExpectedRevisions, input.DesignEntityID)
			}
			c.Payload, _ = json.Marshal(input)
			before := f.snapshot(t)
			if _, err := executeWithEditLeases(t, f.store, ctx, f.actor, c); err == nil {
				t.Fatal("invalid first-track intent accepted")
			}
			after := f.snapshot(t)
			if !reflect.DeepEqual(before.Tracks, after.Tracks) || !reflect.DeepEqual(before.Clips, after.Clips) || !reflect.DeepEqual(before.Entities, after.Entities) {
				t.Fatal("rejection changed creative objects")
			}
		})
	}
}
