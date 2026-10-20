package domain

// ArtifactRef describes a registered private asset and actual references in one
// explicitly selected branch. It is not a bearer capability or a public URL.
type ArtifactRef struct {
	SchemaVersion      int                 `json:"schemaVersion"`
	Kind               string              `json:"kind"`
	ProjectID          string              `json:"projectId"`
	BranchID           string              `json:"branchId"`
	AssetID            string              `json:"assetId"`
	Name               string              `json:"name"`
	MIMEType           string              `json:"mimeType"`
	Version            ArtifactVersion     `json:"version"`
	References         []ArtifactReference `json:"references"`
	ReferencesComplete bool                `json:"referencesComplete"`
	Checks             ArtifactChecks      `json:"checks"`
	Access             ArtifactAccess      `json:"access"`
	Location           ArtifactLocation    `json:"location"`
}
type ArtifactVersion struct {
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}
type ArtifactReference struct {
	Kind           string `json:"kind"`
	ID             string `json:"id"`
	Revision       int64  `json:"revision"`
	Basis          string `json:"basis"`
	EntityID       string `json:"entityId,omitempty"`
	TakeID         string `json:"takeId,omitempty"`
	TimelineID     string `json:"timelineId,omitempty"`
	PlanDigest     string `json:"planDigest,omitempty"`
	SnapshotDigest string `json:"snapshotDigest,omitempty"`
}
type ArtifactChecks struct {
	Identity          string   `json:"identity"`
	ContentCheckedNow bool     `json:"contentCheckedNow"`
	CheckedAt         string   `json:"checkedAt"`
	ReferencesScanned []string `json:"referencesScanned"`
}
type ArtifactAccess struct {
	Href          string  `json:"href"`
	Method        string  `json:"method"`
	Authorization string  `json:"authorization"`
	Public        bool    `json:"public"`
	ExpiresAt     *string `json:"expiresAt"`
	Validity      string  `json:"validity"`
}
type ArtifactLocation struct {
	ProjectPath string `json:"projectPath"`
}
