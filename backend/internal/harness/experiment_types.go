package harness

import (
	"fmt"
	"github.com/google/uuid"
	"strings"
	"time"
)

// Only the server constructs this placement. Public CreateRunRequest has no
// experiment field, so an ordinary caller cannot redirect project artifacts.
type ExperimentSampleRef struct {
	ExperimentID string `json:"experimentId"`
	SampleID     string `json:"sampleId"`
}
type ExperimentCase struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Goal     string             `json:"goal"`
	Bindings map[string]Binding `json:"bindings"`
}
type ExperimentPrepare struct {
	ID                 string           `json:"id"`
	ProjectID          string           `json:"projectId"`
	BranchID           string           `json:"branchId"`
	DefinitionID       string           `json:"definitionId"`
	BaselineRevision   int64            `json:"baselineRevision"`
	CandidateRevision  int64            `json:"candidateRevision"`
	Question           string           `json:"question"`
	Rubric             string           `json:"rubric"`
	Cases              []ExperimentCase `json:"cases"`
	Repetitions        int              `json:"repetitions"`
	MaxOutputTokens    int              `json:"maxOutputTokens"`
	MaxDurationSeconds int              `json:"maxDurationSeconds"`
}
type ExperimentCasePlan struct {
	Input           ExperimentCase `json:"input"`
	CommonInputHash string         `json:"commonInputHash"`
	Baseline        PromptPreview  `json:"baseline"`
	Candidate       PromptPreview  `json:"candidate"`
}
type ExperimentPlan struct {
	ID               string               `json:"id"`
	Scope            Scope                `json:"scope"`
	Request          ExperimentPrepare    `json:"request"`
	InputHash        string               `json:"inputHash"`
	Ready            bool                 `json:"ready"`
	Cases            []ExperimentCasePlan `json:"cases"`
	Diagnostics      []PromptDiagnostic   `json:"diagnostics"`
	RequestLimit     int                  `json:"requestLimit"`
	OutputTokenLimit int                  `json:"outputTokenLimit"`
	CostStatus       string               `json:"costStatus"`
	ProviderCalls    int                  `json:"providerCalls"`
	CreatedAt        time.Time            `json:"createdAt"`
}
type ExperimentAccept struct {
	ID                      string `json:"commandId"`
	ExperimentID            string `json:"experimentId"`
	PlanID                  string `json:"planId"`
	ProjectID               string `json:"projectId"`
	ExpectedInputHash       string `json:"expectedInputHash"`
	RequestLimit            int    `json:"requestLimit"`
	OutputTokenLimit        int    `json:"outputTokenLimit"`
	UnknownCostAcknowledged bool   `json:"unknownCostAcknowledged"`
}
type ExperimentSample struct {
	ID         string `json:"id"`
	CaseID     string `json:"caseId"`
	Side       string `json:"side"`
	Repetition int    `json:"repetition"`
	RunID      string `json:"runId"`
	PreviewID  string `json:"previewId"`
	State      State  `json:"state"`
}
type PromptExperiment struct {
	ID                string             `json:"id"`
	PlanID            string             `json:"planId"`
	Scope             Scope              `json:"scope"`
	Revision          int64              `json:"revision"`
	Stopped           bool               `json:"stopped"`
	Question          string             `json:"question"`
	Rubric            string             `json:"rubric"`
	DefinitionID      string             `json:"definitionId"`
	BaselineRevision  int64              `json:"baselineRevision"`
	CandidateRevision int64              `json:"candidateRevision"`
	RequestLimit      int                `json:"requestLimit"`
	OutputTokenLimit  int                `json:"outputTokenLimit"`
	CostStatus        string             `json:"costStatus"`
	Samples           []ExperimentSample `json:"samples"`
	CreatedAt         time.Time          `json:"createdAt"`
}
type ExperimentReceipt struct {
	ID           string `json:"commandId"`
	ExperimentID string `json:"experimentId"`
	ActorID      string `json:"actorId"`
	Kind         string `json:"kind"`
	PayloadHash  string `json:"payloadHash"`
	Revision     int64  `json:"revision"`
	Status       string `json:"status"`
	ReviewID     string `json:"reviewId,omitempty"`
	OutputRef    string `json:"outputRef,omitempty"`
}
type ExperimentResult struct {
	ID        string `json:"id"`
	SampleID  string `json:"sampleId"`
	Name      string `json:"name"`
	MIME      string `json:"mimeType"`
	SHA256    string `json:"sha256"`
	SizeBytes int    `json:"sizeBytes"`
	Content   []byte `json:"-"`
	Deleted   bool   `json:"deleted"`
}

func experimentID(parent, child string) string {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte("orafo-prompt-experiment:"+parent+":"+child)).String()
}
func (in ExperimentPrepare) validate() error {
	if !promptIdentityValid(in.ID) || !promptIdentityValid(in.ProjectID) || !promptIdentityValid(in.DefinitionID) || in.BaselineRevision < 1 || in.CandidateRevision < 1 || in.BaselineRevision == in.CandidateRevision {
		return &RuntimeError{"EXPERIMENT_ID_INVALID", "选择同一模板的两个不同发布版，并保留本轮稳定身份"}
	}
	if strings.TrimSpace(in.Question) == "" || strings.TrimSpace(in.Rubric) == "" || len(in.Question) > 8192 || len(in.Rubric) > 8192 {
		return &RuntimeError{"EXPERIMENT_QUESTION_REQUIRED", "请填写本轮问题和人工比较标准，长度须在受限载荷内"}
	}
	if len(in.Cases) < 1 || len(in.Cases) > 4 || in.Repetitions < 1 || in.Repetitions > 4 {
		return &RuntimeError{"EXPERIMENT_MATRIX_INVALID", "当前每轮支持1至4组输入、每版每组1至4次，最多32次请求"}
	}
	budget := Budget{MaxSteps: 1, MaxOutputTokens: in.MaxOutputTokens, MaxDurationSeconds: in.MaxDurationSeconds}
	if e := budget.Validate(); e != nil {
		return &RuntimeError{"EXPERIMENT_BUDGET_INVALID", e.Error()}
	}
	seen := map[string]bool{}
	for i, c := range in.Cases {
		if !promptIdentityValid(c.ID) || seen[c.ID] || strings.TrimSpace(c.Name) == "" || strings.TrimSpace(c.Goal) == "" || len(c.Name) > 500 || len(c.Goal) > 12000 || len(marshal(c.Bindings)) > 65536 {
			return &RuntimeError{"EXPERIMENT_INPUT_INVALID", fmt.Sprintf("输入%d需要独立身份、名称、任务目标及有界绑定", i+1)}
		}
		seen[c.ID] = true
	}
	return nil
}
