package harness

import (
	"fmt"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
)

// One original speech request, bound to this variant's human-reviewed text.
// maxAudioMilliseconds is the explicitly reserved output allowance. Unknown
// requests retain it; it is never an estimate of generated audio duration.
type SeriesSoundRequestV1 struct {
	SchemaVersion           int                    `json:"schemaVersion"`
	InvocationID            string                 `json:"invocationId"`
	OperationID             string                 `json:"operationId"`
	BranchID                string                 `json:"branchId"`
	SessionID               string                 `json:"sessionId"`
	ExpectedRevision        int64                  `json:"expectedRevision"`
	VariantKey              string                 `json:"variantKey"`
	ExpectedVariantRevision int64                  `json:"expectedVariantRevision"`
	MasterDigest            string                 `json:"masterDigest"`
	ExpectedPlanDigest      string                 `json:"expectedPlanDigest"`
	DocumentRevision        int64                  `json:"documentRevision"`
	Segment                 SpeechSegmentSelection `json:"segment"`
	ExpectedAudioDigest     string                 `json:"expectedAudioDigest"`
	Generation              int                    `json:"generation"`
	MaxAudioMilliseconds    int64                  `json:"maxAudioMilliseconds"`
	Budget                  Budget                 `json:"budget"`
}

func (v SeriesSoundRequestV1) validate(scope Scope) error {
	if v.SchemaVersion != 1 || v.BranchID != scope.BranchID || v.ExpectedRevision < 1 || v.ExpectedVariantRevision < 1 || v.DocumentRevision < 1 || v.Generation < 1 || v.Generation > 5 || v.Segment.ExpectedContentRevision < 1 || v.MaxAudioMilliseconds < 1 || v.MaxAudioMilliseconds > 500000 || !domain.ValidSHA256(v.MasterDigest) || !domain.ValidSHA256(v.ExpectedPlanDigest) || !domain.ValidSHA256(v.ExpectedAudioDigest) || v.Budget.Validate() != nil || v.Budget.MaxSteps != 1 || v.Budget.MaxAudio != 1 || v.Budget.MaxImages != 0 || v.Budget.MaxVideos != 0 || v.Budget.MaxOutputTokens != 1 {
		return invocationError("SERIES_SOUND_INVALID", "请明确本版原句、修订、声线与一次配音的独立额度")
	}
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, v.InvocationID, v.OperationID, v.SessionID, v.VariantKey, v.Segment.DocumentID, v.Segment.SegmentID, v.Segment.VoiceVersionID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("SERIES_SOUND_INVALID", "本版配音原身份不完整")
		}
	}
	if v.Segment.DocumentID != domain.SeriesSpeechDocumentIDV1(v.InvocationID, v.VariantKey) || (v.Segment.ReadingID != "" && !domain.ValidProjectRecipeID(v.Segment.ReadingID)) {
		return invocationError("SERIES_SOUND_INVALID", "请使用本版固定句稿与真实送读确认")
	}
	return nil
}
func (v *SeriesSoundRequestV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesSoundRequestV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"schemaVersion", "invocationId", "operationId", "branchId", "sessionId", "expectedRevision", "variantKey", "expectedVariantRevision", "masterDigest", "expectedPlanDigest", "documentRevision", "segment", "expectedAudioDigest", "generation", "maxAudioMilliseconds", "budget"}, nil); e != nil {
		return e
	}
	*v = SeriesSoundRequestV1(p)
	return nil
}

type SeriesSoundPreviewV1 struct {
	SchemaVersion int                    `json:"schemaVersion"`
	Kind          string                 `json:"kind"`
	Scope         SkillInvocationScopeV1 `json:"scope"`
	Request       SeriesSoundRequestV1   `json:"request"`
	SkillHash     string                 `json:"skillHash"`
	Segment       FrozenSpeechSegment    `json:"segment"`
	Digest        string                 `json:"digest"`
}

func seriesSoundDigest(v SeriesSoundPreviewV1) string { v.Digest = ""; return imageHash(marshal(v)) }
func validateSeriesSoundPreview(v SeriesSoundPreviewV1) error {
	r := v.Request
	s := Scope{WorkspaceID: v.Scope.WorkspaceID, ProjectID: v.Scope.ProjectID, BranchID: v.Scope.BranchID, ActorID: v.Scope.ActorID}
	if r.validate(s) != nil || v.SchemaVersion != 1 || v.Kind != "series-sound-preview" || !domain.ValidSHA256(v.SkillHash) || v.Digest != seriesSoundDigest(v) || !reflect.DeepEqual(v.Segment.SpeechSegmentSelection, r.Segment) || v.Segment.EntityID != domain.SeriesSpeechEntityIDV1(r.InvocationID, r.VariantKey) || v.Segment.Voice.RoleID != domain.SeriesSpeechRoleIDV1(r.InvocationID, r.VariantKey) || v.Segment.Voice.ID != r.Segment.VoiceVersionID || v.Segment.Digest != r.ExpectedAudioDigest || v.Segment.ConfigurationID == "" || v.Segment.Text == "" || domain.ValidateVoice(v.Segment.Voice) != nil {
		return invocationError("SERIES_SOUND_UNVERIFIABLE", "原句、声线与配音的完整核对资料不一致")
	}
	return nil
}
func seriesSoundRun(v SeriesSoundPreviewV1) Run {
	q := v.Request
	f := v.Segment
	text := f.Text
	if f.Reading != nil {
		text = f.SentText
	}
	return Run{ID: domain.SeriesAdaptationDerivedIDV1(q.OperationID, "run", "sound"), SessionID: q.SessionID, Scope: Scope{WorkspaceID: v.Scope.WorkspaceID, ProjectID: v.Scope.ProjectID, BranchID: v.Scope.BranchID, ActorID: v.Scope.ActorID, ObjectIDs: []string{f.EntityID}, AllowedTools: []string{}, AllowGeneration: true}, Goal: f.Text, Mode: "delegate", Modality: "speech", State: Queued, Revision: 1, PlanRevision: 1, Budget: q.Budget, Speech: &gateway.SpeechInput{Text: text, Voice: f.Voice.Voice, Language: f.Voice.Language}, SpeechSegment: &f, SeriesSound: &v, ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.SeriesAdaptationProfileV1, InvocationID: q.InvocationID, OperationID: q.OperationID, ItemID: domain.SeriesAdaptationDerivedIDV1(q.InvocationID, "speech-item", q.VariantKey+":"+q.Segment.SegmentID), Generation: q.Generation, SourceDigest: v.Digest}}
}
func seriesSoundDispatch(v SeriesSoundPreviewV1) ProductionDispatch {
	r := seriesSoundRun(v)
	d := r.ProductionDomain
	return ProductionDispatch{TaskID: d.ItemID, RunID: r.ID, Generation: d.Generation, ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: d.Kind, InvocationID: d.InvocationID, OperationID: d.OperationID, ItemID: d.ItemID}}
}
func validateSeriesSoundRun(run Run) error {
	if run.SeriesSound == nil {
		return invocationError("SERIES_SOUND_UNVERIFIABLE", "原配音缺少固定输入")
	}
	v := *run.SeriesSound
	if e := validateSeriesSoundPreview(v); e != nil {
		return e
	}
	original := seriesSoundRun(v)
	if run.ID != original.ID || run.SessionID != original.SessionID || !reflect.DeepEqual(run.Scope, original.Scope) || run.Goal != original.Goal || run.Mode != original.Mode || run.Modality != "speech" || run.Budget != original.Budget || run.PlanRevision != 1 || !reflect.DeepEqual(run.ProductionDomain, original.ProductionDomain) || !reflect.DeepEqual(run.Speech, original.Speech) || !reflect.DeepEqual(run.SpeechSegment, original.SpeechSegment) || run.Method != nil || run.SkillRef != "" || run.ContextPolicy != nil || run.FrozenPrompt != nil || run.Brief != nil || run.TextRevisionSelection != nil || run.StoryOutlineSelection != nil || run.FilmSelection != nil || run.ImageEdit != nil || run.SpeechAssembly != nil || run.SeriesTranslation != nil || run.CharacterMethodMedia != nil || run.StoryMethodIdea != nil || run.StoryMethodMedia != nil || run.StoryMethodSound != nil || run.NarrationMethodSound != nil || run.ProductVisualBackground != nil || run.Video != nil || run.Size != "" || run.ProtectedImageAdmissionVersion != 0 || run.Experiment != nil || len(run.ReferenceInputs) != 0 || run.ReferenceModel != "" || run.ReferenceConfigurationID != "" || run.ExpectedBriefDigest != "" || run.ProductionTaskID != "" || run.ProductionGeneration != 0 || !reflect.DeepEqual(run.Prompt, PromptDefinition{}) {
		return invocationError("SERIES_SOUND_UNVERIFIABLE", "原配音不能换用另一来源、范围或执行方式")
	}
	return nil
}
func compileSeriesSound(v SeriesSoundPreviewV1) (PromptRender, error) {
	if e := validateSeriesSoundPreview(v); e != nil {
		return PromptRender{}, e
	}
	r := PromptRender{Compiler: "orafo-series-speech-v1", DefinitionID: v.SkillHash, Version: 1, Messages: []gateway.Message{}, Sources: []SourceMap{{MessageIndex: 0, Source: "series-human-confirmed-sentence", Revision: v.Request.Segment.ExpectedContentRevision}}, MemoryIDs: []string{}, Excluded: []string{"project-memory", "session-history", "output-target-content"}}
	r.Messages = []gateway.Message{{Role: "user", Content: seriesSoundRun(v).Speech.Text}}
	RefreshRenderHash(&r)
	return r, nil
}
func validateSeriesSoundAttempt(run Run, a Attempt) error {
	if e := validateSeriesSoundRun(run); e != nil {
		return e
	}
	render, e := compileSeriesSound(*run.SeriesSound)
	if e != nil {
		return e
	}
	q := a.Request
	if a.Step != 1 || a.RunID != run.ID || a.OperationID != fmt.Sprintf("%s-step-%04d", run.ID, 1) || q.OperationID != a.OperationID || q.Modality != "speech" || q.Count != 1 || q.MaxOutputTokens != run.Budget.MaxOutputTokens || q.Size != "" || q.Reference != nil || q.ImageEdit != nil || q.Video != nil || len(q.Tools) != 0 || !reflect.DeepEqual(q.Speech, run.Speech) || !reflect.DeepEqual(q.Messages, render.Messages) || !reflect.DeepEqual(a.Render, render) {
		return invocationError("SERIES_SOUND_UNVERIFIABLE", "本次只授权原句与固定声线的一次配音")
	}
	return nil
}
