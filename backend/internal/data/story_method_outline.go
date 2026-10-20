package data

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"sort"
)

type storyMethodOutlineContextKey struct{}
type storyMethodOutlineAuthority struct{ Parent, RunID, CommandID string }

func storyMethodOutlineContext(ctx context.Context, parent, runID, command string) context.Context {
	return context.WithValue(ctx, storyMethodOutlineContextKey{}, storyMethodOutlineAuthority{parent, runID, command})
}
func guardStoryMethodOutlineProposal(ctx context.Context, tx pgx.Tx, r domain.StoryOutlineRequest) error {
	var parent string
	e := tx.QueryRow(ctx, `SELECT invocation_id FROM story_method_operations WHERE run_id=$1 AND kind='creative-idea'`, r.Proposal.RunID).Scan(&parent)
	if e == pgx.ErrNoRows {
		return nil
	}
	if e != nil {
		return e
	}
	bound, ok := ctx.Value(storyMethodOutlineContextKey{}).(storyMethodOutlineAuthority)
	if !ok || bound.Parent != parent || bound.RunID != r.Proposal.RunID || bound.CommandID != r.CommandID {
		return storyActionConflict("这份结构候选属于原方法，请从该方法核对并应用")
	}
	return nil
}

// This is a different source arm from an existing script. It can only consume
// the real candidate from the original method child; no invented origin ID is accepted.
func storyMethodOriginalForApply(ctx context.Context, tx pgx.Tx, p Principal, project string, r domain.StoryMethodStepRequestV1, operation string) (domain.StoryMethodOriginalIdeaV1, error) {
	var out domain.StoryMethodOriginalIdeaV1
	if e := r.Action.Validate(); e != nil {
		return out, e
	}
	if e := r.Operation.Validate(); e != nil {
		return out, e
	}
	a := r.Action
	var actor, workspace, pr, branch, stage, gs, ts, control, digest, runState, opState string
	var iv, gv, tv int64
	var generation int
	var head, runID *string
	var raw, runData []byte
	e := tx.QueryRow(ctx, `SELECT p.actor_id::text,p.workspace_id::text,p.project_id::text,p.branch_id::text,i.revision,i.control,i.input,i.source_head_id::text,i.initial_source_digest,g.stage_key,g.revision,g.state,t.revision,t.generation,t.state,t.run_id FROM story_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN story_method_groups g ON g.invocation_id=i.invocation_id JOIN story_method_items t ON t.group_id=g.id WHERE i.invocation_id=$1 AND g.id=$2 AND t.id=$3`, a.InvocationID, a.GroupID, a.ItemID).Scan(&actor, &workspace, &pr, &branch, &iv, &control, &raw, &head, &digest, &stage, &gv, &gs, &tv, &generation, &ts, &runID)
	if e != nil {
		return out, e
	}
	if actor != p.UserID || workspace != p.WorkspaceID || pr != project || branch != a.BranchID {
		return out, domain.E("not_found", "当前身份不能读取原结构候选")
	}
	var input domain.StoryMethodInputV1
	if json.Unmarshal(raw, &input) != nil || input.Original == nil || input.Saved != nil || head != nil || control != "" || stage != "structure" || gs == "accepted" || gs == "blocked" || ts != "waiting_review" || runID == nil || *runID != r.Operation.Outline.Proposal.RunID || iv != a.ExpectedInvocationRevision || gv != a.ExpectedGroupRevision || tv != a.ExpectedItemRevision || generation != a.Generation || digest != a.SourceDigest || domain.StoryMethodOriginalDigest(*input.Original) != digest {
		return out, storyActionConflict("原话、代次或待核对的结构候选已变化")
	}
	if e = tx.QueryRow(ctx, `SELECT r.state,r.data,o.state FROM runtime_runs r JOIN story_method_operations o ON o.run_id=r.id WHERE r.id=$1 AND o.invocation_id=$2 AND o.item_id=$3 AND o.generation=$4 AND o.kind='creative-idea'`, *runID, a.InvocationID, a.ItemID, a.Generation).Scan(&runState, &runData, &opState); e != nil {
		return out, e
	}
	var saved struct {
		StoryMethodIdea *struct {
			Request struct {
				Action domain.StoryMethodActionIdentityV1 `json:"action"`
			} `json:"request"`
		} `json:"storyMethodIdea"`
	}
	if json.Unmarshal(runData, &saved) != nil || saved.StoryMethodIdea == nil || saved.StoryMethodIdea.Request.Action.InvocationID != a.InvocationID || saved.StoryMethodIdea.Request.Action.ItemID != a.ItemID || saved.StoryMethodIdea.Request.Action.SourceDigest != digest || runState != "succeeded" || opState != "waiting_review" {
		return out, storyActionConflict("原结构运行未形成可确认候选")
	}
	var pending bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM story_method_operations WHERE invocation_id=$1 AND state IN('prepared','running','unknown') AND id<>$2)`, a.InvocationID, operation).Scan(&pending); e != nil {
		return out, e
	}
	if pending {
		return out, storyActionConflict("原方法还有操作待核对")
	}
	return *input.Original, nil
}

// The trial source is explicitly prospective. Its origin proof is compiled
// from the original command payload, and finish verifies it again from the
// actual committed command row before storing any source lineage.
func storyMethodPlannedOutlineSource(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) (domain.StoryMethodSourceSnapshotV1, error) {
	var payload domain.StoryOutlineApplyPayload
	if e := json.Unmarshal(c.Payload, &payload); e != nil {
		return domain.StoryMethodSourceSnapshotV1{}, e
	}
	s := domain.StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: payload.Plan.ScriptDocumentID, ScriptRevision: 1}
	out, e := ResolveStoryMethodSourceTx(ctx, tx, p, c.ProjectID, c.BranchID, s)
	if e != nil {
		return out, e
	}
	out.Source.Kind = "outline-script"
	out.Source.OriginOutlineCommandID = c.CommandID
	out.OutlineProof = &domain.StoryMethodOutlineProofV1{CommandID: c.CommandID, PlanSHA256: Hash(string(marshalJSON(payload.Plan))), InputDigest: payload.Plan.InputDigest}
	return out, nil
}
func compileStoryMethodOutline(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, r domain.StoryMethodStepRequestV1, operation string) (out domain.StoryMethodStepPlanV1, returned error) {
	pr := domain.String(project, "id")
	original, e := storyMethodOriginalForApply(ctx, tx, p, pr, r, operation)
	if e != nil {
		return out, e
	}
	a := r.Action
	req := domain.StoryOutlineRequest{SchemaVersion: 1, CommandID: domain.StoryMethodDerivedID(a.MessageID, "command", "outline-apply"), BranchID: a.BranchID, Proposal: r.Operation.Outline.Proposal, Draft: r.Operation.Outline.Draft}
	ctx = storyMethodOutlineContext(ctx, a.InvocationID, req.Proposal.RunID, req.CommandID)
	plan, e := loadStoryOutlinePlan(ctx, tx, p, pr, req)
	if e != nil {
		return out, e
	}
	c := domain.Command{SchemaVersion: 1, CommandID: req.CommandID, CorrelationID: a.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: pr, BranchID: a.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: domain.StoryOutlineApply, Payload: marshalJSON(domain.StoryOutlineApplyPayload{Request: req, Plan: plan}), Scope: plan.CommandScope, ExpectedRevisions: plan.ExpectedRevisions}
	if _, e = tx.Exec(ctx, "SAVEPOINT story_method_outline_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT story_method_outline_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT story_method_outline_preview")
	}()
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution(storyPrimitiveKind("outline-apply"))}
	if e = x.apply(); e == nil {
		e = x.finishFilmPrimitive()
	}
	if e != nil {
		return out, e
	}
	after, e := storyMethodPlannedOutlineSource(ctx, tx, p, c)
	if e != nil {
		return out, e
	}
	digest, e := domain.StoryMethodSnapshotDigest(after)
	if e != nil {
		return out, e
	}
	reads := []domain.FilmResourceVersionV1{}
	for _, v := range x.film.reads {
		reads = append(reads, v)
	}
	sort.Slice(reads, func(i, j int) bool {
		return reads[i].ResourceType+reads[i].ResourceID < reads[j].ResourceType+reads[j].ResourceID
	})
	leases, e := x.requiredEditLeases()
	if e != nil {
		return out, e
	}
	out = domain.StoryMethodStepPlanV1{SchemaVersion: 1, Kind: "story-method-step-plan", Request: r, Command: c, Changes: normalizedFilmChanges(x.changes), ReadResources: reads, BeforeOriginal: &original, AfterSource: after, AfterSourceDigest: digest, RequiredEditLeases: leases}
	out = normalizeStoryStepPlan(out)
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
