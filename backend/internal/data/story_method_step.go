package data

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
	"sort"
)

func storyActionConflict(message string) error {
	return domain.E("story_method_action_conflict", message)
}
func lockStoryActionParent(ctx context.Context, tx pgx.Tx, id string) error {
	_, e := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "production:"+id)
	return e
}
func storyStepProject(ctx context.Context, tx pgx.Tx, p Principal, project, branch string) (domain.Row, error) {
	row, e := one(ctx, tx, "projects", project, project, true)
	if e != nil {
		return nil, e
	}
	if domain.String(row, "workspace_id") != p.WorkspaceID {
		return nil, domain.E("not_found", "项目不可读取")
	}
	if e = storySourceAccess(ctx, tx, p, project, branch, true); e != nil {
		return nil, e
	}
	br, e := branchRow(ctx, tx, project, branch)
	if e != nil {
		return nil, e
	}
	return branchContext(row, br), nil
}

// Caller must already hold parent -> project locks. This reads the original
// actor and exact current generation; client-supplied profile IDs confer no authority.
func storyStepSource(ctx context.Context, tx pgx.Tx, p Principal, project string, a domain.StoryMethodActionIdentityV1, operation string, kinds ...string) (domain.StoryMethodSourceSnapshotV1, error) {
	var out domain.StoryMethodSourceSnapshotV1
	if e := a.Validate(); e != nil {
		return out, e
	}
	var actor, branch, workspace, projectID, key, groupState, itemState, control string
	var iv, gv, itv int64
	var generation int
	var raw []byte
	var digest string
	e := tx.QueryRow(ctx, `SELECT p.actor_id::text,p.branch_id::text,p.workspace_id::text,p.project_id::text,i.revision,i.control,g.stage_key,g.revision,g.state,t.revision,t.generation,t.state,s.snapshot,s.snapshot_digest
 FROM story_method_invocations i JOIN production_plans p ON p.id=i.invocation_id JOIN story_method_groups g ON g.invocation_id=i.invocation_id
 JOIN story_method_items t ON t.group_id=g.id JOIN story_method_source_lineage s ON s.id=i.source_head_id
 WHERE i.invocation_id=$1 AND g.id=$2 AND t.id=$3`, a.InvocationID, a.GroupID, a.ItemID).Scan(&actor, &branch, &workspace, &projectID, &iv, &control, &key, &gv, &groupState, &itv, &generation, &itemState, &raw, &digest)
	if errors.Is(e, pgx.ErrNoRows) {
		return out, storyActionConflict("原阶段或原稿记录不存在")
	}
	if e != nil {
		return out, e
	}
	if actor != p.UserID || branch != a.BranchID || workspace != p.WorkspaceID || projectID != project {
		return out, domain.E("not_found", "当前身份不能执行这份方法")
	}
	stageAllowed := key == "structure"
	acceptedAllowed := false
	if len(kinds) > 0 && in(kinds[0], "reference-first-frame", "reference-direction", "reference-retire") {
		stageAllowed = (key == "sample" || key == "coverage") && itemState == "waiting_input"
	}
	if len(kinds) > 0 && (kinds[0] == "take-select" || kinds[0] == "coverage-confirm") {
		stageAllowed = (key == "direction" || key == "sample" || key == "coverage") && itemState == "accepted"
		acceptedAllowed = true
		if kinds[0] == "coverage-confirm" && key == "direction" {
			stageAllowed = false
		}
	}
	if len(kinds) > 0 && kinds[0] == "edit" {
		stageAllowed = key == "sound-edit" && itemState == "waiting_input"
		var priorReady bool
		if e = tx.QueryRow(ctx, `SELECT NOT EXISTS(SELECT 1 FROM story_method_groups b JOIN story_method_groups g ON b.invocation_id=g.invocation_id WHERE g.id=$1 AND b.ordinal<g.ordinal AND (b.state<>'accepted' OR b.accepted_result_id IS NULL))`, a.GroupID).Scan(&priorReady); e != nil {
			return out, e
		}
		stageAllowed = stageAllowed && priorReady
	}
	if control != "" || !stageAllowed || groupState == "accepted" || itemState == "accepted" && !acceptedAllowed || groupState == "blocked" {
		return out, storyActionConflict("原阶段当前不允许修改结构")
	}
	if iv != a.ExpectedInvocationRevision || gv != a.ExpectedGroupRevision || itv != a.ExpectedItemRevision || generation != a.Generation || digest != a.SourceDigest {
		return out, storyActionConflict("阶段、代次或来源已经变化，请保留原提交并核对")
	}
	var pending bool
	e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM story_method_operations WHERE invocation_id=$1 AND state IN ('prepared','running','unknown') AND id<>$2)`, a.InvocationID, operation).Scan(&pending)
	if e != nil {
		return out, e
	}
	if pending {
		return out, storyActionConflict("本方法还有原操作待核对，不能提交另一份修改")
	}
	if json.Unmarshal(raw, &out) != nil {
		return out, storyActionConflict("原稿记录不可核对")
	}
	pin, e := domain.StoryMethodSnapshotDigest(out)
	if e != nil || pin != digest {
		return out, storyActionConflict("原稿摘要不一致")
	}
	current, e := ResolveStoryMethodSourceTx(ctx, tx, p, project, a.BranchID, out.Source)
	if e != nil {
		return out, e
	}
	pin, e = domain.StoryMethodSnapshotDigest(current)
	if e != nil || pin != digest {
		return out, storyActionConflict("原稿有方法外修改，请先明确核对来源变化")
	}
	return out, nil
}

func storyStructureCommand(p Principal, project string, r domain.StoryMethodStepRequestV1, s domain.StoryMethodSourceSnapshotV1) (domain.Command, error) {
	a := r.Action
	c := domain.Command{SchemaVersion: 1, CommandID: domain.StoryMethodDerivedID(a.MessageID, "command", r.Operation.Kind), CorrelationID: a.MessageID, WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: a.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{}}
	if e := r.Operation.Validate(); e != nil {
		return c, e
	}
	body := domain.Row{"id": s.Source.ScriptDocumentID}
	switch r.Operation.Kind {
	case "subject-associate":
		c.Type = "script.save"
		body["blocks"], body["scenes"] = s.Document.Blocks, s.Document.Scenes
		body["storySubject"] = storySubjectMutation{Request: *r.Operation.Subject, EntityID: domain.StoryMethodDerivedID(a.MessageID, "subject", "entity"), ReferenceID: domain.StoryMethodDerivedID(a.MessageID, "subject", "reference")}
	case "subject-update":
		c.Type = "script.save"
		body["blocks"], body["scenes"] = s.Document.Blocks, s.Document.Scenes
		body["storySubjectUpdate"] = r.Operation.SubjectUpdate
	case "subject-remove":
		c.Type = "script.save"
		body["blocks"], body["scenes"] = s.Document.Blocks, s.Document.Scenes
		body["storySubjectRemove"] = r.Operation.SubjectRemove
	case "script-save":
		c.Type = "script.save"
		body["blocks"] = r.Operation.Save.Blocks
		body["scenes"] = r.Operation.Save.Scenes
	case "requirement-upsert":
		v := r.Operation.Requirement
		c.Type = "coverage.requirement.upsert"
		body["requirementId"] = v.ID
		body["text"] = v.Text
		body["blockId"] = v.BlockID
		body["start"] = v.Start
		body["end"] = v.End
		body["disposition"] = v.Disposition
		body["reason"] = v.Reason
	case "shot-propose":
		v := r.Operation.Propose
		c.Type = "script.shots.propose"
		body["proposalId"] = v.ID
		body["requirementId"] = v.RequirementID
		body["title"] = v.Title
		body["description"] = v.Description
		body["durationSeconds"] = v.DurationSeconds
	case "shot-apply":
		c.Type = "script.shots.apply"
		body["proposalId"] = r.Operation.Apply.ProposalID
		body["confirmed"] = r.Operation.Apply.Confirmed
	default:
		return c, domain.E("story_method_action_invalid", "未知结构操作")
	}
	c.Payload = marshalJSON(body)
	return c, nil
}
func currentStorySource(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, previous domain.StoryMethodSourceSnapshotV1) (domain.StoryMethodSourceSnapshotV1, error) {
	selection := previous.Source
	if e := tx.QueryRow(ctx, `SELECT revision FROM script_documents WHERE id=$1 AND project_id=$2 AND branch_id=$3`, selection.ScriptDocumentID, c.ProjectID, c.BranchID).Scan(&selection.ScriptRevision); e != nil {
		return previous, e
	}
	return ResolveStoryMethodSourceTx(ctx, tx, p, c.ProjectID, c.BranchID, selection)
}
func compileStoryStep(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, r domain.StoryMethodStepRequestV1, operation string) (out domain.StoryMethodStepPlanV1, returned error) {
	if r.Operation.Kind == "outline-apply" {
		return compileStoryMethodOutline(ctx, tx, p, project, r, operation)
	}
	before, e := storyStepSource(ctx, tx, p, domain.String(project, "id"), r.Action, operation, r.Operation.Kind)
	if e != nil {
		return out, e
	}
	c, e := storyStructureCommand(p, domain.String(project, "id"), r, before)
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution(storyOperationPrimitiveKind(r.Operation))}
	x.storySubjectAllowed = r.Operation.Subject != nil || r.Operation.SubjectUpdate != nil || r.Operation.SubjectRemove != nil
	if r.Operation.Kind == "reference-first-frame" {
		c, e = storyFirstFrameCommand(ctx, tx, p, domain.String(project, "id"), r, before)
	}
	if r.Operation.Kind == "reference-direction" || r.Operation.Kind == "reference-retire" {
		c, e = storyDirectionCommand(ctx, tx, p, domain.String(project, "id"), r, before)
	}
	if r.Operation.Kind == "take-select" || r.Operation.Kind == "coverage-confirm" {
		c, e = storySelectedResultCommand(ctx, tx, p, domain.String(project, "id"), r, before)
	}
	if r.Operation.Kind == "edit" {
		c, e = storyEditingCommand(x, r, before)
	}
	if e != nil {
		return out, e
	}
	if _, e = tx.Exec(ctx, "SAVEPOINT story_method_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT story_method_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT story_method_preview")
	}()
	x.c = c
	if r.Operation.Kind == "reference-first-frame" || r.Operation.Kind == "reference-direction" {
		if e = storyFirstFrameReads(x); e != nil {
			return out, e
		}
	}
	if e = x.apply(); e == nil {
		e = x.finishFilmPrimitive()
	}
	if e != nil {
		return out, e
	}
	if len(x.changes) == 0 {
		return out, domain.E("no_change", "当前操作没有修改")
	}
	after, e := currentStorySource(ctx, tx, p, c, before)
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
	x.c.Scope = normalizedFilmScope(x.c.Scope)
	out = domain.StoryMethodStepPlanV1{SchemaVersion: 1, Kind: "story-method-step-plan", Request: r, Command: x.c, Changes: normalizedFilmChanges(x.changes), ReadResources: reads, BeforeSource: &before, AfterSource: after, AfterSourceDigest: digest, RequiredEditLeases: leases}
	out = normalizeStoryStepPlan(out)
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
func (s *Store) PreviewStoryMethodStep(ctx context.Context, p Principal, project string, r domain.StoryMethodStepRequestV1) (domain.StoryMethodStepPlanV1, error) {
	var out domain.StoryMethodStepPlanV1
	if e := r.Action.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockStoryActionParent(ctx, tx, r.Action.InvocationID); e != nil {
		return out, e
	}
	row, e := storyStepProject(ctx, tx, p, project, r.Action.BranchID)
	if e != nil {
		return out, e
	}
	return compileStoryStep(ctx, tx, p, row, r, domain.StoryMethodDerivedID(r.Action.MessageID, "operation", r.Operation.Kind))
}

type storyMethodCommandBridge struct{ plan domain.StoryMethodStepPlanV1 }

func (b *storyMethodCommandBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	// Discover authority from the durable reservation before taking its parent.
	var id, actor, project, branch string
	e := tx.QueryRow(ctx, `SELECT o.invocation_id,p.actor_id::text,p.project_id::text,p.branch_id::text FROM story_method_operations o JOIN production_plans p ON p.id=o.invocation_id WHERE o.command_id=$1`, c.CommandID).Scan(&id, &actor, &project, &branch)
	if e != nil {
		return e
	}
	if id != b.plan.Request.Action.InvocationID || actor != p.UserID || project != c.ProjectID || branch != c.BranchID {
		return domain.E("forbidden", "原命令不属于这次方法动作")
	}
	return lockStoryActionParent(ctx, tx, id)
}
func (b *storyMethodCommandBridge) prepare(x *commandTx) {
	x.storySubjectAllowed = b.plan.Request.Operation.Subject != nil || b.plan.Request.Operation.SubjectUpdate != nil || b.plan.Request.Operation.SubjectRemove != nil
	x.film = newFilmExecution(storyOperationPrimitiveKind(b.plan.Request.Operation))
	x.film.collect = false
	if v := b.plan.Request.Operation.Outline; v != nil {
		x.ctx = storyMethodOutlineContext(x.ctx, b.plan.Request.Action.InvocationID, v.Proposal.RunID, b.plan.Command.CommandID)
	}
}
func storyPrimitiveKind(kind string) string {
	return "story-" + kind
}
func storyOperationPrimitiveKind(op domain.StoryMethodStructureOperationV1) string {
	if op.Kind == "edit" && op.Editing != nil {
		return storyPrimitiveKind(op.Editing.Operation.Kind)
	}
	return storyPrimitiveKind(op.Kind)
}
func rejectReservedStoryCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var occupied bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM story_method_operations WHERE command_id=$1)`, id).Scan(&occupied); e != nil {
		return e
	}
	if occupied {
		return storyActionConflict("此命令属于原方法动作，请从原动作入口核对")
	}
	return nil
}
func (b *storyMethodCommandBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	operation := domain.StoryMethodDerivedID(b.plan.Request.Action.MessageID, "operation", b.plan.Request.Operation.Kind)
	var state, canonical, hash string
	if e := tx.QueryRow(ctx, `SELECT state,canonical_request,request_hash FROM story_method_operations WHERE id=$1 AND command_id=$2 AND invocation_id=$3`, operation, c.CommandID, b.plan.Request.Action.InvocationID).Scan(&state, &canonical, &hash); e != nil {
		return e
	}
	semantic := c
	semantic.EditLeases = nil
	if state != "prepared" || canonical != string(marshalJSON(semantic)) || hash != Hash(canonical) {
		return storyActionConflict("原保留命令与本次内容不一致")
	}
	if e := CheckProjectProductionAllowedTx(ctx, tx, p.WorkspaceID, c.ProjectID); e != nil {
		return e
	}
	var enabled, withinDeadline bool
	if e := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=i.dependency_lock->>'installId' AND s.workspace_id=$2 AND s.project_id=$3 AND s.status='enabled' AND s.dependency_lock_id=i.dependency_lock->>'id'),now()<i.created_at+make_interval(secs=>(i.budget->>'maxDurationSeconds')::integer) FROM story_method_invocations i WHERE invocation_id=$1`, b.plan.Request.Action.InvocationID, p.WorkspaceID, c.ProjectID).Scan(&enabled, &withinDeadline); e != nil {
		return e
	}
	if !enabled || !withinDeadline {
		return storyActionConflict("原安装或方法执行时限已变化，原操作未写入")
	}
	compiled, e := compileStoryStep(ctx, tx, p, project, b.plan.Request, operation)
	if e != nil {
		return e
	}
	if !sameTextRevisionJSON(marshalJSON(compiled), marshalJSON(b.plan)) {
		return storyActionConflict("原计划的完整变化或来源已改变，未写入")
	}
	return nil
}
func (b *storyMethodCommandBridge) verifyChanges(x *commandTx) error {
	if !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(x.changes)), marshalJSON(b.plan.Changes)) {
		return storyActionConflict("实际完整变更与核对计划不一致")
	}
	var after domain.StoryMethodSourceSnapshotV1
	var e error
	if b.plan.BeforeOriginal != nil {
		after, e = storyMethodPlannedOutlineSource(x.ctx, x.tx, x.p, x.c)
	} else if b.plan.BeforeSource != nil {
		after, e = currentStorySource(x.ctx, x.tx, x.p, x.c, *b.plan.BeforeSource)
	} else {
		return storyActionConflict("原来源类型不完整")
	}
	if e != nil {
		return e
	}
	digest, e := domain.StoryMethodSnapshotDigest(after)
	if e != nil {
		return e
	}
	if digest != b.plan.AfterSourceDigest {
		return storyActionConflict("实际原件变化与核对计划不一致")
	}
	return nil
}
