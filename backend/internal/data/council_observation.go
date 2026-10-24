package data

import "encoding/json"

type CouncilObservationLimits struct {
	MaxIndependentSteps int `json:"maxIndependentSteps"`
	MaxToolsPerTurn     int `json:"maxToolsPerTurn"`
	BaseModelCalls      int `json:"baseModelCalls"`
	MaxRepairs          int `json:"maxRepairs"`
	MinimumModelCalls   int `json:"minimumModelCalls"`
	MaxReceiptBytes     int `json:"maxReceiptBytes"`
}

func CouncilV2Limits() CouncilObservationLimits {
	return CouncilObservationLimits{2, 4, 21, 2, 23, 16000}
}
func CouncilBaseModelCalls(c CouncilConfig) int {
	if c.ObservationVersion == 3 {
		n := ProductTeamBaseCalls(c)
		if c.ProductTeamTools {
			if c.ProductTeamTier == "full" {
				n += 14
			} else {
				n += 6
			}
		}
		return n
	}
	if c.ObservationVersion == 2 {
		return 21
	}
	return 14
}

type CouncilToolInfo struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Version      int      `json:"version"`
	EffectClass  string   `json:"effectClass"`
	Availability string   `json:"availability"`
	Scope        string   `json:"scope"`
	Description  string   `json:"description"`
	Gaps         []string `json:"gaps"`
}
type CouncilExternalSource struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	URL        string `json:"url"`
	SourceType string `json:"sourceType"`
	Format     string `json:"format"`
	Enabled    bool   `json:"enabled"`
	Coverage   string `json:"coverage"`
}
type CouncilObservationReceipt struct {
	ID          string          `json:"id"`
	ToolName    string          `json:"toolName"`
	ToolVersion int             `json:"toolVersion"`
	RunID       string          `json:"runId"`
	CallID      string          `json:"callId"`
	Step        int             `json:"step"`
	Status      string          `json:"status"`
	ObservedAt  string          `json:"observedAt"`
	SourceType  string          `json:"sourceType"`
	SourceURL   string          `json:"sourceUrl,omitempty"`
	PublishedAt string          `json:"publishedAt,omitempty"`
	FetchedAt   string          `json:"fetchedAt,omitempty"`
	Coverage    string          `json:"coverage"`
	Gaps        []string        `json:"gaps"`
	Data        json.RawMessage `json:"data"`
	ContentHash string          `json:"contentHash"`
}
