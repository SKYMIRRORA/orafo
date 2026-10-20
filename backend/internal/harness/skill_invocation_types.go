package harness

import "time"

// MethodExecutionV1 is an opt-in, published execution contract. A nil execution
// preserves the legacy single-candidate method and its serialized hash.
type MethodExecutionV1 struct {
	SchemaVersion int              `json:"schemaVersion"`
	Kind          string           `json:"kind"`
	Targets       []MethodTargetV1 `json:"targets"`
	Stages        []MethodStageV1  `json:"stages"`
	Results       []MethodResultV1 `json:"results"`
}
type MethodTargetV1 struct {
	Key                string   `json:"key"`
	AllowedObjectTypes []string `json:"allowedObjectTypes"`
}
type MethodStageTextV1 struct {
	StageID string `json:"stageId"`
	Output  string `json:"output"`
}
type MethodStageV1 struct {
	ImageContext   string              `json:"imageContext,omitempty"`
	Size           string              `json:"size,omitempty"`
	ID             string              `json:"id"`
	Title          string              `json:"title"`
	Target         string              `json:"target"`
	RoleID         string              `json:"roleId"`
	RoleRevision   int                 `json:"roleRevision"`
	Recipe         string              `json:"recipe"`
	Instructions   string              `json:"instructions"`
	DependsOn      []string            `json:"dependsOn"`
	TextInputs     []MethodStageTextV1 `json:"textInputs"`
	Output         string              `json:"output"`
	RequiresReview bool                `json:"requiresReview"`
	Budget         Budget              `json:"budget"`
}
type MethodResultV1 struct {
	Key     string `json:"key"`
	StageID string `json:"stageId"`
	Output  string `json:"output"`
}
type SkillInvocationTargetV1 struct {
	ObjectID         string `json:"objectId"`
	ExpectedRevision int64  `json:"expectedRevision"`
}
type SkillInvocationRequestV1 struct {
	SchemaVersion   int                                `json:"schemaVersion"`
	InvocationID    string                             `json:"invocationId"`
	BranchID        string                             `json:"branchId"`
	SkillRef        string                             `json:"skillRef"`
	MethodSelection MethodSelection                    `json:"methodSelection"`
	Goal            string                             `json:"goal"`
	Bindings        map[string]Binding                 `json:"bindings"`
	Targets         map[string]SkillInvocationTargetV1 `json:"targets"`
	Budget          Budget                             `json:"budget"`
	MaxConcurrent   int                                `json:"maxConcurrent"`
}
type SkillInvocationCompilationV1 struct {
	SchemaVersion int                            `json:"schemaVersion"`
	SkillHash     string                         `json:"skillHash"`
	InputDigest   string                         `json:"inputDigest"`
	Spec          ProductionSpec                 `json:"spec"`
	TextInputs    map[string][]MethodStageTextV1 `json:"textInputs"`
	Results       []MethodResultV1               `json:"results"`
}
type SkillInvocationScopeV1 struct {
	WorkspaceID string `json:"workspaceId"`
	ProjectID   string `json:"projectId"`
	BranchID    string `json:"branchId"`
	ActorID     string `json:"actorId"`
}
type CreateSkillInvocationV1 struct {
	Request            SkillInvocationRequestV1 `json:"request"`
	ExpectedPlanDigest string                   `json:"expectedPlanDigest"`
}
type SkillInvocationPreviewV1 struct {
	SchemaVersion  int                          `json:"schemaVersion"`
	Compilation    SkillInvocationCompilationV1 `json:"compilation"`
	Sources        map[string]ProductionFrozen  `json:"sources"`
	DependencyLock MethodDependencyLock         `json:"dependencyLock"`
	PlanDigest     string                       `json:"planDigest"`
}
type SkillInvocationAdmissionV1 struct {
	SchemaVersion    int                       `json:"schemaVersion"`
	Kind             string                    `json:"kind"`
	State            string                    `json:"state"`
	InvocationID     string                    `json:"invocationId"`
	Scope            SkillInvocationScopeV1    `json:"scope"`
	Request          *CreateSkillInvocationV1  `json:"request"`
	CanonicalRequest string                    `json:"canonicalRequest"`
	RequestHash      string                    `json:"requestHash"`
	Preview          *SkillInvocationPreviewV1 `json:"preview"`
	PlanID           string                    `json:"planId"`
	Code             string                    `json:"code"`
	Message          string                    `json:"message"`
	RecordedAt       *time.Time                `json:"recordedAt"`
}
type SkillInvocationResultV1 struct {
	Key        string `json:"key"`
	StageID    string `json:"stageId"`
	Generation int    `json:"generation"`
	RunID      string `json:"runId"`
	ArtifactID string `json:"artifactId"`
	Ref        string `json:"ref"`
	AssetID    string `json:"assetId"`
	SHA256     string `json:"sha256"`
	MIME       string `json:"mime"`
	Size       int64  `json:"size"`
}
type SkillInvocationV1 struct {
	SchemaVersion int                         `json:"schemaVersion"`
	ID            string                      `json:"id"`
	Admission     *SkillInvocationAdmissionV1 `json:"admission"`
	Plan          ProductionPlan              `json:"plan"`
	PackageState  string                      `json:"packageState"`
	Results       []SkillInvocationResultV1   `json:"results"`
}
type SkillInvocationInputV1 struct {
	SchemaVersion          int    `json:"schemaVersion"`
	MessageID              string `json:"messageId"`
	InvocationID           string `json:"invocationId"`
	Kind                   string `json:"kind"`
	StageID                string `json:"stageId"`
	TaskID                 string `json:"taskId"`
	Generation             int    `json:"generation"`
	RunID                  string `json:"runId"`
	ExpectedPlanRevision   int64  `json:"expectedPlanRevision"`
	ExpectedTaskRevision   int64  `json:"expectedTaskRevision"`
	ArtifactID             string `json:"artifactId,omitempty"`
	Ref                    string `json:"ref,omitempty"`
	Text                   string `json:"text,omitempty"`
	ExpectedObjectRevision int64  `json:"expectedObjectRevision,omitempty"`
}
type SkillInvocationInputReceiptV1 struct {
	SchemaVersion    int                     `json:"schemaVersion"`
	Kind             string                  `json:"kind"`
	State            string                  `json:"state"`
	Scope            SkillInvocationScopeV1  `json:"scope"`
	InvocationID     string                  `json:"invocationId"`
	MessageID        string                  `json:"messageId"`
	Request          *SkillInvocationInputV1 `json:"request"`
	CanonicalRequest string                  `json:"canonicalRequest"`
	RequestHash      string                  `json:"requestHash"`
	Result           map[string]any          `json:"result"`
	RecordedAt       *time.Time              `json:"recordedAt"`
}
