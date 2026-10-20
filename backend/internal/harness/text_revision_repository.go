package harness

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// Lock in the same order as business commands: project, then membership. This
// makes the source read and frozen Run a single stable business snapshot.
func lockTextRevisionAuthority(ctx context.Context, tx pgx.Tx, scope Scope) error {
	var status, role string
	if err := tx.QueryRow(ctx, `SELECT status FROM projects WHERE id::text=$1 AND workspace_id::text=$2 FOR SHARE`, scope.ProjectID, scope.WorkspaceID).Scan(&status); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return &RuntimeError{"AUTH_REVOKED", "项目不可访问"}
	}
	if status == "archived" {
		return &RuntimeError{"AUTH_REVOKED", "归档项目不能创建或处理文字提案"}
	}
	if err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id::text=$1 AND user_id::text=$2 AND disabled_at IS NULL FOR SHARE`, scope.WorkspaceID, scope.ActorID).Scan(&role); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		return &RuntimeError{"AUTH_REVOKED", "当前成员编辑权限已变化"}
	}
	if role != "owner" && role != "editor" {
		return &RuntimeError{"AUTH_REVOKED", "当前成员编辑权限已变化"}
	}
	return validateBranch(ctx, tx, scope, true)
}

func (r *Repository) CreateTextRevisionRun(ctx context.Context, scope Scope, in CreateTextRevisionRunRequest) (created Run, resultErr error) {
	in, selection, err := normalizeTextRunRequest(scope, in)
	if err != nil {
		return Run{}, err
	}
	scope.BranchID = in.BranchID
	if r.LoadTextRevisionSources == nil {
		return Run{}, &RuntimeError{"TEXT_REVISION_UNAVAILABLE", "文字来源读取未配置"}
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
		if old.TextRevisionSelection == nil || old.Scope.WorkspaceID != scope.WorkspaceID || old.Scope.ActorID != scope.ActorID || old.Scope.ProjectID != scope.ProjectID || old.Scope.BranchID != scope.BranchID || !reflect.DeepEqual(old.TextRevisionSelection.Request, in) {
			return Run{}, &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已绑定其他完整请求"}
		}
		if err = old.TextRevisionSelection.validate(); err != nil {
			return Run{}, err
		}
		return old, tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Run{}, err
	}
	admission, err := scanTextRunAdmission(tx.QueryRow(ctx, `SELECT `+textRunAdmissionColumns+` FROM runtime_text_revision_run_admissions WHERE run_id=$1`, in.RunID))
	if err == nil {
		return Run{}, checkTextRunAdmission(admission, scope, in)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Run{}, err
	}
	defer func() {
		if textRunConfirmedRejection(resultErr) {
			resultErr = persistTextRunRejection(ctx, tx, scope, in, resultErr)
		}
	}()
	var storyOccupied bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_story_outline_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_film_run_admissions WHERE run_id=$1 UNION ALL SELECT 1 FROM runtime_run_admissions WHERE run_id=$1)`, in.RunID).Scan(&storyOccupied); err != nil {
		return Run{}, err
	}
	if storyOccupied {
		return Run{}, &RuntimeError{"IDEMPOTENCY_CONFLICT", "Run 身份已有叙事创建记录"}
	}
	sources, speech, owners, err := r.LoadTextRevisionSources(ctx, tx, selection)
	if err != nil {
		var sourceError *domain.Error
		if errors.Is(err, pgx.ErrNoRows) || (errors.As(err, &sourceError) && (sourceError.Code == "not_found" || sourceError.Code == "scope_mismatch" || sourceError.Code == "invalid_argument")) {
			return Run{}, &RuntimeError{"TEXT_REVISION_SOURCE_CONFLICT", "原选择来源已不存在、变更或不再适用；请重新明确选择"}
		}
		return Run{}, runtimeDomainError(err)
	}
	byTarget := map[domain.TextRevisionTarget]domain.TextRevisionSource{}
	for _, s := range sources {
		if _, ok := byTarget[s.Target]; ok {
			return Run{}, &RuntimeError{"TEXT_REVISION_SOURCE_CONFLICT", "来源目标重复"}
		}
		byTarget[s.Target] = s
	}
	frozen := TextRevisionSelectionV1{Kind: "harness-text-selection", SchemaVersion: 1, Scope: selection, Request: in, Sources: []domain.TextRevisionSource{}, SpeechSources: []domain.TextRevisionSpeechSource{}, SpeechOwners: owners}
	for _, want := range in.Selection.Targets {
		source, ok := byTarget[want.Target]
		if !ok || source.Revision != want.ExpectedRevision || domain.ScriptHash(source.Text) != want.BeforeSHA256 {
			return Run{}, &RuntimeError{"TEXT_REVISION_SOURCE_CONFLICT", "文字来源已变化，请重新选择"}
		}
		if err = domain.ValidateTextRevisionSelectionSource(source, selection); err != nil {
			return Run{}, runtimeDomainError(err)
		}
		frozen.Sources = append(frozen.Sources, source)
	}
	for _, want := range in.Selection.SpeechSegments {
		found := false
		for _, source := range speech {
			if source.Target == want.SpeechRevisionTarget {
				if found || source.Scope != selection.TextRevisionIdentity || source.Revision != want.ExpectedRevision || source.LinkProofSHA256 == "" || len(source.LinkedTargets) == 0 {
					return Run{}, &RuntimeError{"TEXT_REVISION_SOURCE_CONFLICT", "配音关联已变化"}
				}
				found = true
				frozen.SpeechSources = append(frozen.SpeechSources, source)
			}
		}
		if !found {
			return Run{}, &RuntimeError{"TEXT_REVISION_SOURCE_CONFLICT", "配音没有可核对的固定关联"}
		}
	}
	for _, source := range frozen.SpeechSources {
		found := false
		for _, owner := range owners {
			if owner.DocumentID == source.Target.DocumentID && textRevisionUUID(owner.OwnerEntityID) && owner.Label != "" {
				found = true
			}
		}
		if !found {
			return Run{}, &RuntimeError{"TEXT_REVISION_SOURCE_CONFLICT", "固定配音所属对象缺失"}
		}
	}
	frozen.Digest = textRevisionHash(frozen)
	run := Run{ID: in.RunID, SessionID: in.SessionID, Scope: scope, Goal: in.Goal, Modality: "text", Mode: "discuss", Budget: in.Budget, State: Queued, Revision: 1, PlanRevision: 1, TextRevisionSelection: &frozen}
	run.Scope.ObjectIDs = []string{}
	run.Scope.AllowedTools = []string{TextRevisionTool}
	run.Scope.AllowGeneration = false
	if len(marshal(frozen)) > 90000 {
		return Run{}, &RuntimeError{"CONTEXT_TOO_LARGE", "固定来源超过当前上下文上限，请减少选择；未截断任何目标"}
	}
	_, err = tx.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,$5,'queued',$6)`, run.ID, scope.WorkspaceID, scope.ProjectID, scope.ActorID, run.SessionID, marshal(run))
	if err != nil {
		return Run{}, err
	}
	if err = appendEvent(ctx, tx, run.ID, "run.accepted", map[string]any{"kind": "text-revision-proposal", "selectionDigest": frozen.Digest, "targetCount": len(frozen.Sources), "candidateOnly": true}); err != nil {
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

const textProposalColumns = `id,run_id,plan_revision,operation_id,tool_call_id,selection_digest,request_hash,preview,proposed_command,created_at,bound_at,bound_by::text`

func scanTextProposal(row rowScanner) (TextRevisionProposal, error) {
	p := TextRevisionProposal{Kind: "harness-text-revision-proposal", SchemaVersion: 1, Status: "waiting_review"}
	var raw, commandRaw []byte
	p.Binding.State = "unbound"
	err := row.Scan(&p.ID, &p.RunID, &p.PlanRevision, &p.OperationID, &p.ToolCallID, &p.SelectionDigest, &p.RequestHash, &raw, &commandRaw, &p.CreatedAt, &p.Binding.BoundAt, &p.Binding.BoundBy)
	if err != nil {
		return p, err
	}
	if err = json.Unmarshal(raw, &p.Preview); err != nil {
		return p, err
	}
	p.ProposedCommand, err = domain.DecodeTextRevisionCommand(commandRaw)
	if p.Binding.BoundAt != nil && p.Binding.BoundBy != nil {
		p.Binding.State = "bound"
		p.Binding.CommandID = &p.ProposedCommand.CommandID
	}
	return p, err
}
func textProposalState(p TextRevisionProposal, run Run) TextRevisionProposal {
	if run.TextRevisionSelection != nil {
		p.FrozenSelection = textRevisionSelectionView(*run.TextRevisionSelection)
	}
	if run.State == Cancelled || run.Control == "cancel" {
		p.Status = "cancelled"
	} else if p.PlanRevision != run.PlanRevision {
		p.Status = "superseded"
	}
	return p
}
func (r *Repository) TextRevisionProposal(ctx context.Context, run Run, id string) (TextRevisionProposal, error) {
	if !textRevisionUUID(id) || run.TextRevisionSelection == nil {
		return TextRevisionProposal{}, pgx.ErrNoRows
	}
	p, err := scanTextProposal(r.Pool.QueryRow(ctx, `SELECT `+textProposalColumns+` FROM runtime_text_revision_proposals WHERE id=$1 AND run_id=$2`, id, run.ID))
	if err != nil {
		return p, err
	}
	if p.SelectionDigest != run.TextRevisionSelection.Digest {
		return p, &RuntimeError{"TEXT_REVISION_PROPOSAL_CONFLICT", "提案固定选择不一致"}
	}
	return textProposalState(p, run), nil
}
func (r *Repository) TextRevisionProposals(ctx context.Context, run Run) ([]TextRevisionProposalSummary, error) {
	rows, err := r.Pool.Query(ctx, `SELECT `+textProposalColumns+` FROM runtime_text_revision_proposals WHERE run_id=$1 ORDER BY plan_revision LIMIT 33`, run.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TextRevisionProposalSummary{}
	for rows.Next() {
		p, e := scanTextProposal(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, textProposalState(p, run).summary())
	}
	if len(out) > 32 {
		return nil, &RuntimeError{"TEXT_REVISION_RESPONSE_TOO_LARGE", "提案数量超出读取上限"}
	}
	return out, rows.Err()
}
func pendingTextRevisionProposal(ctx context.Context, q branchQuery, run Run) (bool, error) {
	if run.TextRevisionSelection == nil {
		return false, nil
	}
	var found bool
	err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_text_revision_proposals WHERE run_id=$1 AND plan_revision=$2 AND resolution IS NULL)`, run.ID, run.PlanRevision).Scan(&found)
	return found, err
}
func textRevisionReviewFence(ctx context.Context, q branchQuery, run Run) error {
	pending, err := pendingTextRevisionProposal(ctx, q, run)
	if err != nil {
		return err
	}
	if pending {
		return &RuntimeError{"TEXT_REVISION_REVIEW_REQUIRED", "已有固定提案等待人工处理，普通继续或补充输入不能确认修改"}
	}
	return nil
}

func (r *Repository) SaveTextRevisionProposal(ctx context.Context, run Run, operation string, call gateway.ToolCall) (TextRevisionProposal, error) {
	var request domain.TextRevisionRequestV1
	if call.ID == "" || len(call.ID) > 200 || strings.TrimSpace(call.ID) != call.ID || strings.ContainsAny(call.ID, "\x00\r\n") || call.Type != "function" || call.Function.Name != "text_revision_preview" || len(call.Function.Arguments) > 2<<20 {
		return TextRevisionProposal{}, &RuntimeError{"TOOL_SCHEMA_INVALID", "需要完整规范的文字提案工具调用"}
	}
	if err := json.Unmarshal([]byte(call.Function.Arguments), &request); err != nil {
		return TextRevisionProposal{}, textRevisionDecodeError(err)
	}
	if run.TextRevisionSelection == nil || !run.Scope.AllowsTool(TextRevisionTool) {
		return TextRevisionProposal{}, &RuntimeError{"TOOL_DENIED", "Run 未授权文字提案"}
	}
	if err := validateTextProposalRequest(*run.TextRevisionSelection, request); err != nil {
		return TextRevisionProposal{}, err
	}
	// Normalize only set order. Content, proposal ID and all semantic fields remain bound.
	sort.Slice(request.Changes, func(i, j int) bool {
		return textRevisionTargetKey(request.Changes[i].Target) < textRevisionTargetKey(request.Changes[j].Target)
	})
	sort.Slice(request.SpeechMarks, func(i, j int) bool {
		return request.SpeechMarks[i].DocumentID+request.SpeechMarks[i].SegmentID < request.SpeechMarks[j].DocumentID+request.SpeechMarks[j].SegmentID
	})
	hash := textRevisionHash(request)
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return TextRevisionProposal{}, err
	}
	defer tx.Rollback(ctx)
	current, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID))
	if err != nil {
		return TextRevisionProposal{}, err
	}
	if current.TextRevisionSelection == nil || current.TextRevisionSelection.Digest != run.TextRevisionSelection.Digest {
		return TextRevisionProposal{}, &RuntimeError{"TEXT_REVISION_SCOPE_CONFLICT", "Run 固定选择不一致"}
	}
	if err = lockTextRevisionAuthority(ctx, tx, current.Scope); err != nil {
		return TextRevisionProposal{}, err
	}
	old, err := scanTextProposal(tx.QueryRow(ctx, `SELECT `+textProposalColumns+` FROM runtime_text_revision_proposals WHERE run_id=$1 AND plan_revision=$2`, run.ID, run.PlanRevision))
	if err == nil {
		if old.ID != request.ProposalID || old.OperationID != operation || old.ToolCallID != call.ID || old.RequestHash != hash {
			return old, &RuntimeError{"TEXT_REVISION_PROPOSAL_CONFLICT", "本轮已经固定另一份提案"}
		}
		return textProposalState(old, current), tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return TextRevisionProposal{}, err
	}
	if current.PlanRevision != run.PlanRevision {
		return TextRevisionProposal{}, &RuntimeError{"PLAN_SUPERSEDED", "本次返回属于旧方案"}
	}
	if current.State.Terminal() || current.Control != "" || current.State == Paused || current.State == Pausing {
		return TextRevisionProposal{}, &RuntimeError{"CONTROL_PENDING", "停止或暂停意图阻止新提案准入"}
	}
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM runtime_attempts WHERE operation_id=$1 AND run_id=$2`, operation, run.ID).Scan(&status)
	if err != nil {
		return TextRevisionProposal{}, err
	}
	if status != "dispatching" && status != "accepted_pending" {
		return TextRevisionProposal{}, &RuntimeError{"TEXT_REVISION_PROPOSAL_CONFLICT", "原模型步骤不可新增提案"}
	}
	if r.PreviewTextRevision == nil {
		return TextRevisionProposal{}, &RuntimeError{"TEXT_REVISION_UNAVAILABLE", "文字预览未配置"}
	}
	preview, err := r.PreviewTextRevision(ctx, current.Scope, request)
	if err != nil {
		// The legacy read path conflates its final membership SQL failure with
		// forbidden. Our transaction already holds confirmed project/member locks;
		// do not seal an uncertain read failure as a successful denied Attempt.
		var permission *domain.Error
		if errors.As(err, &permission) && permission.Code == "forbidden" {
			return TextRevisionProposal{}, &RuntimeError{"TEXT_REVISION_UNAVAILABLE", "来源预览权限复核暂不可确认；保留原模型步骤"}
		}
		return TextRevisionProposal{}, runtimeDomainError(err)
	}
	if preview.Plan.ProposalID != request.ProposalID || !reflect.DeepEqual(preview.Plan.Scope, current.TextRevisionSelection.Scope) {
		return TextRevisionProposal{}, &RuntimeError{"TEXT_REVISION_SCOPE_CONFLICT", "领域预览没有返回原固定范围"}
	}
	if len(marshal(preview)) > 4<<20 {
		return TextRevisionProposal{}, &RuntimeError{"TEXT_REVISION_RESPONSE_TOO_LARGE", "完整预览超出存储上限；未保存部分提案"}
	}
	proposed := domain.Command{CommandID: uuid.NewString(), Type: "content.revision.apply", SchemaVersion: 1, WorkspaceID: current.Scope.WorkspaceID, ProjectID: current.Scope.ProjectID, BranchID: current.Scope.BranchID, Actor: domain.Actor{Kind: "user", ID: current.Scope.ActorID}, Scope: preview.CommandScope, ExpectedRevisions: preview.ExpectedRevisions, Payload: marshal(map[string]any{"plan": preview.Plan}), CorrelationID: uuid.NewString(), CausationID: request.ProposalID}
	p, err := scanTextProposal(tx.QueryRow(ctx, `INSERT INTO runtime_text_revision_proposals(id,run_id,plan_revision,operation_id,tool_call_id,selection_digest,request_hash,preview,proposed_command) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING `+textProposalColumns, request.ProposalID, run.ID, run.PlanRevision, operation, call.ID, current.TextRevisionSelection.Digest, hash, marshal(preview), marshal(proposed)))
	if err != nil {
		var collision *pgconn.PgError
		if errors.As(err, &collision) && collision.Code == "23505" && collision.ConstraintName == "runtime_text_revision_proposals_pkey" {
			return p, &RuntimeError{"TEXT_REVISION_PROPOSAL_CONFLICT", "提案身份已被占用；未覆盖任何原提案"}
		}
		return p, err
	}
	// Preview is repeated inside the proposed semantic command. Bound the whole
	// public object before committing, not just one of its constituent copies.
	if len(marshal(textProposalState(p, current))) > 4<<20 {
		return p, &RuntimeError{"TEXT_REVISION_RESPONSE_TOO_LARGE", "完整提案与原命令超过返回上限；未保存不可核验的部分提案"}
	}
	if err = appendEvent(ctx, tx, run.ID, "text_revision.proposed", p.summary()); err != nil {
		return p, err
	}
	return textProposalState(p, current), tx.Commit(ctx)
}
