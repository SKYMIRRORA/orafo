package harness

import (
	"context"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

const StoryOutlineTool = "story.outline.preview"
const storyOutlineWaitingOutcome = "story_outline_review_required"

type CreateStoryOutlineRunRequest struct {
	SchemaVersion int                       `json:"schemaVersion"`
	RunID         string                    `json:"runId"`
	SessionID     string                    `json:"sessionId"`
	BranchID      string                    `json:"branchId"`
	Idea          string                    `json:"idea"`
	BriefID       string                    `json:"briefId"`
	BriefRevision int64                     `json:"briefRevision"`
	BriefDigest   string                    `json:"briefDigest"`
	Budget        domain.StoryOutlineBudget `json:"budget"`
}

func (v *CreateStoryOutlineRunRequest) UnmarshalJSON(raw []byte) error {
	type plain CreateStoryOutlineRunRequest
	return domain.DecodeTextRevisionObjectStrict(raw, (*plain)(v), []string{"schemaVersion", "runId", "sessionId", "branchId", "idea", "briefId", "briefRevision", "briefDigest", "budget"}, nil)
}
func (v CreateStoryOutlineRunRequest) input() domain.StoryOutlineInput {
	return domain.StoryOutlineInput{SchemaVersion: v.SchemaVersion, RunID: v.RunID, SessionID: v.SessionID, BranchID: v.BranchID, Idea: v.Idea, BriefID: v.BriefID, BriefRevision: v.BriefRevision, BriefDigest: v.BriefDigest, ReadReferences: []string{}, Budget: v.Budget}
}

type StoryOutlineSelectionV1 struct {
	Kind          string                       `json:"kind"`
	SchemaVersion int                          `json:"schemaVersion"`
	Scope         domain.TextRevisionIdentity  `json:"scope"`
	Request       CreateStoryOutlineRunRequest `json:"request"`
	Input         domain.StoryOutlineInput     `json:"input"`
	Brief         domain.BriefInputSnapshot    `json:"brief"`
	Digest        string                       `json:"digest"`
}

// The data adapter resolves only current Brief-owned text within this same
// transaction. It must not expand the first contract into project/media reads.
type StoryOutlineBriefLoader func(context.Context, pgx.Tx, Scope) (domain.BriefInputSnapshot, error)

type StoryOutlineProposal struct {
	Kind            string                         `json:"kind"`
	SchemaVersion   int                            `json:"schemaVersion"`
	Scope           domain.TextRevisionIdentity    `json:"scope"`
	Input           domain.StoryOutlineInput       `json:"input"`
	Proposal        domain.StoryOutlineProposal    `json:"proposal"`
	PlanRevision    int64                          `json:"planRevision"`
	OperationID     string                         `json:"operationId"`
	ToolCallID      string                         `json:"toolCallId"`
	RequestHash     string                         `json:"requestHash"`
	CreatedAt       time.Time                      `json:"createdAt"`
	Status          string                         `json:"status"`
	AppliedCommands []StoryOutlineCommandReference `json:"appliedCommands"`
}

// References aid recovery; the dedicated domain receipt remains authoritative.
type StoryOutlineCommandReference struct {
	CommandID string    `json:"commandId"`
	UndoneBy  *string   `json:"undoneBy"`
	CreatedAt time.Time `json:"createdAt"`
}

func (p StoryOutlineProposal) summary() map[string]any {
	return map[string]any{"proposalId": p.Proposal.ID, "runId": p.Proposal.RunID, "inputDigest": p.Proposal.InputDigest, "title": p.Proposal.Suggestion.Title, "sceneCount": len(p.Proposal.Suggestion.Scenes), "shotCount": len(p.Proposal.Suggestion.Shots), "requiresUserReview": true, "status": p.Status}
}
func storyOutlineIdentity(scope Scope) domain.TextRevisionIdentity {
	return domain.TextRevisionIdentity{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: scope.ActorID}
}
func (f StoryOutlineSelectionV1) validate() error {
	if f.Kind != "harness-story-outline-selection" || f.SchemaVersion != 1 || f.Scope.BranchID != f.Input.BranchID || !reflect.DeepEqual(f.Request.input(), f.Input) {
		return &RuntimeError{"STORY_OUTLINE_SCOPE_CONFLICT", "叙事原输入身份不完整"}
	}
	for _, id := range []string{f.Scope.WorkspaceID, f.Scope.ProjectID, f.Scope.BranchID, f.Scope.ActorID} {
		if !domain.ValidProjectRecipeID(id) {
			return &RuntimeError{"STORY_OUTLINE_SCOPE_CONFLICT", "叙事范围身份无效"}
		}
	}
	if _, err := domain.StoryOutlineInputDigest(f.Input); err != nil {
		return runtimeDomainError(err)
	}
	if f.Brief.BriefID != f.Input.BriefID || f.Brief.BranchID != f.Input.BranchID || f.Brief.Revision != f.Input.BriefRevision || data.BriefInputDigest(f.Brief) != f.Input.BriefDigest || len(f.Brief.References) != 0 || !f.Brief.Ready {
		return &RuntimeError{"STORY_OUTLINE_SOURCE_CONFLICT", "固定简报不匹配或包含本批未授权引用"}
	}
	digest := f.Digest
	f.Digest = ""
	if digest == "" || digest != textRevisionHash(f) {
		return &RuntimeError{"STORY_OUTLINE_SCOPE_CONFLICT", "固定叙事输入摘要不一致"}
	}
	return nil
}

func validateStoryOutlineRun(run Run) error {
	f := run.StoryOutlineSelection
	if f == nil {
		return pgx.ErrNoRows
	}
	if err := f.validate(); err != nil {
		return err
	}
	if f.Scope != storyOutlineIdentity(run.Scope) || f.Input.RunID != run.ID || f.Input.SessionID != run.SessionID || f.Input.Idea != run.Goal || Budget(f.Input.Budget) != run.Budget || run.Modality != "text" || run.Mode != "discuss" || run.Scope.AllowGeneration || len(run.Scope.ObjectIDs) != 0 || !reflect.DeepEqual(run.Scope.AllowedTools, []string{StoryOutlineTool}) || run.PlanRevision != 1 || run.TextRevisionSelection != nil || run.FrozenPrompt != nil || run.Method != nil || run.Brief != nil || len(run.ReferenceInputs) != 0 || run.SkillRef != "" {
		return &RuntimeError{"STORY_OUTLINE_SCOPE_CONFLICT", "原叙事任务身份或能力已变化"}
	}
	return nil
}
func normalizeStoryOutlineRequest(scope Scope, in CreateStoryOutlineRunRequest) error {
	if _, err := domain.StoryOutlineInputDigest(in.input()); err != nil {
		return runtimeDomainError(err)
	}
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.ActorID} {
		if !domain.ValidProjectRecipeID(id) {
			return &RuntimeError{"STORY_OUTLINE_SCOPE_CONFLICT", "叙事范围身份无效"}
		}
	}
	if scope.BranchID != "" && scope.BranchID != in.BranchID {
		return &RuntimeError{"STORY_OUTLINE_SCOPE_CONFLICT", "叙事分支与当前范围不一致"}
	}
	return Budget(in.Budget).Validate()
}
