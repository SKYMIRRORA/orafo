package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func forkFixture(t *testing.T, s *Store, p Principal, proj domain.Project) (domain.Snapshot, domain.Command) {
	t.Helper()
	ctx := context.Background()
	snap, e := s.SnapshotBranch(ctx, p, proj.ID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	ids := []string{}
	for _, r := range snap.Entities {
		ids = append(ids, domain.String(r, "id"))
	}
	id := domain.ID()
	cmd := envelope(p, snap.Project, "branch.create", domain.Row{"id": id, "name": "备选方案"}, ids, map[string]int64{proj.BranchID: snap.Project.BranchHeadRevision})
	if _, e = executeWithEditLeases(t, s, ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	fork, e := s.SnapshotBranch(ctx, p, proj.ID, id)
	if e != nil {
		t.Fatal(e)
	}
	return fork, cmd
}
func mergeFixture(t *testing.T, s *Store, p Principal, proj domain.Project, sourceID string, choose func(BranchDifference) []string) domain.Command {
	t.Helper()
	diff, e := s.BranchDiff(context.Background(), p, proj.ID, sourceID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	selections := []domain.Row{}
	for _, item := range diff.Items {
		fields := choose(item)
		if len(fields) > 0 {
			selections = append(selections, domain.Row{"resourceType": item.ResourceType, "logicalId": item.LogicalID, "fields": fields})
		}
	}
	cmd := envelope(p, proj, "branch.merge", domain.Row{"sourceBranchId": sourceID, "selections": selections}, diff.Scope.EntityIDs, map[string]int64{sourceID: diff.SourceHeadRevision, proj.BranchID: diff.TargetHeadRevision})
	cmd.Scope = diff.Scope
	return cmd
}
func allFields(item BranchDifference) []string {
	out := []string{}
	for _, f := range item.Fields {
		out = append(out, f.Path)
	}
	return out
}
func TestBranchesIndependentTimelineImmutableAssetsAndSelectiveMerge(t *testing.T) {
	f := newTimelineFixture(t)
	s, p, proj := f.store, f.actor, f.project
	ctx := context.Background()
	original := f.snapshot(t)
	fork, create := forkFixture(t, s, p, proj)
	if fork.Project.BranchID == proj.BranchID || fork.Project.BoardID == proj.BoardID || fork.Project.TimelineID == proj.TimelineID || len(fork.Clips) != 2 || fork.Takes[0]["assetId"] != original.Takes[0]["assetId"] {
		t.Fatalf("fork identities/assets incorrect: %+v", fork.Project)
	}
	replay, e := executeWithEditLeases(t, s, ctx, p, create)
	if e != nil || !replay.Replayed {
		t.Fatalf("fork retry: %v %+v", e, replay)
	}
	main, e := s.Snapshot(ctx, p, proj.ID)
	if e != nil || main.Project.BranchID != proj.BranchID || len(main.Entities) != 1 || main.Project.TimelineID != proj.TimelineID {
		t.Fatalf("default branch changed %v", e)
	}
	wrong := envelope(p, fork.Project, "entity.update", domain.Row{"id": f.entity, "title": "cross branch"}, []string{f.entity}, map[string]int64{f.entity: 1})
	if _, e = executeWithEditLeases(t, s, ctx, p, wrong); errorCode(e) != "scope_mismatch" {
		t.Fatalf("cross branch write allowed %v", e)
	}
	entity := domain.String(fork.Entities[0], "id")
	update := envelope(p, fork.Project, "entity.update", domain.Row{"id": entity, "title": "方案标题", "content": "方案正文"}, []string{entity}, map[string]int64{entity: 1})
	if _, e = executeWithEditLeases(t, s, ctx, p, update); e != nil {
		t.Fatal(e)
	}
	if _, e = executeWithEditLeases(t, s, ctx, p, envelope(p, proj, "entity.update", domain.Row{"id": f.entity, "title": "主线标题"}, []string{f.entity}, map[string]int64{f.entity: 1})); e != nil {
		t.Fatal(e)
	}
	diff, e := s.BranchDiff(ctx, p, proj.ID, fork.Project.BranchID, proj.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	conflict := false
	for _, item := range diff.Items {
		for _, field := range item.Fields {
			if field.Path == "title" {
				conflict = field.Conflict && field.Base == "原题" && field.Source == "方案标题" && field.Target == "主线标题"
			}
		}
	}
	if !conflict {
		t.Fatalf("three-way conflict absent %+v", diff)
	}
	cmd := mergeFixture(t, s, p, proj, fork.Project.BranchID, func(item BranchDifference) []string {
		if item.ResourceType == "entity" {
			return []string{"content"}
		}
		return nil
	})
	if _, e = executeWithEditLeases(t, s, ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	after, _ := s.Snapshot(ctx, p, proj.ID)
	if after.Entities[0]["title"] != "主线标题" || after.Entities[0]["content"] != "方案正文" {
		t.Fatalf("unselected field overwritten %+v", after.Entities)
	}
	if !reflect.DeepEqual(original.Clips, after.Clips) {
		t.Fatal("unselected timeline changed")
	}
	replay, e = executeWithEditLeases(t, s, ctx, p, cmd)
	if e != nil || !replay.Replayed {
		t.Fatal("merge retry not stable", e)
	}
	stale := mergeFixture(t, s, p, proj, fork.Project.BranchID, allFields)
	if _, e = executeWithEditLeases(t, s, ctx, p, envelope(p, fork.Project, "entity.update", domain.Row{"id": entity, "content": "later"}, []string{entity}, map[string]int64{entity: 2})); e != nil {
		t.Fatal(e)
	}
	if _, e = executeWithEditLeases(t, s, ctx, p, stale); errorCode(e) != "revision_conflict" {
		t.Fatalf("stale source merged %v", e)
	}
	viewer := p
	viewer.Role = "viewer"
	if _, e = executeWithEditLeases(t, s, ctx, viewer, envelope(viewer, proj, "branch.create", domain.Row{"name": "forbidden"}, nil, nil)); errorCode(e) != "forbidden" {
		t.Fatal("viewer branch write allowed", e)
	}
	undo := envelope(p, fork.Project, "command.undo", domain.Row{"commandId": cmd.CommandID}, nil, nil)
	if _, e = executeWithEditLeases(t, s, ctx, p, undo); errorCode(e) != "not_found" {
		t.Fatal("cross branch undo accepted", e)
	}
}
func TestBranchMergeDeletionReferencesConstraintsAndIndependentNewObjects(t *testing.T) {
	s, p, proj := fixture(t)
	ctx := context.Background()
	entity := createEntity(t, s, p, proj)
	fork, _ := forkFixture(t, s, p, proj)
	copied := domain.String(fork.Entities[0], "id")
	// Source deletes its placement then entity. Target retains a new reference.
	place := fork.BoardItems[0]
	if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, fork.Project, "board.item.delete", domain.Row{"id": place["id"]}, []string{copied}, map[string]int64{domain.String(place, "id"): 1})); e != nil {
		t.Fatal(e)
	}
	if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, fork.Project, "entity.delete", domain.Row{"id": copied}, []string{copied}, map[string]int64{copied: 1})); e != nil {
		t.Fatal(e)
	}
	other := createEntity(t, s, p, proj)
	if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, proj, "relation.create", domain.Row{"sourceId": entity, "targetId": other, "type": "reference"}, []string{entity, other}, nil)); e != nil {
		t.Fatal(e)
	}
	before, _ := s.Snapshot(ctx, p, proj.ID)
	cmd := mergeFixture(t, s, p, proj, fork.Project.BranchID, allFields)
	if _, e := executeWithEditLeases(t, s, ctx, p, cmd); errorCode(e) != "merge_conflict" {
		t.Fatalf("dangling delete merged %v", e)
	}
	after, _ := s.Snapshot(ctx, p, proj.ID)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("failed merge partially committed")
	}
	// A new branch entity and placement are restored together with fresh physical IDs.
	newID := createEntity(t, s, p, fork.Project)
	cmd = mergeFixture(t, s, p, proj, fork.Project.BranchID, func(item BranchDifference) []string {
		if item.Operation == "create" {
			return allFields(item)
		}
		return nil
	})
	if _, e := executeWithEditLeases(t, s, ctx, p, cmd); e != nil {
		t.Fatal(e)
	}
	after, _ = s.Snapshot(ctx, p, proj.ID)
	if len(after.Entities) != 3 || len(after.BoardItems) != 3 {
		t.Fatal("new graph not merged")
	}
	for _, ent := range after.Entities {
		if ent["id"] == newID {
			t.Fatal("physical source ID leaked into target")
		}
	}
	// Child and sibling comparisons use immutable shared ancestry.
	child, _ := forkFixture(t, s, p, fork.Project)
	if _, e := s.BranchDiff(ctx, p, proj.ID, child.Project.BranchID, proj.BranchID); e != nil {
		t.Fatal(e)
	}
	var jobs int
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE project_id=$1`, proj.ID).Scan(&jobs); e != nil || jobs != 0 {
		t.Fatal("branch copied runtime jobs", e, jobs)
	}
	// Cross-project branch IDs and disabled memberships cannot access snapshots.
	another, e := s.CreateProject(ctx, p, "隔离项目", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.SnapshotBranch(ctx, p, proj.ID, another.BranchID); errorCode(e) != "not_found" {
		t.Fatal("foreign branch readable", e)
	}
	_, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.SnapshotBranch(ctx, p, proj.ID, fork.Project.BranchID); errorCode(e) != "not_found" {
		t.Fatal("revoked member read branch", e)
	}
}
func TestBranchDiffJSONAbsentValues(t *testing.T) {
	source := BranchState{Objects: map[string]BranchObject{"entity/x": {ResourceType: "entity", LogicalID: "x", Data: domain.Row{"title": "new"}}}}
	diff := diffBranchStates(BranchState{Objects: map[string]BranchObject{}}, source, BranchState{Objects: map[string]BranchObject{}})
	b, _ := json.Marshal(diff.Items[0])
	var r domain.Row
	json.Unmarshal(b, &r)
	field := r["fields"].([]any)[0].(map[string]any)
	if field["base"] != nil || field["target"] != nil || field["field"] != "*" {
		t.Fatal("absent object not null", string(b))
	}
}

func TestBranchMergeHonorsTargetConstraintsLocksAndTakeAdoption(t *testing.T) {
	for _, scenario := range []string{"constraint", "track_lock", "adoption"} {
		t.Run(scenario, func(t *testing.T) {
			f := newTimelineFixture(t)
			s, p, proj := f.store, f.actor, f.project
			ctx := context.Background()
			fork, _ := forkFixture(t, s, p, proj)
			entity := domain.String(fork.Entities[0], "id")
			switch scenario {
			case "constraint":
				if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, fork.Project, "entity.update", domain.Row{"id": entity, "title": "新名称"}, []string{entity}, map[string]int64{entity: 1})); e != nil {
					t.Fatal(e)
				}
				if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, proj, "constraint.set", domain.Row{"entityId": f.entity, "field": "title", "enabled": true, "reason": "已确认名称"}, []string{f.entity}, nil)); e != nil {
					t.Fatal(e)
				}
				cmd := mergeFixture(t, s, p, proj, fork.Project.BranchID, allFields)
				if _, e := executeWithEditLeases(t, s, ctx, p, cmd); errorCode(e) != "constraint_violation" {
					t.Fatalf("locked content merged: %v", e)
				}
			case "track_lock":
				clip := fork.Clips[0]
				input := domain.Row{"id": clip["id"], "entityId": entity, "takeId": clip["takeId"], "kind": "media", "trackId": clip["trackId"], "startTick": 14000, "sourceInTick": clip["sourceInTick"], "durationTick": clip["durationTick"], "playbackRate": clip["playbackRate"]}
				if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, fork.Project, "clip.upsert", input, []string{entity}, map[string]int64{domain.String(clip, "id"): 1})); e != nil {
					t.Fatal(e)
				}
				if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, proj, "track.update", domain.Row{"id": f.track, "locked": true}, nil, map[string]int64{f.track: 1})); e != nil {
					t.Fatal(e)
				}
				cmd := mergeFixture(t, s, p, proj, fork.Project.BranchID, allFields)
				if _, e := executeWithEditLeases(t, s, ctx, p, cmd); errorCode(e) != "track_locked" {
					t.Fatalf("locked track merged: %v", e)
				}
			case "adoption":
				original := f.snapshot(t)
				oldAsset := domain.String(original.Assets[0], "id")
				oldTake := domain.String(fork.Takes[0], "id")
				if _, e := executeWithEditLeases(t, s, ctx, p, envelope(p, fork.Project, "take.select", domain.Row{"id": oldTake}, []string{entity}, map[string]int64{oldTake: 1, entity: 1})); e != nil {
					t.Fatal(e)
				}
				cmd := mergeFixture(t, s, p, proj, fork.Project.BranchID, allFields)
				if _, e := executeWithEditLeases(t, s, ctx, p, cmd); e != nil {
					t.Fatal(e)
				}
				result := f.snapshot(t)
				if result.Takes[0]["selected"] != true || result.Takes[0]["assetId"] != oldAsset {
					t.Fatal("adoption or immutable asset identity lost")
				}
				if domain.Number(result.Entities[0], "revision") != 2 {
					t.Fatal("merge adoption failed to invalidate stale entity adoption proof")
				}
				if !reflect.DeepEqual(result.Clips, original.Clips) {
					t.Fatal("adoption changed pinned clips")
				}
			}
		})
	}
}
