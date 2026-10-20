package harness

import (
	"orafo/internal/domain"
	"reflect"
	"time"
)

type ResearchMethodModelSelectionV1 struct {
	Compiler        string                               `json:"compiler,omitempty"`
	SchemaVersion   int                                  `json:"schemaVersion"`
	Material        domain.ResearchMethodModelMaterialV1 `json:"material"`
	Plan            domain.ResearchMethodInitialPlanV1   `json:"plan"`
	Working         domain.ResearchMethodWorkingStateV1  `json:"working"`
	ConfigurationID string                               `json:"configurationId"`
	TaskKey         string                               `json:"taskKey"`
	ExecutionDigest string                               `json:"executionDigest"`
	Digest          string                               `json:"digest"`
}
type ResearchMethodModelPreviewV1 struct {
	SchemaVersion int                                 `json:"schemaVersion"`
	Kind          string                              `json:"kind"`
	Scope         SkillInvocationScopeV1              `json:"scope"`
	Request       domain.ResearchMethodModelRequestV1 `json:"request"`
	RunID         string                              `json:"runId"`
	ItemID        string                              `json:"itemId"`
	Generation    int                                 `json:"generation"`
	OperationID   string                              `json:"operationId"`
	Selection     ResearchMethodModelSelectionV1      `json:"selection"`
	Render        PromptRender                        `json:"render"`
	Allocation    domain.ResearchMethodBudgetUsageV1  `json:"allocation"`
	Digest        string                              `json:"digest"`
}
type CreateResearchMethodModelV1 struct {
	Request               domain.ResearchMethodModelRequestV1 `json:"request"`
	ExpectedPreviewDigest string                              `json:"expectedPreviewDigest"`
}

func (v *CreateResearchMethodModelV1) UnmarshalJSON(raw []byte) error {
	type p CreateResearchMethodModelV1
	return domain.DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"request", "expectedPreviewDigest"}, nil)
}

type ResearchMethodModelReceiptV1 struct {
	SchemaVersion    int                           `json:"schemaVersion"`
	Kind             string                        `json:"kind"`
	State            string                        `json:"state"`
	Scope            SkillInvocationScopeV1        `json:"scope"`
	InvocationID     string                        `json:"invocationId"`
	MessageID        string                        `json:"messageId"`
	Request          *CreateResearchMethodModelV1  `json:"request,omitempty"`
	CanonicalRequest string                        `json:"canonicalRequest"`
	RequestHash      string                        `json:"requestHash"`
	Preview          *ResearchMethodModelPreviewV1 `json:"preview,omitempty"`
	Code             string                        `json:"code"`
	Message          string                        `json:"message"`
	RecordedAt       *time.Time                    `json:"recordedAt,omitempty"`
}

func researchModelKey(r domain.ResearchMethodModelRequestV1) string {
	if r.Stage == "section" {
		return "section/" + r.SectionID
	}
	return r.Stage
}
func validateResearchMethodModelRun(run Run) error {
	f, d := run.ResearchMethodModel, run.ProductionDomain
	if f == nil || d == nil {
		return invocationError("RESEARCH_MODEL_UNVERIFIABLE", "原模型提案缺少方法归属")
	}
	r := f.Material.Request
	a := r.Action
	material, e := domain.CompileResearchMethodModelMaterialV1(f.Plan, f.Working, r)
	if e != nil {
		return runtimeDomainError(e)
	}
	copy := *f
	copy.Digest = ""
	if !validResearchMethodCompiler(f.Compiler) || f.SchemaVersion != 1 || !reflect.DeepEqual(material, f.Material) || f.TaskKey != researchModelKey(r) || !domain.ValidSHA256(f.ConfigurationID) || textRevisionHash(copy) != f.Digest || f.ExecutionDigest != filmExecutionDigest(run) || d.SchemaVersion != 1 || d.Kind != domain.ResearchMethodProfileV1 || d.InvocationID != a.InvocationID || d.OperationID != domain.ResearchMethodDerivedID(a.MessageID, "operation", "model") || d.ItemID != domain.ResearchMethodDerivedID(a.InvocationID, "item", f.TaskKey) || d.Generation < 1 || d.SourceDigest != a.SourcesDigest || run.ID != domain.ResearchMethodDerivedID(a.MessageID, "run", "model") || run.SessionID != r.SessionID || run.Scope.BranchID != a.BranchID || run.Modality != "text" || run.Mode != "discuss" || run.Budget.MaxSteps != 1 || run.Budget.MaxOutputTokens != material.MaxOutputTokens || run.Budget.MaxImages != 0 || run.Budget.MaxVideos != 0 || run.Budget.MaxAudio != 0 || run.Scope.AllowGeneration || len(run.Scope.ObjectIDs) != 0 || !reflect.DeepEqual(run.Scope.AllowedTools, []string{researchMethodTool}) || run.SkillRef != "" || run.Method != nil || run.ContextPolicy != nil || run.Brief != nil || run.FrozenPrompt != nil || run.TextRevisionSelection != nil || run.StoryOutlineSelection != nil || run.FilmSelection != nil || run.CharacterMethodMedia != nil || run.StoryMethodIdea != nil || run.StoryMethodMedia != nil || run.StoryMethodSound != nil || run.NarrationMethodSound != nil || run.ProductVisualBackground != nil || run.ProtectedImageAdmissionVersion != 0 || run.Experiment != nil || run.ProductionTaskID != "" || run.Speech != nil || run.SpeechSegment != nil || run.SpeechAssembly != nil || run.Video != nil || run.ImageEdit != nil || run.Size != "" || len(run.ReferenceInputs) != 0 || run.ReferenceModel != "" || run.ReferenceConfigurationID != "" || run.ExpectedBriefDigest != "" || !reflect.DeepEqual(run.Prompt, PromptDefinition{}) {
		return invocationError("RESEARCH_MODEL_UNVERIFIABLE", "模型提案的原完整来源、目标、预算或类型无法核对")
	}
	return nil
}
