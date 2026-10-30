package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"reflect"
	"strings"
	"unicode/utf8"
)

func personalID(s string) bool {
	id, e := uuid.Parse(s)
	return e == nil && id != uuid.Nil && id.String() == s
}
func personalText(s string, max int) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= max
}
func personalAuthority(ctx context.Context, q branchQuery, scope Scope, write bool) error {
	var role string
	e := q.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id::text=$1 AND user_id::text=$2 AND disabled_at IS NULL FOR SHARE`, scope.WorkspaceID, scope.ActorID).Scan(&role)
	if e != nil {
		if errors.Is(e, pgx.ErrNoRows) {
			return personalError("AUTH_REVOKED", "当前个人智能体权限已失效")
		}
		return e
	}
	if write && role != "owner" && role != "editor" {
		return personalError("AUTH_REVOKED", "当前身份不能运行个人智能体")
	}
	return nil
}
func scanPersonalConversation(row rowScanner) (v PersonalConversation, e error) {
	var sourceID, throughTurn, digest string
	var throughSeq int64
	e = row.Scan(&v.ID, &v.Title, &v.Revision, &v.CreatedAt, &v.UpdatedAt, &v.PersonaID, &sourceID, &throughTurn, &throughSeq, &digest)
	if e != nil {
		return
	}
	if sourceID != "" {
		v.SourceConversationID = sourceID
		v.ForkThroughTurnID = throughTurn
		v.ForkThroughSeq = throughSeq
		v.ForkSourceDigest = digest
	}
	return
}

const personalConversationColumns = `id,title,revision,created_at,updated_at,persona_id,COALESCE(source_conversation_id,''),COALESCE(fork_through_turn_id,''),COALESCE(fork_through_seq,0),COALESCE(fork_source_digest,'')`
const personalConversationProjection = `id,CASE WHEN title='新对话' THEN COALESCE((SELECT left(t.text,30) FROM personal_agent_turns t WHERE t.conversation_id=personal_agent_conversations.id ORDER BY t.created_at,t.id LIMIT 1),title) ELSE title END,revision,created_at,updated_at,persona_id,COALESCE(source_conversation_id,''),COALESCE(fork_through_turn_id,''),COALESCE(fork_through_seq,0),COALESCE(fork_source_digest,'')`

func (r *Repository) PersonalConversation(ctx context.Context, scope Scope, id string) (PersonalConversation, error) {
	if e := personalAuthority(ctx, r.Pool, scope, false); e != nil {
		return PersonalConversation{}, e
	}
	return scanPersonalConversation(r.Pool.QueryRow(ctx, `SELECT `+personalConversationProjection+` FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 AND deleted=false`, id, scope.WorkspaceID, scope.ActorID))
}

// PersonalConversations returns at most 100 newest rows without a cursor.
// Prefer PersonalConversationsPage for product history lists (R-1021-16).
func (r *Repository) PersonalConversations(ctx context.Context, scope Scope) ([]PersonalConversation, error) {
	if e := personalAuthority(ctx, r.Pool, scope, false); e != nil {
		return nil, e
	}
	rows, e := r.Pool.Query(ctx, `SELECT `+personalConversationProjection+` FROM personal_agent_conversations WHERE workspace_id=$1 AND actor_id=$2 AND persona_id='' AND deleted=false ORDER BY updated_at DESC,id LIMIT 100`, scope.WorkspaceID, scope.ActorID)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []PersonalConversation{}
	for rows.Next() {
		v, e := scanPersonalConversation(rows)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
func (r *Repository) CreatePersonalConversation(ctx context.Context, scope Scope, id, title string, personaIDs ...string) (PersonalConversation, bool, error) {
	persona := ""
	if len(personaIDs) == 1 {
		persona = personaIDs[0]
	}
	if !personalID(id) || !personalText(title, 100) || len(personaIDs) > 1 || persona != "" && !memberPersonaValid(persona) {
		return PersonalConversation{}, false, personalError("PERSONAL_INPUT_INVALID", "请提供有效对话身份与不超过100字的名称")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return PersonalConversation{}, false, e
	}
	defer tx.Rollback(ctx)
	if e = personalAuthority(ctx, tx, scope, true); e != nil {
		return PersonalConversation{}, false, e
	}
	tag, e := tx.Exec(ctx, `INSERT INTO personal_agent_conversations(id,workspace_id,actor_id,title,persona_id) VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, id, scope.WorkspaceID, scope.ActorID, title, persona)
	if e != nil {
		return PersonalConversation{}, false, e
	}
	v, e := scanPersonalConversation(tx.QueryRow(ctx, `SELECT `+personalConversationColumns+` FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3`, id, scope.WorkspaceID, scope.ActorID))
	if e != nil {
		return v, false, e
	}
	if v.Title != title || !sameMemberPersona(v, personaIDs) {
		return v, false, personalError("IDEMPOTENCY_CONFLICT", "原对话身份已用于另一名称")
	}
	return v, tag.RowsAffected() == 1, tx.Commit(ctx)
}
func (r *Repository) CreatePersonalTurn(ctx context.Context, scope Scope, conversation string, in PersonalMessageRequest) (Run, bool, error) {
	if !personalID(in.ID) || !personalID(in.RunID) || !personalText(in.Text, 4000) || (in.ProjectID != "" && !personalID(in.ProjectID)) || (in.BranchID != "" && !personalID(in.BranchID)) || (in.TargetObjectID != "" && !personalID(in.TargetObjectID)) {
		return Run{}, false, personalError("PERSONAL_INPUT_INVALID", "请求身份、内容或项目范围无效")
	}
	if in.ProjectID == "" && (in.BranchID != "" || in.TargetObjectID != "") {
		return Run{}, false, personalError("PERSONAL_SCOPE_INVALID", "分支和目标必须属于明确项目")
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return Run{}, false, e
	}
	defer tx.Rollback(ctx)
	if e = personalAuthority(ctx, tx, scope, true); e != nil {
		return Run{}, false, e
	}
	var found, persona string
	var deleted bool
	if e = tx.QueryRow(ctx, `SELECT id,persona_id,deleted FROM personal_agent_conversations WHERE id=$1 AND workspace_id=$2 AND actor_id=$3 FOR UPDATE`, conversation, scope.WorkspaceID, scope.ActorID).Scan(&found, &persona, &deleted); e != nil {
		return Run{}, false, e
	}
	var original []byte
	var originalRun string
	e = tx.QueryRow(ctx, `SELECT request,run_id FROM personal_agent_turns WHERE id=$1 AND conversation_id=$2`, in.ID, conversation).Scan(&original, &originalRun)
	if e == nil {
		var old PersonalMessageRequest
		_ = json.Unmarshal(original, &old)
		if !reflect.DeepEqual(old, in) {
			return Run{}, false, personalError("IDEMPOTENCY_CONFLICT", "原消息身份已用于另一请求")
		}
		run, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1`, originalRun))
		return run, false, e
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return Run{}, false, e
	}
	if deleted {
		return Run{}, false, personalConversationDeletedErr()
	}
	var busy bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM personal_agent_turns t JOIN runtime_runs r ON r.id=t.run_id WHERE t.conversation_id=$1 AND r.state NOT IN('succeeded','failed','cancelled'))`, conversation).Scan(&busy); e != nil {
		return Run{}, false, e
	}
	if busy {
		return Run{}, false, personalError("PERSONAL_CONVERSATION_BUSY", "这段对话还有未结束的请求，请先继续或停止原运行")
	}
	binding := &PersonalAgentBindingV1{SchemaVersion: 1, LoopPolicyVersion: 1, ConversationID: conversation, MessageID: in.ID, UseMemories: in.UseMemories == nil || *in.UseMemories, MemoryRevisions: map[string]int64{}, ProjectID: in.ProjectID, BranchID: in.BranchID, TargetObjectID: in.TargetObjectID}
	var memberPolicy creativeteam.ConversationPolicy
	if persona != "" {
		if in.UseMemories != nil && *in.UseMemories {
			return Run{}, false, personalError("PERSONAL_SCOPE_INVALID", "成员对话不读取小拍个人资料和记忆")
		}
		binding.UseMemories = false
		binding.MemberPersonaID = persona
		team, err := data.ResolveCreativeTeamRuntimeTx(ctx, tx, scope.WorkspaceID, persona, "professional."+persona)
		if err != nil {
			return Run{}, false, runtimeDomainError(err)
		}
		binding.MemberDefinition = &team
		memberPolicy = creativeteam.EffectiveConversationPolicy(*team.Definition)
	}
	if in.ProjectID != "" {
		var projectBranch string
		if e = tx.QueryRow(ctx, `SELECT branch_id::text FROM projects WHERE id::text=$1 AND workspace_id::text=$2 FOR SHARE`, in.ProjectID, scope.WorkspaceID).Scan(&projectBranch); e != nil {
			return Run{}, false, e
		}
		if binding.BranchID == "" {
			binding.BranchID = projectBranch
		}
		if e = validateBranch(ctx, tx, Scope{WorkspaceID: scope.WorkspaceID, ProjectID: in.ProjectID, BranchID: binding.BranchID}, true); e != nil {
			return Run{}, false, e
		}
		if in.TargetObjectID != "" {
			if e = tx.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id::text=$1 AND project_id::text=$2 AND branch_id::text=$3 AND workspace_id::text=$4 FOR SHARE`, in.TargetObjectID, in.ProjectID, binding.BranchID, scope.WorkspaceID).Scan(&binding.TargetRevision); e != nil {
				return Run{}, false, e
			}
		}
	}
	if binding.UseMemories {
		material, e := (&data.Store{Pool: r.Pool}).PersonalAgentContextTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, binding.ProjectID, nil)
		if e != nil {
			return Run{}, false, runtimeDomainError(e)
		}
		binding.ProfileRevision = material.Profile.Revision
		for _, m := range material.Memories {
			binding.MemoryRevisions[m.ID] = m.Revision
		}
		binding.MemoryEpoch = material.MemoryEpoch
	}
	scope.ProjectID = ""
	scope.BranchID = ""
	scope.ObjectIDs = []string{}
	scope.AllowGeneration = false
	scope.AllowedTools = []string{"project_list", "current_project_read", "current_objects_list", "current_object_read", "conversation_history_read", "current_runs_read", "image_propose"}
	if binding.ProjectID != "" {
		scope.AllowedTools = append(scope.AllowedTools, "sandbox_report_read")
	}
	if binding.ProjectID != "" && sandboxInspectIntent(in.Text) {
		scope.AllowedTools = append(scope.AllowedTools, "sandbox_inspect")
	}
	if binding.UseMemories {
		scope.AllowedTools = append(scope.AllowedTools, "personal_memory_search")
	}
	run := Run{ID: in.RunID, SessionID: conversation, Scope: scope, Goal: in.Text, Modality: "text", Mode: "discuss", State: Queued, Revision: 1, PlanRevision: 1, PersonalAgent: binding, Budget: Budget{MaxSteps: 6, MaxOutputTokens: 4000, MaxDurationSeconds: 900}}
	if persona != "" {
		run.Scope.AllowedTools = []string{}
		for _, name := range memberPolicy.ToolIDs {
			if name == "sandbox_report_read" && binding.ProjectID == "" || name == "sandbox_inspect" && (binding.ProjectID == "" || !sandboxInspectIntent(in.Text)) {
				continue
			}
			run.Scope.AllowedTools = append(run.Scope.AllowedTools, name)
		}
		run.Budget.MaxSteps = memberPolicy.MaxSteps
		if _, err := memberBindingPolicy(run); err != nil {
			return Run{}, false, err
		}
	}
	if e = r.insertRun(ctx, tx, run); e != nil {
		return Run{}, false, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO personal_agent_turns(id,conversation_id,run_id,request,text) VALUES($1,$2,$3,$4,$5)`, in.ID, conversation, run.ID, marshal(in), in.Text); e != nil {
		return Run{}, false, e
	}
	if _, e = tx.Exec(ctx, `UPDATE personal_agent_conversations SET revision=revision+1,updated_at=now() WHERE id=$1`, conversation); e != nil {
		return Run{}, false, e
	}
	if e = tx.Commit(ctx); e != nil {
		return Run{}, false, e
	}
	saved, e := r.Get(ctx, run.ID)
	return saved, true, e
}
func (r *Repository) PersonalTurns(ctx context.Context, scope Scope, conversation string) ([]PersonalTurn, error) {
	if _, e := r.PersonalConversation(ctx, scope, conversation); e != nil {
		return nil, e
	}
	rows, e := r.Pool.Query(ctx, `SELECT id,text,run_id,created_at FROM (SELECT id,text,run_id,created_at FROM personal_agent_turns WHERE conversation_id=$1 ORDER BY created_at DESC,id DESC LIMIT 100) t ORDER BY created_at,id`, conversation)
	if e != nil {
		return nil, e
	}
	out := []PersonalTurn{}
	ids := []string{}
	for rows.Next() {
		var t PersonalTurn
		var id string
		if e = rows.Scan(&t.ID, &t.Text, &id, &t.CreatedAt); e != nil {
			rows.Close()
			return nil, e
		}
		out = append(out, t)
		ids = append(ids, id)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	for i, id := range ids {
		out[i].Run, e = r.Get(ctx, id)
		if e != nil {
			return nil, e
		}
		out[i].Proposals, e = r.personalProposals(ctx, id)
		if e != nil {
			return nil, e
		}
	}
	return out, nil
}
func (r *Repository) personalRunOwner(ctx context.Context, scope Scope, run Run) error {
	if run.Scope.WorkspaceID != scope.WorkspaceID || run.Scope.ActorID != scope.ActorID {
		return pgx.ErrNoRows
	}
	if e := personalAuthority(ctx, r.Pool, scope, false); e != nil {
		return e
	}
	if run.PersonalAgent != nil {
		var ok bool
		e := r.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM personal_agent_turns t JOIN personal_agent_conversations c ON c.id=t.conversation_id WHERE t.run_id=$1 AND t.id=$2 AND c.id=$3 AND c.workspace_id=$4 AND c.actor_id=$5 AND c.persona_id=$6)`, run.ID, run.PersonalAgent.MessageID, run.PersonalAgent.ConversationID, scope.WorkspaceID, scope.ActorID, run.PersonalAgent.MemberPersonaID).Scan(&ok)
		if e != nil {
			return e
		}
		if !ok {
			return pgx.ErrNoRows
		}
	}
	return nil
}
func (r *Repository) preparePersonalAttempt(ctx context.Context, run Run, a Attempt) (bool, error) {
	if e := validatePersonalLoopPolicy(run); e != nil {
		return false, e
	}
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return false, e
	}
	defer tx.Rollback(ctx)
	if e = checkMemberConfigurationTx(ctx, tx, run); e != nil {
		return false, e
	}
	if e = personalAuthority(ctx, tx, run.Scope, true); e != nil {
		return false, e
	}
	if run.PersonalAgent.UseMemories {
		principal := data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}
		if e = data.LockPersonalAgentContextTx(ctx, tx, principal); e != nil {
			return false, runtimeDomainError(e)
		}
		material, err := (&data.Store{Pool: r.Pool}).PersonalAgentContextTx(ctx, tx, principal, run.PersonalAgent.ProjectID, nil)
		if err != nil {
			return false, runtimeDomainError(err)
		}
		active := map[string]int64{}
		for _, memory := range material.Memories {
			active[memory.ID] = memory.Revision
		}
		for id, revision := range a.Render.PersonalMemorySources {
			if active[id] != revision {
				return false, personalError("PERSONAL_MEMORY_REVOKED", "本轮引用的记忆已被撤回，不会继续发送旧内容")
			}
		}
	}
	if e = r.lockPersonalContextObjectSourcesTx(ctx, tx, run, a.Render.Messages, a.Render.Sources); e != nil {
		return false, e
	}
	if e = r.lockPersonalSandboxReportsTx(ctx, tx, run, a.Render.PersonalSandboxReports); e != nil {
		return false, e
	}
	current, e := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, run.ID))
	if e != nil {
		return false, e
	}
	if current.Control != "" || current.State != Running {
		return false, personalError("CONTROL_PENDING", "原运行已停止新请求")
	}
	if current.PlanRevision != run.PlanRevision || !reflect.DeepEqual(current.PersonalAgent, run.PersonalAgent) || !reflect.DeepEqual(current.Scope, run.Scope) {
		return false, personalError("PLAN_SUPERSEDED", "原个人任务范围已变化")
	}
	if a.RunID != run.ID || a.OperationID != fmt.Sprintf("%s-step-%04d", run.ID, a.Step) || a.Step < 1 || a.Step > run.Budget.MaxSteps || a.Request.Modality != "text" || a.Request.MaxOutputTokens != 4000 || a.Request.Count != 1 {
		return false, personalError("PERSONAL_SCOPE_INVALID", "个人对话只能执行有限文本步骤")
	}
	if r.Expired(current) {
		return false, personalError("BUDGET_BLOCKED", "本轮处理时限已到，请保留原回执后新建请求")
	}
	var exists bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_attempts WHERE operation_id=$1)`, a.OperationID).Scan(&exists); e != nil {
		return false, e
	}
	if exists {
		return false, nil
	}
	if _, e = tx.Exec(ctx, `INSERT INTO runtime_attempts(operation_id,run_id,step,status,request,render) VALUES($1,$2,$3,'dispatching',$4,$5)`, a.OperationID, a.RunID, a.Step, marshal(a.Request), marshal(a.Render)); e != nil {
		return false, e
	}
	if _, e = tx.Exec(ctx, `INSERT INTO runtime_budget(operation_id,run_id,images,token_limit,status) VALUES($1,$2,0,$3,'reserved')`, a.OperationID, a.RunID, 4000); e != nil {
		return false, e
	}
	if e = appendEvent(ctx, tx, run.ID, "attempt.intent_saved", map[string]any{"operationId": a.OperationID, "step": a.Step, "promptRenderHash": a.Render.Hash, "modality": "text"}); e != nil {
		return false, e
	}
	b := current.PersonalAgent
	if e = appendEvent(ctx, tx, run.ID, "personal.context.bound", map[string]any{"step": a.Step, "profileRevision": a.Render.PersonalProfileRevision, "memoryEnabled": b.UseMemories, "projectId": b.ProjectID, "branchId": b.BranchID, "targetObjectId": b.TargetObjectID, "memorySources": a.Render.PersonalMemorySources, "excluded": a.Render.Excluded}); e != nil {
		return false, e
	}
	return true, tx.Commit(ctx)
}
