package domain

// DeliveryBinding explicitly picks immutable output bytes. An adopted Take is not a delivery binding.
type DeliveryBinding struct {
	RequirementID string `json:"requirementId"`
	Kind          string `json:"kind"`               // video, cover, subtitles, source-project, notes
	RenderID      string `json:"renderId,omitempty"` // cover opts into exact original-image membership in a bound video render snapshot
	AudioRenderID string `json:"audioRenderId,omitempty"`
	AssetID       string `json:"assetId,omitempty"`
	Text          string `json:"text,omitempty"`
	Language      string `json:"language"` // human declaration, never inferred from filenames
}
type DeliveryFile struct {
	RequirementID         string                 `json:"requirementId"`
	Title                 string                 `json:"title"`
	Kind                  string                 `json:"kind"`
	Path                  string                 `json:"path"`
	AssetID               string                 `json:"assetId"`
	SHA256                string                 `json:"sha256"`
	Size                  int64                  `json:"size"`
	MIMEType              string                 `json:"mimeType"`
	Width                 int                    `json:"width"`
	Height                int                    `json:"height"`
	DurationMs            int64                  `json:"durationMs"`
	Language              string                 `json:"language"`
	LanguageSource        string                 `json:"languageSource"`
	ApproverID            string                 `json:"approverId"`
	Quality               string                 `json:"quality"`
	RenderID              string                 `json:"renderId,omitempty"`
	AudioRenderID         string                 `json:"audioRenderId,omitempty"`
	Audio                 *DeliveryAudioProof    `json:"audio,omitempty"`
	RenderProjectRevision int64                  `json:"renderProjectRevision,omitempty"`
	CaptionMode           string                 `json:"captionMode,omitempty"`
	Captions              []Row                  `json:"captions,omitempty"`
	Text                  string                 `json:"text,omitempty"`
	Source                *DeliverySourceSummary `json:"source,omitempty"`
	Prepared              bool                   `json:"prepared,omitempty"`
}
type DeliveryDiagnostic struct {
	RequirementID string `json:"requirementId,omitempty"`
	Code          string `json:"code"`
	Message       string `json:"message"`
	Action        string `json:"action"` // brief, render, canvas, transcript, binding
}
type DeliveryPreflight struct {
	Ready          bool                 `json:"ready"`
	TechnicalReady bool                 `json:"technicalReady"`
	UseCheck       *DeliveryUseCheck    `json:"useCheck,omitempty"`
	Bound          int                  `json:"bound"`
	Required       int                  `json:"required"`
	Files          []DeliveryFile       `json:"files"`
	Diagnostics    []DeliveryDiagnostic `json:"diagnostics"`
}

// DeliverySourceSummary describes a frozen editable graph, never pretends it is
// the generated ZIP byte hash. Physical source availability is checked separately.
type DeliverySourceSummary struct {
	SnapshotSHA256         string                `json:"snapshotSha256"`
	UseRecordsDigest       string                `json:"useRecordsDigest"`
	EntityCount            int                   `json:"entityCount"`
	UsageCount             int                   `json:"usageCount"`
	CaptionCount           int                   `json:"captionCount"`
	Assets                 []DeliverySourceAsset `json:"assets"`
	ExcludedAuxiliaryCount int                   `json:"excludedAuxiliaryCount"`
	OriginalBytes          int64                 `json:"originalBytes"`
}
type DeliverySourceAsset struct {
	ID         string                `json:"id"`
	Name       string                `json:"name"`
	MIMEType   string                `json:"mimeType"`
	Size       int64                 `json:"size"`
	SHA256     string                `json:"sha256"`
	DurationMs int64                 `json:"durationMs"`
	Usages     []DeliverySourceUsage `json:"usages"`
}
type DeliverySourceUsage struct {
	ID             string `json:"id"`
	SourceInTick   int64  `json:"sourceInTick"`
	SourceOutTick  int64  `json:"sourceOutTick"`
	SourceTimebase int64  `json:"sourceTimebase"`
	StartTick      int64  `json:"startTick"`
	DurationTick   int64  `json:"durationTick"`
	Timebase       int64  `json:"timebase"`
}
