package harness

import (
	"encoding/json"
	"orafo/internal/domain"
	"time"
)

// Scope is author-declared scene context, never an inferred world chronology.
type MemoryStoryScopeV1 struct {
	ScriptDocumentID string   `json:"scriptDocumentId"`
	ScriptRevision   int64    `json:"scriptRevision"`
	SceneIDs         []string `json:"sceneIds"`
}
type MemoryStoryPointV1 struct {
	ScriptDocumentID string `json:"scriptDocumentId"`
	ScriptRevision   int64  `json:"scriptRevision"`
	SceneID          string `json:"sceneId"`
}
type MemorySourcePinV1 struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	PartID   string `json:"partId"`
	SHA256   string `json:"sha256"`
}
type MemoryContextV1 struct {
	SchemaVersion int                 `json:"schemaVersion"`
	BranchID      *string             `json:"branchId"`
	EntityIDs     []string            `json:"entityIds"`
	StoryScope    *MemoryStoryScopeV1 `json:"storyScope"`
	Role          string              `json:"role"`
	SourcePins    []MemorySourcePinV1 `json:"sourcePins"`
	Overrides     []string            `json:"overrides"`
	ValidUntil    *time.Time          `json:"validUntil"`
}
type MemoryRetrievalRequestV1 struct {
	SchemaVersion int                 `json:"schemaVersion"`
	ID            string              `json:"id"`
	ProjectID     string              `json:"projectId"`
	BranchID      string              `json:"branchId"`
	EntityIDs     []string            `json:"entityIds"`
	StoryPoint    *MemoryStoryPointV1 `json:"storyPoint"`
	Query         string              `json:"query"`
	Predicates    []string            `json:"predicates"`
	Kinds         []string            `json:"kinds"`
	MaxEntries    int                 `json:"maxEntries"`
	MaxCharacters int                 `json:"maxCharacters"`
	RunID         string              `json:"runId"`
	Step          int                 `json:"step"`
}
type MemoryRetrievalScopeV1 struct {
	WorkspaceID string              `json:"workspaceId"`
	ProjectID   string              `json:"projectId"`
	BranchID    string              `json:"branchId"`
	ActorID     string              `json:"actorId"`
	EntityIDs   []string            `json:"entityIds"`
	StoryPoint  *MemoryStoryPointV1 `json:"storyPoint"`
}
type MemoryRetrievalPinV1 struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}
type MemoryDecisionV1 struct {
	MemoryID     string              `json:"memoryId"`
	Revision     int64               `json:"revision"`
	Decision     string              `json:"decision"`
	Code         string              `json:"code"`
	Role         string              `json:"role"`
	Score        int                 `json:"score"`
	ValueSHA256  string              `json:"valueSHA256,omitempty"`
	SourcePins   []MemorySourcePinV1 `json:"sourcePins,omitempty"`
	OverriddenBy []string            `json:"overriddenBy,omitempty"`
}
type MemoryRetrievalV1 struct {
	SchemaVersion  int                       `json:"schemaVersion"`
	Kind           string                    `json:"kind"`
	ID             string                    `json:"id"`
	Scope          MemoryRetrievalScopeV1    `json:"scope"`
	Request        *MemoryRetrievalRequestV1 `json:"request"`
	RequestHash    string                    `json:"requestHash"`
	Algorithm      string                    `json:"algorithm"`
	State          string                    `json:"state"`
	Decisions      []MemoryDecisionV1        `json:"decisions"`
	Selected       []MemoryEntry             `json:"selected"`
	BlockingCodes  []string                  `json:"blockingCodes"`
	FilteredCounts map[string]int            `json:"filteredCounts"`
	Digest         string                    `json:"digest"`
	CreatedAt      time.Time                 `json:"createdAt"`
	ScopeDigest    string                    `json:"scopeDigest"`
	PayloadDeleted bool                      `json:"payloadDeleted"`
}
type MemorySourceResolutionV1 struct {
	Pin       MemorySourcePinV1 `json:"pin"`
	EntityIDs []string          `json:"entityIds"`
	Role      string            `json:"role"`
	Value     string            `json:"value"`
}

func memoryStrict(raw []byte, v any, required []string) error {
	if e := domain.StrictFilmJSON(raw, v, required); e != nil {
		return &RuntimeError{"MEMORY_INPUT_INVALID", "完整明确的记忆范围、来源及查询字段不可缺失、重复或另加字段"}
	}
	return nil
}
func (v *MemoryContextV1) UnmarshalJSON(raw []byte) error {
	type plain MemoryContextV1
	var p plain
	if e := memoryStrict(raw, &p, []string{"schemaVersion", "entityIds", "role", "sourcePins", "overrides"}); e != nil {
		return e
	}
	var f map[string]json.RawMessage
	_ = json.Unmarshal(raw, &f)
	for _, k := range []string{"branchId", "storyScope", "validUntil"} {
		if _, ok := f[k]; !ok {
			return &RuntimeError{"MEMORY_INPUT_INVALID", "范围的可空项必须明确提供"}
		}
	}
	*v = MemoryContextV1(p)
	return nil
}
func (v *MemoryStoryScopeV1) UnmarshalJSON(raw []byte) error {
	type plain MemoryStoryScopeV1
	var p plain
	if e := memoryStrict(raw, &p, []string{"scriptDocumentId", "scriptRevision", "sceneIds"}); e != nil {
		return e
	}
	*v = MemoryStoryScopeV1(p)
	return nil
}
func (v *MemoryStoryPointV1) UnmarshalJSON(raw []byte) error {
	type plain MemoryStoryPointV1
	var p plain
	if e := memoryStrict(raw, &p, []string{"scriptDocumentId", "scriptRevision", "sceneId"}); e != nil {
		return e
	}
	*v = MemoryStoryPointV1(p)
	return nil
}
func (v *MemorySourcePinV1) UnmarshalJSON(raw []byte) error {
	type plain MemorySourcePinV1
	var p plain
	if e := memoryStrict(raw, &p, []string{"kind", "id", "revision", "partId", "sha256"}); e != nil {
		return e
	}
	*v = MemorySourcePinV1(p)
	return nil
}
func (v *MemoryRetrievalRequestV1) UnmarshalJSON(raw []byte) error {
	type plain MemoryRetrievalRequestV1
	var p plain
	if e := memoryStrict(raw, &p, []string{"schemaVersion", "id", "projectId", "branchId", "entityIds", "query", "predicates", "kinds", "maxEntries", "maxCharacters", "runId", "step"}); e != nil {
		return e
	}
	var f map[string]json.RawMessage
	_ = json.Unmarshal(raw, &f)
	if _, ok := f["storyPoint"]; !ok {
		return &RuntimeError{"MEMORY_INPUT_INVALID", "storyPoint必须明确为空或固定场景语境"}
	}
	*v = MemoryRetrievalRequestV1(p)
	return nil
}
