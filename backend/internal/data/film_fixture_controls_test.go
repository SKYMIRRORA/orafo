package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func TestFilmFixtureControlsPGAtomicScopeAndArchive(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	role, scene, shot := domain.ID(), domain.ID(), domain.ID()
	design := filmDataClone(filmDataScene())
	design["fixtures"] = append(design["fixtures"].([]any), map[string]any{"id": "wall_switch", "description": "独立开关", "placement": "门内右门框", "movable": false, "initialState": "idle", "allowedStates": []any{"idle"}, "controlsFixtureId": "wall_light"})
	movement := filmDataClone(filmDataShot(role, scene))
	for _, key := range []string{"startState", "endState"} {
		f := movement[key].(map[string]any)
		f["fixtures"] = append(f["fixtures"].([]any), map[string]any{"fixtureId": "wall_switch", "state": "idle"})
	}
	movement["action"].(map[string]any)["target"] = map[string]any{"kind": "fixture", "id": "wall_switch"}
	for _, entity := range []domain.Row{{"id": role, "type": "character", "title": "robot", "properties": domain.Row{"filmContinuity": filmDataCharacter()}}, {"id": scene, "type": "location", "title": "porch", "properties": domain.Row{"filmContinuity": design}}, {"id": shot, "type": "shot", "title": "light", "properties": domain.Row{"filmContinuity": movement}}} {
		if _, e := s.Execute(ctx, p, envelope(p, project, "entity.create", entity, nil, nil)); e != nil {
			t.Fatal(e)
		}
	}
	wrong := filmDataClone(movement)
	wrong["action"].(map[string]any)["target"] = map[string]any{"kind": "fixture", "id": "wall_light"}
	if _, e := s.Execute(ctx, p, envelope(p, project, "entity.update", domain.Row{"id": shot, "content": "must-not-change", "properties": domain.Row{"filmContinuity": wrong}}, []string{shot}, map[string]int64{shot: 1})); e == nil {
		t.Fatal("direct controlled device target accepted")
	}
	for _, bad := range []string{"wall_switch", "foreign_scene_light"} {
		invalid := filmDataClone(design)
		invalid["fixtures"].([]any)[1].(map[string]any)["controlsFixtureId"] = bad
		if _, e := s.Execute(ctx, p, envelope(p, project, "entity.update", domain.Row{"id": scene, "properties": domain.Row{"filmContinuity": invalid}}, []string{scene}, map[string]int64{scene: 1})); e == nil {
			t.Fatal("self/dangling cross-scene control accepted")
		}
	}
	var raw []byte
	var content string
	if e := s.Pool.QueryRow(ctx, `SELECT properties,content FROM creative_entities WHERE id=$1`, shot).Scan(&raw, &content); e != nil {
		t.Fatal(e)
	}
	if content != "" || !reflect.DeepEqual(domain.DecodeRow(domain.DecodeRow(json.RawMessage(raw))["filmContinuity"]), movement) {
		t.Fatal("rejected update partly changed original")
	}
	source, audit, e := s.ArchiveSnapshot(ctx, p, project.ID)
	if e != nil {
		t.Fatal(e)
	}
	imported, e := s.ImportProject(ctx, p, domain.ID(), Hash("controller-archive"), "control-reopen", source, map[string]domain.Row{}, marshalJSON(audit))
	if e != nil {
		t.Fatal(e)
	}
	opened, e := s.Snapshot(ctx, p, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, entity := range opened.Entities {
		if entity["title"] == "porch" {
			fixtures := domain.DecodeRow(domain.DecodeRow(entity["properties"])["filmContinuity"])["fixtures"].([]any)
			if domain.DecodeRow(fixtures[1])["controlsFixtureId"] != "wall_light" {
				t.Fatal("archive changed control edge")
			}
		}
		if entity["title"] == "light" {
			c := domain.DecodeRow(domain.DecodeRow(entity["properties"])["filmContinuity"])
			if domain.String(c, "sceneId") != imported.IDMap[scene] || domain.DecodeRow(domain.DecodeRow(c["action"])["target"])["id"] != "wall_switch" {
				t.Fatal("archive conflated entity UUID and controller slug")
			}
		}
	}
}
