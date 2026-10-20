package domain

type StoryMethodSoundSourceV1 struct {
	SchemaVersion int                        `json:"schemaVersion"`
	Identity      FilmIdentityV1             `json:"identity"`
	SourceDigest  string                     `json:"sourceDigest"`
	Entity        FrozenFilmEntityV1         `json:"entity"`
	Document      FrozenFilmSpeechDocumentV1 `json:"document"`
	Digest        string                     `json:"digest"`
}
