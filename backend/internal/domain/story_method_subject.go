package domain

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// Explicit original-script associations, not name matching or speaker aliases.
// The entity remains a real character, location or prop in the current branch.
type ScriptSubjectReferenceV1 struct {
	ID             string   `json:"id"`
	EntityID       string   `json:"entityId"`
	Kind           string   `json:"kind"`
	RequirementIDs []string `json:"requirementIds"`
}

type StoryMethodSubjectCreateV1 struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Protection  string `json:"protection"`
}

// One atomic author action either creates and associates a subject, or associates
// an exact existing entity revision. IDs for new entities/references are derived
// from the original action on the server; no arbitrary command is accepted.
type StoryMethodSubjectV1 struct {
	Kind           string                      `json:"kind"`
	Create         *StoryMethodSubjectCreateV1 `json:"create,omitempty"`
	Existing       *FilmEntityRefV1            `json:"existing,omitempty"`
	RequirementIDs []string                    `json:"requirementIds"`
}

// Server-compiled fields in the original script.save command preview. The
// ordinary command entry point cannot authorize this method-only extension.
type StoryMethodSubjectCommandV1 struct {
	Request     StoryMethodSubjectV1 `json:"request"`
	EntityID    string               `json:"entityId"`
	ReferenceID string               `json:"referenceId"`
}

func validScriptSubjectKind(kind string) bool {
	return kind == "character" || kind == "location" || kind == "prop"
}

func (v StoryMethodSubjectV1) Validate() error {
	if !validScriptSubjectKind(v.Kind) || (v.Create == nil) == (v.Existing == nil) || len(v.RequirementIDs) < 1 || len(v.RequirementIDs) > 36 {
		return E("story_method_subject_invalid", "请选择一种真实主体及它出现的原稿要求")
	}
	seen := map[string]bool{}
	for _, id := range v.RequirementIDs {
		if !ValidProjectRecipeID(id) || seen[id] {
			return E("story_method_subject_invalid", "主体关联要求身份无效或重复")
		}
		seen[id] = true
	}
	if v.Create != nil {
		c := v.Create
		if !utf8.ValidString(c.Title) || !utf8.ValidString(c.Description) || !utf8.ValidString(c.Protection) || strings.TrimSpace(c.Title) == "" || len([]rune(c.Title)) > 200 || strings.TrimSpace(c.Description) == "" || len(c.Description) > 16000 || len(c.Protection) > 8000 {
			return E("story_method_subject_invalid", "请明确主体名称、外观描述与需要保留的内容")
		}
	}
	if v.Existing != nil && (!ValidProjectRecipeID(v.Existing.EntityID) || v.Existing.Revision < 1) {
		return E("story_method_subject_invalid", "请核对已有主体的实际版本")
	}
	return nil
}

func (v *StoryMethodSubjectV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodSubjectV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"kind", "requirementIds"}); e != nil {
		return e
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return e
	}
	_, createPresent := fields["create"]
	_, existingPresent := fields["existing"]
	if createPresent == existingPresent {
		return E("story_method_subject_invalid", "新建与已有主体必须明确二选一，不能夹带空值")
	}
	*v = StoryMethodSubjectV1(p)
	return v.Validate()
}

func validateScriptSubjects(d ScriptDocument) error {
	if len(d.SubjectReferences) > 36 {
		return E("invalid_argument", "本稿最多明确关联36个主体")
	}
	requirements := map[string]bool{}
	for _, r := range d.Requirements {
		requirements[r.ID] = true
	}
	ids, entities := map[string]bool{}, map[string]bool{}
	for _, s := range d.SubjectReferences {
		if !ValidID(s.ID) || ids[s.ID] || !ValidID(s.EntityID) || entities[s.EntityID] || !validScriptSubjectKind(s.Kind) || len(s.RequirementIDs) < 1 || len(s.RequirementIDs) > 36 {
			return E("invalid_argument", "原稿主体关联身份、类型或数量无效")
		}
		ids[s.ID], entities[s.EntityID] = true, true
		seen := map[string]bool{}
		for _, id := range s.RequirementIDs {
			if !requirements[id] || seen[id] {
				return E("invalid_argument", "主体关联须引用本稿真实且不重复的要求")
			}
			seen[id] = true
		}
	}
	return nil
}
