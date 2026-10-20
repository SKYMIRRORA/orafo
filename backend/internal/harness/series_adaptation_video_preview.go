package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"reflect"
)

// The editable source graph has a derived project ID. Until the user imports
// it, its assets still belong to the original admitted project. Remap only this
// verified graph identity before the original scoped asset resolver checks it.
func (s *SeriesLocal) resolveSeriesEditableMedia(ctx context.Context, scope Scope, editableProject string, source domain.RenderSource) (string, error) {
	if source.ProjectID != editableProject || !domain.ValidProjectRecipeID(editableProject) {
		return "", invocationError("SERIES_RENDER_UNVERIFIABLE", "原可编辑来源的项目身份不一致")
	}
	source.ProjectID = scope.ProjectID
	return s.ResolveMedia(ctx, scope, source)
}

type SeriesVideoRenderRequestV1 struct {
	SchemaVersion           int                              `json:"schemaVersion"`
	InvocationID            string                           `json:"invocationId"`
	OperationID             string                           `json:"operationId"`
	BranchID                string                           `json:"branchId"`
	ExpectedRevision        int64                            `json:"expectedRevision"`
	VariantKey              string                           `json:"variantKey"`
	ExpectedVariantRevision int64                            `json:"expectedVariantRevision"`
	ExpectedPlanDigest      string                           `json:"expectedPlanDigest"`
	Generation              int                              `json:"generation"`
	Dubbing                 *domain.SeriesDubbingSelectionV1 `json:"dubbing,omitempty"`
}

func (v SeriesVideoRenderRequestV1) validate(scope Scope) error {
	base := SeriesBoardRenderRequestV1{SchemaVersion: v.SchemaVersion, InvocationID: v.InvocationID, OperationID: v.OperationID, BranchID: v.BranchID, ExpectedRevision: v.ExpectedRevision, VariantKey: v.VariantKey, ExpectedVariantRevision: v.ExpectedVariantRevision, ExpectedPlanDigest: v.ExpectedPlanDigest, Generation: v.Generation}
	if e := base.validate(scope); e != nil {
		return e
	}
	if v.Dubbing != nil {
		return runtimeDomainError(v.Dubbing.Validate())
	}
	return nil
}
func (v *SeriesVideoRenderRequestV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesVideoRenderRequestV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"schemaVersion", "invocationId", "operationId", "branchId", "expectedRevision", "variantKey", "expectedVariantRevision", "expectedPlanDigest", "generation"}, []string{"dubbing"}); e != nil {
		return e
	}
	*v = SeriesVideoRenderRequestV1(p)
	return nil
}

type SeriesVideoRenderPreviewV1 struct {
	SchemaVersion       int                        `json:"schemaVersion"`
	Kind                string                     `json:"kind"`
	Scope               SkillInvocationScopeV1     `json:"scope"`
	Request             SeriesVideoRenderRequestV1 `json:"request"`
	RenderID            string                     `json:"renderId"`
	MasterDigest        string                     `json:"masterDigest"`
	VariantPlanDigest   string                     `json:"variantPlanDigest"`
	ProtectionDigest    string                     `json:"protectionDigest"`
	CompilationDigest   string                     `json:"compilationDigest"`
	RenderPlan          domain.RenderPlanV3        `json:"renderPlan"`
	SourceProjectSHA256 string                     `json:"sourceProjectSHA256"`
	Width               int                        `json:"width"`
	Height              int                        `json:"height"`
	VideoMilliseconds   int64                      `json:"videoMilliseconds"`
	Digest              string                     `json:"digest"`
	Dubbing             *SeriesAssemblyCandidateV1 `json:"dubbing,omitempty"`
}
type seriesVideoPrepared struct {
	preview  SeriesVideoRenderPreviewV1
	record   seriesInvocationRecord
	variant  SeriesAdaptationVariantV1
	compiled media.SeriesVideoCompilationV1
	source   domain.Snapshot
	audit    domain.Row
	dubbing  *domain.SeriesDubbingSourceV1
}

func seriesVideoRenderDigest(v SeriesVideoRenderPreviewV1) string {
	v.Digest = ""
	return imageHash(marshal(v))
}
func (s *SeriesLocal) prepareSeriesVideoTx(ctx context.Context, tx pgx.Tx, scope Scope, in SeriesVideoRenderRequestV1) (seriesVideoPrepared, error) {
	return s.prepareSeriesVideoModeTx(ctx, tx, scope, in, false)
}
func (s *SeriesLocal) prepareSeriesVideoModeTx(ctx context.Context, tx pgx.Tx, scope Scope, in SeriesVideoRenderRequestV1, continuation bool) (out seriesVideoPrepared, e error) {
	if e = in.validate(scope); e != nil {
		return out, e
	}
	if s.Compiler == nil || s.ResolveMedia == nil {
		return out, invocationError("SERIES_RENDER_UNAVAILABLE", "固定本地渲染与原件读取服务尚未就绪")
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return out, e
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return out, e
	}
	v, e := seriesInvocationTx(ctx, tx, in.InvocationID)
	if e != nil {
		return out, e
	}
	if v.Scope != invocationIdentity(scope) {
		return out, pgx.ErrNoRows
	}
	conflict := func(message string) (seriesVideoPrepared, error) {
		return out, invocationError("SERIES_RENDER_CONFLICT", message)
	}
	if (!continuation && v.Revision != in.ExpectedRevision || continuation && v.Revision < in.ExpectedRevision) || (!continuation && v.Control != "" || continuation && v.Control == "ended") || v.Stage != "adaptation" || v.Workspace.SourceConfirmedDigest != v.Plan.MasterDigest || v.Workspace.MatrixConfirmedDigest != v.Plan.MatrixDigest {
		return conflict("原阶段、版本或人工取舍已变化，请重新核对原记录")
	}
	var within, enabled, pending bool
	if e = tx.QueryRow(ctx, `SELECT now()<created_at+make_interval(secs=>(plan->'input'->'budget'->>'wallTimeSeconds')::integer),
 EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.workspace_id=n.workspace_id::text AND s.project_id=n.project_id::text AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),
 EXISTS(SELECT 1 FROM series_adaptation_generations g WHERE g.invocation_id=n.invocation_id AND g.variant_key=$2 AND g.state IN('queued','running','unknown') AND (NOT $3 OR g.operation_id<>$4)) OR EXISTS(SELECT 1 FROM series_adaptation_actions a WHERE a.invocation_id=n.invocation_id AND a.state='received')
 FROM series_adaptation_invocations n WHERE invocation_id=$1`, in.InvocationID, in.VariantKey, continuation, in.OperationID).Scan(&within, &enabled, &pending); e != nil {
		return out, e
	}
	if !within || !enabled || pending {
		return conflict("原制作时限、固定安装或本版原任务仍需核对；不会再次派发")
	}

	if e = data.VerifyFrozenSeriesMasterTx(s.Repo.seriesSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, v.Plan.Master); e != nil {
		return out, runtimeDomainError(e)
	}
	variants, e := seriesVariantsTx(ctx, tx, v)
	if e != nil {
		return out, e
	}
	var variant *SeriesAdaptationVariantV1
	for i := range variants {
		if variants[i].Key == in.VariantKey {
			variant = &variants[i]
			break
		}
	}
	if variant == nil || variant.Revision != in.ExpectedVariantRevision || variant.Draft == nil || variant.Check == nil || !variant.Check.ReadyForSample || variant.AcceptedPlanDigest != in.ExpectedPlanDigest || variant.Check.PlanDigest != in.ExpectedPlanDigest {
		return conflict("本版完整编辑稿尚未明确确认，或确认后已发生变化")
	}
	if variant.Spec.Kind != "video" || len(variant.Draft.Pieces) == 0 {
		return conflict("此入口仅制作已确认的实际视频片段")
	}
	cost := variant.Spec.DurationMS
	if cost <= 0 || (!continuation && v.Usage.VideoMilliseconds+cost > v.Plan.Input.Budget.MaxVideoMilliseconds) || v.Usage.VideoMilliseconds > v.Plan.Input.Budget.MaxVideoMilliseconds {
		return conflict("本次本地视频制作额度不足")
	}
	var previous int
	if e = tx.QueryRow(ctx, `SELECT COALESCE(max(generation),0) FROM series_adaptation_generations WHERE invocation_id=$1 AND variant_key=$2 AND kind='video'`, in.InvocationID, in.VariantKey).Scan(&previous); e != nil {
		return out, e
	}
	expectedGeneration := previous + 1
	if continuation {
		expectedGeneration = previous
	}
	if in.Generation != expectedGeneration || in.Generation > 1+v.Plan.Input.Budget.MaxRedosPerVariant {
		return conflict("请恢复本版原代次；新试样必须由用户明确发起")
	}
	renderID := domain.SeriesAdaptationDerivedIDV1(in.OperationID, "render", "fixed-video")
	var selected *SeriesAssemblyCandidateV1
	var dubbing *domain.SeriesDubbingSourceV1
	if variant.Spec.AudioPolicy == "dub" {
		if in.Dubbing == nil || in.Dubbing.Validate() != nil {
			return conflict("请完整试听当前已保存的拼接候选，再明确用于本版视频")
		}
		c, err := seriesAssemblyCandidateTx(ctx, tx, scope, in.InvocationID, in.VariantKey, in.Dubbing.OperationID)
		if err != nil {
			return out, err
		}
		if domain.RenderDigest(c) != in.Dubbing.CandidateDigest {
			return conflict("原完整音轨候选已经变化，请读取原记录核对")
		}
		source, err := data.ResolveSeriesAssemblySourceUseTx(s.Repo.seriesSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, c.Plan.Source.Request, true, in.OperationID)
		if err != nil {
			return out, err
		}
		if !reflect.DeepEqual(source, c.Plan.Source) {
			return conflict("本版声稿、实际校时或已采用声音已经变化，原拼接仍保留")
		}
		actual, err := s.loadSeriesAssemblyCandidate(ctx, scope, c)
		if err != nil {
			return out, err
		}
		if len(actual) == 0 {
			return conflict("原完整音轨字节无法核验")
		}
		selected = &c
		dubbing = &domain.SeriesDubbingSourceV1{Candidate: c.Candidate, Plan: c.Plan}
	} else if in.Dubbing != nil {
		return conflict("本版保留原声或静音的选择不能附加配音候选")
	}
	editableProject := ""
	for _, identity := range v.Plan.Variants {
		if identity.Key == in.VariantKey {
			editableProject = identity.EditProjectID
		}
	}
	compiled, editable, audit, e := media.CompileSeriesVideoWithDubbingV1(ctx, v.Plan, v.Workspace.Protections, *variant.Draft, dubbing, s.Compiler, func(ctx context.Context, source domain.RenderSource) (string, error) {
		return s.resolveSeriesEditableMedia(ctx, scope, editableProject, source)
	})
	if e != nil {
		return out, runtimeDomainError(e)
	}
	p := SeriesVideoRenderPreviewV1{SchemaVersion: 1, Kind: "series-video-render-preview", Scope: v.Scope, Request: in, RenderID: renderID, MasterDigest: v.Plan.MasterDigest, VariantPlanDigest: compiled.VariantPlanDigest, ProtectionDigest: compiled.ProtectionDigest, CompilationDigest: compiled.Digest, RenderPlan: compiled.Plan, SourceProjectSHA256: compiled.SourceProjectSHA256, Width: variant.Spec.Width, Height: variant.Spec.Height, VideoMilliseconds: cost, Dubbing: selected}
	p.Digest = seriesVideoRenderDigest(p)
	out = seriesVideoPrepared{preview: p, record: v, variant: *variant, compiled: compiled, source: editable, audit: audit, dubbing: dubbing}
	return out, nil
}
func (s *SeriesLocal) PreviewSeriesVideoRender(ctx context.Context, scope Scope, in SeriesVideoRenderRequestV1) (SeriesVideoRenderPreviewV1, error) {
	if e := in.validate(scope); e != nil {
		return SeriesVideoRenderPreviewV1{}, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return SeriesVideoRenderPreviewV1{}, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.InvocationID); e != nil {
		return SeriesVideoRenderPreviewV1{}, e
	}
	p, e := s.prepareSeriesVideoTx(ctx, tx, scope, in)
	return p.preview, e
}
func validateSeriesVideoRenderPreview(v SeriesVideoRenderPreviewV1) error {
	scope := Scope{WorkspaceID: v.Scope.WorkspaceID, ProjectID: v.Scope.ProjectID, BranchID: v.Scope.BranchID, ActorID: v.Scope.ActorID}
	if v.Request.validate(scope) != nil || v.SchemaVersion != 1 || v.Kind != "series-video-render-preview" || v.RenderID != domain.SeriesAdaptationDerivedIDV1(v.Request.OperationID, "render", "fixed-video") || v.VideoMilliseconds <= 0 || v.VideoMilliseconds > 500000 || v.VideoMilliseconds != v.RenderPlan.Output.ProgramDurationTick || v.VideoMilliseconds != v.RenderPlan.Output.OutputDurationTick || v.Width < 16 || v.Height < 16 || v.VariantPlanDigest != v.Request.ExpectedPlanDigest || v.Digest != seriesVideoRenderDigest(v) {
		return invocationError("SERIES_RENDER_UNVERIFIABLE", "原视频预览无法完整核验")
	}
	for _, h := range []string{v.MasterDigest, v.VariantPlanDigest, v.ProtectionDigest, v.CompilationDigest, v.SourceProjectSHA256, v.RenderPlan.PlanDigest, v.RenderPlan.ExecutionProfile.Digest} {
		if !domain.ValidSHA256(h) {
			return invocationError("SERIES_RENDER_UNVERIFIABLE", "原视频来源或渲染器摘要缺失")
		}
	}
	if domain.ValidateRenderPlanIdentityV3(v.RenderPlan) != nil || v.RenderPlan.Output.Width != v.Width || v.RenderPlan.Output.Height != v.Height {
		return invocationError("SERIES_RENDER_UNVERIFIABLE", "原视频执行计划无法核验")
	}
	if (v.Request.Dubbing == nil) != (v.Dubbing == nil) {
		return invocationError("SERIES_RENDER_UNVERIFIABLE", "原配音选择与视频预览不一致")
	}
	if v.Dubbing != nil {
		c := v.Dubbing
		if v.Request.Dubbing.Validate() != nil || c.PreviewDigest == "" || c.Plan.Source.Request.OperationID != v.Request.Dubbing.OperationID || c.Plan.Source.Request.InvocationID != v.Request.InvocationID || c.Plan.Source.Request.VariantKey != v.Request.VariantKey || c.Plan.Source.Request.ExpectedPlanDigest != v.VariantPlanDigest || domain.RenderDigest(c) != v.Request.Dubbing.CandidateDigest || c.Plan.DurationMS != v.VideoMilliseconds || (&domain.SeriesDubbingSourceV1{Candidate: c.Candidate, Plan: c.Plan}).Validate() != nil {
			return invocationError("SERIES_RENDER_UNVERIFIABLE", "本版视频的原配音候选无法完整核验")
		}
	}
	copy := v
	raw, e := json.Marshal(copy)
	if e != nil {
		return e
	}
	if e = json.Unmarshal(raw, &copy); e != nil || !reflect.DeepEqual(copy, v) {
		return invocationError("SERIES_RENDER_UNVERIFIABLE", "原视频预览语义无法保持")
	}
	return nil
}
