package domain

// Execute recomputes this proposal under the aggregate lock. The client digest
// and CanUndo are not write authority.
type AssetCollectionUndoPreview struct {
	CommandID             string           `json:"commandId"`
	CollectionID          string           `json:"collectionId"`
	BranchID              string           `json:"branchId"`
	Type                  string           `json:"type"`
	ActorID               string           `json:"actorId"`
	OriginalAfterRevision int64            `json:"originalAfterRevision"`
	CurrentRevision       int64            `json:"currentRevision"`
	Current               Row              `json:"current"`
	OriginalBefore        Row              `json:"originalBefore"`
	OriginalAfter         Row              `json:"originalAfter"`
	Restore               Row              `json:"restore"`
	UndoneBy              string           `json:"undoneBy"`
	CanUndo               bool             `json:"canUndo"`
	Conflict              string           `json:"conflict"`
	Digest                string           `json:"digest"`
	ExpectedRevisions     map[string]int64 `json:"expectedRevisions"`
}
