package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"reflect"
	"testing"
)

func filmDataScene() domain.Row {
	return domain.Row{"schemaVersion": 1, "kind": "scene", "visualStyle": "手绘", "layout": "双柱木门廊，门右灯左", "lighting": "停电冷光", "landmarks": []any{"双木柱"}, "fixtures": []any{domain.Row{"id": "wall_light", "description": "固定圆灯", "placement": "门左墙上", "movable": false, "initialState": "off", "allowedStates": []any{"off", "on"}}}}
}
func filmDataCharacter() domain.Row {
	return domain.Row{"schemaVersion": 1, "kind": "character", "visualStyle": "手绘", "identity": "送货机器人", "silhouette": "方箱躯干", "face": "单横向方窗", "palette": "灰白黄", "clothing": "固定红标", "distinctiveFeatures": []any{"左侧天线"}}
}
func filmDataShot(actor, scene string) domain.Row {
	frame := func(state string) domain.Row {
		return domain.Row{"actors": []any{domain.Row{"actorId": actor, "position": "门左", "pose": "右手按开关", "facing": "墙灯"}}, "fixtures": []any{domain.Row{"fixtureId": "wall_light", "state": state}}}
	}
	return domain.Row{"schemaVersion": 1, "kind": "shot", "visualStyle": "手绘", "sceneId": scene, "startState": frame("off"), "endState": frame("on"), "action": domain.Row{"actorId": actor, "verb": "按开关点灯", "target": domain.Row{"kind": "fixture", "id": "wall_light"}, "hand": "right", "phase": "perform"}, "camera": domain.Row{"framing": "全景", "movement": "按描述"}, "screenDirection": "左向右", "timeJump": false}
}
func filmDataClone(v any) domain.Row {
	b, _ := json.Marshal(v)
	var row domain.Row
	_ = json.Unmarshal(b, &row)
	return row
}

func TestFilmContinuityPGScopeStateAndDelete(t *testing.T) {
	s, actor, project := fixture(t)
	ctx := context.Background()
	create := func(proj domain.Project, kind string, continuity domain.Row) string {
		t.Helper()
		id := domain.ID()
		props := domain.Row{}
		if continuity != nil {
			props["filmContinuity"] = continuity
		}
		_, e := s.Execute(ctx, actor, envelope(actor, proj, "entity.create", domain.Row{"id": id, "type": kind, "title": kind, "properties": props}, nil, nil))
		if e != nil {
			t.Fatal(e)
		}
		return id
	}
	role := create(project, "character", filmDataCharacter())
	scene := create(project, "location", filmDataScene())
	valid := filmDataShot(role, scene)
	shot := create(project, "shot", valid)
	other, e := s.CreateProject(ctx, actor, "另一项目", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	foreign := create(other, "character", filmDataCharacter())
	cases := map[string]func(domain.Row){
		"foreign-role": func(r domain.Row) {
			for _, key := range []string{"startState", "endState"} {
				r[key].(map[string]any)["actors"].([]any)[0].(map[string]any)["actorId"] = foreign
			}
			r["action"].(map[string]any)["actorId"] = foreign
		},
		"wrong-scene-kind": func(r domain.Row) { r["sceneId"] = role },
		"wrong-actor-kind": func(r domain.Row) {
			for _, key := range []string{"startState", "endState"} {
				r[key].(map[string]any)["actors"].([]any)[0].(map[string]any)["actorId"] = scene
			}
			r["action"].(map[string]any)["actorId"] = scene
		},
		"missing-scene": func(r domain.Row) { r["sceneId"] = domain.ID() },
		"state-not-in-bible": func(r domain.Row) {
			r["startState"].(map[string]any)["fixtures"].([]any)[0].(map[string]any)["state"] = "broken"
		},
		"fixed-light-held": func(r domain.Row) {
			r["startState"].(map[string]any)["actors"].([]any)[0].(map[string]any)["heldFixtureIds"] = []any{"wall_light"}
		},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := filmDataClone(valid)
			change(r)
			_, e := s.Execute(ctx, actor, envelope(actor, project, "entity.update", domain.Row{"id": shot, "content": "must-not-partly-save", "properties": domain.Row{"filmContinuity": r}}, []string{shot}, map[string]int64{shot: 1}))
			if e == nil {
				t.Fatal("invalid write accepted")
			}
		})
	}
	var saved []byte
	var content string
	if e = s.Pool.QueryRow(ctx, `SELECT properties,content FROM creative_entities WHERE id=$1`, shot).Scan(&saved, &content); e != nil {
		t.Fatal(e)
	}
	if content != "" || !reflect.DeepEqual(domain.DecodeRow(domain.DecodeRow(json.RawMessage(saved))["filmContinuity"]), filmDataClone(valid)) {
		t.Fatal("rejected command partly changed entity", content)
	}
	// No canvas relation is needed for a typed use to protect its source.
	for _, id := range []string{role, scene} {
		if _, e = s.Execute(ctx, actor, envelope(actor, project, "entity.delete", domain.Row{"id": id}, []string{id}, map[string]int64{id: 1})); errorCode(e) != "resource_in_use" {
			t.Fatal("typed source deleted", e)
		}
	}
	if _, e = s.Execute(ctx, actor, envelope(actor, project, "entity.delete", domain.Row{"id": shot}, []string{shot}, map[string]int64{shot: 1})); e != nil {
		t.Fatal(e)
	}
	for _, id := range []string{role, scene} {
		if _, e = s.Execute(ctx, actor, envelope(actor, project, "entity.delete", domain.Row{"id": id}, []string{id}, map[string]int64{id: 1})); e != nil {
			t.Fatal("deleted shot retained dangling use", e)
		}
	}
}

func TestFilmContinuityPGForkArchiveRoundTrip(t *testing.T) {
	s, actor, project := fixture(t)
	ctx := context.Background()
	role, scene, shot := domain.ID(), domain.ID(), domain.ID()
	for _, entity := range []domain.Row{{"id": role, "type": "character", "title": "robot", "properties": domain.Row{"filmContinuity": filmDataCharacter()}}, {"id": scene, "type": "location", "title": "porch", "properties": domain.Row{"filmContinuity": filmDataScene()}}, {"id": shot, "type": "shot", "title": "light", "properties": domain.Row{"filmContinuity": filmDataShot(role, scene), "durationSeconds": 10, "notes": "谢谢"}}} {
		if _, e := s.Execute(ctx, actor, envelope(actor, project, "entity.create", entity, nil, nil)); e != nil {
			t.Fatal(e)
		}
	}
	fork, _ := forkFixture(t, s, actor, project)
	var forkRole string
	for _, entity := range fork.Entities {
		if entity["title"] == "robot" {
			forkRole = domain.String(entity, "id")
		}
	}
	for _, entity := range fork.Entities {
		if entity["title"] == "light" {
			refs := domain.FilmContinuityEntityReferences(domain.DecodeRow(entity["properties"])["filmContinuity"])
			if refs[forkRole] != "character" || refs[role] != "" || refs[scene] != "" {
				t.Fatal("fork retained old references", refs)
			}
		}
	}
	cross := filmDataShot(forkRole, scene)
	if _, e := s.Execute(ctx, actor, envelope(actor, project, "entity.update", domain.Row{"id": shot, "properties": domain.Row{"filmContinuity": cross}}, []string{shot}, map[string]int64{shot: 1})); errorCode(e) != "scope_mismatch" {
		t.Fatal("cross-branch actor accepted", e)
	}
	source, audit, e := s.ArchiveSnapshot(ctx, actor, project.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = ValidateArchiveGraph(source); e != nil {
		t.Fatal(e)
	}
	imported, e := s.ImportProject(ctx, actor, domain.ID(), Hash("film-continuity-archive"), "continuity-roundtrip", source, map[string]domain.Row{}, marshalJSON(audit))
	if e != nil {
		t.Fatal(e)
	}
	reopened, e := s.Snapshot(ctx, actor, imported.Project.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, entity := range reopened.Entities {
		if entity["title"] != "light" {
			continue
		}
		props := domain.DecodeRow(entity["properties"])
		c := domain.DecodeRow(props["filmContinuity"])
		refs := domain.FilmContinuityEntityReferences(c)
		if refs[imported.IDMap[role]] != "character" || refs[imported.IDMap[scene]] != "location" || refs[role] != "" || props["notes"] != "谢谢" {
			t.Fatal("archive did not remap typed UUIDs", props)
		}
		if domain.DecodeRow(domain.DecodeRow(c["action"])["target"])["id"] != "wall_light" {
			t.Fatal("fixture slug rewritten")
		}
	}
	// Import must reject a graph-valid UUID that names the wrong actual type.
	raw, _ := json.Marshal(source)
	var bad domain.Snapshot
	_ = json.Unmarshal(raw, &bad)
	for _, entity := range bad.Entities {
		if entity["title"] == "light" {
			c := domain.DecodeRow(domain.DecodeRow(entity["properties"])["filmContinuity"])
			c["sceneId"] = role
			props := domain.DecodeRow(entity["properties"])
			props["filmContinuity"] = c
			entity["properties"] = props
		}
	}
	if _, e = ValidateArchiveGraph(bad); e == nil {
		t.Fatal("archive accepted wrong typed reference")
	}
}
