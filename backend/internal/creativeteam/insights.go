package creativeteam

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// InsightRef is a reference, never the definition snapshot or private source.
type InsightRef struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Digest   string `json:"digest"`
}

type InsightCoverage struct {
	Returned         int    `json:"returned"`
	Limit            int    `json:"limit"`
	HasMore          bool   `json:"hasMore"`
	NextCursor       string `json:"nextCursor,omitempty"`
	Scope            string `json:"scope"`
	CompleteForQuery bool   `json:"completeForQuery"`
}

type TraceQuery struct {
	ProjectID string `json:"projectId"`
	BranchID  string `json:"branchId"`
	Limit     int    `json:"limit"`
	Cursor    string `json:"cursor,omitempty"`
}

type TraceCounts struct {
	Attempts  int `json:"attempts"`
	Tools     int `json:"tools"`
	Reads     int `json:"reads"`
	Handoffs  int `json:"handoffs"`
	Findings  int `json:"findings"`
	Reworks   int `json:"reworks"`
	Artifacts int `json:"artifacts"`
	Adoptions int `json:"adoptions"`
}

// Usage is Runtime's reported usage, not monetary cost or proof of quality.
type TraceUsage struct {
	InputTokens        int64  `json:"inputTokens"`
	OutputTokens       int64  `json:"outputTokens"`
	ReportedAttempts   int    `json:"reportedAttempts"`
	UnknownAttempts    int    `json:"unknownAttempts"`
	CostStatus         string `json:"costStatus"`
	HeldCredits        int64  `json:"heldCredits"`
	SettledCredits     int64  `json:"settledCredits"`
	HeldOperations     int    `json:"heldOperations"`
	SettledOperations  int    `json:"settledOperations"`
	ReleasedOperations int    `json:"releasedOperations"`
}

type TraceSummary struct {
	SpecialtyProfileRef    *SpecialtyProfileRef `json:"specialtyProfileRef,omitempty"`
	PlanID                 string               `json:"planId"`
	TaskID                 string               `json:"taskId"`
	Generation             int                  `json:"generation"`
	CurrentGeneration      int                  `json:"currentGeneration"`
	PlanRevision           int64                `json:"planRevision"`
	TaskRevision           int64                `json:"taskRevision"`
	RunID                  string               `json:"runId"`
	TaskType               string               `json:"taskType"`
	RoleID                 string               `json:"roleId"`
	RoleRevision           int                  `json:"roleRevision"`
	GatewayConfigurationID string               `json:"gatewayConfigurationId"`
	MemberID               string               `json:"memberId,omitempty"`
	MemberName             string               `json:"memberName,omitempty"`
	DefinitionRef          *InsightRef          `json:"definitionRef,omitempty"`
	RecipeRef              *InsightRef          `json:"recipeRef,omitempty"`
	DefinitionSource       string               `json:"definitionSource"`
	SourceDigest           string               `json:"sourceDigest"`
	InputDigest            string               `json:"inputDigest"`
	State                  string               `json:"state"`
	Control                string               `json:"control,omitempty"`
	CreatedAt              time.Time            `json:"createdAt"`
	UpdatedAt              time.Time            `json:"updatedAt"`
	Counts                 TraceCounts          `json:"counts"`
	Usage                  TraceUsage           `json:"usage"`
}

// TraceEntry has no free-form payload, prompt, goal, report, source text or error
// message. Additional entry kinds must explicitly opt into this whitelist.
type TraceEntry struct {
	ID                      string    `json:"id"`
	Kind                    string    `json:"kind"`
	At                      time.Time `json:"at"`
	State                   string    `json:"state,omitempty"`
	OperationID             string    `json:"operationId,omitempty"`
	OperationType           string    `json:"operationType,omitempty"`
	Step                    int       `json:"step,omitempty"`
	ArtifactID              string    `json:"artifactId,omitempty"`
	FindingID               string    `json:"findingId,omitempty"`
	OfferID                 string    `json:"offerId,omitempty"`
	ProducerTaskID          string    `json:"producerTaskId,omitempty"`
	RecipientTaskID         string    `json:"recipientTaskId,omitempty"`
	Purpose                 string    `json:"purpose,omitempty"`
	InputDigest             string    `json:"inputDigest,omitempty"`
	ReadReceiptID           string    `json:"readReceiptId,omitempty"`
	CoveredCount            int       `json:"coveredCount,omitempty"`
	OmittedCount            int       `json:"omittedCount,omitempty"`
	Complete                *bool     `json:"complete,omitempty"`
	ContractPassed          *bool     `json:"contractPassed,omitempty"`
	InputTokens             *int64    `json:"inputTokens,omitempty"`
	OutputTokens            *int64    `json:"outputTokens,omitempty"`
	UsageCertainty          string    `json:"usageCertainty,omitempty"`
	EventType               string    `json:"eventType,omitempty"`
	Sequence                int64     `json:"sequence,omitempty"`
	MemoryIDs               []string  `json:"memoryIds,omitempty"`
	RetrievalIDs            []string  `json:"retrievalIds,omitempty"`
	MemoryInvalidated       bool      `json:"memoryInvalidated,omitempty"`
	MemoryPayloadDeleted    bool      `json:"memoryPayloadDeleted,omitempty"`
	KnowledgeIDs            []string  `json:"knowledgeIds,omitempty"`
	KnowledgePreviewIDs     []string  `json:"knowledgePreviewIds,omitempty"`
	KnowledgeInvalidated    bool      `json:"knowledgeInvalidated,omitempty"`
	KnowledgePayloadDeleted bool      `json:"knowledgePayloadDeleted,omitempty"`
	PayloadDeleted          bool      `json:"payloadDeleted,omitempty"`
}

type TraceList struct {
	Traces     []TraceSummary  `json:"traces"`
	Coverage   InsightCoverage `json:"coverage"`
	ObservedAt time.Time       `json:"observedAt"`
}
type TraceDetail struct {
	Trace      TraceSummary    `json:"trace"`
	Entries    []TraceEntry    `json:"entries"`
	Coverage   InsightCoverage `json:"coverage"`
	ObservedAt time.Time       `json:"observedAt"`
}

type EvaluationRequest struct {
	CommandID     string     `json:"commandId"`
	ProjectID     string     `json:"projectId"`
	BranchID      string     `json:"branchId"`
	TaskID        string     `json:"taskId"`
	Generation    int        `json:"generation"`
	DefinitionRef InsightRef `json:"definitionRef"`
	ArtifactID    string     `json:"artifactId,omitempty"`
	Score         *int       `json:"score"`
	Verdict       string     `json:"verdict"`
	Comment       string     `json:"comment"`
}

func (r EvaluationRequest) Validate() error {
	if r.CommandID == "" || r.ProjectID == "" || r.BranchID == "" || r.TaskID == "" || r.Generation < 1 || r.Score == nil || *r.Score < 0 || *r.Score > 5 {
		return fmt.Errorf("评价必须绑定原任务代次、配置版本与0到5的明确分数")
	}
	if r.DefinitionRef.Kind != "definition" || r.DefinitionRef.ID == "" || r.DefinitionRef.Revision < 1 || !InsightDigestValid(r.DefinitionRef.Digest) {
		return fmt.Errorf("评价必须引用原任务实际使用的固定定义")
	}
	if r.Verdict != "pass" && r.Verdict != "needs_revision" && r.Verdict != "reject" {
		return fmt.Errorf("评价结论无效")
	}
	if strings.TrimSpace(r.Comment) == "" || len([]rune(r.Comment)) > 4000 {
		return fmt.Errorf("请填写不超过4000字的评价依据")
	}
	return nil
}
func InsightDigestValid(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

type Evaluation struct {
	EvaluationRequest
	RunID        string    `json:"runId"`
	PlanID       string    `json:"planId"`
	SourceDigest string    `json:"sourceDigest"`
	InputDigest  string    `json:"inputDigest"`
	CreatedAt    time.Time `json:"createdAt"`
}
type EvaluationReceipt struct {
	CommandID  string     `json:"commandId"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Evaluation Evaluation `json:"evaluation"`
}
type EvaluationList struct {
	Evaluations []Evaluation    `json:"evaluations"`
	Coverage    InsightCoverage `json:"coverage"`
	ObservedAt  time.Time       `json:"observedAt"`
}
type ComparisonQuery struct {
	TraceQuery
	Kind          string `json:"kind"`
	Key           string `json:"key"`
	LeftRevision  int64  `json:"leftRevision"`
	RightRevision int64  `json:"rightRevision"`
}
type ConfigurationDifference struct {
	Field string          `json:"field"`
	Left  json.RawMessage `json:"left"`
	Right json.RawMessage `json:"right"`
}
type ComparisonSide struct {
	Ref                 InsightRef `json:"ref"`
	ObservedGenerations int        `json:"observedGenerations"`
	Succeeded           int        `json:"succeeded"`
	Failed              int        `json:"failed"`
	UnknownAttempts     int        `json:"unknownAttempts"`
	Evaluations         int        `json:"evaluations"`
	ScoreTotal          int        `json:"scoreTotal"`
	SourceDigests       []string   `json:"sourceDigests"`
	Usage               TraceUsage `json:"usage"`
}
type ConfigurationComparison struct {
	Left                    ComparisonSide            `json:"left"`
	Right                   ComparisonSide            `json:"right"`
	Differences             []ConfigurationDifference `json:"differences"`
	Coverage                InsightCoverage           `json:"coverage"`
	SameObservedInputs      bool                      `json:"sameObservedInputs"`
	CausalComparisonAllowed bool                      `json:"causalComparisonAllowed"`
	Notice                  string                    `json:"notice"`
	ObservedAt              time.Time                 `json:"observedAt"`
}
