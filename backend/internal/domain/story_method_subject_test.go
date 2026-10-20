package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStoryMethodSubjectsStrictUnionAndRealPropType(t *testing.T) {
	id := ID()
	good := StoryMethodSubjectV1{Kind: "prop", Create: &StoryMethodSubjectCreateV1{Title: "茶壶", Description: "原文 English 😀", Protection: "不出现商标"}, RequirementIDs: []string{id}}
	b, _ := json.Marshal(good)
	var out StoryMethodSubjectV1
	if e := json.Unmarshal(b, &out); e != nil {
		t.Fatal(e)
	}
	for _, raw := range []string{strings.TrimSuffix(string(b), "}") + `,"existing":null}`, strings.TrimSuffix(string(b), "}") + `,"extra":true}`, strings.Replace(string(b), `"prop"`, `"product"`, 1), strings.Replace(string(b), `"requirementIds":["`+id+`"]`, `"requirementIds":[]`, 1)} {
		if e := json.Unmarshal([]byte(raw), &out); e == nil {
			t.Fatal("invalid subject accepted", raw)
		}
	}
	if e := ValidateEntityProperties("prop", Row{"notes": "保留项", "richText": Row{"type": "doc", "content": []any{}}}); e != nil {
		t.Fatal("real prop properties unavailable", e)
	}
	if !collectionEntityType("prop") {
		t.Fatal("prop absent from actual entity collection")
	}
	invalid := good
	invalid.Create = &StoryMethodSubjectCreateV1{Title: "t", Description: string([]byte{0xff})}
	if invalid.Validate() == nil {
		t.Fatal("invalid UTF8 accepted")
	}
	original := ParseScript("原话。", false)
	raw, _ := json.Marshal(original)
	if strings.Contains(string(raw), "subjectReferences") {
		t.Fatal("old canonical gained empty property")
	}
}
