package harness

import (
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"time"
)

const contextAlgorithm = "context-extractive-v1"
const contextMaxBytes = 96000
const contextMaxTokens = 24000
const contextToolReserve = 2048
const contextMaxCompactions = 8

// Opt-in applies only to newly admitted ordinary text Runs. The algorithm
// version fixes limits; callers cannot silently raise them or grant tools.
type ContextPolicyV1 struct {
	SchemaVersion int    `json:"schemaVersion"`
	Algorithm     string `json:"algorithm"`
}

func (v *ContextPolicyV1) UnmarshalJSON(raw []byte) error {
	type plain ContextPolicyV1
	return domain.DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"schemaVersion", "algorithm"}, nil)
}
func contextError(code, message string) error { return &RuntimeError{code, message} }
func validateContextPolicy(run Run) error {
	if run.ContextPolicy == nil {
		return nil
	}
	p := run.ContextPolicy
	if run.ProductionDomain != nil {
		return contextError("CONTEXT_POLICY_UNSUPPORTED", "领域方法使用本次明确来源，不启用普通多步上下文策略")
	}
	if p.SchemaVersion != 1 || p.Algorithm != contextAlgorithm {
		return contextError("CONTEXT_POLICY_INVALID", "不支持的上下文策略版本")
	}
	if run.Modality != "text" || run.Scope.BranchID == "" || run.Budget.MaxSteps < 2 || run.SkillRef != "" || run.Method != nil || run.FrozenPrompt != nil || run.Experiment != nil || run.ProductionTaskID != "" || run.ProtectedImageAdmissionVersion != 0 || run.FilmSelection != nil || run.StoryOutlineSelection != nil || run.TextRevisionSelection != nil || run.ImageEdit != nil || run.Speech != nil || run.SpeechAssembly != nil || run.SpeechSegment != nil || run.Video != nil || len(run.ReferenceInputs) > 0 {
		return contextError("CONTEXT_POLICY_UNSUPPORTED", "此策略仅用于新建的普通文本多步骤运行；固定制作入口保持原合约")
	}
	if !run.Scope.AllowsTool("context.resource.read") {
		return contextError("CONTEXT_POLICY_INVALID", "上下文资源读取必须在原准入中明确授权")
	}
	return nil
}

type ContextFenceV1 struct {
	SourceDigest       string `json:"sourceDigest"`
	AppliedInputDigest string `json:"appliedInputDigest"`
	PlanRevision       int64  `json:"planRevision"`
	TargetStep         int    `json:"targetStep"`
	ThroughStep        int    `json:"throughStep"`
}
type ContextSnapshotPinV1 struct {
	ID     string `json:"id"`
	Digest string `json:"digest"`
}
type ContextResourceRefV1 struct {
	ID          string `json:"id"`
	SnapshotID  string `json:"snapshotId"`
	OperationID string `json:"operationId"`
	ToolCallID  string `json:"toolCallId"`
	Tool        string `json:"tool"`
	SHA256      string `json:"sha256"`
	Bytes       int    `json:"bytes"`
}
type ContextOperationFactV1 struct {
	OperationID  string   `json:"operationId"`
	Step         int      `json:"step"`
	Status       string   `json:"status"`
	ArtifactRefs []string `json:"artifactRefs"`
}
type ContextSourcePinV1 struct {
	OperationID  string `json:"operationId"`
	Step         int    `json:"step"`
	RenderSHA256 string `json:"renderSHA256"`
	ResultSHA256 string `json:"resultSHA256"`
}
type ContextMeasurementsV1 struct {
	BeforeBytes           int    `json:"beforeBytes"`
	AfterBytes            int    `json:"afterBytes"`
	BeforeEstimatedTokens int    `json:"beforeEstimatedTokens"`
	AfterEstimatedTokens  int    `json:"afterEstimatedTokens"`
	EstimatorVersion      string `json:"estimatorVersion"`
	OutputReserve         int    `json:"outputReserve"`
	ToolReserve           int    `json:"toolReserve"`
	ElapsedMS             int64  `json:"elapsedMs"`
	ProviderCalls         int    `json:"providerCalls"`
}
type ContextCheckV1 struct {
	Code   string `json:"code"`
	Passed bool   `json:"passed"`
}
type ContextSnapshotV1 struct {
	SourcePins          []ContextSourcePinV1     `json:"sourcePins"`
	SchemaVersion       int                      `json:"schemaVersion"`
	ID                  string                   `json:"id"`
	Algorithm           string                   `json:"algorithm"`
	GeneratorVersion    string                   `json:"generatorVersion"`
	Policy              ContextPolicyV1          `json:"policy"`
	Scope               Scope                    `json:"scope"`
	SessionID           string                   `json:"sessionId"`
	RunID               string                   `json:"runId"`
	Fence               ContextFenceV1           `json:"fence"`
	FromSeq             int64                    `json:"fromSeq"`
	ThroughSeq          int64                    `json:"throughSeq"`
	BaseRenderHash      string                   `json:"baseRenderHash"`
	MemoryRetrievalPins []MemoryRetrievalPinV1   `json:"memoryRetrievalPins"`
	MemorySources       []SourceMap              `json:"memorySources"`
	MemoryIDs           []string                 `json:"memoryIds"`
	Goal                string                   `json:"goal"`
	OriginalGoal        string                   `json:"originalGoal"`
	InputReceipts       []Input                  `json:"inputReceipts"`
	OperationFacts      []ContextOperationFactV1 `json:"operationFacts"`
	ProjectionMessages  []gateway.Message        `json:"projectionMessages"`
	Resources           []ContextResourceRefV1   `json:"resources"`
	Measurements        ContextMeasurementsV1    `json:"measurements"`
	Checks              []ContextCheckV1         `json:"checks"`
	State               string                   `json:"state"`
	BlockingCodes       []string                 `json:"blockingCodes"`
	CreatedAt           time.Time                `json:"createdAt"`
	Digest              string                   `json:"digest"`
	PayloadDeleted      bool                     `json:"payloadDeleted"`
}
type ContextResourcePageV1 struct {
	Kind            string               `json:"kind"`
	Resource        ContextResourceRefV1 `json:"resource"`
	StartCodepoint  int                  `json:"startCodepoint"`
	EndCodepoint    int                  `json:"endCodepoint"`
	TotalCodepoints int                  `json:"totalCodepoints"`
	Text            string               `json:"text"`
	NextCursor      *int                 `json:"nextCursor"`
}

func contextSnapshotDigest(v ContextSnapshotV1) string { v.Digest = ""; return imageHash(marshal(v)) }
func contextMeasure(messages []gateway.Message) (int, int) {
	b := marshal(messages)
	return len(b), (len([]rune(string(b))) + 2) / 3
}
func contextPins(r PromptRender) []MemoryRetrievalPinV1 {
	out := append([]MemoryRetrievalPinV1{}, r.MemoryHistoryRetrievals...)
	if r.MemoryRetrieval != nil {
		out = append(out, *r.MemoryRetrieval)
	}
	return out
}
