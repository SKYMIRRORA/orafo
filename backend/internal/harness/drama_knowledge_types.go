package harness

import (
	"time"

	"orafo/internal/creativeteam"
	"orafo/internal/data"
)

type DramaKnowledgePreviewPin struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}

type DramaKnowledgeSelection struct {
	SchemaVersion int                       `json:"schemaVersion"`
	Pin           DramaKnowledgePreviewPin  `json:"pin"`
	Entries       []data.KnowledgeReference `json:"entries"`
	Inherited     bool                      `json:"inherited"`
}

type DramaKnowledgePreviewRequest struct {
	TeamRecipeSelection *creativeteam.RuntimeSelection `json:"teamRecipeSelection,omitempty"`
	ID                  string                         `json:"id"`
	ProjectID           string                         `json:"projectId"`
	BranchID            string                         `json:"branchId"`
	TargetObjectID      string                         `json:"targetObjectId"`
	TaskType            string                         `json:"taskType"`
	Goal                string                         `json:"goal"`
	Entries             []data.KnowledgeReference      `json:"entries"`
}

type DramaKnowledgeCaps struct {
	MaxEntries    int `json:"maxEntries"`
	MaxCharacters int `json:"maxCharacters"`
}

// The original pin and refs remain available when sources become unavailable.
// Sources contains original bodies only while every fixed reference is usable.
type DramaKnowledgePreview struct {
	ProjectID      string                  `json:"projectId"`
	BranchID       string                  `json:"branchId"`
	TargetObjectID string                  `json:"targetObjectId"`
	TaskType       string                  `json:"taskType"`
	QueryDigest    string                  `json:"queryDigest"`
	Usable         bool                    `json:"usable"`
	Selection      DramaKnowledgeSelection `json:"selection"`
	Sources        []data.KnowledgeSource  `json:"sources"`
	Caps           DramaKnowledgeCaps      `json:"caps"`
	BlockingCodes  []string                `json:"blockingCodes"`
	CreatedAt      time.Time               `json:"createdAt"`
}

type DramaKnowledgeSourcePage struct {
	ProjectID      string                 `json:"projectId"`
	BranchID       string                 `json:"branchId"`
	TargetObjectID string                 `json:"targetObjectId"`
	TaskType       string                 `json:"taskType"`
	Sources        []data.KnowledgeSource `json:"sources"`
	Truncated      bool                   `json:"truncated"`
	HasMore        bool                   `json:"hasMore"`
	NextCursor     string                 `json:"nextCursor,omitempty"`
	Caps           DramaKnowledgeCaps     `json:"caps"`
}

type DramaKnowledgeAttemptUsage struct {
	OperationID    string                    `json:"operationId"`
	Step           int                       `json:"step"`
	AttemptStatus  string                    `json:"attemptStatus"`
	UsageCertainty string                    `json:"usageCertainty"`
	Selections     []DramaKnowledgeSelection `json:"selections"`
	KnowledgeIDs   []string                  `json:"knowledgeIds"`
}

type DramaKnowledgeUsage struct {
	PlanID                  string                          `json:"planId"`
	TaskID                  string                          `json:"taskId"`
	Generation              int                             `json:"generation"`
	RunID                   string                          `json:"runId"`
	KnowledgeSelections     []DramaKnowledgeSelection       `json:"knowledgeSelections"`
	KnowledgeInvalidated    bool                            `json:"knowledgeInvalidated"`
	KnowledgePayloadDeleted bool                            `json:"knowledgePayloadDeleted"`
	Usages                  []DramaKnowledgeAttemptUsage    `json:"usages"`
	Previews                []DramaKnowledgePreviewMetadata `json:"previews"`
}

type DramaKnowledgePreviewMetadata struct {
	TeamRecipeSelection *creativeteam.RuntimeSelection `json:"teamRecipeSelection,omitempty"`
	Pin                 DramaKnowledgePreviewPin       `json:"pin"`
	TaskType            string                         `json:"taskType"`
	QueryDigest         string                         `json:"queryDigest"`
	TargetObjectID      string                         `json:"targetObjectId"`
	Usable              bool                           `json:"usable"`
}
