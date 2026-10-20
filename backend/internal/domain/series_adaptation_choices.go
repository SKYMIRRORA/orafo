package domain

// Discovery metadata is not a fixed-source proof. In particular DurationMS is
// the full recorded duration, including originals longer than the 500s input
// limit; the author must choose the interval before normal source preview.
type SeriesMasterChoiceV1 struct {
	ID                string `json:"id"`
	Kind              string `json:"kind"`
	Title             string `json:"title"`
	EntityID          string `json:"entityId"`
	EntityRevision    int64  `json:"entityRevision"`
	TakeID            string `json:"takeId"`
	TakeRevision      int64  `json:"takeRevision"`
	AssetID           string `json:"assetId"`
	SHA256            string `json:"sha256"`
	DocumentSHA256    string `json:"documentSHA256"`
	RenderID          string `json:"renderId"`
	PlanDigest        string `json:"planDigest"`
	Width             int    `json:"width"`
	Height            int    `json:"height"`
	DurationMS        int64  `json:"durationMS"`
	UnavailableReason string `json:"unavailableReason"`
}
type SeriesMasterChoicesV1 struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Scope         SeriesScopeV1          `json:"scope"`
	Kind          string                 `json:"kind"`
	BeforeID      string                 `json:"beforeId"`
	Limit         int                    `json:"limit"`
	Items         []SeriesMasterChoiceV1 `json:"items"`
	NextBeforeID  string                 `json:"nextBeforeId"`
}
