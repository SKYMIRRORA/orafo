package data

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestImportedOutputsAvoidExistingBoardItemsAndPreserveUserPlacement(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	importCommand := func(entityID string, create bool) domain.Command {
		assetID := domain.ID()
		body := domain.Row{
			"asset": domain.Row{"id": assetID, "name": "domain-export-fixture.mp4", "mime_type": "video/mp4", "size": 1, "sha256": strings.Repeat("0", 64), "storage_key": "domain-only/" + assetID},
			"take":  domain.Row{"id": domain.ID(), "entity_id": entityID, "asset_id": assetID, "label": "domain export placement fixture"},
		}
		if create {
			body["entity"] = domain.Row{"id": entityID, "type": "video", "title": "新输出"}
		}
		return envelope(p, proj, "asset.import", body, []string{entityID}, nil)
	}
	execute := func(cmd domain.Command) domain.Result {
		t.Helper()
		result, e := s.Execute(ctx, p, cmd)
		if e != nil {
			t.Fatal(e)
		}
		return result
	}
	snapshot := func() domain.Snapshot {
		t.Helper()
		snap, e := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
		if e != nil {
			t.Fatal(e)
		}
		return snap
	}
	placement := func(snap domain.Snapshot, entityID string) domain.Row {
		t.Helper()
		for _, item := range snap.BoardItems {
			if domain.String(item, "entityId") == entityID {
				return item
			}
		}
		t.Fatalf("missing placement for %s", entityID)
		return nil
	}
	move := func(project domain.Project, item domain.Row, xpos, ypos, width, height float64) {
		t.Helper()
		execute(envelope(p, project, "board.move", domain.Row{"items": []domain.Row{{"id": item["id"], "x": xpos, "y": ypos, "width": width, "height": height}}}, []string{domain.String(item, "entityId")}, map[string]int64{domain.String(item, "id"): int64(domain.Number(item, "revision"))}))
	}

	// An empty board retains the familiar origin. The user then resizes and moves
	// that object across the origin; a fixed column/count heuristic would overlap.
	source := domain.ID()
	execute(importCommand(source, true))
	first := placement(snapshot(), source)
	if domain.Number(first, "x") != 0 || domain.Number(first, "y") != 0 {
		t.Fatal("empty board placement changed", first)
	}
	move(proj, first, -200, -100, 900, 640)
	before := snapshot()
	fork, _ := forkFixture(t, s, p, proj)
	move(fork.Project, fork.BoardItems[0], 100000, 0, 900, 640)

	output := domain.ID()
	command := importCommand(output, true)
	execute(command)
	after := snapshot()
	placed := placement(after, output)
	if domain.Number(placed, "x") != 748 || domain.Number(placed, "y") != 0 {
		t.Fatal("output did not use the current board's actual right edge plus gap", placed)
	}
	if !reflect.DeepEqual(placement(before, source), placement(after, source)) {
		t.Fatal("new output changed the user's existing placement")
	}

	// A user may move the delivered result. Durable retry must recover the same
	// artifact without resetting its position or creating another board item.
	move(proj, placed, 22, 850, 600, 260)
	moved := snapshot()
	if result := execute(command); !result.Replayed {
		t.Fatal("output retry was not idempotent")
	}
	if !reflect.DeepEqual(moved.BoardItems, snapshot().BoardItems) {
		t.Fatal("output retry changed user positions or duplicated a placement")
	}
	execute(importCommand(source, false))
	if !reflect.DeepEqual(moved.BoardItems, snapshot().BoardItems) {
		t.Fatal("adding a candidate to an existing object changed its placements")
	}

	// Separate imports race at the public domain boundary; the aggregate lock
	// serializes choosing an empty location with publishing the new board item.
	const count = 6
	commands := make([]domain.Command, count)
	newIDs := map[string]bool{}
	for i := range commands {
		id := domain.ID()
		newIDs[id] = true
		commands[i] = importCommand(id, true)
	}
	start := make(chan struct{})
	errors := make(chan error, count)
	for _, cmd := range commands {
		go func(cmd domain.Command) { <-start; _, e := s.Execute(ctx, p, cmd); errors <- e }(cmd)
	}
	close(start)
	for range commands {
		if e := <-errors; e != nil {
			t.Fatal(e)
		}
	}
	concurrent := snapshot()
	if len(concurrent.BoardItems) != len(moved.BoardItems)+count {
		t.Fatal("concurrent output placement count incorrect")
	}
	for _, a := range concurrent.BoardItems {
		if !newIDs[domain.String(a, "entityId")] {
			continue
		}
		for _, b := range concurrent.BoardItems {
			if a["id"] == b["id"] {
				continue
			}
			if domain.Number(a, "x") < domain.Number(b, "x")+domain.Number(b, "width") && domain.Number(a, "x")+domain.Number(a, "width") > domain.Number(b, "x") && domain.Number(a, "y") < domain.Number(b, "y")+domain.Number(b, "height") && domain.Number(a, "y")+domain.Number(a, "height") > domain.Number(b, "y") {
				t.Fatal("a concurrent output overlapped an existing or sibling placement", a, b)
			}
		}
	}
	for _, old := range moved.BoardItems {
		if !reflect.DeepEqual(old, placement(concurrent, domain.String(old, "entityId"))) {
			t.Fatal("concurrent outputs moved an existing object")
		}
	}
}
