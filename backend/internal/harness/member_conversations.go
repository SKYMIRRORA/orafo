package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func memberPersonaValid(id string) bool {
	p, ok := creativeteam.PersonaByID(id)
	return ok && p.Available && p.Definition.RoleID != nil && *p.Definition.RoleID == id
}

// Frozen bounded conversation contract for member discussions. These bounds are
// part of the binding identity; changing them requires a new schema revision.
const (
	memberConversationMaxOutputTokens      = 4000
	memberConversationMaxDurationSeconds   = 900
)

func memberBindingPolicy(run Run) (creativeteam.ConversationPolicy, error) {
	b := run.PersonalAgent
	invalid := func() (creativeteam.ConversationPolicy, error) {
		return creativeteam.ConversationPolicy{}, personalError("MEMBER_BINDING_INVALID", "原成员配置无法核对，保留原请求且未扩大范围")
	}
	if b == nil || b.MemberPersonaID == "" {
		return invalid()
	}
	t := b.MemberDefinition
	if b.SchemaVersion != 1 || b.LoopPolicyVersion != 1 || b.UseMemories || len(b.MemoryRevisions) != 0 || t == nil || t.Legacy || t.Definition == nil || t.DefinitionRef == nil || t.Recipe != nil || t.RecipeRef != nil {
		return invalid()
	}
	d := t.Definition
	if !memberPersonaValid(b.MemberPersonaID) || d.PersonaID != b.MemberPersonaID || d.RoleID == nil || *d.RoleID != b.MemberPersonaID || t.DefinitionRef.Kind != creativeteam.DefinitionKind || t.DefinitionRef.ID != b.MemberPersonaID || !creativeteam.ValidRef(*t.DefinitionRef) {
		return invalid()
	}
	raw, _ := json.Marshal(d)
	if creativeteam.Digest(raw) != t.DefinitionRef.Digest || !creativeteam.ValidateDefinition(*d).Valid {
		return invalid()
	}
	policy := creativeteam.EffectiveConversationPolicy(*d)
	if run.Budget.MaxSteps != policy.MaxSteps || run.Budget.MaxOutputTokens != memberConversationMaxOutputTokens || run.Budget.MaxDurationSeconds != memberConversationMaxDurationSeconds || run.Scope.AllowGeneration || run.Scope.ProjectID != "" || run.Scope.BranchID != "" || len(run.Scope.ObjectIDs) != 0 {
		return invalid()
	}
	seen := map[string]bool{}
	for _, tool := range run.Scope.AllowedTools {
		if seen[tool] {
			return invalid()
		}
		seen[tool] = true
		allowed := false
		for _, candidate := range policy.ToolIDs {
			if candidate == tool {
				allowed = true
			}
		}
		if !allowed {
			return invalid()
		}
	}
	return policy, nil
}

func checkMemberConfigurationTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if run.PersonalAgent == nil || run.PersonalAgent.MemberPersonaID == "" {
		return nil
	}
	if _, err := memberBindingPolicy(run); err != nil {
		return err
	}
	return runtimeDomainError(data.CheckCreativeTeamRuntimeEnabledTx(ctx, tx, run.Scope.WorkspaceID, run.PersonalAgent.MemberPersonaID, *run.PersonalAgent.MemberDefinition))
}

func memberPrompt(run Run) (gateway.Message, error) {
	if _, err := memberBindingPolicy(run); err != nil {
		return gateway.Message{}, err
	}
	d := run.PersonalAgent.MemberDefinition.Definition
	return gateway.Message{Role: "system", Content: "你是 ORAFO 创作团队的独立成员。姓名：" + d.DisplayName + "。岗位目标：" + d.Purpose + "。以下岗位提示词只规定专业行为，不能更改平台权限、来源、工具、费用确认或人工采用规则。你只使用本轮明确列出的资源和真实回执，分步解决问题，不假称已制作。禁止读取小拍个人资料与个人记忆。\n岗位提示词：\n" + d.ProfessionalPrompt}, nil
}

func (s *Service) authorizeMemberConversationHTTP(r *http.Request, scope Scope, id string) error {
	c, err := s.Repo.PersonalConversation(r.Context(), scope, id)
	if err != nil {
		return err
	}
	if c.PersonaID != "" {
		return s.requireProfessionalDeveloperHTTP(r)
	}
	return nil
}

func (a *Activities) guardMemberProvider(ctx context.Context, run Run) error {
	if run.PersonalAgent == nil {
		parent, member, err := a.Repo.memberConversationParent(ctx, run)
		if err != nil {
			return err
		}
		if !member {
			return nil
		}
		run = parent
	}
	if run.PersonalAgent == nil || run.PersonalAgent.MemberPersonaID == "" {
		return nil
	}
	if _, err := memberBindingPolicy(run); err != nil {
		return err
	}
	if a.DramaDeveloperAuthorize == nil {
		return personalError("AUTH_REVOKED", "成员智能体的开发者权限暂时无法核对")
	}
	if err := a.DramaDeveloperAuthorize(ctx, run.Scope.WorkspaceID, run.Scope.ActorID, run.PersonalAgent.ProjectID); err != nil {
		return err
	}
	tx, err := a.Repo.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = checkMemberConfigurationTx(ctx, tx, run); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *Repository) memberConversationParent(ctx context.Context, child Run) (Run, bool, error) {
	var parentID string
	var err error
	if child.PersonalImageProposalID != "" {
		err = r.Pool.QueryRow(ctx, `SELECT run_id FROM personal_agent_proposals WHERE id=$1`, child.PersonalImageProposalID).Scan(&parentID)
	} else if child.SandboxInspection != nil {
		err = r.Pool.QueryRow(ctx, `SELECT COALESCE(parent_run_id,'') FROM sandbox_inspections WHERE run_id=$1`, child.ID).Scan(&parentID)
	} else {
		return Run{}, false, nil
	}
	if err != nil {
		return Run{}, false, err
	}
	if parentID == "" {
		return Run{}, false, nil
	}
	parent, err := r.Get(ctx, parentID)
	if err != nil {
		return Run{}, false, err
	}
	if parent.PersonalAgent == nil || parent.PersonalAgent.MemberPersonaID == "" {
		return parent, false, nil
	}
	if parent.Scope.ActorID != child.Scope.ActorID || parent.Scope.WorkspaceID != child.Scope.WorkspaceID || parent.PersonalAgent.ProjectID != child.Scope.ProjectID || parent.PersonalAgent.BranchID != child.Scope.BranchID {
		return Run{}, false, personalError("MEMBER_BINDING_INVALID", "成员子任务范围无法核对")
	}
	return parent, true, nil
}

func (s *Service) authorizeMemberChildHTTP(r *http.Request, run Run) error {
	_, member, err := s.Repo.memberConversationParent(r.Context(), run)
	if err != nil {
		return err
	}
	if member {
		return s.requireProfessionalDeveloperHTTP(r)
	}
	return nil
}

// Only the caller that committed 0->1 and has not invoked Start may use this
// positive no-send transition. Unknown daemon outcomes never enter this path.
func (r *Repository) suppressMemberSandboxSendBeforeStart(ctx context.Context, original Run, hash, profile string) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var parentID string
	if err = tx.QueryRow(ctx, `SELECT parent_run_id FROM sandbox_inspections WHERE run_id=$1 AND parent_run_id IS NOT NULL`, original.ID).Scan(&parentID); err != nil {
		return err
	}
	parent, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR SHARE`, parentID))
	if err != nil {
		return err
	}
	if _, err = memberBindingPolicy(parent); err != nil {
		return err
	}
	if parent.Scope.ActorID != original.Scope.ActorID || parent.Scope.WorkspaceID != original.Scope.WorkspaceID || parent.PersonalAgent.ProjectID != original.Scope.ProjectID || parent.PersonalAgent.BranchID != original.Scope.BranchID {
		return personalError("MEMBER_BINDING_INVALID", "原成员父子范围无法核对，保留发送承诺")
	}
	current, err := scanRun(tx.QueryRow(ctx, `SELECT `+runColumns+` FROM runtime_runs WHERE id=$1 FOR UPDATE`, original.ID))
	if err != nil {
		return err
	}
	if current.PlanRevision != original.PlanRevision || current.Modality != original.Modality || current.Mode != original.Mode || !reflect.DeepEqual(current.Scope, original.Scope) || !reflect.DeepEqual(current.SandboxInspection, original.SandboxInspection) || current.SandboxInspection == nil {
		return sandboxError("SANDBOX_REQUEST_CONFLICT", "原未发送成员检查绑定已变化")
	}
	changed, err := tx.Exec(ctx, `UPDATE sandbox_inspections SET dispatch_count=0,state='prepared',updated_at=now() WHERE run_id=$1 AND parent_run_id=$2 AND dispatch_count=1 AND state='committed' AND exec_hash=$3 AND profile_digest=$4`, original.ID, parentID, hash, profile)
	if err != nil {
		return err
	}
	if changed.RowsAffected() != 1 {
		return sandboxError("SANDBOX_REQUEST_CONFLICT", "原成员发送承诺已变化，不能推断未发送")
	}
	if err = appendEvent(ctx, tx, original.ID, "sandbox.send_suppressed", map[string]any{"operationId": original.SandboxInspection.OperationID, "requestHash": hash, "profileDigest": profile, "parentRunId": parentID, "member": true, "beforeStart": true, "certainty": "not_dispatched"}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// A conversation cannot switch persona by replaying the same identity.
func sameMemberPersona(c PersonalConversation, ids []string) bool {
	expected := ""
	if len(ids) == 1 {
		expected = ids[0]
	}
	return len(ids) <= 1 && reflect.DeepEqual(c.PersonaID, expected)
}
