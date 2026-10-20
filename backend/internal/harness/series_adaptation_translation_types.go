package harness

import (
	"orafo/internal/domain"
	"reflect"
)

type SeriesTranslationRequestV1 struct {
	SchemaVersion           int    `json:"schemaVersion"`
	InvocationID            string `json:"invocationId"`
	OperationID             string `json:"operationId"`
	BranchID                string `json:"branchId"`
	SessionID               string `json:"sessionId"`
	ExpectedRevision        int64  `json:"expectedRevision"`
	VariantKey              string `json:"variantKey"`
	ExpectedVariantRevision int64  `json:"expectedVariantRevision"`
	MasterDigest            string `json:"masterDigest"`
	Generation              int    `json:"generation"`
	Budget                  Budget `json:"budget"`
}

func (v SeriesTranslationRequestV1) validate(scope Scope) error {
	if v.SchemaVersion != 1 || v.BranchID != scope.BranchID || v.ExpectedRevision < 1 || v.ExpectedVariantRevision < 1 || !domain.ValidSHA256(v.MasterDigest) || v.Generation < 1 || v.Generation > 5 || v.Budget.Validate() != nil || v.Budget.MaxSteps != 1 || v.Budget.MaxImages != 0 || v.Budget.MaxAudio != 0 || v.Budget.MaxVideos != 0 || v.Budget.MaxOutputTokens < 1 || v.Budget.MaxOutputTokens > 16384 {
		return invocationError("SERIES_TRANSLATION_INVALID", "请明确原文、本版修订与一次译稿的额度")
	}
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, v.InvocationID, v.OperationID, v.SessionID, v.VariantKey} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("SERIES_TRANSLATION_INVALID", "原译稿身份不完整")
		}
	}
	return nil
}
func (v *SeriesTranslationRequestV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesTranslationRequestV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"schemaVersion", "invocationId", "operationId", "branchId", "sessionId", "expectedRevision", "variantKey", "expectedVariantRevision", "masterDigest", "generation", "budget"}, nil); e != nil {
		return e
	}
	*v = SeriesTranslationRequestV1(p)
	return nil
}

// The complete material is fixed at read-only preview. Target objects and
// session history are not additional author inputs for this operation.
type SeriesTranslationPreviewV1 struct {
	SchemaVersion   int                                `json:"schemaVersion"`
	Kind            string                             `json:"kind"`
	Scope           SkillInvocationScopeV1             `json:"scope"`
	Request         SeriesTranslationRequestV1         `json:"request"`
	SkillHash       string                             `json:"skillHash"`
	ConfigurationID string                             `json:"configurationId"`
	Goal            string                             `json:"goal"`
	SourceLanguage  string                             `json:"sourceLanguage"`
	TargetLanguage  string                             `json:"targetLanguage"`
	Source          []domain.SeriesTextUnitV1          `json:"source"`
	Protections     []domain.SeriesLiteralProtectionV1 `json:"protections"`
	Instructions    string                             `json:"instructions"`
	Render          PromptRender                       `json:"render"`
	Digest          string                             `json:"digest"`
}

func seriesTranslationDigest(v SeriesTranslationPreviewV1) string {
	v.Digest = ""
	return imageHash(marshal(v))
}
func validateSeriesTranslationPreview(v SeriesTranslationPreviewV1) error {
	scope := Scope{WorkspaceID: v.Scope.WorkspaceID, ProjectID: v.Scope.ProjectID, BranchID: v.Scope.BranchID, ActorID: v.Scope.ActorID}
	if v.Request.validate(scope) != nil || v.SchemaVersion != 1 || v.Kind != "series-translation-preview" || !domain.ValidSHA256(v.SkillHash) || v.ConfigurationID == "" || v.Goal == "" || v.SourceLanguage == "" || v.TargetLanguage == "" || v.Instructions == "" || len(v.Source) < 1 || len(v.Source) > 480 || v.Protections == nil || v.Digest != seriesTranslationDigest(v) {
		return invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿的完整预览无法核验")
	}
	render, e := compileSeriesTranslation(v)
	if e != nil || !reflect.DeepEqual(render, v.Render) {
		return invocationError("SERIES_TRANSLATION_UNVERIFIABLE", "原译稿的编译材料不一致")
	}
	return nil
}
func seriesTranslationRun(v SeriesTranslationPreviewV1) Run {
	r := v.Request
	return Run{ID: domain.SeriesAdaptationDerivedIDV1(r.OperationID, "run", "translation"), SessionID: r.SessionID,
		Scope: Scope{WorkspaceID: v.Scope.WorkspaceID, ProjectID: v.Scope.ProjectID, BranchID: v.Scope.BranchID, ActorID: v.Scope.ActorID, ObjectIDs: []string{}, AllowedTools: []string{}},
		Goal:  v.Goal, Mode: "delegate", Modality: "text", State: Queued, Revision: 1, PlanRevision: 1, Budget: r.Budget, SeriesTranslation: &v,
		ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.SeriesAdaptationProfileV1, InvocationID: r.InvocationID, OperationID: r.OperationID, ItemID: domain.SeriesAdaptationDerivedIDV1(r.InvocationID, "translation", r.VariantKey), Generation: r.Generation, SourceDigest: v.Digest}}
}
func seriesTranslationDispatch(v SeriesTranslationPreviewV1) ProductionDispatch {
	r := seriesTranslationRun(v)
	d := r.ProductionDomain
	return ProductionDispatch{TaskID: d.ItemID, RunID: r.ID, Generation: d.Generation, ExecutionKind: "creative-run", Domain: &ProductionDomainDispatchV1{SchemaVersion: 1, Kind: d.Kind, InvocationID: d.InvocationID, OperationID: d.OperationID, ItemID: d.ItemID}}
}
