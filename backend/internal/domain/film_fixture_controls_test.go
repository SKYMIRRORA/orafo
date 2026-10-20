package domain

import "testing"

func controlledFixtureExample() (Row, Row) {
	scene, shot := continuityClone(filmTestScene()), continuityClone(filmTestShot())
	scene["fixtures"] = append(scene["fixtures"].([]any), map[string]any{"id": "wall_switch", "description": "独立墙开关", "placement": "门内右门框低位", "movable": false, "initialState": "idle", "allowedStates": []any{"idle"}, "controlsFixtureId": "wall_light"})
	for _, key := range []string{"startState", "endState"} {
		f := shot[key].(map[string]any)
		f["fixtures"] = append(f["fixtures"].([]any), map[string]any{"fixtureId": "wall_switch", "state": "idle"})
	}
	shot["action"].(map[string]any)["target"] = map[string]any{"kind": "fixture", "id": "wall_switch"}
	return scene, shot
}
func TestFilmFixtureControlsTopologyAndCausalTarget(t *testing.T) {
	scene, shot := controlledFixtureExample()
	if e := ValidateFilmContinuityScene(shot, scene); e != nil {
		t.Fatal(e)
	}
	for name, target := range map[string]any{"self": "wall_switch", "missing": "other_scene_switch", "null": nil, "not-slug": "开关"} {
		t.Run(name, func(t *testing.T) {
			s := continuityClone(scene)
			s["fixtures"].([]any)[1].(map[string]any)["controlsFixtureId"] = target
			if e := ValidateFilmContinuity("location", s); e == nil {
				t.Fatal("invalid control edge accepted")
			}
		})
	}
	cycle := continuityClone(scene)
	cycle["fixtures"].([]any)[0].(map[string]any)["controlsFixtureId"] = "wall_switch"
	if e := ValidateFilmContinuity("location", cycle); e == nil {
		t.Fatal("control cycle accepted")
	}
	wrong := continuityClone(shot)
	wrong["action"].(map[string]any)["target"] = map[string]any{"kind": "fixture", "id": "wall_light"}
	if e := ValidateFilmContinuityScene(wrong, scene); e == nil {
		t.Fatal("controlled lamp changed by directly targeting lamp")
	}
	jump := continuityClone(wrong)
	jump["timeJump"], jump["timeJumpReason"] = true, "明确数分钟后"
	if e := ValidateFilmContinuityScene(jump, scene); e != nil {
		t.Fatal("explicit time jump should bypass direct-controller action requirement", e)
	}
	if e := ValidateFilmContinuityScene(filmTestShot(), filmTestScene()); e != nil {
		t.Fatal("legacy fixture without control edge changed semantics", e)
	}
	remapped := RemapFilmContinuity(scene, map[string]string{"wall_switch": "must-not-be-remapped", "wall_light": "also-not-an-entity"})
	fixture := DecodeRow(remapped["fixtures"].([]any)[1])
	if fixture["id"] != "wall_switch" || fixture["controlsFixtureId"] != "wall_light" {
		t.Fatal("local control slugs remapped as UUIDs")
	}
}
