// Package drama contains the executable, versioned contracts for drama-agents-v1.
// It does not dispatch providers, grant authority, or adopt creative output.
package drama

import (
	"encoding/json"
	"errors"
	"fmt"
)

const Profile = "drama-agents-v1"

type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }
func Code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return "DRAMA_CONTRACT_INVALID"
}
func invalid(code, format string, args ...any) error {
	return &Error{code, fmt.Sprintf(format, args...)}
}

type Ref struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Digest   string `json:"digest"`
}
type Scope struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type Binding struct {
	Profile      string `json:"profile"`
	PlanID       string `json:"planId"`
	PlanRevision int64  `json:"planRevision"`
	TaskID       string `json:"taskId"`
	TaskRevision int64  `json:"taskRevision"`
	Generation   int    `json:"generation"`
	RunID        string `json:"runId"`
	RoleID       string `json:"roleId"`
	RoleRevision int    `json:"roleRevision"`
	TaskType     string `json:"taskType"`
	InputDigest  string `json:"inputDigest"`
}
type Limits struct {
	InputTokenLimit         int   `json:"inputTokenLimit"`
	OutputTokenLimit        int   `json:"outputTokenLimit"`
	MaxModelSteps           int   `json:"maxModelSteps"`
	MaxToolCalls            int   `json:"maxToolCalls"`
	MaxContextBytes         int   `json:"maxContextBytes"`
	MaxContextItems         int   `json:"maxContextItems"`
	MaxObservationFrames    int   `json:"maxObservationFrames"`
	MaxAudioSeconds         int   `json:"maxAudioSeconds"`
	DeadlineMS              int64 `json:"deadlineMs"`
	MaxSchemaRepairRounds   int   `json:"maxSchemaRepairRounds"`
	MaxSemanticReworkRounds int   `json:"maxSemanticReworkRounds"`
}
type ContextItem struct {
	InputRefID string          `json:"inputRefId"`
	SourceRef  Ref             `json:"sourceRef"`
	Trust      string          `json:"trust"`
	Purpose    string          `json:"purpose"`
	Required   bool            `json:"required"`
	Coverage   json.RawMessage `json:"coverage"`
	ByteLength int             `json:"byteLength"`
	TokenCount int             `json:"tokenCount"`
	Priority   int             `json:"priority"`
}
type ContextManifest struct {
	SchemaVersion        int               `json:"schemaVersion"`
	Binding              Binding           `json:"binding"`
	Scope                Scope             `json:"scope"`
	Items                []ContextItem     `json:"items"`
	Limits               Limits            `json:"limits"`
	OperationIDs         []string          `json:"operationIds"`
	RequiredValidatorIDs []string          `json:"requiredValidatorIds"`
	CreatedAt            string            `json:"createdAt"`
	Digest               string            `json:"digest"`
	Anchors              []json.RawMessage `json:"anchors"`
	Evidence             []json.RawMessage `json:"evidence"`
	ReadReceipts         []json.RawMessage `json:"readReceipts"`
}

// FrozenResource is the immutable content carried beside the manifest, never a
// path or URL to be fetched on a model's request.
type FrozenResource struct {
	InputRefID string          `json:"inputRefId"`
	SourceRef  Ref             `json:"sourceRef"`
	Data       json.RawMessage `json:"data"`
	Trust      string          `json:"trust"`
	Purpose    string          `json:"purpose"`
	Required   bool            `json:"required"`
}
type RoleResult struct {
	SchemaVersion int             `json:"schemaVersion"`
	TaskType      string          `json:"taskType"`
	InputDigest   string          `json:"inputDigest"`
	Payload       json.RawMessage `json:"payload"`
	Unresolved    []string        `json:"unresolved"`
}
type TaskDefinition struct {
	TaskType           string   `json:"taskType"`
	DisplayName        string   `json:"displayName,omitempty"`
	ExecutionKind      string   `json:"executionKind,omitempty"`
	TargetKinds        []string `json:"targetKinds,omitempty"`
	RequiredInputs     []string `json:"requiredInputs,omitempty"`
	RoleID             string   `json:"roleId"`
	OutputType         string   `json:"outputType"`
	// ReviewerRoleID is catalog metadata only. The runtime review pairing is
	// the explicit professionalHandoffProducer/professionalHandoffRecipient
	// contract in harness/drama_agents_professional.go; the runtime never
	// consumes this field to authorize a review handoff.
	ReviewerRoleID     string   `json:"reviewerRoleId"`
	ValidatorIDs       []string `json:"validatorIds"`
	OperationIDs       []string `json:"operationIds"`
	Available          bool     `json:"available"`
	AvailabilityReason string   `json:"availabilityReason"`
}
type OperationDefinition struct {
	OperationID        string         `json:"operationId"`
	InputSchema        map[string]any `json:"inputSchema"`
	OutputSchema       map[string]any `json:"outputSchema"`
	SideEffect         string         `json:"sideEffect"`
	Idempotency        string         `json:"idempotency"`
	AllowedRoles       []string       `json:"allowedRoles"`
	Available          bool           `json:"available"`
	AvailabilityReason string         `json:"availabilityReason"`
}
type RoleDefinition struct {
	RoleID             string `json:"roleId"`
	RoleRevision       int    `json:"roleRevision"`
	Available          bool   `json:"available"`
	AvailabilityReason string `json:"availabilityReason"`
}
type CatalogSnapshot struct {
	Profile    string                `json:"profile"`
	Revision   int                   `json:"revision"`
	Digest     string                `json:"digest"`
	Roles      []RoleDefinition      `json:"roles"`
	Tasks      []TaskDefinition      `json:"tasks"`
	Operations []OperationDefinition `json:"operations"`
}
type TimeRange struct {
	Start        int64 `json:"start"`
	EndExclusive int64 `json:"endExclusive"`
	RateNum      int64 `json:"rateNum"`
	RateDen      int64 `json:"rateDen"`
}
type ScriptAnchor struct {
	ScriptID       string `json:"scriptId"`
	ScriptRevision int64  `json:"scriptRevision"`
	BlockID        string `json:"blockId"`
	ScalarStart    int64  `json:"scalarStart"`
	ScalarEnd      int64  `json:"scalarEnd"`
}

func (r TimeRange) Validate() error {
	if r.Start < 0 || r.EndExclusive <= r.Start || r.RateNum <= 0 || r.RateDen <= 0 {
		return invalid("DRAMA_RANGE_INVALID", "invalid half-open time range")
	}
	return nil
}
func (a ScriptAnchor) Validate() error {
	if a.ScriptID == "" || a.BlockID == "" || a.ScriptRevision < 1 || a.ScalarStart < 0 || a.ScalarEnd <= a.ScalarStart {
		return invalid("DRAMA_RANGE_INVALID", "invalid Unicode-scalar anchor")
	}
	return nil
}
