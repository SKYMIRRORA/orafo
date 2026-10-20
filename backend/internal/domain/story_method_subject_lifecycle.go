package domain

import (
	"strings"
	"unicode/utf8"
)

// Association edits preserve the original reference and entity identities.
// They never edit the entity content or remove the entity from the project.
type StoryMethodSubjectUpdateV1 struct {
	ReferenceID    string          `json:"referenceId"`
	Entity         FilmEntityRefV1 `json:"entity"`
	ScriptRevision int64           `json:"scriptRevision"`
	RequirementIDs []string        `json:"requirementIds"`
	Reason         string          `json:"reason"`
}
type StoryMethodSubjectRemoveV1 struct {
	ReferenceID    string          `json:"referenceId"`
	Entity         FilmEntityRefV1 `json:"entity"`
	ScriptRevision int64           `json:"scriptRevision"`
	Reason         string          `json:"reason"`
}

func validateStorySubjectAssociationIdentity(reference string, entity FilmEntityRefV1, revision int64, reason string) error {
	if !ValidProjectRecipeID(reference) || !ValidProjectRecipeID(entity.EntityID) || entity.Revision < 1 || revision < 1 || !utf8.ValidString(reason) || strings.TrimSpace(reason) == "" || len(reason) > 4000 {
		return E("story_method_subject_invalid", "请核对原关联、原主体与剧本版本，并说明修改原因")
	}
	return nil
}
func (v StoryMethodSubjectUpdateV1) Validate() error {
	if e := validateStorySubjectAssociationIdentity(v.ReferenceID, v.Entity, v.ScriptRevision, v.Reason); e != nil {
		return e
	}
	if len(v.RequirementIDs) < 1 || len(v.RequirementIDs) > 36 {
		return E("story_method_subject_invalid", "请明确选择主体出现的完整原稿要求；移除关联须使用独立移除操作")
	}
	seen := map[string]bool{}
	for _, id := range v.RequirementIDs {
		if !ValidProjectRecipeID(id) || seen[id] {
			return E("story_method_subject_invalid", "主体关联要求身份无效或重复")
		}
		seen[id] = true
	}
	return nil
}
func (v StoryMethodSubjectRemoveV1) Validate() error {
	return validateStorySubjectAssociationIdentity(v.ReferenceID, v.Entity, v.ScriptRevision, v.Reason)
}
func (v *StoryMethodSubjectUpdateV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodSubjectUpdateV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"referenceId", "entity", "scriptRevision", "requirementIds", "reason"}); e != nil {
		return e
	}
	*v = StoryMethodSubjectUpdateV1(p)
	return v.Validate()
}
func (v *StoryMethodSubjectRemoveV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodSubjectRemoveV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"referenceId", "entity", "scriptRevision", "reason"}); e != nil {
		return e
	}
	*v = StoryMethodSubjectRemoveV1(p)
	return v.Validate()
}
