package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStoryMethodSubjectLifecycleStrictUnionAndLegacyBytes(t *testing.T) {
	id, entity, req := ID(), ID(), ID()
	v := StoryMethodSubjectUpdateV1{ReferenceID: id, Entity: FilmEntityRefV1{EntityID: entity, Revision: 2}, ScriptRevision: 3, RequirementIDs: []string{req}, Reason: "保留原身份，明确改出现位置 😀"}
	good, _ := json.Marshal(StoryMethodStructureOperationV1{Kind: "subject-update", SubjectUpdate: &v})
	var op StoryMethodStructureOperationV1
	if e := json.Unmarshal(good, &op); e != nil {
		t.Fatal(e)
	}
	for name, raw := range map[string]string{"cross-null": strings.TrimSuffix(string(good), "}") + `,"subjectRemove":null}`, "missing-reason": strings.Replace(string(good), `"reason":"`+v.Reason+`"`, `"reason":""`, 1), "zero-script": strings.Replace(string(good), `"scriptRevision":3`, `"scriptRevision":0`, 1), "empty-selection": strings.Replace(string(good), `"requirementIds":["`+req+`"]`, `"requirementIds":[]`, 1), "duplicate-selection": strings.Replace(string(good), `"requirementIds":["`+req+`"]`, `"requirementIds":["`+req+`","`+req+`"]`, 1), "extra-field": strings.Replace(string(good), `"reason":`, `"extra":true,"reason":`, 1), "wrong-kind": strings.Replace(string(good), `"kind":"subject-update"`, `"kind":"subject-remove"`, 1)} {
		t.Run(name, func(t *testing.T) {
			if json.Unmarshal([]byte(raw), &op) == nil {
				t.Fatal("invalid lifecycle accepted")
			}
		})
	}
	old := StoryMethodStructureOperationV1{Kind: "script-save", Save: &StoryMethodScriptSaveV1{Blocks: []ScriptBlock{}, Scenes: []ScriptScene{}}}
	raw, _ := json.Marshal(old)
	expected := `{"kind":"script-save","save":{"blocks":[],"scenes":[]},"requirement":null,"propose":null,"apply":null,"firstFrame":null,"direction":null,"retireReference":null,"adopt":null,"coverage":null,"editing":null,"outline":null}`
	if string(raw) != expected {
		t.Fatalf("old wire drift: %s", raw)
	}
}
