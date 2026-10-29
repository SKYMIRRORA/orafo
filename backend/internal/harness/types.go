package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"time"
)

type State string

const (
	Queued          State = "queued"
	Running         State = "running"
	WaitingInput    State = "waiting_input"
	WaitingApproval State = "waiting_approval"
	WaitingExternal State = "waiting_external"
	Pausing         State = "pausing"
	Paused          State = "paused"
	CancelRequested State = "cancel_requested"
	Cancelled       State = "cancelled"
	Succeeded       State = "succeeded"
	Failed          State = "failed"
	Interrupted     State = "interrupted"
)

func (s State) Terminal() bool { return s == Succeeded || s == Failed || s == Cancelled }
func TransitionAllowed(from, to State) bool {
	if from == to {
		return true
	}
	if from.Terminal() {
		return false
	}
	allowed := map[State][]State{Queued: {Running, Paused, Cancelled, WaitingInput, Failed}, Running: {Queued, WaitingInput, WaitingApproval, WaitingExternal, Pausing, CancelRequested, Succeeded, Failed, Interrupted}, WaitingInput: {Queued, Paused, Cancelled, Failed}, WaitingApproval: {Queued, WaitingInput, Paused, Cancelled, Failed}, WaitingExternal: {Queued, Paused, CancelRequested, Failed}, Pausing: {Paused, CancelRequested}, Paused: {Queued, CancelRequested, Cancelled}, CancelRequested: {Cancelled}, Interrupted: {Queued, Failed, Cancelled}}
	for _, s := range allowed[from] {
		if s == to {
			return true
		}
	}
	return false
}

type Scope struct {
	// Only an internal list discriminator; never serialized into execution scope.
	conversationPersonaID string
	WorkspaceID           string   `json:"workspaceId"`
	ProjectID             string   `json:"projectId"`
	BranchID              string   `json:"branchId,omitempty"`
	ActorID               string   `json:"actorId"`
	ObjectIDs             []string `json:"objectIds"`
	AllowedTools          []string `json:"allowedTools"`
	AllowGeneration       bool     `json:"allowGeneration"`
}

func (s Scope) AllowsTool(name string) bool {
	for _, n := range s.AllowedTools {
		if n == name {
			return true
		}
	}
	return false
}

type Budget struct {
	MaxSteps           int `json:"maxSteps"`
	MaxImages          int `json:"maxImages"`
	MaxAudio           int `json:"maxAudio"`
	MaxVideos          int `json:"maxVideos"`
	MaxOutputTokens    int `json:"maxOutputTokens"`
	MaxDurationSeconds int `json:"maxDurationSeconds"`
}

func (b *Budget) Defaults() {
	if b.MaxSteps == 0 {
		b.MaxSteps = 6
	}
	if b.MaxOutputTokens == 0 {
		b.MaxOutputTokens = 4096
	}
	if b.MaxDurationSeconds == 0 {
		b.MaxDurationSeconds = 900
	}
}
func (b Budget) Validate() error {
	if b.MaxAudio < 0 || b.MaxAudio > 32 || b.MaxVideos < 0 || b.MaxVideos > 32 {
		return errors.New("BUDGET_INVALID: audio/video quantity must be 0–32")
	}
	if b.MaxSteps < 1 || b.MaxSteps > 32 || b.MaxImages < 0 || b.MaxImages > 32 || b.MaxOutputTokens < 1 || b.MaxOutputTokens > 16384 || b.MaxDurationSeconds < 1 || b.MaxDurationSeconds > 86400 {
		return errors.New("BUDGET_INVALID: steps 1–32, images 0–32, tokens 1–16384, deadline 1–86400 seconds")
	}
	return nil
}

type Run struct {
	Decision                       *gateway.DecisionRuntimeInput         `json:"decision,omitempty"`
	DecisionQuote                  *gateway.DecisionRuntimeQuote         `json:"decisionQuote,omitempty"`
	ScriptSetter                   *ScriptSetterRunBinding               `json:"scriptSetter,omitempty"`
	ImageBatch                     *ImageBatchBinding                    `json:"imageBatch,omitempty"`
	CharacterIdentity              *domain.CharacterIdentityBinding      `json:"characterIdentity,omitempty"`
	AgentMedia                     *AgentMediaBindingV1                  `json:"agentMedia,omitempty"`
	CouncilReportID                string                                `json:"councilReportId,omitempty"`
	CouncilTools                   *CouncilToolsBindingV2                `json:"councilTools,omitempty"`
	CouncilObservations            []data.CouncilObservationReceipt      `json:"councilObservations,omitempty"`
	CanvasAgent                    *CanvasAgentBindingV1                 `json:"canvasAgent,omitempty"`
	CanvasConversation             *CanvasConversationV1                 `json:"canvasConversation,omitempty"`
	NodeConversation               *NodeConversationBinding              `json:"nodeConversation,omitempty"`
	CanvasToolProgress             *CanvasAgentProgressV1                `json:"canvasToolProgress,omitempty"`
	CanvasActions                  []CanvasActionProposalV1              `json:"canvasActions,omitempty"`
	CanvasMediaObservations        []CanvasMediaObservationV1            `json:"canvasMediaObservations,omitempty"`
	CanvasGeneration               *CanvasGenerationBindingV1            `json:"canvasGeneration,omitempty"`
	SandboxInspection              *SandboxBinding                       `json:"sandboxInspection,omitempty"`
	WebRead                        *WebReadBindingV1                     `json:"webRead,omitempty"`
	PersonalAgent                  *PersonalAgentBindingV1               `json:"personalAgent,omitempty"`
	PersonalImageProposalID        string                                `json:"personalImageProposalId,omitempty"`
	InterviewMethodProgram         *InterviewMethodSelectionV1           `json:"interviewMethodProgram,omitempty"`
	LongVideoMethodStructure       *LongVideoMethodSelectionV1           `json:"longVideoMethodStructure,omitempty"`
	ComicMethodStructure           *ComicMethodSelectionV1               `json:"comicMethodStructure,omitempty"`
	SeriesSound                    *SeriesSoundPreviewV1                 `json:"seriesSound,omitempty"`
	SeriesTranslation              *SeriesTranslationPreviewV1           `json:"seriesTranslation,omitempty"`
	NarrationMethodSound           *NarrationSoundSelectionV1            `json:"narrationMethodSound,omitempty"`
	ResearchMethodModel            *ResearchMethodModelSelectionV1       `json:"researchMethodModel,omitempty"`
	ProductVisualBackground        *ProductVisualBackgroundSelectionV1   `json:"productVisualBackground,omitempty"`
	StoryMethodMedia               *StoryMethodMediaSelectionV1          `json:"storyMethodMedia,omitempty"`
	StoryMethodSound               *StoryMethodSoundSelectionV1          `json:"storyMethodSound,omitempty"`
	StoryMethodIdea                *StoryMethodIdeaSelectionV1           `json:"storyMethodIdea,omitempty"`
	CharacterMethodMedia           *CharacterMethodMediaSelectionV1      `json:"characterMethodMedia,omitempty"`
	ProductionDomain               *ProductionDomainRunV1                `json:"productionDomain,omitempty"`
	ContextPolicy                  *ContextPolicyV1                      `json:"contextPolicy,omitempty"`
	ProtectedImageAdmissionVersion int                                   `json:"protectedImageAdmissionVersion,omitempty"`
	FilmSelection                  *FilmSelectionV1                      `json:"filmSelection,omitempty"`
	FilmContinuity                 *FilmContinuityRunV1                  `json:"filmContinuity,omitempty"`
	StoryOutlineSelection          *StoryOutlineSelectionV1              `json:"storyOutlineSelection,omitempty"`
	TextRevisionSelection          *TextRevisionSelectionV1              `json:"textRevisionSelection,omitempty"`
	Method                         *MethodRunBinding                     `json:"method,omitempty"`
	Experiment                     *ExperimentSampleRef                  `json:"experiment,omitempty"`
	FrozenPrompt                   *FrozenPrompt                         `json:"frozenPrompt,omitempty"`
	ID                             string                                `json:"id"`
	SessionID                      string                                `json:"sessionId"`
	Scope                          Scope                                 `json:"scope"`
	Goal                           string                                `json:"goal"`
	DisplayTitle                   string                                `json:"displayTitle,omitempty"`
	DisplayGoal                    string                                `json:"displayGoal,omitempty"`
	Modality                       string                                `json:"modality"`
	Mode                           string                                `json:"mode"`
	State                          State                                 `json:"state"`
	Revision                       int64                                 `json:"revision"`
	PlanRevision                   int64                                 `json:"planRevision"`
	Budget                         Budget                                `json:"budget"`
	Control                        string                                `json:"control,omitempty"`
	Reason                         string                                `json:"reason,omitempty"`
	Step                           int                                   `json:"step"`
	Result                         gateway.Result                        `json:"result"`
	CreatedAt                      time.Time                             `json:"createdAt"`
	UpdatedAt                      time.Time                             `json:"updatedAt"`
	Prompt                         PromptDefinition                      `json:"prompt"`
	SkillRef                       string                                `json:"skillRef,omitempty"`
	Size                           string                                `json:"size,omitempty"`
	ImageEdit                      *ImageEditSpec                        `json:"imageEdit,omitempty"`
	Text                           *gateway.TextInput                    `json:"text,omitempty"`
	Speech                         *gateway.SpeechInput                  `json:"speech,omitempty"`
	SpeechSegment                  *FrozenSpeechSegment                  `json:"speechSegment,omitempty"`
	SpeechAssembly                 *FrozenSpeechAssembly                 `json:"speechAssembly,omitempty"`
	Video                          *gateway.VideoInput                   `json:"video,omitempty"`
	ProductionTaskID               string                                `json:"productionTaskId,omitempty"`
	ProductionGeneration           int                                   `json:"productionGeneration,omitempty"`
	Brief                          *domain.BriefInputSnapshot            `json:"brief,omitempty"`
	TargetSnapshot                 *TargetSnapshot                       `json:"targetSnapshot,omitempty"`
	ReferenceInputs                []FrozenReferenceInput                `json:"referenceInputs,omitempty"`
	ReferenceAssetIDs              []string                              `json:"referenceAssetIds,omitempty"`
	ReferenceFence                 *ReferenceFence                       `json:"referenceFence,omitempty"`
	ImageCapabilityID              string                                `json:"imageCapabilityId,omitempty"`
	ImageProvider                  string                                `json:"imageProvider,omitempty"`
	ImageProviderModel             string                                `json:"imageProviderModel,omitempty"`
	ImageProviderConfigurationID   string                                `json:"imageProviderConfigurationId,omitempty"`
	ImageReferencePlan             *gateway.ImageReferenceProviderPlanV1 `json:"imageReferencePlan,omitempty"`
	ImageCapabilityConfigurationID string                                `json:"imageCapabilityConfigurationId,omitempty"`
	ImageCapabilityModel           string                                `json:"imageCapabilityModel,omitempty"`
	ReferenceModel                 string                                `json:"referenceModel,omitempty"`
	ReferenceConfigurationID       string                                `json:"referenceConfigurationId,omitempty"`
	ExpectedBriefDigest            string                                `json:"expectedBriefDigest,omitempty"`
}
type Input struct {
	MessageID            string     `json:"messageId"`
	RunID                string     `json:"runId"`
	Kind                 string     `json:"kind"`
	Text                 string     `json:"text,omitempty"`
	ExpectedPlanRevision int64      `json:"expectedPlanRevision"`
	Receipt              string     `json:"receipt"`
	Reason               string     `json:"reason,omitempty"`
	ReceivedAt           time.Time  `json:"receivedAt"`
	AppliedAt            *time.Time `json:"appliedAt,omitempty"`
}
type Event struct {
	ID            string          `json:"eventId"`
	Type          string          `json:"eventType"`
	SchemaVersion int             `json:"schemaVersion"`
	RunID         string          `json:"runId"`
	Seq           int64           `json:"seq"`
	OccurredAt    time.Time       `json:"occurredAt"`
	Payload       json.RawMessage `json:"payload"`
}
type Attempt struct {
	MethodConfigurationID string          `json:"-"`
	OperationID           string          `json:"operationId"`
	RunID                 string          `json:"runId"`
	Step                  int             `json:"step"`
	Status                string          `json:"status"`
	Request               gateway.Request `json:"request"`
	Result                gateway.Result  `json:"result"`
	Error                 *gateway.Error  `json:"error,omitempty"`
	Render                PromptRender    `json:"render"`
}
type StepResult struct {
	Outcome string         `json:"outcome"`
	Reason  string         `json:"reason,omitempty"`
	Result  gateway.Result `json:"result"`
	Step    int            `json:"step"`
}
type ProjectAccess func(context.Context, string, string, string) error
type ArtifactSink func(context.Context, Run, string, gateway.Artifact) (string, error)
type AssetLoader func(context.Context, Scope, string) ([]byte, error)
type RuntimeError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *RuntimeError) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }
