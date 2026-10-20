package domain

// This is a read-only projection of current saved references. It never grants
// permission to adopt, replace, delete, or mutate the original asset.
const AssetUsageImpactVersion = "current-usage-sha256-size-locations-first-v2"

type AssetUsageImpactLimits struct {
	Page            int   `json:"page"`
	Assets          int   `json:"assets"`
	Projects        int   `json:"projects"`
	Branches        int   `json:"branches"`
	Records         int   `json:"records"`
	Bytes           int64 `json:"bytes"`
	RecordBytes     int64 `json:"recordBytes"`
	DurationSeconds int   `json:"durationSeconds"`
}

func CurrentAssetUsageImpactLimits() AssetUsageImpactLimits {
	return AssetUsageImpactLimits{100, 2000, 200, 1000, 10000, 8 << 20, 512 << 10, 5}
}

type AssetUsageImpactAsset struct {
	ID         string `json:"id"`
	ProjectID  string `json:"projectId"`
	Name       string `json:"name"`
	MIMEType   string `json:"mimeType"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
	DurationMs int64  `json:"durationMs"`
	Identity   string `json:"identity"` // exact or same_bytes; never logical identity
}

type AssetUsageImpactProject struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Status   string `json:"status"`
	Revision int64  `json:"revision"`
}

type AssetUsageImpactBranch struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Revision int64  `json:"revision"`
}

type AssetUsageImpactEntity struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Revision int64  `json:"revision"`
}

type AssetUsageImpactTake struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Selected bool   `json:"selected"`
	Status   string `json:"status"`
}

type AssetUsageImpactClip struct {
	TimelineID       string `json:"timelineId"`
	TimelineRevision int64  `json:"timelineRevision"`
	TrackID          string `json:"trackId"`
	TrackName        string `json:"trackName"`
	TrackLocked      bool   `json:"trackLocked"`
	StartTick        int64  `json:"startTick"`
	DurationTick     int64  `json:"durationTick"`
	Timebase         int64  `json:"timebase"`
	SourceInTick     int64  `json:"sourceInTick"`
	SourceTimebase   int64  `json:"sourceTimebase"`
	RateNumerator    int64  `json:"rateNumerator"`
	RateDenominator  int64  `json:"rateDenominator"`
	// Rational strings retain exact source endpoints without unsafe rounding.
	SourceOutNumerator   string `json:"sourceOutNumerator"`
	SourceOutDenominator string `json:"sourceOutDenominator"`
}

type AssetUsageImpactSourceRange struct {
	StartTick int64 `json:"startTick"`
	EndTick   int64 `json:"endTick"`
	Timebase  int64 `json:"timebase"`
}

type AssetUsageImpactItem struct {
	Key            string                       `json:"key"`
	Kind           string                       `json:"kind"`     // asset, take, clip, board, layer, binding, transcript
	Category       string                       `json:"category"` // inventory, location, dependency
	ResourceID     string                       `json:"resourceId"`
	Revision       int64                        `json:"revision"`
	Asset          AssetUsageImpactAsset        `json:"asset"`
	Project        AssetUsageImpactProject      `json:"project"`
	Branch         *AssetUsageImpactBranch      `json:"branch"`
	Entity         *AssetUsageImpactEntity      `json:"entity"`
	Take           *AssetUsageImpactTake        `json:"take"`
	Surface        string                       `json:"surface"`
	LayerID        string                       `json:"layerId,omitempty"`
	Hidden         bool                         `json:"hidden"`
	VersionPolicy  string                       `json:"versionPolicy"`
	Status         string                       `json:"status"`
	SourceRevision int64                        `json:"sourceRevision"`
	TargetEntityID string                       `json:"targetEntityId,omitempty"`
	Clip           *AssetUsageImpactClip        `json:"clip"`
	SourceRange    *AssetUsageImpactSourceRange `json:"sourceRange"`
}

type AssetUsageImpactCoveragePart struct {
	Kind         string `json:"kind"`
	Eligible     int    `json:"eligible"`
	Scanned      int    `json:"scanned"`
	Matched      int    `json:"matched"`
	Invalid      int    `json:"invalid"`
	LimitReached bool   `json:"limitReached"`
}

type AssetUsageImpactCoverage struct {
	Complete     bool                           `json:"complete"`
	Parts        []AssetUsageImpactCoveragePart `json:"parts"`
	NotScanned   []string                       `json:"notScanned"`
	Reasons      []string                       `json:"reasons"`
	ScannedBytes int64                          `json:"scannedBytes"`
}

type AssetUsageImpactCounts struct {
	Assets       int  `json:"assets"`
	Projects     int  `json:"projects"`
	Branches     int  `json:"branches"`
	Items        int  `json:"items"`
	Locations    int  `json:"locations"`
	Dependencies int  `json:"dependencies"`
	Inventory    int  `json:"inventory"`
	Complete     bool `json:"complete"`
}

type AssetUsageImpactResult struct {
	SchemaVersion     int                      `json:"schemaVersion"`
	ProjectionVersion string                   `json:"projectionVersion"`
	Scope             string                   `json:"scope"`
	Anchor            AssetUsageImpactAsset    `json:"anchor"`
	Items             []AssetUsageImpactItem   `json:"items"`
	NextCursor        string                   `json:"nextCursor"`
	Digest            string                   `json:"digest"`
	Counts            AssetUsageImpactCounts   `json:"counts"`
	Coverage          AssetUsageImpactCoverage `json:"coverage"`
	Limits            AssetUsageImpactLimits   `json:"limits"`
}
