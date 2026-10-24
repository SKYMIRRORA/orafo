package domain

import (
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
)

type Actor struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}
type Scope struct {
	AssetIDs     []string `json:"assetIds,omitempty"`
	EntityIDs    []string `json:"entityIds"`
	UsageIDs     []string `json:"usageIds,omitempty"`
	BoardItemIDs []string `json:"boardItemIds,omitempty"`
}
type Command struct {
	CommandID         string           `json:"commandId"`
	Type              string           `json:"type"`
	SchemaVersion     int              `json:"schemaVersion"`
	WorkspaceID       string           `json:"workspaceId"`
	ProjectID         string           `json:"projectId"`
	BranchID          string           `json:"branchId"`
	Actor             Actor            `json:"actor"`
	Scope             Scope            `json:"scope"`
	ExpectedRevisions map[string]int64 `json:"expectedRevisions"`
	EditLeases        []EditLeaseProof `json:"editLeases,omitempty"`
	Payload           json.RawMessage  `json:"payload"`
	CorrelationID     string           `json:"correlationId"`
	CausationID       string           `json:"causationId,omitempty"`
}
type Error struct {
	Code            string `json:"code"`
	Message         string `json:"message"`
	Retryable       bool   `json:"retryable"`
	Details         any    `json:"details,omitempty"`
	CurrentRevision int64  `json:"currentRevision,omitempty"`
}

func (e *Error) Error() string      { return e.Message }
func E(code, message string) *Error { return &Error{Code: code, Message: message} }
func ID() string                    { return uuid.NewString() }
func ValidID(s string) bool         { _, e := uuid.Parse(s); return e == nil }
func (c Command) Validate() error {
	if !ValidID(c.CommandID) || !ValidID(c.WorkspaceID) || !ValidID(c.ProjectID) || !ValidID(c.BranchID) {
		return E("invalid_argument", "命令和资源身份必须为 UUID")
	}
	if c.SchemaVersion != 1 {
		return E("unsupported_schema", "仅支持命令 schemaVersion 1")
	}
	if c.CorrelationID == "" {
		return E("invalid_argument", "correlationId 必填")
	}
	return nil
}

type Row map[string]any
type Change struct {
	ResourceType string   `json:"resourceType"`
	ResourceID   string   `json:"resourceId"`
	Before       Row      `json:"before"`
	After        Row      `json:"after"`
	Fields       []string `json:"fields"`
}
type Result struct {
	BranchID           string           `json:"branchId,omitempty"`
	BranchHeadRevision int64            `json:"branchHeadRevision,omitempty"`
	CommandID          string           `json:"commandId"`
	ProjectRevision    int64            `json:"projectRevision"`
	Changes            []Change         `json:"changes"`
	Revisions          map[string]int64 `json:"revisions"`
	EventID            int64            `json:"eventId"`
	Replayed           bool             `json:"replayed,omitempty"`
}
type Project struct {
	DefaultBranchID    string   `json:"defaultBranchId"`
	BranchHeadRevision int64    `json:"branchHeadRevision"`
	ID                 string   `json:"id"`
	WorkspaceID        string   `json:"workspaceId"`
	BranchID           string   `json:"branchId"`
	BoardID            string   `json:"boardId"`
	TimelineID         string   `json:"timelineId"`
	Name               string   `json:"name"`
	Kind               string   `json:"kind"`
	Description        string   `json:"description"`
	Status             string   `json:"status"`
	Tags               []string `json:"tags"`
	Revision           int64    `json:"revision"`
	CreatedAt          string   `json:"createdAt"`
	UpdatedAt          string   `json:"updatedAt"`
}
type Asset struct {
	ID          string `json:"id"`
	ProjectID   string `json:"projectId"`
	WorkspaceID string `json:"workspaceId"`
	Name        string `json:"name"`
	MimeType    string `json:"mimeType"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	StorageKey  string `json:"-"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	DurationMs  int64  `json:"durationMs"`
	Metadata    Row    `json:"metadata"`
	URL         string `json:"url"`
	CreatedAt   string `json:"createdAt"`
}
type Take struct {
	ID         string `json:"id"`
	EntityID   string `json:"entityId"`
	AssetID    string `json:"assetId"`
	Label      string `json:"label"`
	Status     string `json:"status"`
	Selected   bool   `json:"selected"`
	Revision   int64  `json:"revision"`
	CreatedAt  string `json:"createdAt"`
	Provenance Row    `json:"provenance"`
}
type Snapshot struct {
	NovelEpisodeLinks         []Row            `json:"novelEpisodeLinks,omitempty"`
	PropAssetReferences       []Row            `json:"propAssetReferences,omitempty"`
	AssetUseRecords           []AssetUseRecord `json:"assetUseRecords,omitempty"`
	AssetMetadata             []Row            `json:"assetMetadata,omitempty"`
	EntityDetailDocuments     []Row            `json:"entityDetailDocuments,omitempty"`
	EntityDetailVersions      []Row            `json:"entityDetailVersions,omitempty"`
	EntityDetailDecisions     []Row            `json:"entityDetailDecisions,omitempty"`
	BrandKitPins              []Row            `json:"brandKitPins,omitempty"`
	BrandKits                 []Row            `json:"brandKits,omitempty"`
	BrandKitRevisions         []Row            `json:"brandKitRevisions,omitempty"`
	Project                   Project          `json:"project"`
	Brief                     Row              `json:"brief"`
	Timeline                  Row              `json:"timeline"`
	Entities                  []Row            `json:"entities"`
	BoardItems                []Row            `json:"boardItems"`
	Relations                 []Row            `json:"relations"`
	ReferenceBindings         []Row            `json:"referenceBindings"`
	PaperEdits                []Row            `json:"paperEdits,omitempty"`
	Collections               []Row            `json:"collections,omitempty"`
	Transcripts               []Row            `json:"transcripts,omitempty"`
	Scripts                   []Row            `json:"scripts,omitempty"`
	SpeechDocuments           []Row            `json:"speechDocuments,omitempty"`
	PronunciationDictionaries []Row            `json:"pronunciationDictionaries,omitempty"`
	Assets                    []Row            `json:"assets"`
	Takes                     []Row            `json:"takes"`
	Tracks                    []Row            `json:"tracks"`
	Clips                     []Row            `json:"clips"`
	Captions                  []Row            `json:"captions"`
	Comments                  []Row            `json:"comments"`
	Checkpoints               []Row            `json:"checkpoints"`
	History                   []Row            `json:"history"`
	Constraints               []Row            `json:"constraints"`
	Reviews                   []Row            `json:"reviews"`
}

func String(r Row, key string) string { v, _ := r[key].(string); return v }
func Number(r Row, key string) float64 {
	switch v := r[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case json.Number:
		f, _ := v.Float64()
		return f
	}
	return 0
}
func DecodeRow(v any) Row { b, _ := json.Marshal(v); r := Row{}; _ = json.Unmarshal(b, &r); return r }
func Required(r Row, fields ...string) error {
	for _, k := range fields {
		if v, ok := r[k]; !ok || v == nil || v == "" {
			return E("invalid_argument", fmt.Sprintf("%s 必填", k))
		}
	}
	return nil
}
