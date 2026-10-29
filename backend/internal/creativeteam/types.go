// Package creativeteam contains versioned professional configuration. It never
// grants a Runtime role, operation, media capability, approval or model route.
package creativeteam

import (
	"encoding/json"
	"time"

	"orafo/internal/drama"
)

type DocumentKind string

const (
	DefinitionKind DocumentKind = "definition"
	RecipeKind     DocumentKind = "recipe"
)

type Ref struct {
	Kind     DocumentKind `json:"kind"`
	ID       string       `json:"id"`
	Revision int64        `json:"revision"`
	Digest   string       `json:"digest"`
}

type ModelPolicy struct {
	Mode   string `json:"mode"`
	Method string `json:"method"`
}
type ContextPolicy struct {
	Mode                    string `json:"mode"`
	IncludeRequiredInputs   bool   `json:"includeRequiredInputs"`
	IncludeAcceptedHandoffs bool   `json:"includeAcceptedHandoffs"`
}
type RetrievalPolicy struct {
	Mode          string `json:"mode"`
	MaxEntries    int    `json:"maxEntries,omitempty"`
	MaxCharacters int    `json:"maxCharacters,omitempty"`
}

// ConversationPolicy restricts the existing private discussion loop. It never
// authorizes professional production operations, memories or external effects.
type ConversationPolicy struct {
	ToolIDs  []string `json:"toolIds"`
	MaxSteps int      `json:"maxSteps"`
}

type Definition struct {
	PersonaID          string              `json:"personaId"`
	RoleID             *string             `json:"roleId"`
	DisplayName        string              `json:"displayName"`
	Purpose            string              `json:"purpose"`
	ProfessionalPrompt string              `json:"professionalPrompt"`
	ConversationPolicy *ConversationPolicy `json:"conversationPolicy,omitempty"`
	OperationIDs       []string            `json:"operationIds"`
	Limits             map[string]int64    `json:"limits"`
	MediaLimits        *MediaLimits        `json:"mediaLimits,omitempty"`
	ModelPolicy        ModelPolicy         `json:"modelPolicy"`
	ContextPolicy      ContextPolicy       `json:"contextPolicy"`
	KnowledgePolicy    RetrievalPolicy     `json:"knowledgePolicy"`
	MemoryPolicy       RetrievalPolicy     `json:"memoryPolicy"`
	QualityChecklist   []string            `json:"qualityChecklist"`
}

type Slot struct {
	SlotID          string   `json:"slotId"`
	PersonaID       string   `json:"personaId"`
	MemberName      string   `json:"memberName"`
	DefinitionRef   Ref      `json:"definitionRef"`
	TaskTypes       []string `json:"taskTypes"`
	HandoffStrategy string   `json:"handoffStrategy"`
}
type Recipe struct {
	WorkType    string `json:"workType"`
	DisplayName string `json:"displayName"`
	Description string `json:"description"`
	Slots       []Slot `json:"slots"`
}

// A nil Definition and Legacy=true preserve the original Runtime prompt exactly.
// References and snapshots are frozen in the original task, never refreshed by
// the worker. Active pointer changes affect new preparation only.
type RuntimeBinding struct {
	Legacy        bool        `json:"legacy"`
	DefinitionRef *Ref        `json:"definitionRef,omitempty"`
	Definition    *Definition `json:"definition,omitempty"`
	RecipeRef     *Ref        `json:"recipeRef,omitempty"`
	Recipe        *Recipe     `json:"recipe,omitempty"`
	SlotID        string      `json:"slotId,omitempty"`
	MemberName    string      `json:"memberName,omitempty"`
}

// RuntimeSelection is an explicit request to use one slot of an immutable
// published recipe. It never starts the other slots or grants a new task.
type RuntimeSelection struct {
	RecipeRef Ref    `json:"recipeRef"`
	SlotID    string `json:"slotId"`
}

type DocumentRevision struct {
	Kind      DocumentKind    `json:"kind"`
	Key       string          `json:"key"`
	Revision  int64           `json:"revision"`
	Digest    string          `json:"digest"`
	Document  json.RawMessage `json:"document"`
	State     string          `json:"state"`
	CreatedBy string          `json:"createdBy"`
	CreatedAt time.Time       `json:"createdAt"`
}
type DocumentView struct {
	Kind               DocumentKind       `json:"kind"`
	Key                string             `json:"key"`
	WorkspaceID        string             `json:"workspaceId"`
	HeadRevision       int64              `json:"headRevision"`
	ActivationRevision int64              `json:"activationRevision"`
	ActiveRef          *Ref               `json:"activeRef"`
	Enabled            bool               `json:"enabled"`
	Versions           []DocumentRevision `json:"versions"`
	NextCursor         string             `json:"nextCursor,omitempty"`
	Coverage           string             `json:"coverage"`
}
type SaveInput struct {
	CommandID        string          `json:"commandId"`
	Kind             DocumentKind    `json:"kind"`
	Key              string          `json:"key"`
	ExpectedRevision int64           `json:"expectedRevision"`
	Document         json.RawMessage `json:"document"`
}
type ActionInput struct {
	CommandID                  string `json:"commandId"`
	Action                     string `json:"action"`
	Revision                   int64  `json:"revision"`
	Digest                     string `json:"digest"`
	ExpectedActivationRevision int64  `json:"expectedActivationRevision"`
}
type CommandReceipt struct {
	CommandID          string            `json:"commandId"`
	Kind               DocumentKind      `json:"kind"`
	Key                string            `json:"key"`
	Action             string            `json:"action"`
	Ref                Ref               `json:"ref"`
	State              string            `json:"state"`
	HeadRevision       int64             `json:"headRevision"`
	ActivationRevision int64             `json:"activationRevision"`
	Enabled            bool              `json:"enabled"`
	Report             *ValidationReport `json:"report,omitempty"`
}
type Issue struct {
	Code    string `json:"code"`
	Path    string `json:"path"`
	Message string `json:"message"`
}
type ValidationReport struct {
	Valid      bool    `json:"valid"`
	Executable bool    `json:"executable"`
	Issues     []Issue `json:"issues"`
}
type PreviewInput struct {
	Kind     DocumentKind    `json:"kind"`
	Key      string          `json:"key"`
	Document json.RawMessage `json:"document"`
	TaskType string          `json:"taskType,omitempty"`
}
type Preview struct {
	Kind               DocumentKind     `json:"kind"`
	Key                string           `json:"key"`
	Digest             string           `json:"digest"`
	Report             ValidationReport `json:"report"`
	PublicPolicy       string           `json:"publicPolicy"`
	ProfessionalPrompt string           `json:"professionalPrompt,omitempty"`
	TaskTypes          []string         `json:"taskTypes"`
	OperationIDs       []string         `json:"operationIds"`
	ContextPolicy      *ContextPolicy   `json:"contextPolicy,omitempty"`
	Slots              []Slot           `json:"slots,omitempty"`
	ModelCalled        bool             `json:"modelCalled"`
	Evidence           string           `json:"evidence"`
}
type Persona struct {
	PersonaID          string     `json:"personaId"`
	Name               string     `json:"name"`
	Title              string     `json:"title"`
	Available          bool       `json:"available"`
	AvailabilityReason string     `json:"availabilityReason,omitempty"`
	Definition         Definition `json:"definition"`
}
type SpecialtyProfile struct {
	ID                 string   `json:"id"`
	PersonaID          string   `json:"personaId"`
	Title              string   `json:"title"`
	ProfessionalPrompt string   `json:"professionalPrompt"`
	QualityChecklist   []string `json:"qualityChecklist"`
}
type CatalogSnapshot struct {
	Personas          []Persona             `json:"personas"`
	SpecialtyProfiles []SpecialtyProfile    `json:"specialtyProfiles"`
	RecipeTemplates   []Recipe              `json:"recipeTemplates"`
	Runtime           drama.CatalogSnapshot `json:"runtime"`
	Policy            string                `json:"policy"`
}
