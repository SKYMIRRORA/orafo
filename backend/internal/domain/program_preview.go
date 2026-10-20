package domain

const ProgramPreviewKind = "program"
const ProgramPreviewRendition = "program-mp4-original-v1"

// ProgramPreviewResponse describes a transient rendition of the exact fixed
// RenderPlan. It is not an Asset, Take, export, or a lower-resolution plan.
type ProgramPreviewResponse struct {
	SchemaVersion int              `json:"schemaVersion"`
	Kind          string           `json:"kind"`
	Rendition     string           `json:"rendition"`
	Scope         PreviewScope     `json:"scope"`
	RequestID     string           `json:"requestId"`
	TicketID      string           `json:"ticketId"`
	Status        string           `json:"status"`
	Plan          AudioPreviewPlan `json:"plan"`
	CreatedAt     string           `json:"createdAt"`
	ExpiresAt     string           `json:"expiresAt"`
	StatusURL     string           `json:"statusUrl"`
	RetryAfterMs  int              `json:"retryAfterMs"`
	Reason        *PreviewReason   `json:"reason"`
	Proxy         *ProgramProxy    `json:"proxy"`
}

type ProgramProxy struct {
	URL                 string         `json:"url"`
	SHA256              string         `json:"sha256"`
	Size                int64          `json:"size"`
	MIMEType            string         `json:"mimeType"`
	Container           string         `json:"container"`
	VideoCodec          string         `json:"videoCodec"`
	PixelFormat         string         `json:"pixelFormat"`
	Width               int            `json:"width"`
	Height              int            `json:"height"`
	FrameRate           RenderRational `json:"frameRate"`
	FrameCount          int64          `json:"frameCount"`
	Timebase            int64          `json:"timebase"`
	OutputDurationTick  int64          `json:"outputDurationTick"`
	ProgramZeroTick     int64          `json:"programZeroTick"`
	CaptionsBurnedIn    bool           `json:"captionsBurnedIn"`
	AudioCodec          string         `json:"audioCodec"`
	BitRate             int            `json:"bitRate"`
	SampleRate          int            `json:"sampleRate"`
	Channels            int            `json:"channels"`
	DurationSamples     int64          `json:"durationSamples"`
	ProgramZeroSample   int64          `json:"programZeroSample"`
	EncoderDelaySamples int64          `json:"encoderDelaySamples"`
	PaddingSamples      int64          `json:"paddingSamples"`
}
