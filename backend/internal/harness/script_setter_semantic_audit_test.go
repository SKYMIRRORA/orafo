package harness

import (
	"reflect"
	"strings"
	"testing"
)

func TestScriptSetterSemanticAuditPairUsesTwoIndependentPeople(t *testing.T) {
	for _, samePerson := range []bool{false, true} {
		t.Run(map[bool]string{false: "independent", true: "same-formal-person"}[samePerson], func(t *testing.T) {
			v := setterTestSelection()
			v.Characters[0].EntityRef = &SetterEntityRef{EntityID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", Revision: 2}
			v.Characters[1].EntityRef = &SetterEntityRef{EntityID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbb1", Revision: 2}
			if samePerson {
				// A different source revision does not make a second person.
				v.Characters[1].EntityRef = &SetterEntityRef{EntityID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa1", Revision: 3}
			}
			v.Relationships = []SetterRelationship{{ID: "pair1", TagID: "pair", CharacterIDs: []string{"A", "B"}}}
			draft, err := normalizeSetter(v, true)
			if err != nil || !reflect.DeepEqual(draft, v) {
				t.Fatalf("author's editable draft was lost: %v", err)
			}
			_, err = compileSetter(v)
			if samePerson && (err == nil || !strings.Contains(err.Error(), "relationships.characterIds")) {
				t.Fatalf("two aliases of one formal person were accepted as a pair: %v", err)
			}
			if !samePerson && err != nil {
				t.Fatalf("two independent people must remain usable: %v", err)
			}
		})
	}
	// Two invented people can share a display name; their explicit local slots
	// establish the distinction until the author binds formal identities.
	v := setterTestSelection()
	v.Characters[1].DisplayName = v.Characters[0].DisplayName
	v.Relationships = []SetterRelationship{{ID: "pair1", TagID: "pair", CharacterIDs: []string{"A", "B"}}}
	if _, err := compileSetter(v); err != nil {
		t.Fatal(err)
	}
}

func TestScriptSetterSemanticAuditPresetMetadataMatchesTypedDefaults(t *testing.T) {
	for _, preset := range ScriptSetterCatalog().Presets {
		t.Run(preset.ID, func(t *testing.T) {
			if preset.Defaults == nil {
				t.Fatal("missing typed defaults")
			}
			represented := map[string]bool{}
			for _, character := range preset.Defaults.Characters {
				for _, tag := range character.TagIDs {
					represented[tag] = true
				}
			}
			for _, relationship := range preset.Defaults.Relationships {
				represented[relationship.TagID] = true
			}
			for _, hook := range preset.Defaults.Hooks {
				represented[hook.ID] = true
			}
			for _, tag := range preset.TagIDs {
				if !represented[tag] {
					t.Fatalf("recipe metadata %q is absent from its executable defaults", tag)
				}
			}
			if _, err := compileSetter(*preset.Defaults); err != nil {
				t.Fatal(err)
			}
		})
	}
}
