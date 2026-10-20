package data

import (
	"context"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestClipReplacementProtectsUsagesAndRequiresVerifiedMapping(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	entity := createEntity(t, s, p, proj)
	makeTake := func(duration int) string {
		asset, take := domain.ID(), domain.ID()
		cmd := envelope(p, proj, "asset.import", domain.Row{"asset": domain.Row{"id": asset, "name": "domain-test-fixture.mp4", "mime_type": "video/mp4", "size": 1, "sha256": strings.Repeat("0", 64), "storage_key": "domain-test-only/" + asset, "duration_ms": duration}, "take": domain.Row{"id": take, "entity_id": entity, "asset_id": asset, "label": "domain test metadata"}}, []string{entity}, nil)
		if _, e := executeWithEditLeases(t, s, ctx, p, cmd); e != nil {
			t.Fatal(e)
		}
		return take
	}
	old, newTake, tooShort := makeTake(8000), makeTake(16000), makeTake(2000)
	snap, _ := s.Snapshot(ctx, p, proj.ID)
	var track string
	for _, tr := range snap.Tracks {
		if tr["kind"] == "video" {
			track = domain.String(tr, "id")
		}
	}
	usage, other := domain.ID(), domain.ID()
	clipPayload := func(id, take string) domain.Row {
		return domain.Row{"id": id, "entityId": entity, "takeId": take, "kind": "media", "trackId": track, "startTick": 12000, "sourceInTick": 1000, "durationTick": 3000, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 0.7}
	}
	for _, id := range []string{usage, other} {
		if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, proj, "clip.upsert", clipPayload(id, old), []string{entity}, nil)); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, proj, "clip.upsert", clipPayload(usage, newTake), []string{entity}, map[string]int64{usage: 1})); errorCode(e) != "replacement_plan_required" {
		t.Fatalf("generic upsert replaced a Take: %v", e)
	}
	mapping := domain.Row{"oldStartTick": 0, "oldEndTick": 8000, "newStartTick": 0, "newEndTick": 16000, "evidence": "用户确认完整素材范围对应，新素材时长为两倍"}
	replace := func(take string, sourceMap domain.Row) domain.Command {
		return envelope(p, proj, "clip.replaceTake", domain.Row{"usageId": usage, "oldTakeId": old, "newTakeId": take, "sourceMap": sourceMap}, []string{entity}, map[string]int64{usage: 1})
	}
	if _, e := executeWithEditLeases(t, s, ctx, p, replace(tooShort, mapping)); errorCode(e) != "source_range_exceeded" {
		t.Fatalf("out-of-bounds map accepted: %v", e)
	}
	incomplete := domain.Row{"oldStartTick": 1000, "oldEndTick": 2000, "newStartTick": 0, "newEndTick": 2000, "evidence": "不完整映射"}
	if _, e := executeWithEditLeases(t, s, ctx, p, replace(newTake, incomplete)); errorCode(e) != "source_map_incomplete" {
		t.Fatalf("incomplete source map accepted: %v", e)
	}
	cmd := replace(newTake, mapping)
	if _, e := executeWithEditLeases(t, s, ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	snap, _ = s.Snapshot(ctx, p, proj.ID)
	for _, clip := range snap.Clips {
		if clip["id"] == usage {
			rate := domain.DecodeRow(clip["playbackRate"])
			if clip["takeId"] != newTake || domain.Number(clip, "sourceInTick") != 2000 || domain.Number(rate, "numerator") != 2 || domain.Number(clip, "startTick") != 12000 || domain.Number(clip, "durationTick") != 3000 || domain.Number(clip, "volume") != 0.7 || clip["trackId"] != track {
				t.Fatalf("replacement changed protected editing %+v", clip)
			}
		} else if clip["takeId"] != old {
			t.Fatal("replacement escaped to another usage")
		}
	}
	var plans int
	s.Pool.QueryRow(ctx, `SELECT count(*) FROM clip_replacement_plans WHERE clip_id=$1`, usage).Scan(&plans)
	if plans != 1 {
		t.Fatal("missing persisted replacement plan")
	}
	if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, proj, "command.undo", domain.Row{"commandId": cmd.CommandID}, []string{entity}, nil)); e != nil {
		t.Fatal(e)
	}
	snap, _ = s.Snapshot(ctx, p, proj.ID)
	for _, clip := range snap.Clips {
		if clip["id"] == usage && (clip["takeId"] != old || domain.Number(clip, "sourceInTick") != 1000) {
			t.Fatal("scoped replacement undo failed")
		}
	}
}

func TestImageClipReplacementRejectsUnrepresentableRate(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	entity := createEntity(t, s, p, proj)
	takes := []string{domain.ID(), domain.ID()}
	for _, take := range takes {
		asset := domain.ID()
		cmd := envelope(p, proj, "asset.import", domain.Row{
			"asset": domain.Row{"id": asset, "name": "domain-metadata-fixture.png", "mime_type": "image/png", "size": 1, "sha256": strings.Repeat("0", 64), "storage_key": "domain-test-only/" + asset},
			"take":  domain.Row{"id": take, "entity_id": entity, "asset_id": asset, "label": "domain test metadata"},
		}, []string{entity}, nil)
		if _, e := executeWithEditLeases(t, s, ctx, p, cmd); e != nil {
			t.Fatal(e)
		}
	}
	snap, e := s.Snapshot(ctx, p, proj.ID)
	if e != nil {
		t.Fatal(e)
	}
	var track string
	for _, tr := range snap.Tracks {
		if tr["kind"] == "video" {
			track = domain.String(tr, "id")
		}
	}
	usage := domain.ID()
	if _, e = executeWithEditLeases(t, s, ctx, p, envelope(p, proj, "clip.upsert", domain.Row{"id": usage, "entityId": entity, "takeId": takes[0], "kind": "media", "trackId": track, "startTick": 0, "sourceInTick": 0, "durationTick": 1, "playbackRate": domain.Row{"numerator": 1, "denominator": 1}, "volume": 1}, []string{entity}, nil)); e != nil {
		t.Fatal(e)
	}
	cmd := envelope(p, proj, "clip.replaceTake", domain.Row{"usageId": usage, "oldTakeId": takes[0], "newTakeId": takes[1], "sourceMap": domain.Row{"oldStartTick": 0, "oldEndTick": 1, "newStartTick": 0, "newEndTick": 1000001, "evidence": "测试图片映射速率上限"}}, []string{entity}, map[string]int64{usage: 1})
	if _, e = executeWithEditLeases(t, s, ctx, p, cmd); errorCode(e) != "invalid_argument" {
		t.Fatalf("invalid image ratio accepted: %v", e)
	}
	snap, e = s.Snapshot(ctx, p, proj.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, clip := range snap.Clips {
		if clip["id"] == usage && (clip["takeId"] != takes[0] || domain.Number(clip, "revision") != 1) {
			t.Fatal("rejected replacement mutated the clip")
		}
	}
	var plans int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM clip_replacement_plans WHERE clip_id=$1`, usage).Scan(&plans); e != nil || plans != 0 {
		t.Fatalf("rejected mapping persisted: %d %v", plans, e)
	}
}
