package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func readStoryOutlineAuthority(ctx context.Context, q branchQuery, scope Scope, edit bool) error {
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID} {
		if !domain.ValidProjectRecipeID(id) {
			return pgx.ErrNoRows
		}
	}
	var role, status string
	err := q.QueryRow(ctx, `SELECT m.role,p.status FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE m.workspace_id::text=$1 AND m.user_id::text=$2 AND p.id::text=$3 AND m.disabled_at IS NULL`, scope.WorkspaceID, scope.ActorID, scope.ProjectID).Scan(&role, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &RuntimeError{"AUTH_REVOKED", "当前项目访问权限已变化"}
		}
		return err
	}
	if role != "owner" && role != "editor" && role != "reviewer" && role != "viewer" {
		return &RuntimeError{"AUTH_REVOKED", "当前项目访问权限已变化"}
	}
	if edit && (status == "archived" || (role != "owner" && role != "editor")) {
		return &RuntimeError{"AUTH_REVOKED", "当前项目状态或权限不允许生成和修改"}
	}
	return validateBranch(ctx, q, scope, false)
}
func (r *Repository) CreateStoryOutlineRun(ctx context.Context, scope Scope, in CreateStoryOutlineRunRequest) (created Run, resultErr error) {
	if err := normalizeStoryOutlineRequest(scope, in); err != nil {
		return Run{}, err
	}
	scope.BranchID = in.BranchID
	if r.LoadStoryOutlineBrief == nil {
		return Run{}, &RuntimeError{"STORY_OUTLINE_UNAVAILABLE", "叙事简报读取未配置"}
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return Run{}, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "runtime-text-run:"+in.RunID); err != nil {
		return Run{}, err
	}
	if err = rejectCharacterMethodRunID(ctx, tx, in.RunID); err != nil {
		return Run{}, err
	}
	if err = rejectStoryMethodRunReuse(ctx, tx, in.RunID); err != nil {
		return Run{}, err
	}

	if err = lockTextRevisionAuthority(ctx, tx, scope); err != nil {
		return Run{}, err
	}
	old, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, in.RunID))
	if err == nil {
		if old.StoryOutlineSelection == nil || storyOutlineIdentity(old.Scope) != storyOutlineIdentity(scope) || !reflect.DeepEqual(old.StoryOutlineSelection.Request, in) {
			return Run{}, &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已绑定其他完整请求"}
		}
		if err = validateStoryOutlineRun(old); err != nil {
			return Run{}, err
		}
		return old, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Run{}, err
	}
	admission, err := scanStoryAdmission(tx.QueryRow(ctx, `SELECT `+storyAdmissionColumns+` FROM runtime_story_outline_run_admissions WHERE run_id=$1`, in.RunID))
	if err == nil {
		return Run{}, sameStoryAdmission(admission, scope, in)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Run{}, err
	}
	var occupied bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_text_revision_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_film_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_run_admissions WHERE run_id=$1)`, in.RunID).Scan(&occupied); err != nil {
		return Run{}, err
	}
	if occupied {
		return Run{}, &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已有其他永久创建记录"}
	}
	defer func() {
		if storyOutlineConfirmedRejection(resultErr) {
			resultErr = persistStoryOutlineRejection(ctx, tx, scope, in, resultErr)
		}
	}()
	brief, err := r.LoadStoryOutlineBrief(ctx, tx, scope)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Run{}, &RuntimeError{"STORY_OUTLINE_SOURCE_CONFLICT", "原简报已不存在，请保留原话并重新核对"}
		}
		return Run{}, err
	}
	if brief.BriefID != in.BriefID || brief.BranchID != in.BranchID || brief.Revision != in.BriefRevision || data.BriefInputDigest(brief) != in.BriefDigest || len(brief.References) != 0 || !brief.Ready {
		return Run{}, &RuntimeError{"STORY_OUTLINE_SOURCE_CONFLICT", "简报已变化或包含本批未授权来源；请保留原话并重新预览"}
	}
	frozen := StoryOutlineSelectionV1{Kind: "harness-story-outline-selection", SchemaVersion: 1, Scope: storyOutlineIdentity(scope), Request: in, Input: in.input(), Brief: brief}
	frozen.Digest = textRevisionHash(frozen)
	if len(marshal(frozen)) > 64000 {
		return Run{}, &RuntimeError{"STORY_OUTLINE_CONTEXT_TOO_LARGE", "固定简报与原话超过本批上下文上限；未截断来源，请缩小后新建请求"}
	}
	if err = frozen.validate(); err != nil {
		return Run{}, err
	}
	run := Run{ID: in.RunID, SessionID: in.SessionID, Scope: scope, Goal: in.Idea, Modality: "text", Mode: "discuss", Budget: Budget(in.Budget), State: Queued, Revision: 1, PlanRevision: 1, StoryOutlineSelection: &frozen}
	run.Scope.ObjectIDs = []string{}
	run.Scope.AllowedTools = []string{StoryOutlineTool}
	run.Scope.AllowGeneration = false
	if _, err = tx.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,'queued',$6)`, run.ID, scope.WorkspaceID, scope.ProjectID, scope.ActorID, run.SessionID, marshal(run)); err != nil {
		return Run{}, err
	}
	inputDigest, _ := domain.StoryOutlineInputDigest(frozen.Input)
	if err = appendEvent(ctx, tx, run.ID, "run.accepted", map[string]any{"kind": "story-outline-proposal", "inputDigest": inputDigest, "candidateOnly": true}); err != nil {
		return Run{}, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO runtime_outbox(run_id,kind) VALUES($1,'start')`, run.ID); err != nil {
		return Run{}, err
	}
	if err = tx.Commit(ctx); err != nil {
		return Run{}, err
	}
	return r.Get(ctx, run.ID)
}

const storyProposalColumns = `id::text,run_id,workspace_id::text,project_id::text,branch_id::text,actor_id::text,plan_revision,operation_id,tool_call_id,input_digest,request_hash,input,proposal,created_at`

func scanStoryProposal(row rowScanner) (StoryOutlineProposal, error) {
	p := StoryOutlineProposal{Kind: "harness-story-outline-proposal", SchemaVersion: 1, Status: "waiting_review"}
	var id, runID, inputDigest string
	var inputRaw, proposalRaw []byte
	err := row.Scan(&id, &runID, &p.Scope.WorkspaceID, &p.Scope.ProjectID, &p.Scope.BranchID, &p.Scope.ActorID, &p.PlanRevision, &p.OperationID, &p.ToolCallID, &inputDigest, &p.RequestHash, &inputRaw, &proposalRaw, &p.CreatedAt)
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(inputRaw, &p.Input); err != nil {
		return p, err
	}
	if err = json.Unmarshal(proposalRaw, &p.Proposal); err != nil {
		return p, err
	}
	digest, err := domain.StoryOutlineInputDigest(p.Input)
	if err != nil {
		return p, err
	}
	if p.Proposal.ID != id || p.Proposal.RunID != runID || p.Input.RunID != runID || digest != inputDigest || p.Proposal.InputDigest != inputDigest || p.Input.BranchID != p.Scope.BranchID || textRevisionHash(p.Proposal.Suggestion) != p.RequestHash {
		return p, &RuntimeError{"STORY_OUTLINE_UNAVAILABLE", "原提案身份或完整输入摘要不一致"}
	}
	return p, domain.ValidateStoryOutlineSuggestion(p.Proposal.Suggestion)
}
func (r *Repository) SaveStoryOutlineProposal(ctx context.Context, run Run, operation string, call gateway.ToolCall) (StoryOutlineProposal, error) {
	if call.ID == "" || len(call.ID) > 200 || strings.TrimSpace(call.ID) != call.ID || strings.ContainsAny(call.ID, "\x00\r\n") || call.Type != "function" || call.Function.Name != "story_outline_preview" {
		return StoryOutlineProposal{}, &RuntimeError{"STORY_OUTLINE_TOOL_INVALID", "需要一个完整的叙事建议工具调用"}
	}
	suggestion, err := domain.DecodeStoryOutlineSuggestion([]byte(call.Function.Arguments))
	if err != nil {
		return StoryOutlineProposal{}, &RuntimeError{"STORY_OUTLINE_TOOL_INVALID", "模型建议结构无效；原输出保留，未修改作品"}
	}
	if run.StoryOutlineSelection == nil || !run.Scope.AllowsTool(StoryOutlineTool) {
		return StoryOutlineProposal{}, &RuntimeError{"TOOL_DENIED", "Run 未授权叙事提案"}
	}
	if err = run.StoryOutlineSelection.validate(); err != nil {
		return StoryOutlineProposal{}, err
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return StoryOutlineProposal{}, err
	}
	defer tx.Rollback(ctx)
	if run.StoryMethodIdea != nil {
		// Domain execution always takes its parent before project/member and Run.
		// The ordinary proposal path retains its existing semantics.
		if err = lockProductionDomainCandidate(ctx, tx, run); err != nil {
			return StoryOutlineProposal{}, err
		}
	}
	current, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID))
	if err != nil {
		return StoryOutlineProposal{}, err
	}
	if current.StoryOutlineSelection == nil || current.StoryOutlineSelection.Digest != run.StoryOutlineSelection.Digest {
		return StoryOutlineProposal{}, &RuntimeError{"STORY_OUTLINE_SCOPE_CONFLICT", "Run 固定叙事输入不一致"}
	}
	if err = validateStoryOutlineRun(current); err != nil {
		return StoryOutlineProposal{}, err
	}
	if err = lockTextRevisionAuthority(ctx, tx, current.Scope); err != nil {
		return StoryOutlineProposal{}, err
	}
	inputDigest, _ := domain.StoryOutlineInputDigest(current.StoryOutlineSelection.Input)
	requestHash := textRevisionHash(suggestion)
	id := uuid.NewSHA1(uuid.NameSpaceURL, []byte("orafo-story-proposal-v1:"+run.ID+":"+operation+":"+call.ID)).String()
	old, err := scanStoryProposal(tx.QueryRow(ctx, `SELECT `+storyProposalColumns+` FROM runtime_story_outline_proposals WHERE run_id=$1 AND plan_revision=$2`, run.ID, run.PlanRevision))
	if err == nil {
		if old.Proposal.ID != id || old.OperationID != operation || old.ToolCallID != call.ID || old.RequestHash != requestHash {
			return old, &RuntimeError{"STORY_OUTLINE_PROPOSAL_CONFLICT", "本轮已固定另一份完整建议"}
		}
		return old, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return StoryOutlineProposal{}, err
	}
	if current.PlanRevision != run.PlanRevision {
		return StoryOutlineProposal{}, &RuntimeError{"PLAN_SUPERSEDED", "本次返回属于旧方案"}
	}
	retainPausedMethodCandidate := current.StoryMethodIdea != nil && current.Control == "pause" && !current.State.Terminal()
	if !retainPausedMethodCandidate && (current.State.Terminal() || current.Control != "" || current.State == Paused || current.State == Pausing) {
		return StoryOutlineProposal{}, &RuntimeError{"CONTROL_PENDING", "停止或暂停意图阻止新提案准入"}
	}
	var status string
	if err = tx.QueryRow(ctx, `SELECT status FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2 AND step=1`, operation, run.ID).Scan(&status); err != nil {
		return StoryOutlineProposal{}, err
	}
	if status != "dispatching" && status != "accepted_pending" {
		return StoryOutlineProposal{}, &RuntimeError{"STORY_OUTLINE_PROPOSAL_CONFLICT", "原模型步骤不可新增提案"}
	}
	proposal := domain.StoryOutlineProposal{SchemaVersion: 1, ID: id, RunID: run.ID, InputDigest: inputDigest, Suggestion: suggestion}
	p, err := scanStoryProposal(tx.QueryRow(ctx, `INSERT INTO runtime_story_outline_proposals(id,run_id,workspace_id,project_id,branch_id,actor_id,plan_revision,operation_id,tool_call_id,input_digest,request_hash,input,proposal) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13) RETURNING `+storyProposalColumns, id, run.ID, current.Scope.WorkspaceID, current.Scope.ProjectID, current.Scope.BranchID, current.Scope.ActorID, run.PlanRevision, operation, call.ID, inputDigest, requestHash, marshal(current.StoryOutlineSelection.Input), marshal(proposal)))
	if err != nil {
		return p, err
	}
	if err = appendEvent(ctx, tx, run.ID, "story_outline.proposed", p.summary()); err != nil {
		return p, err
	}
	return p, tx.Commit(ctx)
}
func storyOutlineReviewFence(ctx context.Context, q branchQuery, run Run) error {
	if run.StoryOutlineSelection == nil {
		return nil
	}
	var found bool
	if err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_story_outline_proposals WHERE run_id=$1)`, run.ID).Scan(&found); err != nil {
		return err
	}
	if found {
		return &RuntimeError{"STORY_OUTLINE_REVIEW_REQUIRED", "已有原叙事提案；普通继续不会确认写入或再次生成"}
	}
	return nil
}
