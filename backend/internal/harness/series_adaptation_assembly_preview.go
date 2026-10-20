package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"os"
	"reflect"
)

type SeriesAssemblyRenderRequestV1 struct {
	SchemaVersion           int                                `json:"schemaVersion"`
	InvocationID            string                             `json:"invocationId"`
	OperationID             string                             `json:"operationId"`
	BranchID                string                             `json:"branchId"`
	ExpectedRevision        int64                              `json:"expectedRevision"`
	VariantKey              string                             `json:"variantKey"`
	ExpectedVariantRevision int64                              `json:"expectedVariantRevision"`
	ExpectedPlanDigest      string                             `json:"expectedPlanDigest"`
	DocumentRevision        int64                              `json:"documentRevision"`
	Alignments              []domain.SeriesAssemblyAlignmentV1 `json:"alignments"`
	PadToVariant            bool                               `json:"padToVariant"`
	Generation              int                                `json:"generation"`
}

func (v SeriesAssemblyRenderRequestV1) sourceRequest() domain.SeriesAssemblyRequestV1 {
	return domain.SeriesAssemblyRequestV1{SchemaVersion: v.SchemaVersion, InvocationID: v.InvocationID, OperationID: v.OperationID, BranchID: v.BranchID, ExpectedRevision: v.ExpectedRevision, VariantKey: v.VariantKey, ExpectedVariantRevision: v.ExpectedVariantRevision, ExpectedPlanDigest: v.ExpectedPlanDigest, DocumentRevision: v.DocumentRevision, Alignments: v.Alignments, PadToVariant: v.PadToVariant}
}
func (v SeriesAssemblyRenderRequestV1) validate(scope Scope) error {
	if v.sourceRequest().Validate() != nil || v.BranchID != scope.BranchID || v.Generation < 1 || v.Generation > 5 {
		return invocationError("SERIES_RENDER_INVALID", "请固定本版完整声稿、原校时和本地拼接代次")
	}
	return nil
}
func (v *SeriesAssemblyRenderRequestV1) UnmarshalJSON(raw []byte) error {
	type plain SeriesAssemblyRenderRequestV1
	var p plain
	if e := domain.DecodeTextRevisionObjectStrict(raw, &p, []string{"schemaVersion", "invocationId", "operationId", "branchId", "expectedRevision", "variantKey", "expectedVariantRevision", "expectedPlanDigest", "documentRevision", "alignments", "padToVariant", "generation"}, nil); e != nil {
		return e
	}
	*v = SeriesAssemblyRenderRequestV1(p)
	return nil
}

type SeriesAssemblyRenderPreviewV1 struct {
	SchemaVersion     int                           `json:"schemaVersion"`
	Kind              string                        `json:"kind"`
	Scope             SkillInvocationScopeV1        `json:"scope"`
	Request           SeriesAssemblyRenderRequestV1 `json:"request"`
	MasterDigest      string                        `json:"masterDigest"`
	CompilationDigest string                        `json:"compilationDigest"`
	AssemblyPlan      domain.SeriesAssemblyPlanV1   `json:"assemblyPlan"`
	Digest            string                        `json:"digest"`
}
type seriesAssemblyPrepared struct {
	preview SeriesAssemblyRenderPreviewV1
	record  seriesInvocationRecord
	wav     []byte
}

func seriesAssemblyRenderDigest(v SeriesAssemblyRenderPreviewV1) string {
	v.Digest = ""
	return imageHash(marshal(v))
}
func validateSeriesAssemblyRenderPreview(v SeriesAssemblyRenderPreviewV1) error {
	bad := func() error {
		return invocationError("SERIES_RENDER_UNVERIFIABLE", "原本地拼接预览与完整实际来源无法核验")
	}
	s := Scope{WorkspaceID: v.Scope.WorkspaceID, ProjectID: v.Scope.ProjectID, BranchID: v.Scope.BranchID, ActorID: v.Scope.ActorID}
	p := v.AssemblyPlan
	digest := p.Digest
	p.Digest = ""
	sourceDigest, e := p.Source.Digest()
	if e != nil || v.Request.validate(s) != nil || v.SchemaVersion != 1 || v.Kind != "series-assembly-render-preview" || v.Digest != seriesAssemblyRenderDigest(v) || v.CompilationDigest != digest || digest != imageHash(marshal(p)) || p.SourceDigest != sourceDigest || p.Source.Scope != (domain.SeriesScopeV1{WorkspaceID: s.WorkspaceID, ProjectID: s.ProjectID, BranchID: s.BranchID, ActorID: s.ActorID}) || !reflect.DeepEqual(p.Source.Request, v.Request.sourceRequest()) || p.Source.MasterDigest != v.MasterDigest || p.DurationMS != p.Source.VariantDurationMS || p.OutputSamples != p.DurationMS*24 || p.Bytes != 44+p.OutputSamples*2 || !domain.ValidSHA256(p.SHA256) || !domain.ValidSHA256(p.PCMSHA256) {
		return bad()
	}
	return nil
}
func (s *SeriesLocal) prepareSeriesAssemblyTx(ctx context.Context, tx pgx.Tx, scope Scope, in SeriesAssemblyRenderRequestV1) (seriesAssemblyPrepared, error) {
	return s.prepareSeriesAssemblyModeTx(ctx, tx, scope, in, false)
}
func (s *SeriesLocal) prepareSeriesAssemblyModeTx(ctx context.Context, tx pgx.Tx, scope Scope, in SeriesAssemblyRenderRequestV1, continuation bool) (out seriesAssemblyPrepared, e error) {
	if e = in.validate(scope); e != nil {
		return out, e
	}
	if s == nil || s.Repo == nil || s.Assets == nil {
		return out, invocationError("SERIES_RENDER_UNAVAILABLE", "原件读取与本地拼接服务尚未配置")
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
	var previous int
	if e = tx.QueryRow(ctx, `SELECT COALESCE(max(generation),0) FROM series_adaptation_generations WHERE invocation_id=$1 AND variant_key=$2 AND kind='assembly'`, in.InvocationID, in.VariantKey).Scan(&previous); e != nil {
		return out, e
	}
	expected := previous + 1
	if continuation {
		expected = previous
	}
	if in.Generation != expected || in.Generation > 1+v.Plan.Input.Budget.MaxRedosPerVariant {
		return out, invocationError("SERIES_RENDER_CONFLICT", "请恢复原拼接代次；重新制作须明确发起并遵守本版重做额度")
	}
	p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
	source, e := data.ResolveSeriesAssemblySourceModeTx(s.Repo.seriesSourceContext(ctx), tx, p, scope.ProjectID, in.sourceRequest(), continuation)
	if e != nil {
		return out, e
	}
	wav, plan, e := media.CompileSeriesAssemblyV1(ctx, source, func(c context.Context, id string) ([]byte, error) {
		file, e := s.Assets.Resolve(c, p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(file)
	})
	if e != nil {
		return out, e
	}
	preview := SeriesAssemblyRenderPreviewV1{SchemaVersion: 1, Kind: "series-assembly-render-preview", Scope: v.Scope, Request: in, MasterDigest: source.MasterDigest, CompilationDigest: plan.Digest, AssemblyPlan: plan}
	preview.Digest = seriesAssemblyRenderDigest(preview)
	if e = validateSeriesAssemblyRenderPreview(preview); e != nil {
		return out, e
	}
	return seriesAssemblyPrepared{preview: preview, record: v, wav: wav}, nil
}
func (s *SeriesLocal) PreviewSeriesAssemblyRender(ctx context.Context, scope Scope, in SeriesAssemblyRenderRequestV1) (SeriesAssemblyRenderPreviewV1, error) {
	if e := in.validate(scope); e != nil {
		return SeriesAssemblyRenderPreviewV1{}, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return SeriesAssemblyRenderPreviewV1{}, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.InvocationID); e != nil {
		return SeriesAssemblyRenderPreviewV1{}, e
	}
	p, e := s.prepareSeriesAssemblyTx(ctx, tx, scope, in)
	return p.preview, e
}
