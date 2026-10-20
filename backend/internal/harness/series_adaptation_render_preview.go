package harness

import (
	"context"
	"encoding/json"
	"os"
	"reflect"

	"github.com/jackc/pgx/v5"
	"orafo/internal/artboard"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
)

// SeriesLocal uses the existing fixed renderer. Public callers never select
// executables, network resources, or provide source bytes as render evidence.
type SeriesLocal struct {
	Assets               *assets.Service
	SourceArchiveBuilder ProductVisualSourceArchiveBuilder
	// Private derived pixels from the fixed source reader, never an HTTP body.
	FrameSourceArchiveBuilder func(context.Context, data.Principal, domain.Snapshot, domain.Row, any, map[string][]byte) (*os.File, error)
	Repo                      *Repository
	Renderer                  interface {
		Profile(context.Context) (artboard.Profile, error)
		Render(context.Context, artboard.Request) (artboard.Result, error)
	}
	LoadImage       media.SeriesImageLoaderV1
	LoadScopedImage func(context.Context, Scope, domain.SeriesAssetPinV1) ([]byte, error)
	Compiler        *media.PlanCompiler
	ResolveMedia    func(context.Context, Scope, domain.RenderSource) (string, error)
}
type SeriesBoardRenderRequestV1 struct {
	SchemaVersion           int    `json:"schemaVersion"`
	InvocationID            string `json:"invocationId"`
	OperationID             string `json:"operationId"`
	BranchID                string `json:"branchId"`
	ExpectedRevision        int64  `json:"expectedRevision"`
	VariantKey              string `json:"variantKey"`
	ExpectedVariantRevision int64  `json:"expectedVariantRevision"`
	ExpectedPlanDigest      string `json:"expectedPlanDigest"`
	Generation              int    `json:"generation"`
}

func (v SeriesBoardRenderRequestV1) validate(scope Scope) error {
	if v.SchemaVersion != 1 || v.BranchID != scope.BranchID || v.ExpectedRevision < 1 || v.ExpectedVariantRevision < 1 || v.Generation < 1 || v.Generation > 100 || !domain.ValidSHA256(v.ExpectedPlanDigest) {
		return invocationError("SERIES_RENDER_INVALID", "本版试样须绑定原修订、完整方案和明确代次")
	}
	for _, id := range []string{scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID, v.InvocationID, v.OperationID, v.VariantKey} {
		if !domain.ValidProjectRecipeID(id) {
			return invocationError("SERIES_RENDER_INVALID", "本版试样身份不完整")
		}
	}
	return nil
}
func (v *SeriesBoardRenderRequestV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesBoardRenderRequestV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"schemaVersion", "invocationId", "operationId", "branchId", "expectedRevision", "variantKey", "expectedVariantRevision", "expectedPlanDigest", "generation"}, nil); e != nil {
		return e
	}
	*v = SeriesBoardRenderRequestV1(p)
	return nil
}

type SeriesBoardRenderPreviewV1 struct {
	SchemaVersion       int                        `json:"schemaVersion"`
	Kind                string                     `json:"kind"`
	Scope               SkillInvocationScopeV1     `json:"scope"`
	Request             SeriesBoardRenderRequestV1 `json:"request"`
	RenderID            string                     `json:"renderId"`
	MasterDigest        string                     `json:"masterDigest"`
	VariantPlanDigest   string                     `json:"variantPlanDigest"`
	ProtectionDigest    string                     `json:"protectionDigest"`
	CompilationDigest   string                     `json:"compilationDigest"`
	RendererProfile     artboard.Profile           `json:"rendererProfile"`
	SourceProjectSHA256 string                     `json:"sourceProjectSHA256"`
	Width               int                        `json:"width"`
	Height              int                        `json:"height"`
	BoardRenderCost     int                        `json:"boardRenderCost"`
	Digest              string                     `json:"digest"`
}
type seriesBoardPrepared struct {
	preview  SeriesBoardRenderPreviewV1
	record   seriesInvocationRecord
	variant  SeriesAdaptationVariantV1
	compiled media.SeriesBoardCompilationV1
	source   domain.Snapshot
	audit    domain.Row
}

func seriesBoardRenderDigest(v SeriesBoardRenderPreviewV1) string {
	v.Digest = ""
	return imageHash(marshal(v))
}
func (s *SeriesLocal) prepareSeriesBoardTx(ctx context.Context, tx pgx.Tx, scope Scope, in SeriesBoardRenderRequestV1) (seriesBoardPrepared, error) {
	return s.prepareSeriesBoardModeTx(ctx, tx, scope, in, false)
}
func (s *SeriesLocal) prepareSeriesBoardModeTx(ctx context.Context, tx pgx.Tx, scope Scope, in SeriesBoardRenderRequestV1, continuation bool) (out seriesBoardPrepared, e error) {
	if e = in.validate(scope); e != nil {
		return out, e
	}
	if s.Renderer == nil || s.LoadImage == nil && s.LoadScopedImage == nil {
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
	conflict := func(message string) (seriesBoardPrepared, error) {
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
	if (!continuation && v.Usage.BoardRenders >= v.Plan.Input.Budget.MaxBoardRenders) || v.Usage.BoardRenders > v.Plan.Input.Budget.MaxBoardRenders {
		return conflict("本次本地画板制作额度已用完")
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
	if variant.Spec.Kind == "video" || variant.Draft.Board == nil {
		return conflict("此入口仅制作已确认的实际画板；视频须使用完整片段制作入口")
	}
	var previous int
	if e = tx.QueryRow(ctx, `SELECT COALESCE(max(generation),0) FROM series_adaptation_generations WHERE invocation_id=$1 AND variant_key=$2 AND kind='board'`, in.InvocationID, in.VariantKey).Scan(&previous); e != nil {
		return out, e
	}
	expectedGeneration := previous + 1
	if continuation {
		expectedGeneration = previous
	}
	if in.Generation != expectedGeneration || in.Generation > 1+v.Plan.Input.Budget.MaxRedosPerVariant {
		return conflict("请恢复本版原代次；新试样必须由用户明确发起")
	}
	profile, e := s.Renderer.Profile(ctx)
	if e != nil {
		return out, e
	}
	renderID := domain.SeriesAdaptationDerivedIDV1(in.OperationID, "render", "fixed-board")
	frame, originals, _, load, e := s.seriesBoardMaterials(ctx, scope, v.Plan, *variant.Draft, variant.Spec)
	if e != nil {
		return out, e
	}
	compiled, e := media.CompileSeriesBoardV1(ctx, v.Plan, v.Workspace.Protections, *variant.Draft, renderID, profile, frame, load)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	editable, audit, e := data.BuildSeriesBoardSourceProjectV1(v.Plan, v.Workspace.Protections, *variant.Draft, originals)
	if e != nil {
		return out, runtimeDomainError(e)
	}
	p := SeriesBoardRenderPreviewV1{SchemaVersion: 1, Kind: "series-board-render-preview", Scope: v.Scope, Request: in, RenderID: renderID, MasterDigest: v.Plan.MasterDigest, VariantPlanDigest: compiled.VariantPlanDigest, ProtectionDigest: compiled.ProtectionDigest, CompilationDigest: compiled.Digest, RendererProfile: profile, SourceProjectSHA256: imageHash(marshal(editable)), Width: variant.Spec.Width, Height: variant.Spec.Height, BoardRenderCost: 1}
	p.Digest = seriesBoardRenderDigest(p)
	out = seriesBoardPrepared{preview: p, record: v, variant: *variant, compiled: compiled, source: editable, audit: audit}
	return out, nil
}
func (s *SeriesLocal) PreviewSeriesBoardRender(ctx context.Context, scope Scope, in SeriesBoardRenderRequestV1) (SeriesBoardRenderPreviewV1, error) {
	if e := in.validate(scope); e != nil {
		return SeriesBoardRenderPreviewV1{}, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return SeriesBoardRenderPreviewV1{}, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.InvocationID); e != nil {
		return SeriesBoardRenderPreviewV1{}, e
	}
	p, e := s.prepareSeriesBoardTx(ctx, tx, scope, in)
	return p.preview, e
}
func validateSeriesBoardRenderPreview(v SeriesBoardRenderPreviewV1) error {
	scope := Scope{WorkspaceID: v.Scope.WorkspaceID, ProjectID: v.Scope.ProjectID, BranchID: v.Scope.BranchID, ActorID: v.Scope.ActorID}
	if v.Request.validate(scope) != nil || v.SchemaVersion != 1 || v.Kind != "series-board-render-preview" || v.RenderID != domain.SeriesAdaptationDerivedIDV1(v.Request.OperationID, "render", "fixed-board") || v.BoardRenderCost != 1 || v.Width < 16 || v.Height < 16 || v.VariantPlanDigest != v.Request.ExpectedPlanDigest || v.Digest != seriesBoardRenderDigest(v) {
		return invocationError("SERIES_RENDER_UNVERIFIABLE", "原画板预览无法完整核验")
	}
	for _, h := range []string{v.MasterDigest, v.VariantPlanDigest, v.ProtectionDigest, v.CompilationDigest, v.SourceProjectSHA256, v.RendererProfile.Digest, v.RendererProfile.ModuleSHA256} {
		if !domain.ValidSHA256(h) {
			return invocationError("SERIES_RENDER_UNVERIFIABLE", "原画板来源或渲染器摘要缺失")
		}
	}
	if v.RendererProfile.SchemaVersion != 1 || v.RendererProfile.RendererVersion != "orafo-artboard-canvas-v1" || len(v.RendererProfile.Fonts) == 0 {
		return invocationError("SERIES_RENDER_UNVERIFIABLE", "原固定渲染器资料无法核验")
	}
	copy := v
	raw, e := json.Marshal(copy)
	if e != nil {
		return e
	}
	if e = json.Unmarshal(raw, &copy); e != nil || !reflect.DeepEqual(copy, v) {
		return invocationError("SERIES_RENDER_UNVERIFIABLE", "原画板预览语义无法保持")
	}
	return nil
}
