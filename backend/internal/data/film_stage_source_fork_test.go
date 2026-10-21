package data

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"testing"
	"time"

	"orafo/internal/domain"
)

func filmForkRow(t *testing.T, rows []domain.Row, key, value string) domain.Row {
	t.Helper()
	for _, row := range rows {
		if domain.String(row, key) == value {
			return row
		}
	}
	t.Fatalf("missing %s=%s", key, value)
	return nil
}

func TestBranchFilmStageSourceTypedReferencesAndImmutableEvidence(t *testing.T) {
	actor, scene, shot := domain.ID(), domain.ID(), domain.ID()
	ids := map[string]string{actor: domain.ID(), scene: domain.ID(), shot: domain.ID(), "wall_switch": "must-not-remap-local-slug"}
	source := domain.Row{"entityId": shot, "sceneId": scene, "startState": domain.Row{"actors": []any{domain.Row{"actorId": actor}}, "fixtures": []any{domain.Row{"fixtureId": "wall_switch", "state": "off"}}}, "endState": domain.Row{"actors": []any{domain.Row{"actorId": actor}}}, "action": domain.Row{"actorId": actor, "target": domain.Row{"kind": "actor", "id": actor}}, "camera": domain.Row{"framing": "full", "movement": "pan"}, "subjects": []any{domain.Row{"entityId": actor}}, "referenceImages": []any{domain.Row{"entityId": scene, "sha256": Hash("image")}}}
	before := filmDataClone(source)
	proof := domain.Row{"filmStageSource": source, "filmStageSourceDigest": Hash("immutable digest"), "runId": actor, "operationId": "original-step-0001"}
	got := domain.DecodeRow(branchRemap(proof, ids))
	material := domain.DecodeRow(got["filmStageSource"])
	if material["entityId"] != ids[shot] || material["sceneId"] != ids[scene] || domain.DecodeRow(domain.DecodeRow(material["action"])["target"])["id"] != ids[actor] || domain.DecodeRow(material["action"])["actorId"] != ids[actor] {
		t.Fatal("typed actor/scene/action was only partly remapped", material)
	}
	for _, frame := range []string{"startState", "endState"} {
		actors := domain.DecodeRow(material[frame])["actors"].([]any)
		if domain.DecodeRow(actors[0])["actorId"] != ids[actor] {
			t.Fatal("state retained old actor", material)
		}
	}
	fixtures := domain.DecodeRow(material["startState"])["fixtures"].([]any)
	if domain.DecodeRow(fixtures[0])["fixtureId"] != "wall_switch" || !reflect.DeepEqual(domain.DecodeRow(material["camera"]), domain.DecodeRow(before["camera"])) || got["filmStageSourceDigest"] != proof["filmStageSourceDigest"] || got["runId"] != actor || got["operationId"] != proof["operationId"] || !reflect.DeepEqual(domain.DecodeRow(source), before) {
		t.Fatal("remap changed local fixture, camera or immutable source identity")
	}
	source["action"] = domain.Row{"actorId": actor, "target": domain.Row{"kind": "fixture", "id": "wall_switch"}}
	fixture := domain.DecodeRow(branchRemap(domain.Row{"filmStageSource": source}, ids))
	if domain.DecodeRow(domain.DecodeRow(domain.DecodeRow(fixture["filmStageSource"])["action"])["target"])["id"] != "wall_switch" {
		t.Fatal("fixture target was treated as a global entity")
	}
}

// Real PG branch creation over metadata-only technical assets. No provider,
// Runtime request or image-quality claim. Optional export is consumed by the
// actual Web canonical-source comparator, not a reimplementation of remapping.
func TestFilmStageSourcePGForkFreshness(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	role, scene, shot := domain.ID(), domain.ID(), domain.ID()
	character := filmDataCharacter()
	location := filmDataScene()
	location["fixtures"] = append(location["fixtures"].([]any), domain.Row{"id": "wall_switch", "description": "固定开关", "placement": "灯正下方", "movable": false, "initialState": "off", "allowedStates": []any{"off", "on"}, "controlsFixtureId": "wall_light"})
	continuity := filmDataShot(role, scene)
	for _, name := range []string{"startState", "endState"} {
		frame := domain.DecodeRow(continuity[name])
		state := "off"
		if name == "endState" {
			state = "on"
		}
		frame["fixtures"] = append(frame["fixtures"].([]any), domain.Row{"fixtureId": "wall_switch", "state": state})
		continuity[name] = frame
	}
	action := domain.DecodeRow(continuity["action"])
	action["target"] = domain.Row{"kind": "fixture", "id": "wall_switch"}
	continuity["action"] = action
	for _, entity := range []domain.Row{{"id": role, "type": "character", "title": "fork robot", "properties": domain.Row{"filmContinuity": character}}, {"id": scene, "type": "location", "title": "fork porch", "properties": domain.Row{"filmContinuity": location}}, {"id": shot, "type": "shot", "title": "fork shot", "properties": domain.Row{"filmContinuity": continuity, "durationSeconds": 5, "notes": ""}}} {
		if _, err := s.Execute(ctx, p, envelope(p, project, "entity.create", entity, nil, nil)); err != nil {
			t.Fatal(err)
		}
	}
	for _, relation := range []domain.Row{{"sourceId": role, "targetId": shot, "type": "character_in_shot"}, {"sourceId": scene, "targetId": shot, "type": "location_in_shot"}} {
		if _, err := executeWithEditLeases(t, s, ctx, p, envelope(p, project, "relation.create", relation, []string{role, scene, shot}, nil)); err != nil {
			t.Fatal(err)
		}
	}
	proofs := map[string]domain.Row{}
	reviews := map[string]domain.Row{}
	for _, item := range []struct {
		id, kind, title string
		design          domain.Row
	}{{role, "character", "fork robot", character}, {scene, "location", "fork porch", location}, {shot, "shot", "fork shot", continuity}} {
		material := domain.Row{"schemaVersion": 1, "projectionVersion": 2, "entityId": item.id, "entityType": item.kind, "title": item.title, "subjects": []any{}}
		policy := "image." + item.kind
		if item.id != shot {
			material["design"] = item.design
		} else {
			policy = "image.start"
			for _, key := range []string{"visualStyle", "sceneId", "startState", "screenDirection"} {
				material[key] = continuity[key]
			}
			material["camera"] = domain.Row{"framing": domain.DecodeRow(continuity["camera"])["framing"]}
			material["subjects"] = []any{domain.Row{"entityId": role, "entityType": "character", "title": "fork robot", "design": character}, domain.Row{"entityId": scene, "entityType": "location", "title": "fork porch", "design": location}}
			material["referenceImages"] = []any{domain.Row{"entityId": scene, "sha256": reviews[scene]["sha256"], "sourceDigest": reviews[scene]["sourceDigest"]}, domain.Row{"entityId": role, "sha256": reviews[role]["sha256"], "sourceDigest": reviews[role]["sourceDigest"]}}
		}
		asset, take, historicalRun := domain.ID(), domain.ID(), domain.ID()
		sha, digest := Hash(asset), Hash("technical-frozen-film-source:"+item.id)
		proof := domain.Row{"filmProjectionVersion": 2, "filmStagePolicy": policy, "filmStageSource": material, "filmStageSourceDigest": digest, "sha256": sha, "requestGoal": "technical fixture, no provider call", "runId": historicalRun, "operationId": historicalRun + "-step-0001"}
		if item.id == shot {
			proof["referenceAssetIds"] = []any{reviews[scene]["assetId"], reviews[role]["assetId"]}
			proof["submittedReferences"] = []any{domain.Row{"sourceEntityId": scene, "sha256": reviews[scene]["sha256"]}, domain.Row{"sourceEntityId": role, "sha256": reviews[role]["sha256"]}}
		}
		if _, err := s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,width,height) VALUES($1,$2,$3,'technical fork.png','image/png',100,$4,'metadata-only-fork',512,512)`, asset, p.WorkspaceID, project.ID, sha); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Pool.Exec(ctx, `INSERT INTO takes(id,workspace_id,project_id,branch_id,entity_id,asset_id,label,status,selected,provenance) VALUES($1,$2,$3,$4,$5,$6,'technical fork','accepted',true,$7)`, take, p.WorkspaceID, project.ID, project.BranchID, item.id, asset, marshalJSON(proof)); err != nil {
			t.Fatal(err)
		}
		review := domain.Row{"schemaVersion": 1, "takeId": take, "assetId": asset, "sha256": sha, "sourceDigest": digest, "decision": "approved", "issues": []any{}, "reviewedAt": time.Now().UTC().Format(time.RFC3339Nano)}
		props := domain.Row{"filmContinuity": item.design, "filmImageReviews": []any{review}}
		if item.id == shot {
			props["durationSeconds"], props["notes"] = 5, ""
		}
		if _, err := s.Execute(ctx, p, envelope(p, project, "entity.update", domain.Row{"id": item.id, "properties": props}, []string{item.id}, map[string]int64{item.id: 1})); err != nil {
			t.Fatal(err)
		}
		proofs[item.id], reviews[item.id] = filmDataClone(proof), review
	}
	bind := domain.ID()
	spec := domain.ReferenceSpec{SourceEntityID: shot, TargetEntityID: shot, Name: "approved first frame", Role: "firstFrame", VersionPolicy: "fixed", TakeID: domain.String(reviews[shot], "takeId"), SourceRevision: 2, Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}}
	if _, err := s.Execute(ctx, p, envelope(p, project, "reference.bind", domain.Row{"id": bind, "spec": asRow(spec)}, []string{shot}, map[string]int64{shot: 2})); err != nil {
		t.Fatal(err)
	}
	source, err := s.SnapshotBranch(ctx, p, project.ID, project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	fork, _ := forkFixture(t, s, p, project)
	export := domain.Row{"source": source, "fork": fork}
	writeExport := func() {
		if file := os.Getenv("ORAFO_FILM_FORK_EXPORT"); file != "" {
			b, _ := json.MarshalIndent(export, "", "  ")
			if err := os.WriteFile(file, b, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	writeExport()
	forkActor := domain.String(filmForkRow(t, fork.Entities, "title", "fork robot"), "id")
	forkScene := domain.String(filmForkRow(t, fork.Entities, "title", "fork porch"), "id")
	forkShot := filmForkRow(t, fork.Entities, "title", "fork shot")
	forkTake := filmForkRow(t, fork.Takes, "entityId", domain.String(forkShot, "id"))
	material := domain.DecodeRow(domain.DecodeRow(forkTake["provenance"])["filmStageSource"])
	startActors := domain.DecodeRow(material["startState"])["actors"].([]any)
	if material["sceneId"] != forkScene || domain.DecodeRow(startActors[0])["actorId"] != forkActor {
		t.Fatal("real fork produced mixed old/new source identities", material)
	}
	for _, entity := range fork.Entities {
		if entity["title"] != "fork robot" && entity["title"] != "fork porch" && entity["title"] != "fork shot" {
			continue
		}
		take := filmForkRow(t, fork.Takes, "entityId", domain.String(entity, "id"))
		proof := domain.DecodeRow(take["provenance"])
		oldID := role
		if entity["title"] == "fork porch" {
			oldID = scene
		} else if entity["title"] == "fork shot" {
			oldID = shot
		}
		if proof["filmStageSourceDigest"] != proofs[oldID]["filmStageSourceDigest"] || proof["runId"] != proofs[oldID]["runId"] || proof["operationId"] != proofs[oldID]["operationId"] {
			t.Fatal("fork re-signed immutable provenance", proof)
		}
		approved, err := domain.ParseFilmImageReviews(domain.DecodeRow(entity["properties"])["filmImageReviews"])
		if err != nil || len(approved) != 1 || approved[0].TakeID != take["id"] || approved[0].AssetID != take["assetId"] || approved[0].SourceDigest != proof["filmStageSourceDigest"] || approved[0].Decision != "approved" {
			t.Fatal("explicit review did not follow mapped image", approved, err)
		}
	}
	forkBinding := filmForkRow(t, fork.ReferenceBindings, "sourceEntityId", domain.String(forkShot, "id"))
	forkSpec := domain.DecodeRow(forkBinding["spec"])
	if forkSpec["takeId"] != forkTake["id"] || forkSpec["targetEntityId"] != forkShot["id"] || forkSpec["versionPolicy"] != "fixed" || forkSpec["status"] != "confirmed" {
		t.Fatal("fixed frame binding lost mapped identity", forkBinding)
	}
	if !reflect.DeepEqual(domain.DecodeRow(forkTake["provenance"])["referenceAssetIds"], proofs[shot]["referenceAssetIds"]) {
		t.Fatal("ordered immutable asset inputs changed")
	}
	props := filmDataClone(forkShot["properties"])
	design := domain.DecodeRow(props["filmContinuity"])
	camera := domain.DecodeRow(design["camera"])
	camera["movement"] = "only camera movement changed"
	design["camera"] = camera
	props["filmContinuity"] = design
	if _, err := s.Execute(ctx, p, envelope(p, fork.Project, "entity.update", domain.Row{"id": forkShot["id"], "properties": props}, []string{domain.String(forkShot, "id")}, map[string]int64{domain.String(forkShot, "id"): int64(domain.Number(forkShot, "revision"))})); err != nil {
		t.Fatal(err)
	}
	export["movementOnly"], err = s.SnapshotBranch(ctx, p, project.ID, fork.Project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	locationRow := filmForkRow(t, fork.Entities, "title", "fork porch")
	props = filmDataClone(locationRow["properties"])
	design = domain.DecodeRow(props["filmContinuity"])
	design["lighting"] = "actual changed lighting design"
	props["filmContinuity"] = design
	if _, err := s.Execute(ctx, p, envelope(p, fork.Project, "entity.update", domain.Row{"id": forkScene, "properties": props}, []string{forkScene}, map[string]int64{forkScene: int64(domain.Number(locationRow, "revision"))})); err != nil {
		t.Fatal(err)
	}
	export["designChanged"], err = s.SnapshotBranch(ctx, p, project.ID, fork.Project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	after, err := s.SnapshotBranch(ctx, p, project.ID, project.BranchID)
	if err != nil || !reflect.DeepEqual(source.Entities, after.Entities) || !reflect.DeepEqual(source.Takes, after.Takes) || !reflect.DeepEqual(source.ReferenceBindings, after.ReferenceBindings) {
		t.Fatal("fork or fork edits rewrote original branch proof", err)
	}
	var runs int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); err != nil || runs != 0 {
		t.Fatal("fork created executable runtime work", runs, err)
	}
	writeExport()
}
