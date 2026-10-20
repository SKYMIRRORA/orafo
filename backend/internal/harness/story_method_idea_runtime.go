package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
)

func readStoryMethodIdeaTx(ctx context.Context, tx pgx.Tx, scope Scope, a domain.StoryMethodActionIdentityV1, admission bool) (domain.StoryMethodOriginalIdeaV1, error) {
	var out domain.StoryMethodOriginalIdeaV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	var actor, ws, project, branch, control, stage, gs, ts, digest string
	var iv, gv, tv int64
	var generation int
	var head *string
	var raw []byte
	e := tx.QueryRow(ctx, `SELECT p.actor_id::text,p.workspace_id::text,p.project_id::text,p.branch_id::text,i.revision,i.control,i.input,i.source_head_id::text,i.initial_source_digest,g.stage_key,g.revision,g.state,t.revision,t.generation,t.state FROM story_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN story_method_groups g ON g.invocation_id=i.invocation_id JOIN story_method_items t ON t.group_id=g.id WHERE i.invocation_id=$1 AND g.id=$2 AND t.id=$3`, a.InvocationID, a.GroupID, a.ItemID).Scan(&actor, &ws, &project, &branch, &iv, &control, &raw, &head, &digest, &stage, &gv, &gs, &tv, &generation, &ts)
	if e != nil {
		return out, e
	}
	if actor != scope.ActorID || ws != scope.WorkspaceID || project != scope.ProjectID || branch != scope.BranchID {
		return out, pgx.ErrNoRows
	}
	var input domain.StoryMethodInputV1
	if json.Unmarshal(raw, &input) != nil || input.Original == nil || input.Saved != nil || head != nil || stage != "structure" || gs == "accepted" || gs == "blocked" || control != "" || generation != a.Generation || digest != a.SourceDigest || domain.StoryMethodOriginalDigest(*input.Original) != digest {
		return out, invocationError("STORY_METHOD_SOURCE_CHANGED", "原故事输入或结构阶段已变化")
	}
	if admission && (iv != a.ExpectedInvocationRevision || gv != a.ExpectedGroupRevision || tv != a.ExpectedItemRevision || ts != "waiting_input") {
		return out, invocationError("STORY_METHOD_SOURCE_CHANGED", "请核对当前结构阶段，未替换原输入")
	}
	return *input.Original, nil
}
func (s *Service) prepareStoryMethodIdeaTx(ctx context.Context, tx pgx.Tx, scope Scope, in StoryMethodIdeaRequestV1) (Run, error) {
	var run Run
	if e := in.validate(scope); e != nil {
		return run, e
	}
	original, e := readStoryMethodIdeaTx(ctx, tx, scope, in.Action, true)
	if e != nil {
		return run, e
	}
	brief, e := data.ReadStoryOutlineBriefTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID)
	if e != nil {
		return run, e
	}
	if !brief.Ready || len(brief.References) != 0 || brief.BriefID != original.BriefID || brief.Revision != original.BriefRevision || data.BriefInputDigest(brief) != original.BriefDigest {
		return run, invocationError("STORY_METHOD_SOURCE_CHANGED", "原明确简报已经变化，未扩大读取来源")
	}
	_, config, e := s.Gateway.DomainMethodConfiguration("text.generate")
	if e != nil {
		return run, e
	}
	r := CreateStoryOutlineRunRequest{SchemaVersion: 1, RunID: domain.StoryMethodDerivedID(in.Action.MessageID, "run", "idea"), SessionID: in.SessionID, BranchID: scope.BranchID, Idea: original.Idea, BriefID: original.BriefID, BriefRevision: original.BriefRevision, BriefDigest: original.BriefDigest, Budget: in.Budget}
	if e = normalizeStoryOutlineRequest(scope, r); e != nil {
		return run, e
	}
	frozen := StoryOutlineSelectionV1{Kind: "harness-story-outline-selection", SchemaVersion: 1, Scope: storyOutlineIdentity(scope), Request: r, Input: r.input(), Brief: brief}
	frozen.Digest = textRevisionHash(frozen)
	if e = frozen.validate(); e != nil {
		return run, e
	}
	if len(marshal(frozen)) > 64000 {
		return run, invocationError("STORY_OUTLINE_CONTEXT_TOO_LARGE", "原故事与简报过长，未截断")
	}
	scope.ObjectIDs = []string{}
	scope.AllowedTools = []string{StoryOutlineTool}
	scope.AllowGeneration = false
	run = Run{ID: r.RunID, SessionID: r.SessionID, Scope: scope, Goal: r.Idea, Modality: "text", Mode: "discuss", Budget: Budget(r.Budget), State: Queued, Revision: 1, PlanRevision: 1, StoryOutlineSelection: &frozen, ProductionDomain: &ProductionDomainRunV1{SchemaVersion: 1, Kind: "story-short-v1", InvocationID: in.Action.InvocationID, OperationID: domain.StoryMethodDerivedID(in.Action.MessageID, "operation", "idea"), ItemID: in.Action.ItemID, Generation: in.Action.Generation, SourceDigest: in.Action.SourceDigest}}
	goal, e := readStoryMethodAdmittedGoalTx(ctx, tx, scope, in.Action.InvocationID)
	if e != nil {
		return run, e
	}
	f := &StoryMethodIdeaSelectionV1{AdmittedGoal: goal, SchemaVersion: 1, Request: in, ConfigurationID: config, ExecutionDigest: filmExecutionDigest(run)}
	f.Digest = textRevisionHash(f)
	run.StoryMethodIdea = f
	if e = validateStoryMethodIdeaRun(run); e != nil {
		return run, e
	}
	if goal != nil {
		if _, e = compileStoryMethodIdeaGoalPreview(run); e != nil {
			return run, e
		}
	}
	return run, nil
}
func storyMethodIdeaPreview(run Run) (StoryMethodIdeaPreviewV1, error) {
	out := StoryMethodIdeaPreviewV1{Scope: invocationIdentity(run.Scope), Selection: *run.StoryMethodIdea, Original: *run.StoryOutlineSelection, RunID: run.ID, OperationID: run.ProductionDomain.OperationID}
	if run.StoryMethodIdea.AdmittedGoal != nil {
		render, e := compileStoryMethodIdeaGoalPreview(run)
		if e != nil {
			return out, e
		}
		out.Render = &render
	}
	out.Digest = textRevisionHash(out)
	return out, nil
}
func checkStoryMethodIdeaTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := validateStoryMethodIdeaRun(run); e != nil {
		return e
	}
	original, e := readStoryMethodIdeaTx(ctx, tx, run.Scope, run.StoryMethodIdea.Request.Action, false)
	if e != nil {
		return e
	}
	goal, e := readStoryMethodAdmittedGoalTx(ctx, tx, run.Scope, run.ProductionDomain.InvocationID)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(goal, run.StoryMethodIdea.AdmittedGoal) {
		return invocationError("STORY_METHOD_SOURCE_CHANGED", "原受理本次目标或固定方法已变化")
	}
	r := run.StoryOutlineSelection.Request
	if original.Idea != r.Idea || original.BriefID != r.BriefID || original.BriefRevision != r.BriefRevision || original.BriefDigest != r.BriefDigest {
		return invocationError("STORY_METHOD_SOURCE_CHANGED", "本次结构不是原方法明确输入")
	}
	brief, e := data.ReadStoryOutlineBriefTx(ctx, tx, data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}, run.Scope.ProjectID, run.Scope.BranchID)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(brief, run.StoryOutlineSelection.Brief) {
		return invocationError("STORY_METHOD_SOURCE_CHANGED", "原简报已经改变")
	}
	return nil
}
func (a *Activities) checkStoryMethodIdeaConfiguration(run Run) error {
	if run.StoryMethodIdea == nil {
		return nil
	}
	if e := validateStoryMethodIdeaRun(run); e != nil {
		return e
	}
	_, config, e := a.Gateway.DomainMethodConfiguration("text.generate")
	if e != nil {
		return e
	}
	if config != run.StoryMethodIdea.ConfigurationID {
		return invocationError("STORY_METHOD_CONFIGURATION_CHANGED", "原文字服务配置已经变化")
	}
	return nil
}
