package harness

import (
	"encoding/json"
	"time"

	"orafo/internal/creativeteam"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

const AgentMediaKindV1 = "agent_media/v1"

// This is the complete public intent. Private provider, prompt authority,
// receipts, configuration and the immutable role binding cannot be supplied by
// callers. Budget is fixed to one step and one matching output by the service.
type AgentMediaPrepareRequestV1 struct {
	SchemaVersion          int                       `json:"schemaVersion"`
	Kind                   string                    `json:"kind"`
	CommandID              string                    `json:"commandId"`
	RunID                  string                    `json:"runId"`
	PersonaID              string                    `json:"personaId"`
	ProjectID              string                    `json:"projectId"`
	BranchID               string                    `json:"branchId"`
	TargetObjectID         string                    `json:"targetObjectId"`
	ExpectedRevision       int64                     `json:"expectedRevision"`
	Modality               string                    `json:"modality"`
	Goal                   string                    `json:"goal"`
	Size                   string                    `json:"size,omitempty"`
	ImageCapabilityID      ImageCapabilityID         `json:"imageCapabilityId,omitempty"`
	ImageProvider          string                    `json:"imageProvider,omitempty"`
	Speech                 *gateway.SpeechInput      `json:"speech,omitempty"`
	Video                  *gateway.VideoInput       `json:"video,omitempty"`
	ReferenceInputs        []ReferenceInputSelection `json:"referenceInputs,omitempty"`
	ReferenceAssetIDs      []string                  `json:"referenceAssetIds,omitempty"`
	ExpectedBriefDigest    string                    `json:"expectedBriefDigest,omitempty"`
	ExpectedReferenceModel string                    `json:"expectedReferenceModel,omitempty"`
}

type AgentMediaAdmitRequestV1 struct {
	PrepareCommandID string `json:"prepareCommandId"`
	InputDigest      string `json:"inputDigest"`
	QuoteDigest      string `json:"quoteDigest"`
}

// Data is the complete actual object projection; JSON properties/constraints
// are preserved as original PostgreSQL JSON text, including large integers and
// legal fractional values. Goal is never substituted for source material.
type AgentMediaSourceV1 struct {
	TargetObjectID string          `json:"targetObjectId"`
	Revision       int64           `json:"revision"`
	Digest         string          `json:"digest"`
	Data           json.RawMessage `json:"data"`
}

type AgentMediaBindingV1 struct {
	SchemaVersion            int                     `json:"schemaVersion"`
	Kind                     string                  `json:"kind"`
	PrepareCommandID         string                  `json:"prepareCommandId"`
	PersonaID                string                  `json:"personaId"`
	OperationID              string                  `json:"operationId"`
	DefinitionRef            creativeteam.Ref        `json:"definitionRef"`
	Definition               creativeteam.Definition `json:"definition"`
	Source                   AgentMediaSourceV1      `json:"source"`
	SourceDigest             string                  `json:"sourceDigest"`
	InputDigest              string                  `json:"inputDigest"`
	Model                    string                  `json:"model"`
	ModelConfigurationID     string                  `json:"modelConfigurationId"`
	References               []FrozenReferenceInput  `json:"references,omitempty"`
	ReferenceModel           string                  `json:"referenceModel,omitempty"`
	ReferenceConfigurationID string                  `json:"referenceConfigurationId,omitempty"`
	ExpectedBriefDigest      string                  `json:"expectedBriefDigest,omitempty"`
	Quote                    pricelist.Quote         `json:"quote"`
	QuoteDigest              string                  `json:"quoteDigest"`
}

type AgentMediaPreparedV1 struct {
	SchemaVersion    int                        `json:"schemaVersion"`
	Kind             string                     `json:"kind"`
	CommandID        string                     `json:"commandId"`
	RunID            string                     `json:"runId"`
	Request          AgentMediaPrepareRequestV1 `json:"request"`
	CreateRunRequest CreateRunRequest           `json:"createRunRequest"`
	Binding          AgentMediaBindingV1        `json:"binding"`
	InputDigest      string                     `json:"inputDigest"`
	QuoteDigest      string                     `json:"quoteDigest"`
	RecordedAt       time.Time                  `json:"recordedAt"`
}
