package harness

import (
	"crypto/sha256"
	"encoding/json"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func filmControlScene() domain.Row {
	scene := filmRuntimeScene()
	lamp := filmRows(scene["fixtures"])[0]
	lamp["allowedStates"] = []string{"off", "on", "FUTURE_UNREQUESTED_FLASH"}
	scene["fixtures"] = []domain.Row{lamp, {"id": "switch", "description": "独立墙面按钮", "placement": "门内侧右门框，门外墙绝无按钮", "movable": false, "initialState": "released", "allowedStates": []string{"released", "pressed"}, "controlsFixtureId": "lamp"}}
	return scene
}

func TestFilmControlRetainedV2ReceiptCompatibility(t *testing.T) {
	path, spoolRoot, checkpoint := os.Getenv("ORAFO_TEST_FILM_RETAINED_SNAPSHOT"), os.Getenv("ORAFO_TEST_FILM_RETAINED_SPOOL"), os.Getenv("ORAFO_TEST_FILM_RETAINED_CHECKPOINT")
	ids := strings.Split(os.Getenv("ORAFO_TEST_FILM_RETAINED_RUNS"), ",")
	if path == "" || spoolRoot == "" || checkpoint == "" || len(ids) != 3 {
		t.Skip("explicit read-only three original Run receipts required")
	}
	var snapshot struct {
		Takes []domain.Row `json:"takes"`
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	var journal struct {
		Runs map[string]struct {
			Body struct {
				Goal string `json:"goal"`
			} `json:"body"`
		} `json:"runs"`
	}
	raw, err = os.ReadFile(checkpoint)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &journal); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		t.Run(id, func(t *testing.T) {
			var take domain.Row
			for _, candidate := range snapshot.Takes {
				if domain.String(domain.DecodeRow(candidate["provenance"]), "runId") == id {
					take = candidate
					break
				}
			}
			if take == nil {
				t.Fatal("original take absent", id)
			}
			proof := domain.DecodeRow(take["provenance"])
			source := domain.DecodeRow(proof["filmStageSource"])
			if len(filmSceneControlEdges(domain.DecodeRow(source["design"]))) != 0 {
				t.Fatal("retained reference unexpectedly has new topology")
			}
			prompt := canonicalFilmPrompt(source, domain.String(proof, "filmStagePolicy"))
			if prompt != domain.String(proof, "prompt") || filmStageDigest(source) != domain.String(proof, "filmStageSourceDigest") {
				t.Fatal("existing v2 prompt/source digest changed", id)
			}
			var spool struct {
				Files []struct {
					Provenance domain.Row `json:"provenance"`
				} `json:"files"`
			}
			raw, err := os.ReadFile(filepath.Join(spoolRoot, id+"-step-0001.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(raw, &spool); err != nil {
				t.Fatal(err)
			}
			if len(spool.Files) != 1 || domain.String(spool.Files[0].Provenance, "prompt") != prompt {
				t.Fatal("original provider spool prompt drifted")
			}
			goal := domain.String(proof, "requestGoal")
			if goal == "" || journal.Runs[id].Body.Goal != goal {
				t.Fatal("admitted client Goal audit changed")
			}
			_, err = compileFilmContinuity(Run{FilmContinuity: &FilmContinuityRunV1{SchemaVersion: 1, ProjectionVersion: 2, TargetID: domain.String(take, "entityId"), Policy: domain.String(proof, "filmStagePolicy"), Source: source, SourceDigest: domain.String(proof, "filmStageSourceDigest"), Prompt: prompt}})
			if err != nil {
				t.Fatal("original frozen v2 can no longer compile", err)
			}
			t.Logf("source=%s promptSHA256=%x goalSHA256=%x", domain.String(proof, "filmStageSourceDigest"), sha256.Sum256([]byte(prompt)), sha256.Sum256([]byte(goal)))
		})
	}
}

func filmControlShot(robot, girl, scene string) domain.Row {
	shot := filmRuntimeShot(robot, girl, scene)
	start, end := domain.DecodeRow(shot["startState"]), domain.DecodeRow(shot["endState"])
	start["fixtures"] = append(filmRows(start["fixtures"]), domain.Row{"fixtureId": "switch", "state": "released"})
	end["fixtures"] = append(filmRows(end["fixtures"]), domain.Row{"fixtureId": "switch", "state": "pressed"})
	shot["startState"], shot["endState"] = start, end
	action := domain.DecodeRow(shot["action"])
	action["target"] = domain.Row{"kind": "fixture", "id": "switch"}
	action["verb"] = "CONTROL_PRESS_ONCE"
	shot["action"] = action
	return shot
}

func TestFilmControlTopologyProjectsOnlyCurrentImageAndCausalVideo(t *testing.T) {
	scene := filmContinuityEntity{ID: "scene", Kind: "location", Title: "门廊", Design: filmControlScene()}
	material, policy, err := filmStageMaterial(scene, nil, "image")
	if err != nil {
		t.Fatal(err)
	}
	image := canonicalFilmPrompt(material, policy)
	for _, part := range []string{"控制器【switch】", "直接控制物件【lamp】", "门内侧右门框", "当前状态【off】", "当前状态【released】"} {
		if !strings.Contains(image, part) {
			t.Fatal("scene projection lost control geometry/state", part, image)
		}
	}
	for _, future := range []string{"FUTURE_UNREQUESTED_FLASH", "allowedStates", "当前状态【on】", "当前状态【pressed】", "CONTROL_PRESS_ONCE"} {
		if strings.Contains(image, future) {
			t.Fatal("scene projected future", future, image)
		}
	}
	shot := filmContinuityEntity{ID: "shot", Kind: "shot", Title: "按开关", Design: filmControlShot("robot", "girl", "scene")}
	subjects := []filmContinuityEntity{{ID: "robot", Kind: "character", Title: "机器人", Design: filmRuntimeCharacter("robot")}, {ID: "girl", Kind: "character", Title: "女孩", Design: filmRuntimeCharacter("girl")}, scene}
	material, policy, _ = filmStageMaterial(shot, subjects, "image")
	keyframe := canonicalFilmPrompt(material, policy)
	if !strings.Contains(keyframe, "直接控制物件【lamp】") || strings.Contains(keyframe, "CONTROL_PRESS_ONCE") || strings.Contains(keyframe, "END_ONLY") || strings.Contains(keyframe, "当前状态【pressed】") || utf8.RuneCountInString(keyframe) > 1500 {
		t.Fatal("keyframe leaked action/end or exceeded budget", keyframe)
	}
	material, policy, _ = filmStageMaterial(shot, subjects, "video")
	video := canonicalFilmPrompt(material, policy)
	for _, part := range []string{"动作目标是此控制器，不是被控物件【lamp】本体", "操作后被控物件才从【off】变为【on】", "控制器自身从【released】至【pressed】", "CONTROL_PRESS_ONCE"} {
		if !strings.Contains(video, part) {
			t.Fatal("video lost causal control contract", part, video)
		}
	}
	if strings.Contains(video, "controlsFixtureId") || utf8.RuneCountInString(video) > 7000 {
		t.Fatal("video topology was not naturally projected or exceeded budget", video)
	}
	var before domain.Row
	_ = json.Unmarshal(marshal(material), &before)
	oldSubjects := filmRows(before["subjects"])
	for _, subject := range oldSubjects {
		design := domain.DecodeRow(subject["design"])
		fixtures := filmRows(design["fixtures"])
		for _, fixture := range fixtures {
			delete(fixture, "controlsFixtureId")
		}
		design["fixtures"], subject["design"] = fixtures, design
	}
	before["subjects"] = oldSubjects
	if filmStageDigest(before) == filmStageDigest(material) {
		t.Fatal("topology missing from source identity")
	}
	if canonicalFilmPrompt(before, policy) != canonicalFilmPromptV1(before, policy) {
		t.Fatal("pre-topology v2 video rewritten")
	}
	if !strings.Contains(string(marshal(material)), "controlsFixtureId") {
		t.Fatal("full topology erased from audit source")
	}
	material["timeJump"] = true
	material["timeJumpReason"] = "明确转至稍后"
	jump := canonicalFilmPrompt(material, policy)
	if !strings.Contains(jump, "本镜明确跳时") || strings.Contains(jump, "状态变化因果：") {
		t.Fatal("time jump invented controller action", jump)
	}
}
