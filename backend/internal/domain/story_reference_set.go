package domain

// Only the new fixed Story image policy consumes this closed, ordered set.
// The request carries identities; every image fact is resolved by the server.
const StorySeedreamVisualContextV1 = "stage-visual-seedream-reference-v1"

type StoryReferenceSelectionV1 struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Bindings      []FilmRevisionRefV1 `json:"bindings"`
}
type StoryReferenceImageV1 struct {
	Index           int               `json:"index"`
	Image           FrozenFilmImageV1 `json:"image"`
	SubmittedSHA256 string            `json:"submittedSHA256"`
}
type StoryReferenceSetV1 struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Images        []StoryReferenceImageV1 `json:"images"`
	Digest        string                  `json:"digest"`
}

func (v StoryReferenceSelectionV1) Validate() error {
	if v.SchemaVersion != 1 || v.Bindings == nil || len(v.Bindings) > 3 {
		return E("story_reference_invalid", "请明确选择0至3份原参考，不能省略集合或自动删减。")
	}
	seen := map[string]bool{}
	for _, b := range v.Bindings {
		if !ValidProjectRecipeID(b.ID) || b.Revision < 1 || seen[b.ID] {
			return E("story_reference_invalid", "固定参考身份、版本或顺序重复。")
		}
		seen[b.ID] = true
	}
	return nil
}
func (v *StoryReferenceSelectionV1) UnmarshalJSON(raw []byte) error {
	type plain StoryReferenceSelectionV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"schemaVersion", "bindings"}); e != nil {
		return e
	}
	*v = StoryReferenceSelectionV1(p)
	return v.Validate()
}
