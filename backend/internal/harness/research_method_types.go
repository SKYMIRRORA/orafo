package harness

import (
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"time"
)

var researchMethodCapabilities = []string{"text.generate"}
var researchMethodOutputs = []string{"fixed-selected-sources", "reviewed-claims", "reviewed-outline", "saved-reviewed-article", "reviewed-script-translations", "fixed-evidence-package"}

func validateResearchDomainMethod(s Skill, caps []gateway.Capability) MethodValidation {
	out := MethodValidation{Valid: true, Checks: []ValidationCheck{}, MissingCapabilities: []string{}, Verification: "deterministic_domain_contract_only"}
	check := func(name string, ok bool, msg string) {
		out.Checks = append(out.Checks, ValidationCheck{name, ok, msg})
		out.Valid = out.Valid && ok
	}
	check("exclusive-research-domain", s.Execution == nil && s.DomainExecution != nil && s.DomainExecution.Kind == "research-writing" && s.DomainExecution.Research != nil && s.DomainExecution.Validate() == nil, "资料写作需完整六阶段原领域合同")
	check("fixed-method-identity", s.ID != "" && s.Title != "" && semver.MatchString(s.Version), "需要明确方法名称与固定版本")
	check("source-and-human-boundaries", strings.TrimSpace(s.Description) != "" && strings.TrimSpace(s.Instructions) != "" && len(s.WhenNotToUse) > 0, "需说明实际来源、人工核对和不适用范围")
	check("typed-research-input", len(s.RequiredInputs) == 0 && len(s.Inputs) == 0, "资料、论断与预算使用专用类型化输入")
	check("bounded-research-actions", len(s.Tools) == 0 && len(s.Steps) == 0, "只走已实现的专门受审动作，不授予任意命令")
	check("research-output-contract", reflect.DeepEqual(s.Outputs, researchMethodOutputs), "输出包括原资料、已审论断与文稿、固定证据包")
	check("research-text-capability", reflect.DeepEqual(s.Capabilities, researchMethodCapabilities), "模型可用能力仅本次文字提案；手工阶段可授权零模型次数")
	for _, id := range s.Capabilities {
		available := false
		for _, cap := range caps {
			available = available || cap.ID == id && cap.Available
		}
		if !available {
			out.MissingCapabilities = append(out.MissingCapabilities, id)
		}
	}
	return out
}

type ResearchMethodInvocationRequestV1 struct {
	SchemaVersion   int                          `json:"schemaVersion"`
	InvocationID    string                       `json:"invocationId"`
	BranchID        string                       `json:"branchId"`
	SkillRef        string                       `json:"skillRef"`
	MethodSelection MethodSelection              `json:"methodSelection"`
	Input           domain.ResearchMethodInputV1 `json:"input"`
}

func (v ResearchMethodInvocationRequestV1) validate(scope Scope) error {
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.ActorID, scope.BranchID, v.InvocationID, v.MethodSelection.InstallID, v.MethodSelection.DependencyLockID} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("RESEARCH_METHOD_INVALID", "原方法、项目与作者身份不完整")
		}
	}
	if v.SchemaVersion != 1 || v.BranchID != scope.BranchID || v.SkillRef == "" || v.MethodSelection.ExpectedRevision < 1 {
		return invocationError("RESEARCH_METHOD_INVALID", "需固定当前方法版本与安装修订")
	}
	return runtimeDomainError(v.Input.Validate())
}
func (v *ResearchMethodInvocationRequestV1) UnmarshalJSON(raw []byte) error {
	type p ResearchMethodInvocationRequestV1
	return domain.DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"schemaVersion", "invocationId", "branchId", "skillRef", "methodSelection", "input"}, nil)
}

type CreateResearchMethodInvocationV1 struct {
	Request            ResearchMethodInvocationRequestV1 `json:"request"`
	ExpectedPlanDigest string                            `json:"expectedPlanDigest"`
}

func (v *CreateResearchMethodInvocationV1) UnmarshalJSON(raw []byte) error {
	type p CreateResearchMethodInvocationV1
	return domain.DecodeTextRevisionObjectStrict(raw, (*p)(v), []string{"request", "expectedPlanDigest"}, nil)
}

type ResearchMethodPreviewV1 struct {
	SchemaVersion  int                                  `json:"schemaVersion"`
	Kind           string                               `json:"kind"`
	Scope          SkillInvocationScopeV1               `json:"scope"`
	Request        ResearchMethodInvocationRequestV1    `json:"request"`
	DependencyLock MethodDependencyLock                 `json:"dependencyLock"`
	Sources        domain.ResearchMethodSourcePreviewV1 `json:"sources"`
	Plan           domain.ResearchMethodInitialPlanV1   `json:"plan"`
	PlanDigest     string                               `json:"planDigest"`
}
type ResearchMethodAdmissionV1 struct {
	SchemaVersion    int                               `json:"schemaVersion"`
	Kind             string                            `json:"kind"`
	State            string                            `json:"state"`
	InvocationID     string                            `json:"invocationId"`
	Scope            SkillInvocationScopeV1            `json:"scope"`
	Request          *CreateResearchMethodInvocationV1 `json:"request,omitempty"`
	CanonicalRequest string                            `json:"canonicalRequest"`
	RequestHash      string                            `json:"requestHash"`
	Preview          *ResearchMethodPreviewV1          `json:"preview,omitempty"`
	Code             string                            `json:"code"`
	Message          string                            `json:"message"`
	RecordedAt       *time.Time                        `json:"recordedAt,omitempty"`
}
