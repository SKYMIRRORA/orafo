package harness

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func storyMethodLock(ctx context.Context, tx pgx.Tx, id string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}

func (r *Repository) storyMethodPreviewTx(ctx context.Context, tx pgx.Tx, scope Scope, in StoryMethodInvocationRequestV1, g *gateway.Gateway) (StoryMethodPreviewV1, error) {
	out := StoryMethodPreviewV1{SchemaVersion: 1, Kind: "story-method-preview", Scope: invocationIdentity(scope), Request: in}
	if e := validateStoryMethodRequest(scope, in); e != nil {
		return out, e
	}
	if e := projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e := validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	if e := checkProjectProduction(ctx, tx, scope); e != nil {
		return out, e
	}
	selection := in.MethodSelection
	install, e := scanMethodInstall(tx.QueryRow(ctx, `SELECT `+methodInstallColumns+` FROM runtime_skill_installs WHERE id=$1 AND workspace_id=$2 AND project_id=$3 FOR SHARE`, selection.InstallID, scope.WorkspaceID, scope.ProjectID))
	if errors.Is(e, pgx.ErrNoRows) {
		return out, invocationError("METHOD_SELECTION_CONFLICT", "原固定安装已不可读取")
	}
	if e != nil {
		return out, e
	}
	if install.Status != "enabled" || install.Revision != selection.ExpectedRevision || install.DependencyLockID != selection.DependencyLockID || install.SkillID+"@"+install.SelectedVersion != in.SkillRef {
		return out, invocationError("METHOD_SELECTION_CONFLICT", "固定安装或版本已经变化")
	}
	lock, e := methodLockTx(ctx, tx, scope, selection.DependencyLockID)
	if e != nil {
		return out, e
	}
	skill, e := methodSkillTx(ctx, tx, scope, in.SkillRef, true)
	if e != nil {
		return out, e
	}
	if skill.Execution != nil || skill.DomainExecution == nil || skill.DomainExecution.Kind != "story-short" || skill.DomainExecution.Story == nil {
		return out, invocationError("STORY_METHOD_INVALID", "所选方法没有明确的故事领域执行合同")
	}
	if e = skill.DomainExecution.Validate(); e != nil {
		return out, runtimeDomainError(e)
	}
	if lock.InstallID != install.ID || lock.SkillRef != in.SkillRef || lock.SkillHash != methodSkillHash(skill) || !reflect.DeepEqual(lock.Skill.DomainExecution, skill.DomainExecution) {
		return out, invocationError("METHOD_LOCK_INVALID", "原安装内容无法核对")
	}
	if g == nil {
		return out, invocationError("METHOD_CONFIGURATION_UNAVAILABLE", "无法核对制作服务配置")
	}
	live, problems := methodDependencies(skill, g)
	if len(problems) > 0 || live.Digest != lock.Digest {
		return out, invocationError("METHOD_CONFIGURATION_CONFLICT", "实际依赖与原安装快照不一致")
	}
	if in.Input.Saved != nil {
		source, e := data.ResolveStoryMethodCapturedSourceTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, *in.Input.Saved, true)
		if e != nil {
			return out, runtimeDomainError(e)
		}
		out.Source = &source
	} else {
		if r.LoadStoryOutlineBrief == nil {
			return out, invocationError("STORY_OUTLINE_UNAVAILABLE", "叙事简报读取未配置")
		}
		brief, e := r.LoadStoryOutlineBrief(ctx, tx, scope)
		if e != nil {
			return out, e
		}
		original := in.Input.Original
		if !brief.Ready || brief.BriefID != original.BriefID || brief.Revision != original.BriefRevision || brief.BranchID != scope.BranchID || data.BriefInputDigest(brief) != original.BriefDigest || len(brief.References) != 0 {
			return out, invocationError("STORY_METHOD_SOURCE_CHANGED", "原话对应简报或其明确来源已经变化")
		}
	}
	expansion, e := domain.ExpandStoryMethodV1(in.InvocationID, in.Input, out.Source)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	out.DependencyLock = lock
	out.Expansion = expansion
	out.PlanDigest = imageHash(marshal(out))
	return out, nil
}

func (r *Repository) PreviewStoryMethodInvocation(ctx context.Context, scope Scope, in StoryMethodInvocationRequestV1, g *gateway.Gateway) (StoryMethodPreviewV1, error) {
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return StoryMethodPreviewV1{}, e
	}
	defer tx.Rollback(ctx)
	// Use the same order even for a checked preview. This is a short read of
	// persisted metadata, never a provider or filesystem operation under locks.
	if e = storyMethodLock(ctx, tx, in.InvocationID); e != nil {
		return StoryMethodPreviewV1{}, e
	}
	return r.storyMethodPreviewTx(ctx, tx, scope, in, g)
}

const storyMethodAdmissionColumns = `invocation_id::text,workspace_id::text,project_id::text,branch_id::text,actor_id::text,canonical_request,request_hash,state,receipt,recorded_at`

func scanStoryMethodAdmission(row rowScanner) (StoryMethodAdmissionV1, error) {
	var v StoryMethodAdmissionV1
	var id, canonical, hash, state string
	var scope SkillInvocationScopeV1
	var raw []byte
	var at time.Time
	if e := row.Scan(&id, &scope.WorkspaceID, &scope.ProjectID, &scope.BranchID, &scope.ActorID, &canonical, &hash, &state, &raw, &at); e != nil {
		return v, e
	}
	if e := json.Unmarshal(raw, &v); e != nil {
		return v, e
	}
	if v.SchemaVersion != 1 || v.Kind != "story-method-admission" || v.InvocationID != id || v.Scope != scope || v.Request == nil || v.Request.Request.InvocationID != id || v.State != state || v.RecordedAt == nil || !v.RecordedAt.Equal(at) || v.CanonicalRequest != canonical || v.RequestHash != hash {
		return StoryMethodAdmissionV1{}, invocationError("STORY_METHOD_RECEIPT_INVALID", "原受理记录无法完整核对")
	}
	c, h := invocationCanonical(invocationScope(scope), *v.Request)
	if c != canonical || h != hash {
		return StoryMethodAdmissionV1{}, invocationError("STORY_METHOD_RECEIPT_INVALID", "原请求内容或身份不一致")
	}
	if state == "accepted" {
		if v.Code != "STORY_METHOD_ACCEPTED" || v.Preview == nil || !reflect.DeepEqual(v.Preview.Request, v.Request.Request) || v.Preview.Scope != scope || v.Preview.PlanDigest != v.Request.ExpectedPlanDigest {
			return StoryMethodAdmissionV1{}, invocationError("STORY_METHOD_RECEIPT_INVALID", "原计划证明不完整")
		}
		copy := *v.Preview
		copy.PlanDigest = ""
		if imageHash(marshal(copy)) != v.Preview.PlanDigest {
			return StoryMethodAdmissionV1{}, invocationError("STORY_METHOD_RECEIPT_INVALID", "原计划摘要不一致")
		}
	} else if state != "rejected" || v.Preview != nil || !storyMethodDurable(v.Code) {
		return StoryMethodAdmissionV1{}, invocationError("STORY_METHOD_RECEIPT_INVALID", "原拒绝记录无效")
	}
	return v, nil
}
func storyMethodDurable(code string) bool {
	return invocationDurableCode(code) || code == "STORY_METHOD_INVALID" || code == "STORY_METHOD_INPUT_INVALID" || code == "STORY_METHOD_BUDGET_INVALID" || code == "STORY_METHOD_SOURCE_CHANGED" || code == "STORY_METHOD_SOURCE_INVALID"
}
func (r *Repository) StoryMethodAdmission(ctx context.Context, scope Scope, id string) (StoryMethodAdmissionV1, error) {
	empty := StoryMethodAdmissionV1{SchemaVersion: 1, Kind: "story-method-admission", State: "not_found", InvocationID: id, Scope: invocationIdentity(scope)}
	if e := readStoryOutlineAuthority(ctx, r.Pool, scope, false); e != nil {
		return empty, e
	}
	v, e := scanStoryMethodAdmission(r.Pool.QueryRow(ctx, `SELECT `+storyMethodAdmissionColumns+` FROM story_method_invocation_admissions WHERE invocation_id=$1`, id))
	if errors.Is(e, pgx.ErrNoRows) {
		return empty, nil
	}
	if e != nil {
		return empty, e
	}
	if v.Scope != invocationIdentity(scope) {
		return empty, pgx.ErrNoRows
	}
	return v, nil
}

func (r *Repository) CreateStoryMethodInvocation(ctx context.Context, scope Scope, in CreateStoryMethodInvocationV1, g *gateway.Gateway) (StoryMethodAdmissionV1, error) {
	var out StoryMethodAdmissionV1
	if e := validateStoryMethodRequest(scope, in.Request); e != nil {
		return out, e
	}
	if !domain.ValidSHA256(in.ExpectedPlanDigest) {
		return out, invocationError("STORY_METHOD_INVALID", "请先核对本次完整计划")
	}
	canonical, hash := invocationCanonical(scope, in)
	tx, e := r.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = storyMethodLock(ctx, tx, in.Request.InvocationID); e != nil {
		return out, e
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	old, e := scanStoryMethodAdmission(tx.QueryRow(ctx, `SELECT `+storyMethodAdmissionColumns+` FROM story_method_invocation_admissions WHERE invocation_id=$1`, in.Request.InvocationID))
	if e == nil {
		if old.CanonicalRequest != canonical || old.RequestHash != hash {
			return out, invocationError("STORY_METHOD_ID_CONFLICT", "同一执行身份必须保留原完整内容")
		}
		return old, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return out, e
	}
	var occupied bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM research_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM comic_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM long_video_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM interview_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM reference_video_admissions WHERE operation_id=$1 UNION ALL SELECT 1 FROM production_plans WHERE id=$1 UNION ALL SELECT 1 FROM product_visual_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM skill_invocation_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM character_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM narration_method_admissions WHERE invocation_id=$1 UNION ALL SELECT 1 FROM series_adaptation_admissions WHERE invocation_id=$1)`, in.Request.InvocationID).Scan(&occupied); e != nil {
		return out, e
	}
	if occupied {
		return out, invocationError("STORY_METHOD_ID_CONFLICT", "原身份已有另一份计划或受理记录")
	}
	preview, e := r.storyMethodPreviewTx(ctx, tx, scope, in.Request, g)
	if e == nil && preview.PlanDigest != in.ExpectedPlanDigest {
		e = invocationError("STORY_METHOD_SOURCE_CHANGED", "核对后的方法或来源已变化")
	}
	state, code, message := "accepted", "STORY_METHOD_ACCEPTED", "故事方法已受理；各阶段仍需制作和人工核对"
	if e != nil {
		var re *RuntimeError
		if !errors.As(e, &re) || !storyMethodDurable(re.Code) {
			return out, e
		}
		state, code, message = "rejected", re.Code, re.Message
	}
	var at time.Time
	if e = tx.QueryRow(ctx, `SELECT date_trunc('microseconds',now())`).Scan(&at); e != nil {
		return out, e
	}
	// Match the JSON receipt representation independently of process time.Local.
	at = at.UTC()
	out = StoryMethodAdmissionV1{SchemaVersion: 1, Kind: "story-method-admission", State: state, InvocationID: in.Request.InvocationID, Scope: invocationIdentity(scope), Request: &in, CanonicalRequest: canonical, RequestHash: hash, Code: code, Message: message, RecordedAt: &at}
	if state == "accepted" {
		out.Preview = &preview
	}
	if _, e = tx.Exec(ctx, `INSERT INTO story_method_invocation_admissions(invocation_id,workspace_id,project_id,branch_id,actor_id,canonical_request,request_hash,state,receipt,recorded_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, out.InvocationID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, canonical, hash, state, marshal(out), at); e != nil {
		return StoryMethodAdmissionV1{}, e
	}
	if state == "accepted" {
		if e = r.createStoryMethodPlanTx(ctx, tx, scope, preview); e != nil {
			return StoryMethodAdmissionV1{}, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return StoryMethodAdmissionV1{}, e
	}
	return out, nil
}

func (r *Repository) createStoryMethodPlanTx(ctx context.Context, tx pgx.Tx, scope Scope, p StoryMethodPreviewV1) error {
	in := p.Request
	parentID := domain.StoryMethodDerivedID(in.InvocationID, "parent-run", "coordination")
	// This Run only represents coordination. Aggregate authorization is stored
	// separately, never squeezed into or used to relax legacy Creative Budget.
	parent := Run{ID: parentID, SessionID: domain.StoryMethodDerivedID(in.InvocationID, "session", "coordination"), Scope: scope, Goal: in.Input.Goal, Modality: "coordination", Mode: "delegated", State: Queued, Revision: 1, PlanRevision: 1, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 86400}}
	if e := insertProductionRun(ctx, tx, parent); e != nil {
		return e
	}
	spec := ProductionSpec{DomainProfile: &ProductionDomainProfileV1{SchemaVersion: 1, Kind: "story-short-v1", InvocationID: in.InvocationID}, Goal: in.Input.Goal, MaxConcurrent: in.MaxConcurrent, Budget: parent.Budget, Tasks: []ProductionTaskSpec{}}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plans(id,run_id,workspace_id,project_id,branch_id,actor_id,spec) VALUES($1,$2,$3,$4,$5,$6,$7)`, in.InvocationID, parentID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, marshal(spec)); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `INSERT INTO production_plan_revisions(plan_id,revision,spec,actor_id,reason) VALUES($1,1,$2,$3,'story-method domain profile')`, in.InvocationID, marshal(spec), scope.ActorID); e != nil {
		return e
	}
	if _, e := tx.Exec(ctx, `INSERT INTO story_method_invocations(invocation_id,admission_id,definition,dependency_lock,input,budget,max_concurrent,initial_source_digest) VALUES($1,$1,$2,$3,$4,$5,$6,$7)`, in.InvocationID, marshal(p.DependencyLock.Skill.DomainExecution.Story), marshal(p.DependencyLock), marshal(in.Input), marshal(in.Budget), in.MaxConcurrent, p.Expansion.SourceDigest); e != nil {
		return e
	}
	if p.Source != nil {
		head := domain.StoryMethodDerivedID(in.InvocationID, "source", "initial")
		if _, e := tx.Exec(ctx, `INSERT INTO story_method_source_lineage(id,invocation_id,source_id,snapshot,snapshot_digest,effect_hash) VALUES($1,$2,$3,$4,$5,'')`, head, in.InvocationID, in.Input.Saved.SourceID, marshal(p.Source), p.Expansion.SourceDigest); e != nil {
			return e
		}
		if _, e := tx.Exec(ctx, `UPDATE story_method_invocations SET source_head_id=$2 WHERE invocation_id=$1`, in.InvocationID, head); e != nil {
			return e
		}
	}
	for ordinal, group := range p.Expansion.Groups {
		if _, e := tx.Exec(ctx, `INSERT INTO story_method_groups(id,invocation_id,stage_key,ordinal,state,blockers) VALUES($1,$2,$3,$4,$5,$6)`, group.ID, in.InvocationID, group.Key, ordinal, group.State, marshal(group.Blockers)); e != nil {
			return e
		}
		for itemOrdinal, item := range group.Items {
			var entity any
			if item.EntityID != "" {
				entity = item.EntityID
			}
			if _, e := tx.Exec(ctx, `INSERT INTO story_method_items(id,invocation_id,group_id,item_key,kind,entity_id,requirement_ids,state,ordinal) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, item.ID, in.InvocationID, group.ID, item.Key, item.Kind, entity, marshal(item.RequirementIDs), item.State, itemOrdinal); e != nil {
				return e
			}
			if _, e := tx.Exec(ctx, `INSERT INTO story_method_item_generations(item_id,generation,source_digest) VALUES($1,1,$2)`, item.ID, p.Expansion.SourceDigest); e != nil {
				return e
			}
		}
	}
	if len(p.Expansion.Groups) != 6 {
		return fmt.Errorf("story method group expansion incomplete")
	}
	_, e := tx.Exec(ctx, `INSERT INTO production_outbox(plan_id,workflow_id,kind) VALUES($1,$2,'start')`, in.InvocationID, "orafo-plan-"+in.InvocationID)
	return e
}
