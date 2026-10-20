package harness

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"orafo/internal/domain"
)

func TestFilmImageV2ProjectsOnlyOneStateAndKeepsLegacyFrozen(t *testing.T) {
	character := filmContinuityEntity{ID: "robot", Kind: "character", Title: "机器人", Design: filmRuntimeCharacter("机器人")}
	character.Design["face"] = "头部两黑圆眼，无眉无嘴；胸前只有圆灯"
	material, policy, _ := filmStageMaterial(character, nil, "image")
	prompt := canonicalFilmPrompt(material, policy)
	for _, expected := range []string{"正面或前3/4", "脸在头部正面", "胸部部件不变成眼口", domain.String(character.Design, "face")} {
		if !strings.Contains(prompt, expected) {
			t.Fatalf("image projection lost %s: %s", expected, prompt)
		}
	}
	legacy := domain.Row{}
	_ = json.Unmarshal(marshal(material), &legacy)
	delete(legacy, "projectionVersion")
	legacyPrompt := canonicalFilmPromptV1(legacy, policy)
	old := Run{FilmContinuity: &FilmContinuityRunV1{SchemaVersion: 1, Policy: policy, TargetID: "robot", Source: legacy, SourceDigest: filmStageDigest(legacy), Prompt: legacyPrompt}}
	render, err := compileFilmContinuity(old)
	if err != nil || render.Compiler != filmContinuityCompiler || render.Messages[0].Content != legacyPrompt || strings.Contains(render.Messages[0].Content, "图像投影v2") {
		t.Fatalf("legacy request rewritten: %+v %v", render, err)
	}
	if filmStageDigest(legacy) == filmStageDigest(material) {
		t.Fatal("v1 reference remained fresh for v2")
	}
	old.FilmContinuity.Prompt = prompt
	if _, err := compileFilmContinuity(old); err == nil {
		t.Fatal("mixed new prompt into old frozen version")
	}
	scene := filmContinuityEntity{ID: "scene", Kind: "location", Title: "门廊", Design: filmRuntimeScene()}
	fixtures := filmRows(scene.Design["fixtures"])
	fixtures[0]["allowedStates"] = []string{"off", "FUTURE_ONLY_ON"}
	scene.Design["fixtures"] = fixtures
	material, policy, _ = filmStageMaterial(scene, nil, "image")
	prompt = canonicalFilmPrompt(material, policy)
	if !strings.Contains(prompt, "本图唯一当前状态【off】") || strings.Contains(prompt, "FUTURE_ONLY_ON") || strings.Contains(prompt, "allowedStates") || strings.Contains(prompt, "合法态") {
		t.Fatalf("future state leaked into scene image: %s", prompt)
	}
	if !strings.Contains(string(marshal(material)), "FUTURE_ONLY_ON") {
		t.Fatal("full audit Source was erased")
	}
	shot := filmContinuityEntity{ID: "shot", Kind: "shot", Title: "本镜", Design: filmRuntimeShot("robot", "girl", "scene")}
	state := domain.DecodeRow(shot.Design["startState"])
	state["fixtures"] = []domain.Row{{"fixtureId": "lamp", "state": "CURRENT_ONLY_LIT"}}
	shot.Design["startState"] = state
	material, policy, _ = filmStageMaterial(shot, []filmContinuityEntity{character, {ID: "girl", Kind: "character", Title: "女孩", Design: filmRuntimeCharacter("女孩")}, scene}, "image")
	prompt = canonicalFilmPrompt(material, policy, []string{"robot", "girl", "scene"})
	if !strings.Contains(prompt, "本图唯一当前状态【CURRENT_ONLY_LIT】") || strings.Contains(prompt, "本图唯一当前状态【off】") || strings.Contains(prompt, "FUTURE_ONLY_ON") || strings.Contains(prompt, "END_ONLY_") {
		t.Fatalf("keyframe mixed scene initial/future/action: %s", prompt)
	}
	if utf8.RuneCountInString(prompt) > 1500 {
		t.Fatal("full representative three-reference image exceeded real prompt cap")
	}
}

func TestFilmV2ReferenceSHAIsSemanticAndRemapStable(t *testing.T) {
	shot := filmContinuityEntity{ID: "shot", Kind: "shot", Title: "本镜", Design: filmRuntimeShot("robot", "girl", "scene")}
	subjects := []filmContinuityEntity{{ID: "robot", Kind: "character", Title: "机器人", Design: filmRuntimeCharacter("机器人")}, {ID: "girl", Kind: "character", Title: "女孩", Design: filmRuntimeCharacter("女孩")}, {ID: "scene", Kind: "location", Title: "场景", Design: filmRuntimeScene()}}
	a, _, _ := filmStageMaterial(shot, subjects, "image")
	addFilmReferenceMaterial(a, []filmReviewedImageV1{{EntityID: "robot", SHA256: "sha-robot", SourceDigest: "design-robot"}, {EntityID: "scene", SHA256: "sha-scene", SourceDigest: "design-scene"}})
	var b domain.Row
	_ = json.Unmarshal(marshal(a), &b)
	ref := filmRows(b["referenceImages"])
	ref[0], ref[1] = ref[1], ref[0]
	b["referenceImages"] = ref
	if filmStageDigest(a) != filmStageDigest(b) {
		t.Fatal("unordered physical references broke semantic identity")
	}
	ref[0]["sha256"] = "same-design-new-actual-image"
	if filmStageDigest(a) == filmStageDigest(b) {
		t.Fatal("new actual image bytes did not invalidate old frame")
	}
}

func TestFilmImageV2ActualSnapshotPromptBudget(t *testing.T) {
	path := os.Getenv("ORAFO_TEST_FILM_V2_SNAPSHOT")
	if path == "" {
		t.Skip("explicit read-only local snapshot path required")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var receipt struct {
		After json.RawMessage `json:"after"`
	}
	if err = json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if len(receipt.After) > 0 {
		raw = receipt.After
	}
	var snapshot struct {
		Entities []domain.Row `json:"entities"`
	}
	if err = json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	entities := map[string]filmContinuityEntity{}
	for _, row := range snapshot.Entities {
		design := domain.DecodeRow(domain.DecodeRow(row["properties"])["filmContinuity"])
		if design != nil {
			id := domain.String(row, "id")
			entities[id] = filmContinuityEntity{ID: id, Kind: domain.String(row, "type"), Title: domain.String(row, "title"), Design: design}
		}
	}
	count := 0
	for _, entity := range entities {
		subjects := []filmContinuityEntity{}
		for id := range domain.FilmContinuityEntityReferences(entity.Design) {
			subjects = append(subjects, entities[id])
		}
		material, policy, err := filmStageMaterial(entity, subjects, "image")
		if err != nil {
			t.Fatal(err)
		}
		prompt := canonicalFilmPrompt(material, policy)
		length := utf8.RuneCountInString(prompt)
		t.Logf("%s %s %d/1500", entity.Title, policy, length)
		if length > 1500 {
			t.Fatalf("%s needs a shorter complete design, not truncation: %d", entity.Title, length)
		}
		count++
	}
	if count != 10 {
		t.Fatalf("expected actual4refs+6frames, got%d", count)
	}
}
