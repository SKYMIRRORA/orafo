package domain

// Film selections identify existing authorized objects, never client snapshots.
type FilmEntityRefV1 struct {
	EntityID string `json:"entityId"`
	Revision int64  `json:"revision"`
}
type FilmRevisionRefV1 struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
}
type FilmUsageRefV1 struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	TakeID   string `json:"takeId"`
}
type FilmSourceSelectionV1 struct {
	SchemaVersion          int              `json:"schemaVersion"`
	ScriptDocumentID       string           `json:"scriptDocumentId"`
	ScriptRevision         int64            `json:"scriptRevision"`
	OriginOutlineCommandID string           `json:"originOutlineCommandId"`
	Shot                   *FilmEntityRefV1 `json:"shot"`
	Usage                  *FilmUsageRefV1  `json:"usage"`
}
type FilmSpeechSelectionV1 struct {
	DocumentID      string `json:"documentId"`
	Revision        int64  `json:"revision"`
	SegmentID       string `json:"segmentId"`
	ContentRevision int64  `json:"contentRevision"`
	VoiceVersionID  string `json:"voiceVersionId"`
}
type FilmSourceDependenciesV1 struct {
	Target       *FilmEntityRefV1       `json:"target"`
	ImageBinding *FilmRevisionRefV1     `json:"imageBinding"`
	Speech       *FilmSpeechSelectionV1 `json:"speech"`
	Document     *FilmRevisionRefV1     `json:"document"`
}
type FilmIdentityV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
}
type FrozenFilmEntityV1 struct {
	EntityID string `json:"entityId"`
	Revision int64  `json:"revision"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	Content  string `json:"content"`
}
type FrozenFilmImageV1 struct {
	BindingID            string `json:"bindingId"`
	BindingRevision      int64  `json:"bindingRevision"`
	Role                 string `json:"role"`
	VersionPolicy        string `json:"versionPolicy"`
	SourceEntityID       string `json:"sourceEntityId"`
	SourceEntityRevision int64  `json:"sourceEntityRevision"`
	SourceEntityType     string `json:"sourceEntityType"`
	TakeID               string `json:"takeId"`
	TakeRevision         int64  `json:"takeRevision"`
	AssetID              string `json:"assetId"`
	SHA256               string `json:"sha256"`
	MIME                 string `json:"mimeType"`
	Size                 int64  `json:"size"`
	Width                int    `json:"width"`
	Height               int    `json:"height"`
}
type FrozenFilmSpeechV1 struct {
	DocumentID       string        `json:"documentId"`
	DocumentRevision int64         `json:"documentRevision"`
	EntityID         string        `json:"entityId"`
	Segment          SpeechSegment `json:"segment"`
	Voice            VoiceVersion  `json:"voice"`
	AudioDigest      string        `json:"audioDigest"`
}
type FrozenFilmSpeechDocumentV1 struct {
	ID       string         `json:"id"`
	Revision int64          `json:"revision"`
	EntityID string         `json:"entityId"`
	Document SpeechDocument `json:"document"`
}
type FrozenFilmUsageV1 struct {
	ID              string         `json:"id"`
	Revision        int64          `json:"revision"`
	EntityID        string         `json:"entityId"`
	TakeID          string         `json:"takeId"`
	TimelineID      string         `json:"timelineId"`
	TrackID         string         `json:"trackId"`
	SourceStartTick int64          `json:"sourceStartTick"`
	SourceEndTick   int64          `json:"sourceEndTick"`
	DurationTick    int64          `json:"durationTick"`
	SourceEnd       RenderRational `json:"sourceEnd"`
	PlaybackRate    RenderRational `json:"playbackRate"`
	Timebase        int64          `json:"timebase"`
	SourceTimebase  int64          `json:"sourceTimebase"`
}
type FrozenFilmSourceV1 struct {
	SchemaVersion  int                         `json:"schemaVersion"`
	Identity       FilmIdentityV1              `json:"identity"`
	Selection      FilmSourceSelectionV1       `json:"selection"`
	Dependencies   FilmSourceDependenciesV1    `json:"dependencies"`
	ScriptEntityID string                      `json:"scriptEntityId"`
	ScriptRevision int64                       `json:"scriptRevision"`
	Shot           *FrozenFilmEntityV1         `json:"shot"`
	Target         *FrozenFilmEntityV1         `json:"target"`
	Blocks         []ScriptBlock               `json:"blocks"`
	Requirements   []ScriptRequirement         `json:"requirements"`
	Links          []ScriptLink                `json:"links"`
	Usage          *FrozenFilmUsageV1          `json:"usage"`
	Image          *FrozenFilmImageV1          `json:"image"`
	Speech         *FrozenFilmSpeechV1         `json:"speech"`
	Document       *FrozenFilmSpeechDocumentV1 `json:"document"`
	Digest         string                      `json:"digest"`
}
