package domain

// Exact current edit facts for the explicit fifth human gate. This is neither
// a render promise nor a generated transcript; the existing primitives own both.
type StoryMethodEditCheckV1 struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Identity      FilmIdentityV1          `json:"identity"`
	InvocationID  string                  `json:"invocationId"`
	ItemID        string                  `json:"itemId"`
	Sound         string                  `json:"sound"`
	TimelineID    string                  `json:"timelineId"`
	DurationTick  int64                   `json:"durationTick"`
	Resources     []FilmResourceVersionV1 `json:"resources"`
	Blockers      []string                `json:"blockers"`
	Ready         bool                    `json:"ready"`
	Digest        string                  `json:"digest"`
}
