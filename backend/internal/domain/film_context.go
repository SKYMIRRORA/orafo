package domain

type FilmContextSourceV1 struct {
	ScriptDocumentID       string `json:"scriptDocumentId"`
	ScriptEntityID         string `json:"scriptEntityId"`
	ScriptRevision         int64  `json:"scriptRevision"`
	OriginOutlineCommandID string `json:"originOutlineCommandId"`
	Title                  string `json:"title"`
}
type FilmCandidateV1 struct {
	TakeID      string `json:"takeId"`
	Revision    int64  `json:"revision"`
	EntityID    string `json:"entityId"`
	AssetID     string `json:"assetId"`
	AssetSHA256 string `json:"assetSha256"`
	MIME        string `json:"mimeType"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	DurationMS  int64  `json:"durationMs"`
	Selected    bool   `json:"selected"`
	Status      string `json:"status"`
}
type FilmShotContextV1 struct {
	Entity                   FilmEntityRefV1       `json:"entity"`
	Title                    string                `json:"title"`
	Description              string                `json:"description"`
	Number                   string                `json:"number"`
	SuggestedDurationSeconds float64               `json:"suggestedDurationSeconds"`
	Source                   FilmSourceSelectionV1 `json:"source"`
	Links                    []ScriptLink          `json:"links"`
	Requirements             []ScriptRequirement   `json:"requirements"`
	Candidates               []FilmCandidateV1     `json:"candidates"`
	BindingIDs               []string              `json:"bindingIds"`
	HumanCoverageConfirmed   bool                  `json:"humanCoverageConfirmed"`
}
type FilmVoiceContextV1 struct {
	Entity     FilmEntityRefV1   `json:"entity"`
	Title      string            `json:"title"`
	DocumentID *string           `json:"documentId"`
	Revision   *int64            `json:"revision"`
	Document   *SpeechDocument   `json:"document"`
	Candidates []FilmCandidateV1 `json:"candidates"`
}
type FilmAuxiliaryContextV1 struct {
	Entity     FilmEntityRefV1   `json:"entity"`
	Type       string            `json:"type"`
	Title      string            `json:"title"`
	Candidates []FilmCandidateV1 `json:"candidates"`
}
type FilmUsageContextV1 struct {
	UsageID      string  `json:"usageId"`
	Revision     int64   `json:"revision"`
	EntityID     string  `json:"entityId"`
	TakeID       *string `json:"takeId"`
	Kind         string  `json:"kind"`
	TimelineID   string  `json:"timelineId"`
	TrackID      string  `json:"trackId"`
	StartTick    int64   `json:"startTick"`
	SourceInTick int64   `json:"sourceInTick"`
	DurationTick int64   `json:"durationTick"`
}
type FilmRunContextV1 struct {
	RunID             string `json:"runId"`
	State             string `json:"state"`
	EntityID          string `json:"entityId"`
	HasUnknownOutcome bool   `json:"hasUnknownOutcome"`
}
type FilmDeliveryContextV1 struct {
	ExportID string  `json:"exportId"`
	State    string  `json:"state"`
	AssetID  *string `json:"assetId"`
}
type FilmReadinessItemV1 struct {
	Code     string  `json:"code"`
	EntityID *string `json:"entityId"`
	UsageID  *string `json:"usageId"`
	Message  string  `json:"message"`
}
type FilmReadinessV1 struct {
	CanDeliver bool                  `json:"canDeliver"`
	Items      []FilmReadinessItemV1 `json:"items"`
	Meaning    string                `json:"meaning"`
}
type FilmRenderHintV1 struct {
	RenderVersion int    `json:"renderVersion"`
	PreviewKind   string `json:"previewKind"`
}
type FilmContextV1 struct {
	SchemaVersion int                      `json:"schemaVersion"`
	Identity      FilmIdentityV1           `json:"identity"`
	Source        FilmContextSourceV1      `json:"source"`
	OrderedShots  []FilmShotContextV1      `json:"orderedShots"`
	Auxiliary     []FilmAuxiliaryContextV1 `json:"auxiliary"`
	Voice         []FilmVoiceContextV1     `json:"voice"`
	Usages        []FilmUsageContextV1     `json:"usages"`
	Runs          []FilmRunContextV1       `json:"runs"`
	Deliveries    []FilmDeliveryContextV1  `json:"deliveries"`
	Readiness     FilmReadinessV1          `json:"readiness"`
	RenderHint    FilmRenderHintV1         `json:"renderHint"`
}
