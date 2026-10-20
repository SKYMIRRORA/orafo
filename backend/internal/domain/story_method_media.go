package domain

// This is a method source proof, not a Film origin. Saved scripts retain their
// real source union and never acquire an invented outline command identity.
type StoryMethodMediaSourceV1 struct {
	ReferenceSet  *StoryReferenceSetV1         `json:"referenceSet,omitempty"`
	Subjects      []StoryMethodEntityV1        `json:"subjects,omitempty"`
	ImageContext  string                       `json:"imageContext,omitempty"`
	SchemaVersion int                          `json:"schemaVersion"`
	Kind          string                       `json:"kind"`
	Identity      FilmIdentityV1               `json:"identity"`
	Source        StoryMethodSourceSelectionV1 `json:"source"`
	SourceDigest  string                       `json:"sourceDigest"`
	Stage         string                       `json:"stage"`
	Target        StoryMethodEntityV1          `json:"target"`
	Blocks        []ScriptBlock                `json:"blocks"`
	Requirements  []ScriptRequirement          `json:"requirements"`
	Image         *FrozenFilmImageV1           `json:"image"`
	Digest        string                       `json:"digest"`
}
