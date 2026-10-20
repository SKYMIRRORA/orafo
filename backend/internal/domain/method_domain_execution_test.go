package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMethodDomainExecutionStrictSingleProfile(t *testing.T) {
	story := StoryMethodExecutionV1{SchemaVersion: 1, Kind: "story-short", Adapter: "story-short-v1", PackageSHA256: strings.Repeat("a", 64), MaxShots: 36, Stages: StoryMethodStageDefinitionsV1()}
	character := CharacterMethodExecutionV1{SchemaVersion: 1, Kind: "character-package", Adapter: "character-package-v1", PackageSHA256: strings.Repeat("b", 64), MaxDirections: 3, MinViews: 5, MaxViews: 12, ImageSize: "1024x1024", Stages: CharacterMethodStageDefinitionsV1()}
	for _, v := range []MethodDomainExecutionV1{{SchemaVersion: 1, Kind: "story-short", Story: &story}, {SchemaVersion: 1, Kind: "character-package", Character: &character}} {
		raw, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		var parsed MethodDomainExecutionV1
		if e = json.Unmarshal(raw, &parsed); e != nil {
			t.Fatal(e)
		}
		again, e := json.Marshal(parsed)
		if e != nil || string(again) != string(raw) {
			t.Fatal("typed roundtrip changed", e)
		}
	}
	s, _ := json.Marshal(story)
	c, _ := json.Marshal(character)
	invalid := []string{`{"schemaVersion":1,"kind":"story-short","story":null}`, `{"schemaVersion":1,"kind":"character-package","character":null}`, `{"schemaVersion":1,"kind":"story-short","character":` + string(c) + `}`, `{"schemaVersion":1,"kind":"story-short","story":` + string(s) + `,"character":` + string(c) + `}`, `{"schemaVersion":1,"kind":"character-package","character":` + string(c) + `,"story":null}`, `{"schemaVersion":1,"kind":"story-short","story":` + string(s) + `,"extra":true}`, `{"schemaVersion":1,"kind":"arbitrary","story":` + string(s) + `}`}
	for _, raw := range invalid {
		var got MethodDomainExecutionV1
		if e := json.Unmarshal([]byte(raw), &got); e == nil {
			t.Fatalf("accepted mixed/invalid domain %s", raw)
		}
	}
	if _, e := json.Marshal(MethodDomainExecutionV1{SchemaVersion: 1, Kind: "story-short", Story: &story, Character: &character}); e == nil {
		t.Fatal("in-process mixed content encoded")
	}
}
func TestMethodDomainExecutionNilOmitsLegacyBytes(t *testing.T) {
	type legacy struct {
		ID     string                   `json:"id"`
		Domain *MethodDomainExecutionV1 `json:"domainExecution,omitempty"`
	}
	raw, e := json.Marshal(legacy{ID: "old"})
	if e != nil || string(raw) != `{"id":"old"}` {
		t.Fatal(string(raw), e)
	}
}
