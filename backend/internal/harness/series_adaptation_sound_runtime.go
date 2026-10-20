package harness

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
)

// Caller owns Production -> project/member -> branch. Admission uses the full
// parent/document CAS; dispatch instead rechecks the frozen sentence and this
// variant's unchanged human plan, so another sentence's result is not input.
func (r *Repository) seriesSoundSourceTx(ctx context.Context, tx pgx.Tx, scope Scope, in SeriesSoundRequestV1, admit bool) (seriesInvocationRecord, error) {
	v, e := seriesInvocationTx(ctx, tx, in.InvocationID)
	if e != nil {
		return v, e
	}
	if v.Scope != invocationIdentity(scope) {
		return v, pgx.ErrNoRows
	}
	bad := func(message string) (seriesInvocationRecord, error) {
		return v, invocationError("SERIES_SOUND_CONFLICT", message)
	}
	// Resume checks the frozen source while the existing parent is still paused.
	// This grants no dispatch: admission requires empty control, and the final
	// Attempt lock separately requires both parent and original Run to be active.
	controlAllowed := v.Control == "" || !admit && v.Control == "paused"
	if !controlAllowed || v.Stage != "adaptation" || v.Plan.MasterDigest != in.MasterDigest || v.Workspace.SourceConfirmedDigest != in.MasterDigest || v.Workspace.MatrixConfirmedDigest != v.Plan.MatrixDigest || (admit && v.Revision != in.ExpectedRevision) {
		return bad("原件、本版阶段或修订已经变化")
	}
	var within, enabled, pending bool
	e = tx.QueryRow(ctx, `SELECT now()<created_at+make_interval(secs=>(plan->'input'->'budget'->>'wallTimeSeconds')::integer),EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.workspace_id=n.workspace_id::text AND s.project_id=n.project_id::text AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),EXISTS(SELECT 1 FROM series_adaptation_actions WHERE invocation_id=n.invocation_id AND state='received') FROM series_adaptation_invocations n WHERE invocation_id=$1`, in.InvocationID).Scan(&within, &enabled, &pending)
	if e != nil {
		return v, e
	}
	if !within || !enabled || pending {
		return bad("固定安装、时限或原修改尚待核对，未另发配音")
	}
	if r.SeriesAssetVerifier != nil || r.SeriesFontVerifier != nil {
		ctx = r.seriesSourceContext(ctx)
	}
	if e = data.VerifyFrozenSeriesMasterTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, v.Plan.Master); e != nil {
		return v, runtimeDomainError(e)
	}
	variants, e := seriesVariantsTx(ctx, tx, v)
	if e != nil {
		return v, e
	}
	var variant *SeriesAdaptationVariantV1
	for i := range variants {
		if variants[i].Key == in.VariantKey {
			variant = &variants[i]
		}
	}
	if variant == nil || variant.Revision != in.ExpectedVariantRevision || variant.Draft == nil {
		return bad("此版本或已保存译稿已变化")
	}
	digest, e := domain.CheckSeriesSpeechTextV1(v.Plan, v.Workspace.Protections, *variant.Draft)
	if e != nil || digest != in.ExpectedPlanDigest {
		return bad("当前完整译稿或配音取舍尚未人工确认")
	}
	var raw []byte
	var revision int64
	e = tx.QueryRow(ctx, `SELECT d.document,d.revision FROM speech_documents d JOIN creative_entities e ON e.id=d.entity_id AND e.workspace_id=d.workspace_id AND e.project_id=d.project_id AND e.branch_id=d.branch_id WHERE d.id=$1 AND d.entity_id=$2 AND d.workspace_id=$3 AND d.project_id=$4 AND d.branch_id=$5 AND e.type='audio'`, in.Segment.DocumentID, domain.SeriesSpeechEntityIDV1(in.InvocationID, in.VariantKey), scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&raw, &revision)
	if e != nil {
		return v, e
	}
	var doc domain.SpeechDocument
	if json.Unmarshal(raw, &doc) != nil || domain.ValidateSpeechDocument(doc) != nil || (admit && revision != in.DocumentRevision) || len(doc.Segments) != len(variant.Draft.TargetText) {
		return bad("本版完整声稿或文稿修订已变化")
	}
	for i, u := range variant.Draft.TargetText {
		line := doc.Segments[i]
		voice, ok := domain.SpeechVoice(doc, line.VoiceVersionID)
		if !ok || line.ID != u.ID || line.Text != u.Text || voice.RoleID != domain.SeriesSpeechRoleIDV1(in.InvocationID, in.VariantKey) {
			return bad("声音稿没有完整对应本版已确认的译文")
		}
	}
	return v, nil
}
func (s *Service) prepareSeriesSoundTx(ctx context.Context, tx pgx.Tx, scope Scope, in SeriesSoundRequestV1) (out SeriesSoundPreviewV1, e error) {
	if e = in.validate(scope); e != nil {
		return
	}
	if e = projectAuthoringAuthority(ctx, tx, scope); e != nil {
		return
	}
	if e = validateBranch(ctx, tx, scope, true); e != nil {
		return
	}
	v, e := s.Repo.seriesSoundSourceTx(ctx, tx, scope, in, true)
	if e != nil {
		return out, e
	}
	b := v.Plan.Input.Budget
	if v.Usage.SpeechRequests+1 > b.MaxSpeechRequests || v.Usage.SpeechMilliseconds+in.MaxAudioMilliseconds > b.MaxSpeechMilliseconds || in.Budget.MaxDurationSeconds > b.WallTimeSeconds {
		return out, invocationError("SERIES_SOUND_CONFLICT", "原配音次数、预留声音时长或任务时限不足")
	}
	var previous int
	var pending bool
	item := domain.SeriesAdaptationDerivedIDV1(in.InvocationID, "speech-item", in.VariantKey+":"+in.Segment.SegmentID)
	e = tx.QueryRow(ctx, `SELECT COALESCE(max(generation),0),COALESCE(bool_or(state IN('queued','running','unknown')),false) FROM series_adaptation_generations WHERE invocation_id=$1 AND item_id=$2`, in.InvocationID, item).Scan(&previous, &pending)
	if e != nil {
		return
	}
	if pending || in.Generation != previous+1 || in.Generation > 1+b.MaxRedosPerVariant {
		return out, invocationError("SERIES_SOUND_CONFLICT", "原句尚有未明结果，或本句返工代次不一致")
	}
	scope.ObjectIDs = []string{domain.SeriesSpeechEntityIDV1(in.InvocationID, in.VariantKey)}
	frozen, e := s.Repo.pinSpeechSegment(ctx, scope, in.Segment)
	if e != nil {
		return out, e
	}
	if frozen.Digest != in.ExpectedAudioDigest {
		return out, invocationError("SERIES_SOUND_CONFLICT", "本句实际送读已变化")
	}
	if e = s.Gateway.ValidateSpeechVoice(frozen.Voice.Model, frozen.Voice.Voice); e != nil {
		return
	}
	_, frozen.ConfigurationID, e = s.Gateway.SpeechConfiguration()
	if e != nil {
		return
	}
	out = SeriesSoundPreviewV1{SchemaVersion: 1, Kind: "series-sound-preview", Scope: v.Scope, Request: in, SkillHash: v.DependencyLock.SkillHash, Segment: *frozen}
	out.Digest = seriesSoundDigest(out)
	run := seriesSoundRun(out)
	render, e := compileSeriesSound(out)
	if e != nil {
		return out, e
	}
	e = s.Gateway.Validate(gateway.Request{OperationID: run.ID + "-step-0001", Modality: "speech", Count: 1, MaxOutputTokens: run.Budget.MaxOutputTokens, Speech: run.Speech, Messages: render.Messages, Checkpoint: func(context.Context, gateway.ProviderJob) error { return nil }})
	return
}
func (s *Service) PreviewSeriesSound(ctx context.Context, scope Scope, in SeriesSoundRequestV1) (SeriesSoundPreviewV1, error) {
	if e := in.validate(scope); e != nil {
		return SeriesSoundPreviewV1{}, e
	}
	tx, e := s.Repo.Pool.Begin(ctx)
	if e != nil {
		return SeriesSoundPreviewV1{}, e
	}
	defer tx.Rollback(ctx)
	if e = seriesAdaptationLock(ctx, tx, in.InvocationID); e != nil {
		return SeriesSoundPreviewV1{}, e
	}
	return s.prepareSeriesSoundTx(ctx, tx, scope, in)
}
func (r *Repository) checkSeriesSoundSourceTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := validateSeriesSoundRun(run); e != nil {
		return e
	}
	v, e := r.seriesSoundSourceTx(ctx, tx, run.Scope, run.SeriesSound.Request, false)
	if e != nil {
		return e
	}
	if v.DependencyLock.SkillHash != run.SeriesSound.SkillHash {
		return invocationError("SERIES_SOUND_CONFLICT", "原方法版本证明不一致")
	}
	return nil
}
func (a *Activities) checkSeriesSoundConfiguration(run Run) error {
	if e := validateSeriesSoundRun(run); e != nil {
		return e
	}
	_, pin, e := a.Gateway.SpeechConfiguration()
	if e != nil {
		return e
	}
	if pin != run.SeriesSound.Segment.ConfigurationID {
		return invocationError("SERIES_SOUND_CONFIGURATION_CHANGED", "原配音服务配置已变化，未另发请求")
	}
	return a.Gateway.ValidateSpeechVoice(run.SpeechSegment.Voice.Model, run.SpeechSegment.Voice.Voice)
}
func lockSeriesSound(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := validateSeriesSoundRun(run); e != nil {
		return e
	}
	p, e := lockProduction(ctx, tx, run.ProductionDomain.InvocationID)
	if e != nil {
		return e
	}
	if e = projectAuthoringAuthority(ctx, tx, run.Scope); e != nil {
		return e
	}
	if e = validateBranch(ctx, tx, run.Scope, true); e != nil {
		return e
	}
	original, state, e := originalSeriesSoundTx(ctx, tx, p, seriesSoundDispatch(*run.SeriesSound))
	if e != nil {
		return e
	}
	if p.Control != "" || (state != "queued" && state != "running") || !reflect.DeepEqual(original.SeriesSound, run.SeriesSound) {
		return invocationError("SERIES_SOUND_CONFLICT", "原配音仍有停止意图或未明结果，未派发")
	}
	return (&Repository{}).checkSeriesSoundSourceTx(ctx, tx, run)
}
