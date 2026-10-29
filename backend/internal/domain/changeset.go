package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

const ChangeSetUsageReplaceV1 = "timeline_usage_take_replace"

// The first adapter has one closed write selector. Callers cannot supply paths,
// executable commands, arbitrary protections, or a second canonical document.
type ChangeSetRequestV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	Kind          string `json:"kind"`
	BranchID      string `json:"branchId"`
	UsageID       string `json:"usageId"`
	NewTakeID     string `json:"newTakeId"`
	Evidence      string `json:"evidence"`
}

func (r ChangeSetRequestV1) Validate() error {
	if r.SchemaVersion != 1 || r.Kind != ChangeSetUsageReplaceV1 || !ValidID(r.BranchID) || !ValidID(r.UsageID) || !ValidID(r.NewTakeID) || strings.TrimSpace(r.Evidence) != r.Evidence || utf8.RuneCountInString(r.Evidence) < 1 || utf8.RuneCountInString(r.Evidence) > 1000 {
		return E("invalid_argument", "局部变更须明确一处片段、原候选与范围依据")
	}
	return nil
}

type ChangeSetScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ActorID     string `json:"actorId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
}
type ChangeSetRefV1 struct {
	ResourceType string `json:"resourceType"`
	ResourceID   string `json:"resourceId"`
	Revision     int64  `json:"revision"`
	Selector     string `json:"selector"`
	Digest       string `json:"digest"`
}
type ChangeSetEditV1 struct {
	ResourceType string `json:"resourceType"`
	ResourceID   string `json:"resourceId"`
	Selector     string `json:"selector"`
	Before       Row    `json:"before"`
	After        Row    `json:"after"`
}
type ChangeSetImpactV1 struct {
	ResourceType string   `json:"resourceType"`
	ResourceID   string   `json:"resourceId"`
	State        string   `json:"state"`
	Reason       string   `json:"reason"`
	Path         []string `json:"path"`
}
type ChangeSetMediaV1 struct {
	TakeID      string `json:"takeId"`
	AssetID     string `json:"assetId"`
	SourceRunID string `json:"sourceRunId,omitempty"`
	SHA256      string `json:"sha256"`
	MIMEType    string `json:"mimeType"`
}
type ChangeSetPlanV1 struct {
	SchemaVersion     int                 `json:"schemaVersion"`
	Kind              string              `json:"kind"`
	Scope             ChangeSetScopeV1    `json:"scope"`
	Request           ChangeSetRequestV1  `json:"request"`
	TimelineID        string              `json:"timelineId"`
	EntityID          string              `json:"entityId"`
	ReadSet           []ChangeSetRefV1    `json:"readSet"`
	WriteSet          []ChangeSetEditV1   `json:"writeSet"`
	ProtectSet        []ChangeSetRefV1    `json:"protectSet"`
	Membership        []string            `json:"membership"`
	Impacts           []ChangeSetImpactV1 `json:"impacts"`
	OldMedia          ChangeSetMediaV1    `json:"oldMedia"`
	NewMedia          ChangeSetMediaV1    `json:"newMedia"`
	SourceMap         FilmSourceMapV1     `json:"sourceMap"`
	ExpectedRevisions map[string]int64    `json:"expectedRevisions"`
	Digest            string              `json:"digest"`
}

func ChangeSetDigest(value any) string {
	b, _ := json.Marshal(value)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func (p ChangeSetPlanV1) ValidDigest() bool {
	digest := p.Digest
	p.Digest = ""
	return ValidSHA256(digest) && digest == ChangeSetDigest(p)
}
