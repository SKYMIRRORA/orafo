package domain

// A paper edit selects immutable source ranges. It never edits the transcript.
type PaperEditEntry struct {
	ID              string `json:"id"`
	SegmentID       string `json:"segmentId"`
	SourceStartTick int64  `json:"sourceStartTick"`
	SourceEndTick   int64  `json:"sourceEndTick"`
}
type PaperEditSpec struct {
	SchemaVersion int              `json:"schemaVersion"`
	Name          string           `json:"name"`
	StartTick     int64            `json:"startTick"`
	Entries       []PaperEditEntry `json:"entries"`
}
type PaperEditDiagnostic struct {
	ID       string `json:"id"`
	Code     string `json:"code"`
	Message  string `json:"message"`
	EntryID  string `json:"entryId,omitempty"`
	Blocking bool   `json:"blocking"`
}
type PaperEditClip struct {
	EntryID         string            `json:"entryId"`
	SegmentID       string            `json:"segmentId"`
	SourceStartTick int64             `json:"sourceStartTick"`
	SourceEndTick   int64             `json:"sourceEndTick"`
	StartTick       int64             `json:"startTick"`
	EndTick         int64             `json:"endTick"`
	Text            string            `json:"text"`
	SpeakerID       string            `json:"speakerId"`
	SpeakerLabel    string            `json:"speakerLabel"`
	ContextBefore   string            `json:"contextBefore"`
	ContextAfter    string            `json:"contextAfter"`
	Caption         TranscriptCaption `json:"caption"`
}
type PaperEditPlan struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Name          string                `json:"name"`
	StartTick     int64                 `json:"startTick"`
	EndTick       int64                 `json:"endTick"`
	Timebase      int64                 `json:"timebase"`
	TrackKind     string                `json:"trackKind"`
	Clips         []PaperEditClip       `json:"clips"`
	Diagnostics   []PaperEditDiagnostic `json:"diagnostics"`
	Ready         bool                  `json:"ready"`
}
