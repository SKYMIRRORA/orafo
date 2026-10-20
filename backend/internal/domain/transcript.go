package domain

// Source times are integer milliseconds on the immutable original asset, never
// timeline positions or offsets into the temporary audio sent to the provider.
type TranscriptSource struct {
	EntityID       string `json:"entityId"`
	EntityRevision int64  `json:"entityRevision"`
	TakeID         string `json:"takeId"`
	TakeRevision   int64  `json:"takeRevision"`
	AssetID        string `json:"assetId"`
	SHA256         string `json:"sha256"`
	Name           string `json:"name"`
	MIME           string `json:"mimeType"`
	DurationTick   int64  `json:"durationTick"`
	StartTick      int64  `json:"startTick"`
	EndTick        int64  `json:"endTick"`
	Timebase       int64  `json:"timebase"`
}
type TranscriptSegment struct {
	ID         string   `json:"id"`
	StartTick  int64    `json:"startTick"`
	EndTick    int64    `json:"endTick"`
	Text       string   `json:"text"`
	SpeakerID  string   `json:"speakerId"`
	Confidence *float64 `json:"confidence"`
	Alignment  string   `json:"alignment"` // provider, text_changed, or human_checked
}
type TranscriptSpeaker struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Confirmed   bool   `json:"confirmed"`
	ConfirmedBy string `json:"confirmedBy,omitempty"`
}
type TranscriptDocument struct {
	SchemaVersion int                 `json:"schemaVersion"`
	Language      string              `json:"language"`
	Granularity   string              `json:"granularity"`
	Segments      []TranscriptSegment `json:"segments"`
	Speakers      []TranscriptSpeaker `json:"speakers"`
}
type TranscriptSegmentPatch struct {
	ID            string  `json:"id"`
	Text          *string `json:"text,omitempty"`
	SpeakerID     *string `json:"speakerId,omitempty"`
	StartTick     *int64  `json:"startTick,omitempty"`
	EndTick       *int64  `json:"endTick,omitempty"`
	ConfirmTiming bool    `json:"confirmTiming,omitempty"`
}
type TranscriptCaption struct {
	SegmentID       string `json:"segmentId"`
	StartTick       int64  `json:"startTick"`
	EndTick         int64  `json:"endTick"`
	Text            string `json:"text"`
	SourceStartTick int64  `json:"sourceStartTick"`
	SourceEndTick   int64  `json:"sourceEndTick"`
	Clipped         bool   `json:"clipped"`
}
