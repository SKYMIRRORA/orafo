package data

import (
	"context"
	"encoding/json"
	"reflect"
	"sort"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

func seriesStepConflict(message string) error { return domain.E("series_action_conflict", message) }
func seriesStepScope(p Principal, project, branch string) domain.SeriesScopeV1 {
	return domain.SeriesScopeV1{WorkspaceID: p.WorkspaceID, ProjectID: project, BranchID: branch, ActorID: p.UserID}
}
func lockSeriesStep(ctx context.Context, tx pgx.Tx, id string) error {
	_, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", "production:"+id)
	return e
}

type seriesStepState struct {
	Plan        domain.SeriesAdaptationInitialPlanV1
	Draft       domain.SeriesVariantDraftV1
	Spec        domain.SeriesVariantSpecV1
	Protections []domain.SeriesProtectionV1
	Target      string
}

func seriesStepStateTx(ctx context.Context, tx pgx.Tx, p Principal, project string, r domain.SeriesStepRequestV1) (out seriesStepState, e error) {
	return seriesStepStateModeTx(ctx, tx, p, project, r, false)
}

func seriesStepStateModeTx(ctx context.Context, tx pgx.Tx, p Principal, project string, r domain.SeriesStepRequestV1, continuation bool) (out seriesStepState, e error) {
	var actor, workspace, proj, branch, stage, control, accepted string
	var revision, version int64
	var raw, draft, spec, view []byte
	var active, enabled, within bool
	e = tx.QueryRow(ctx, `SELECT n.actor_id::text,n.workspace_id::text,n.project_id::text,n.branch_id::text,n.revision,n.stage,n.control,n.plan,n.draft,v.revision,v.spec,v.adaptation,COALESCE(v.accepted_plan_digest,''),
 EXISTS(SELECT 1 FROM series_adaptation_actions a WHERE a.invocation_id=n.invocation_id AND a.state='received' AND a.operation_id::text<>$3) OR EXISTS(SELECT 1 FROM series_adaptation_generations g WHERE g.invocation_id=n.invocation_id AND g.variant_key=$2 AND g.state IN('queued','running','unknown') AND (NOT $4 OR g.operation_id::text<>$3)),
 EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.workspace_id=n.workspace_id::text AND s.project_id=n.project_id::text AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),
 now()<n.created_at+make_interval(secs=>(n.plan->'input'->'budget'->>'wallTimeSeconds')::integer)
 FROM series_adaptation_invocations n JOIN series_adaptation_variants v ON v.invocation_id=n.invocation_id AND v.variant_key=$2 WHERE n.invocation_id=$1`, r.InvocationID, r.VariantKey, r.OperationID, continuation).Scan(&actor, &workspace, &proj, &branch, &revision, &stage, &control, &raw, &view, &version, &spec, &draft, &accepted, &active, &enabled, &within)
	if e != nil {
		return out, e
	}
	if actor != p.UserID || workspace != p.WorkspaceID || proj != project || branch != r.BranchID {
		return out, domain.E("not_found", "此身份不能修改原适配制作")
	}
	if revision != r.ExpectedRevision || version != r.ExpectedVariantRevision || control != "" || stage != "adaptation" || active || !enabled || !within {
		return out, seriesStepConflict("原制作版本、待核对操作、安装或时限已变化")
	}
	var w struct {
		SourceConfirmedDigest string                      `json:"sourceConfirmedDigest"`
		MatrixConfirmedDigest string                      `json:"matrixConfirmedDigest"`
		Protections           []domain.SeriesProtectionV1 `json:"protections"`
	}
	if json.Unmarshal(raw, &out.Plan) != nil || json.Unmarshal(view, &w) != nil || json.Unmarshal(spec, &out.Spec) != nil || json.Unmarshal(draft, &out.Draft) != nil {
		return out, seriesStepConflict("原适配方案或完整编辑稿无法核验")
	}
	exact, e := domain.CompileSeriesAdaptationInitialPlanV1(r.InvocationID, out.Plan.Input, out.Plan.Master, out.Plan.MaxConcurrent)
	if e != nil || !reflect.DeepEqual(exact, out.Plan) || out.Plan.Master.Scope != seriesStepScope(p, project, r.BranchID) || w.SourceConfirmedDigest != out.Plan.MasterDigest || w.MatrixConfirmedDigest != out.Plan.MatrixDigest {
		return out, seriesStepConflict("原固定来源或人工确认无法核验")
	}
	out.Protections = w.Protections
	check, e := domain.CheckSeriesVariantPlanV1(out.Plan, w.Protections, out.Draft)
	if e != nil || check.PlanDigest != r.ExpectedPlanDigest || out.Spec.Key != r.VariantKey {
		return out, seriesStepConflict("本版完整方案尚未确认或已变化")
	}
	if r.Kind == "speech" {
		if _, e = domain.CheckSeriesSpeechTextV1(out.Plan, w.Protections, out.Draft); e != nil {
			return out, e
		}
	} else if !check.ReadyForSample || accepted != r.ExpectedPlanDigest {
		return out, seriesStepConflict("本版完整方案尚未确认或已变化")
	}
	for i, v := range out.Plan.Variants {
		if v.Key == r.VariantKey {
			out.Target = v.OutputEntityID
			if !reflect.DeepEqual(out.Spec, out.Plan.Input.Variants[i]) {
				return out, seriesStepConflict("原版本规格已改变")
			}
		}
	}
	if out.Target == "" {
		return out, seriesStepConflict("原版本输出身份不存在")
	}
	if e = VerifyFrozenSeriesMasterTx(ctx, tx, p, out.Plan.Master); e != nil {
		return out, e
	}
	return out, nil
}
func compileSeriesStep(ctx context.Context, tx pgx.Tx, p Principal, project domain.Row, r domain.SeriesStepRequestV1) (out domain.SeriesStepPlanV1, returned error) {
	if e := r.Validate(); e != nil {
		return out, e
	}
	var state seriesStepState
	var e error
	if r.Kind != "package-publish" {
		state, e = seriesStepStateTx(ctx, tx, p, domain.String(project, "id"), r)
		if e != nil {
			return out, e
		}
	}
	kind := "image"
	if state.Spec.Kind == "video" {
		kind = "video"
	}
	c := domain.Command{SchemaVersion: 1, CommandID: domain.SeriesAdaptationDerivedIDV1(r.OperationID, "command", r.Kind), CorrelationID: r.OperationID, WorkspaceID: p.WorkspaceID, ProjectID: domain.String(project, "id"), BranchID: r.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: "entity.create", Scope: domain.Scope{EntityIDs: []string{state.Target}}, ExpectedRevisions: map[string]int64{state.Target: 0}, Payload: marshalJSON(domain.Row{"id": state.Target, "type": kind, "title": state.Spec.Title, "content": "", "x": 0, "y": 0})}
	if r.Kind == "package-publish" {
		c, e = seriesPackageCommand(ctx, tx, p, project, r)
		if e != nil {
			return out, e
		}
	}
	if r.Kind == "candidate-adopt" {
		var raw, review, adoption []byte
		if e = tx.QueryRow(ctx, `SELECT candidate,review,adopted FROM series_adaptation_variants WHERE invocation_id=$1 AND variant_key=$2`, r.InvocationID, r.VariantKey).Scan(&raw, &review, &adoption); e != nil {
			return out, e
		}
		var approved domain.SeriesCandidateReviewV1
		if len(adoption) > 0 && string(adoption) != "null" {
			var old domain.SeriesCandidateAdoptionV1
			if json.Unmarshal(adoption, &old) != nil || old.Validate() != nil {
				return out, seriesStepConflict("原采用记录无法完整核验")
			}
			if old.PlanDigest == r.ExpectedPlanDigest && sameTextRevisionJSON(marshalJSON(old.Candidate), marshalJSON(r.Candidate)) {
				return out, seriesStepConflict("此候选已经明确采用，请读取原采用记录")
			}
		}
		h, _ := domain.SeriesBoardCandidateDigestV1(*r.Candidate)
		if !sameTextRevisionJSON(raw, marshalJSON(r.Candidate)) || json.Unmarshal(review, &approved) != nil || approved.Decision.ValidateForCandidate(*r.Candidate) != nil || approved.Decision.Decision != "pass" || approved.Decision.CandidateDigest != h || approved.ActorID != p.UserID {
			return out, seriesStepConflict("候选尚未由当前操作者逐项核对，未采用")
		}
		if e = VerifySeriesBoardCandidateTx(ctx, tx, p, c.ProjectID, c.BranchID, r.InvocationID, r.VariantKey, state.Target, r.ExpectedPlanDigest, *r.Candidate); e != nil {
			return out, e
		}
		c.Type = "take.select"
		c.Payload = marshalJSON(domain.Row{"id": r.Candidate.TakeID})
		c.ExpectedRevisions = map[string]int64{}
	}
	x := &commandTx{ctx: ctx, tx: tx, p: p, c: c, project: project, changes: []domain.Change{}, revisions: map[string]int64{}, film: newFilmExecution("series-" + r.Kind)}
	if r.Kind == "speech" {
		if c, e = x.seriesSpeechCommand(r, state); e != nil {
			return out, e
		}
		x.c = c
	}
	if _, e = tx.Exec(ctx, "SAVEPOINT series_preview"); e != nil {
		return out, e
	}
	defer func() {
		_, e := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT series_preview")
		if returned == nil && e != nil {
			returned = e
		}
		_, _ = tx.Exec(ctx, "RELEASE SAVEPOINT series_preview")
	}()
	if e = x.apply(); e == nil {
		e = x.finishFilmPrimitive()
	}
	if e != nil {
		return out, e
	}
	if r.Kind == "output-create" && len(x.changes) != 2 {
		return out, seriesStepConflict("建立输出位置必须仅生成一个对象和一个画布入口")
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
	out = domain.SeriesStepPlanV1{SchemaVersion: 1, Kind: "series-step-plan", Scope: seriesStepScope(p, c.ProjectID, c.BranchID), Request: r, Command: x.c, Changes: normalizedFilmChanges(x.changes), ReadResources: reads, RequiredEditLeases: leases, DraftDigest: Hash(string(marshalJSON(state.Draft)))}
	if r.Kind == "package-publish" {
		out.DraftDigest = r.Package.Plan.Manifest.MaterialDigest
	}
	out = normalizeSeriesStep(out)
	out.Digest = Hash(string(marshalJSON(out)))
	return out, nil
}
func (s *Store) PreviewSeriesAdaptationStep(ctx context.Context, p Principal, project string, r domain.SeriesStepRequestV1) (domain.SeriesStepPlanV1, error) {
	var out domain.SeriesStepPlanV1
	if e := r.Validate(); e != nil {
		return out, e
	}
	tx, e := s.Pool.Begin(ctx)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if e = lockSeriesStep(ctx, tx, r.InvocationID); e != nil {
		return out, e
	}
	row, e := storyStepProject(ctx, tx, p, project, r.BranchID)
	if e != nil {
		return out, e
	}
	return compileSeriesStep(ctx, tx, p, row, r)
}

type seriesCommandBridge struct{ plan domain.SeriesStepPlanV1 }

func (b *seriesCommandBridge) lockParent(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command) error {
	var id, actor, project, branch, workspace string
	e := tx.QueryRow(ctx, `SELECT n.invocation_id,n.actor_id::text,n.project_id::text,n.branch_id::text,n.workspace_id::text FROM series_adaptation_steps s JOIN series_adaptation_invocations n ON n.invocation_id=s.invocation_id WHERE s.command_id=$1`, c.CommandID).Scan(&id, &actor, &project, &branch, &workspace)
	if e != nil {
		return e
	}
	if id != b.plan.Request.InvocationID || actor != p.UserID || workspace != p.WorkspaceID || project != c.ProjectID || branch != c.BranchID {
		return domain.E("forbidden", "原操作不属于本次适配制作")
	}
	return lockSeriesStep(ctx, tx, id)
}
func (b *seriesCommandBridge) before(ctx context.Context, tx pgx.Tx, p Principal, c domain.Command, project domain.Row) error {
	receipt, e := scanSeriesStepReceipt(tx.QueryRow(ctx, "SELECT "+seriesStepColumns+" FROM series_adaptation_actions WHERE operation_id=$1", b.plan.Request.OperationID))
	if e != nil {
		return e
	}
	semantic := c
	semantic.EditLeases = nil
	if receipt.State != "received" || !sameTextRevisionJSON(marshalJSON(receipt.Request), marshalJSON(b.plan)) || !sameTextRevisionJSON(marshalJSON(semantic), marshalJSON(b.plan.Command)) {
		return seriesStepConflict("原保留操作的身份或完整内容不一致")
	}
	compiled, e := compileSeriesStep(ctx, tx, p, project, b.plan.Request)
	if e != nil {
		return e
	}
	if !sameTextRevisionJSON(marshalJSON(compiled), marshalJSON(b.plan)) {
		return seriesStepConflict("核对后的完整修改或来源已改变")
	}
	return nil
}
func (b *seriesCommandBridge) prepare(x *commandTx) {
	x.film = newFilmExecution("series-" + b.plan.Request.Kind)
	x.film.collect = false
}
func (b *seriesCommandBridge) verifyChanges(x *commandTx) error {
	if !sameTextRevisionJSON(marshalJSON(normalizedFilmChanges(x.changes)), marshalJSON(b.plan.Changes)) {
		return seriesStepConflict("实际完整修改与预览不一致")
	}
	return nil
}
func rejectReservedSeriesCommand(ctx context.Context, tx pgx.Tx, id string) error {
	var yes bool
	if e := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM series_adaptation_steps WHERE command_id=$1)", id).Scan(&yes); e != nil {
		return e
	}
	if yes {
		return seriesStepConflict("此命令属于原系列适配，请在原记录核对")
	}
	return nil
}
