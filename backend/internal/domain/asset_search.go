package domain

// Cp positions are half-open Unicode scalar offsets, never UTF-16 or byte offsets.
const AssetSearchMatcher = "unicode-simple-lower-literal-v1"
const AssetSearchExtractor = "utf8-original-newlines-v1"

type AssetSearchQuery struct {
	Q      string `json:"q"`
	Media  string `json:"media"`
	Source string `json:"source"`
}
type AssetSearchAsset struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	MIMEType    string `json:"mimeType"`
	SHA256      string `json:"sha256"`
}
type AssetSearchSource struct {
	Kind             string  `json:"kind"`
	SourceID         string  `json:"sourceId"`
	Revision         *int64  `json:"revision"`
	BranchID         *string `json:"branchId"`
	Field            string  `json:"field,omitempty"`
	FieldOrdinal     int     `json:"fieldOrdinal"`
	Paragraph        int     `json:"paragraph,omitempty"`
	SegmentID        string  `json:"segmentId,omitempty"`
	ExtractorVersion string  `json:"extractorVersion,omitempty"`
	TextSHA256       string  `json:"textSHA256"`
	Alignment        string  `json:"alignment,omitempty"`
	EntityID         string  `json:"entityId,omitempty"`
	TakeID           string  `json:"takeId,omitempty"`
}
type AssetSearchRange struct {
	StartCp int `json:"startCp"`
	EndCp   int `json:"endCp"`
}
type AssetSearchExcerpt struct {
	Text          string `json:"text"`
	StartCp       int    `json:"startCp"`
	EndCp         int    `json:"endCp"`
	ClippedBefore bool   `json:"clippedBefore"`
	ClippedAfter  bool   `json:"clippedAfter"`
}
type AssetSearchLocator struct {
	Kind         string `json:"kind"`
	Field        string `json:"field,omitempty"`
	FieldOrdinal int    `json:"fieldOrdinal"`
	Paragraph    int    `json:"paragraph,omitempty"`
	StartCp      int    `json:"startCp"`
	EndCp        int    `json:"endCp"`
	StartTick    int64  `json:"startTick"`
	EndTick      int64  `json:"endTick"`
	Timebase     int64  `json:"timebase"`
}
type AssetSearchHit struct {
	EvidenceKey    string             `json:"evidenceKey"`
	Asset          AssetSearchAsset   `json:"asset"`
	Source         AssetSearchSource  `json:"source"`
	Excerpt        AssetSearchExcerpt `json:"excerpt"`
	Matches        []AssetSearchRange `json:"matches"`
	OmittedMatches int                `json:"omittedMatches"`
	Locator        AssetSearchLocator `json:"locator"`
}
type AssetSearchCoveragePart struct {
	Eligible        int `json:"eligible"`
	Searched        int `json:"searched"`
	TooLarge        int `json:"tooLarge"`
	ReadFailed      int `json:"readFailed"`
	InvalidEncoding int `json:"invalidEncoding"`
	InvalidSource   int `json:"invalidSource"`
	BudgetSkipped   int `json:"budgetSkipped"`
}
type AssetSearchCoverage struct {
	Metadata            AssetSearchCoveragePart `json:"metadata"`
	Text                AssetSearchCoveragePart `json:"text"`
	Transcript          AssetSearchCoveragePart `json:"transcript"`
	TranscriptDocuments int                     `json:"transcriptDocuments"`
	Complete            bool                    `json:"complete"`
	UnsupportedSources  []string                `json:"unsupportedSources"`
}
type AssetSearchLimits struct {
	QueryCp            int   `json:"queryCp"`
	Page               int   `json:"page"`
	Assets             int   `json:"assets"`
	TextFileBytes      int64 `json:"textFileBytes"`
	TotalTextBytes     int64 `json:"totalTextBytes"`
	TextFiles          int   `json:"textFiles"`
	ScanCp             int   `json:"scanCp"`
	TranscriptSegments int   `json:"transcriptSegments"`
	DurationSeconds    int   `json:"durationSeconds"`
	ExcerptCp          int   `json:"excerptCp"`
	EvidenceCp         int   `json:"evidenceCp"`
	MatchesPerSource   int   `json:"matchesPerSource"`
}

func CurrentAssetSearchLimits() AssetSearchLimits {
	return AssetSearchLimits{120, 50, 2000, 1 << 20, 16 << 20, 200, 2000000, 10000, 10, 600, 2000, 20}
}

type AssetSearchCounts struct {
	MatchedAssets   int  `json:"matchedAssets"`
	MatchedEvidence int  `json:"matchedEvidence"`
	Complete        bool `json:"complete"`
}
type AssetSearchResult struct {
	SchemaVersion   int                 `json:"schemaVersion"`
	ProjectID       string              `json:"projectId"`
	BranchID        string              `json:"branchId"`
	ProjectRevision int64               `json:"projectRevision"`
	BranchRevision  int64               `json:"branchRevision"`
	Query           AssetSearchQuery    `json:"query"`
	MatcherVersion  string              `json:"matcherVersion"`
	Items           []AssetSearchHit    `json:"items"`
	NextCursor      string              `json:"nextCursor"`
	Counts          AssetSearchCounts   `json:"counts"`
	Coverage        AssetSearchCoverage `json:"coverage"`
	Limits          AssetSearchLimits   `json:"limits"`
}
type AssetSearchEvidence struct {
	SchemaVersion  int                `json:"schemaVersion"`
	ProjectID      string             `json:"projectId"`
	BranchID       string             `json:"branchId"`
	Hit            AssetSearchHit     `json:"hit"`
	OriginalURL    string             `json:"originalUrl"`
	Window         AssetSearchExcerpt `json:"window"`
	Matches        []AssetSearchRange `json:"matches"`
	OmittedMatches int                `json:"omittedMatches"`
}
