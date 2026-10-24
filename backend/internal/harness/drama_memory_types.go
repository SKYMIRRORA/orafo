package harness

// DramaMemorySelection freezes provenance only. Memory bodies are read from the
// original retrieval into purgeable attempt renders, never copied into a plan.
type DramaMemoryEntryRef struct {
	MemoryID    string `json:"memoryId"`
	Revision    int64  `json:"revision"`
	ValueSHA256 string `json:"valueSHA256"`
}

type DramaMemorySelection struct {
	SchemaVersion int                   `json:"schemaVersion"`
	Pin           MemoryRetrievalPinV1  `json:"pin"`
	ScopeDigest   string                `json:"scopeDigest"`
	Entries       []DramaMemoryEntryRef `json:"entries"`
	Inherited     bool                  `json:"inherited"`
}
