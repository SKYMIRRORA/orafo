package domain

import (
	"encoding/json"
	"time"
)

// Each operation has its own closed input. Command type, scope and revisions
// are compiled from actual resources; callers cannot supply arbitrary commands.
type StoryMethodStructureOperationV1 struct {
	SubjectUpdate   *StoryMethodSubjectUpdateV1   `json:"subjectUpdate,omitempty"`
	SubjectRemove   *StoryMethodSubjectRemoveV1   `json:"subjectRemove,omitempty"`
	Subject         *StoryMethodSubjectV1         `json:"subject,omitempty"`
	Kind            string                        `json:"kind"`
	Save            *StoryMethodScriptSaveV1      `json:"save"`
	Requirement     *StoryMethodRequirementV1     `json:"requirement"`
	Propose         *StoryMethodShotProposeV1     `json:"propose"`
	Apply           *StoryMethodShotApplyV1       `json:"apply"`
	FirstFrame      *StoryMethodFirstFrameV1      `json:"firstFrame"`
	Direction       *StoryMethodFirstFrameV1      `json:"direction"`
	RetireReference *StoryMethodReferenceRetireV1 `json:"retireReference"`
	Adopt           *StoryMethodAdoptV1           `json:"adopt"`
	Coverage        *StoryMethodCoverageV1        `json:"coverage"`
	Editing         *StoryMethodEditingV1         `json:"editing"`
	Outline         *StoryMethodOutlineApplyV1    `json:"outline"`
}
type StoryMethodOutlineApplyV1 struct {
	Proposal StoryOutlineProposalRef `json:"proposal"`
	Draft    StoryOutlineDraft       `json:"draft"`
}
type StoryMethodReferenceRetireV1 struct {
	BindingID string `json:"bindingId"`
	Revision  int64  `json:"revision"`
	Reason    string `json:"reason"`
}
type StoryMethodAdoptV1 struct {
	ResultID string `json:"resultId"`
}
type StoryMethodCoverageV1 struct {
	ResultID string `json:"resultId"`
	LinkID   string `json:"linkId"`
	Reason   string `json:"reason"`
}
type StoryMethodFirstFrameV1 struct {
	BindingID string `json:"bindingId"`
	ResultID  string `json:"resultId"`
	Name      string `json:"name"`
}
type StoryMethodScriptSaveV1 struct {
	Blocks []ScriptBlock `json:"blocks"`
	Scenes []ScriptScene `json:"scenes"`
}
type StoryMethodRequirementV1 struct {
	ID          string `json:"id"`
	Text        string `json:"text"`
	BlockID     string `json:"blockId"`
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Disposition string `json:"disposition"`
	Reason      string `json:"reason"`
}
type StoryMethodShotProposeV1 struct {
	ID              string  `json:"id"`
	RequirementID   string  `json:"requirementId"`
	Title           string  `json:"title"`
	Description     string  `json:"description"`
	DurationSeconds float64 `json:"durationSeconds"`
}
type StoryMethodShotApplyV1 struct {
	ProposalID string `json:"proposalId"`
	Confirmed  bool   `json:"confirmed"`
}

func (v StoryMethodStructureOperationV1) Validate() error {
	count := 0
	for _, yes := range []bool{v.Save != nil, v.Requirement != nil, v.Propose != nil, v.Apply != nil, v.FirstFrame != nil, v.Adopt != nil, v.Coverage != nil, v.Direction != nil, v.RetireReference != nil, v.Editing != nil, v.Outline != nil, v.Subject != nil, v.SubjectUpdate != nil, v.SubjectRemove != nil} {
		if yes {
			count++
		}
	}
	valid := v.Kind == "script-save" && v.Save != nil || v.Kind == "requirement-upsert" && v.Requirement != nil || v.Kind == "shot-propose" && v.Propose != nil || v.Kind == "shot-apply" && v.Apply != nil || v.Kind == "reference-first-frame" && v.FirstFrame != nil
	valid = valid || v.Kind == "take-select" && v.Adopt != nil || v.Kind == "coverage-confirm" && v.Coverage != nil
	valid = valid || v.Kind == "reference-direction" && v.Direction != nil || v.Kind == "reference-retire" && v.RetireReference != nil
	valid = valid || v.Kind == "edit" && v.Editing != nil
	valid = valid || v.Kind == "outline-apply" && v.Outline != nil
	valid = valid || v.Kind == "subject-associate" && v.Subject != nil
	valid = valid || v.Kind == "subject-update" && v.SubjectUpdate != nil || v.Kind == "subject-remove" && v.SubjectRemove != nil
	if count != 1 || !valid {
		return E("story_method_action_invalid", "请选择一个完整的剧本或补镜操作")
	}
	if v.Editing != nil {
		return v.Editing.Validate()
	}
	if v.SubjectUpdate != nil {
		return v.SubjectUpdate.Validate()
	}
	if v.SubjectRemove != nil {
		return v.SubjectRemove.Validate()
	}
	if v.Subject != nil {
		return v.Subject.Validate()
	}
	return nil
}
func (v *StoryMethodStructureOperationV1) UnmarshalJSON(raw []byte) error {
	type plain StoryMethodStructureOperationV1
	var p plain
	if e := StrictFilmJSON(raw, &p, []string{"kind"}); e != nil {
		return e
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return e
	}
	for field, kind := range map[string]string{"subject": "subject-associate", "subjectUpdate": "subject-update", "subjectRemove": "subject-remove"} {
		if _, present := fields[field]; present && p.Kind != kind {
			return E("story_method_action_invalid", "不能夹带其他主体操作或空值")
		}
	}
	*v = StoryMethodStructureOperationV1(p)
	return v.Validate()
}

type StoryMethodActionIdentityV1 struct {
	SchemaVersion              int    `json:"schemaVersion"`
	InvocationID               string `json:"invocationId"`
	MessageID                  string `json:"messageId"`
	BranchID                   string `json:"branchId"`
	GroupID                    string `json:"groupId"`
	ItemID                     string `json:"itemId"`
	ExpectedInvocationRevision int64  `json:"expectedInvocationRevision"`
	ExpectedGroupRevision      int64  `json:"expectedGroupRevision"`
	ExpectedItemRevision       int64  `json:"expectedItemRevision"`
	Generation                 int    `json:"generation"`
	SourceDigest               string `json:"sourceDigest"`
}

func (v StoryMethodActionIdentityV1) Validate() error {
	for _, id := range []string{v.InvocationID, v.MessageID, v.BranchID, v.GroupID, v.ItemID} {
		if !ValidProjectRecipeID(id) {
			return E("story_method_action_invalid", "方法操作身份不完整")
		}
	}
	if v.SchemaVersion != 1 || v.ExpectedInvocationRevision < 1 || v.ExpectedGroupRevision < 1 || v.ExpectedItemRevision < 1 || v.Generation < 1 || !ValidSHA256(v.SourceDigest) {
		return E("story_method_action_invalid", "请核对原阶段、代次和来源")
	}
	return nil
}

type StoryMethodStepRequestV1 struct {
	Action    StoryMethodActionIdentityV1     `json:"action"`
	Operation StoryMethodStructureOperationV1 `json:"operation"`
}
type StoryMethodStepPlanV1 struct {
	SchemaVersion      int                          `json:"schemaVersion"`
	Kind               string                       `json:"kind"`
	Request            StoryMethodStepRequestV1     `json:"request"`
	Command            Command                      `json:"command"`
	Changes            []Change                     `json:"changes"`
	ReadResources      []FilmResourceVersionV1      `json:"readResources"`
	BeforeSource       *StoryMethodSourceSnapshotV1 `json:"beforeSource"`
	BeforeOriginal     *StoryMethodOriginalIdeaV1   `json:"beforeOriginal"`
	AfterSource        StoryMethodSourceSnapshotV1  `json:"afterSource"`
	AfterSourceDigest  string                       `json:"afterSourceDigest"`
	RequiredEditLeases []LeaseResource              `json:"requiredEditLeases"`
	Digest             string                       `json:"digest"`
}
type StoryMethodExecuteStepV1 struct {
	Plan       StoryMethodStepPlanV1 `json:"plan"`
	EditLeases []EditLeaseProof      `json:"editLeases"`
}
type StoryMethodStepReceiptV1 struct {
	SchemaVersion    int                      `json:"schemaVersion"`
	Kind             string                   `json:"kind"`
	ActionType       string                   `json:"actionType"`
	State            string                   `json:"state"`
	Scope            StoryMethodSourceScopeV1 `json:"scope"`
	MessageID        string                   `json:"messageId"`
	InvocationID     string                   `json:"invocationId"`
	Request          *StoryMethodStepPlanV1   `json:"request"`
	CanonicalRequest string                   `json:"canonicalRequest"`
	RequestHash      string                   `json:"requestHash"`
	Result           *Result                  `json:"result"`
	Code             string                   `json:"code"`
	Message          string                   `json:"message"`
	RecordedAt       *time.Time               `json:"recordedAt"`
	AppliedAt        *time.Time               `json:"appliedAt"`
}
