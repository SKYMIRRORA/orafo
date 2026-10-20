package domain

import (
	"encoding/json"
	"testing"
)

func continuityClone(v any) Row {
	b, _ := json.Marshal(v)
	var r Row
	_ = json.Unmarshal(b, &r)
	return r
}
func filmTestScene() Row {
	return Row{"schemaVersion": 1, "kind": "scene", "visualStyle": "手绘", "layout": "木门在右，圆灯固定门左", "lighting": "停电冷光", "landmarks": []any{"双木柱"}, "fixtures": []any{Row{"id": "wall_light", "description": "圆形壁灯", "placement": "门左墙面", "movable": false, "initialState": "off", "allowedStates": []any{"off", "on"}}}}
}
func filmTestShot() Row {
	actor, scene := "10000000-0000-4000-8000-000000000001", "20000000-0000-4000-8000-000000000001"
	frame := func(state string) Row {
		return Row{"actors": []any{Row{"actorId": actor, "position": "门左", "pose": "抬右手", "facing": "开关", "heldFixtureIds": []any{}}}, "fixtures": []any{Row{"fixtureId": "wall_light", "state": state}}}
	}
	return Row{"schemaVersion": 1, "kind": "shot", "visualStyle": "手绘", "sceneId": scene, "startState": frame("off"), "endState": frame("on"), "action": Row{"actorId": actor, "verb": "按墙上开关点灯", "target": Row{"kind": "fixture", "id": "wall_light"}, "hand": "right", "phase": "perform"}, "camera": Row{"framing": "全景", "movement": "固定"}, "screenDirection": "左向右", "timeJump": false}
}

func TestFilmContinuityPersistedSchemaAndStateGates(t *testing.T) {
	scene, shot := filmTestScene(), filmTestShot()
	if e := ValidateFilmContinuityScene(shot, scene); e != nil {
		t.Fatal(e)
	}
	invalid := map[string]func(Row){
		"unknown":              func(r Row) { r["visualReviewed"] = true },
		"symbolic-scene":       func(r Row) { r["sceneId"] = "家门廊" },
		"wrong-hand":           func(r Row) { r["action"].(map[string]any)["hand"] = "guess" },
		"actor-outside-frame":  func(r Row) { r["action"].(map[string]any)["actorId"] = ID() },
		"hold-change":          func(r Row) { r["action"].(map[string]any)["phase"] = "hold" },
		"missing-action-actor": func(r Row) { delete(r["action"].(map[string]any), "actorId") },
		"unknown-fixture-state": func(r Row) {
			r["endState"].(map[string]any)["fixtures"].([]any)[0].(map[string]any)["state"] = "broken"
		},
		"fixed-fixture-held": func(r Row) {
			r["startState"].(map[string]any)["actors"].([]any)[0].(map[string]any)["heldFixtureIds"] = []any{"wall_light"}
		},
		"no-causal-target": func(r Row) { delete(r["action"].(map[string]any), "target") },
		"untyped-null":     func(r Row) { r["timeJumpReason"] = nil },
	}
	for name, change := range invalid {
		t.Run(name, func(t *testing.T) {
			r := continuityClone(shot)
			change(r)
			if e := ValidateFilmContinuityScene(r, scene); e == nil {
				t.Fatal("invalid state accepted")
			}
		})
	}
	// A distinct switch may control the lamp; causal targets need not equal each
	// changed fixture. This is a reusable state machine, not a lamp-name regex.
	separate := continuityClone(scene)
	separate["fixtures"] = append(separate["fixtures"].([]any), map[string]any{"id": "wall_switch", "description": "小开关", "placement": "门边低处", "movable": false, "initialState": "up", "allowedStates": []any{"up", "down"}})
	r := continuityClone(shot)
	for _, key := range []string{"startState", "endState"} {
		f := r[key].(map[string]any)
		f["fixtures"] = append(f["fixtures"].([]any), map[string]any{"fixtureId": "wall_switch", "state": "up"})
	}
	r["action"].(map[string]any)["target"] = map[string]any{"kind": "fixture", "id": "wall_switch"}
	if e := ValidateFilmContinuityScene(r, separate); e != nil {
		t.Fatal(e)
	}
	if e := ValidateEntityProperties("note", Row{"filmContinuity": scene}); e == nil {
		t.Fatal("continuity accepted on unrelated entity")
	}
	if e := ValidateEntityProperties("shot", Row{"filmContinuity": nil}); e == nil {
		t.Fatal("null silently disabled continuity")
	}
}

func TestFilmContinuityRemapPreservesFixtureAndProse(t *testing.T) {
	r := filmTestShot()
	actor := String(DecodeRow(r["action"]), "actorId")
	scene := String(r, "sceneId")
	nextActor, nextScene := ID(), ID()
	mapped := RemapFilmContinuity(r, map[string]string{actor: nextActor, scene: nextScene, "wall_light": "must-not-be-used"})
	if String(mapped, "sceneId") != nextScene || String(DecodeRow(mapped["action"]), "actorId") != nextActor {
		t.Fatal("entity references retained old UUID")
	}
	for id, kind := range FilmContinuityEntityReferences(mapped) {
		if id != nextActor && id != nextScene || kind != "character" && kind != "location" {
			t.Fatal("bad remapped references", id, kind)
		}
	}
	target := DecodeRow(DecodeRow(mapped["action"])["target"])
	if target["id"] != "wall_light" || DecodeRow(mapped["action"])["verb"] != "按墙上开关点灯" {
		t.Fatal("fixture/prose rewritten")
	}
	if e := ValidateFilmContinuityScene(mapped, filmTestScene()); e != nil {
		t.Fatal(e)
	}
}
