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

// The transaction already owns Production -> project/member -> branch locks.
// A sound source is the actual method-owned speech document, never an invented
// Film/Story selection. A document revision CAS is required at admission only;
// dispatch also checks the complete original sentence/assembly pin below.
func (r *Repository) narrationSoundSourceTx(ctx context.Context, tx pgx.Tx, scope Scope, in NarrationSoundRequestV1, admit bool) (NarrationSoundSourceV1, error) {
	if in.Kind == "mix" {
		return r.narrationMixSourceTx(ctx, tx, scope, in)
	}
	var out NarrationSoundSourceV1
	var raw, draft []byte
	var revision int64
	var stage, control string
	var enabled, live bool
	e := tx.QueryRow(ctx, `SELECT n.plan,n.draft,n.revision,n.stage,p.control,EXISTS(SELECT 1 FROM runtime_skill_installs s WHERE s.id=n.dependency_lock->>'installId' AND s.status='enabled' AND s.dependency_lock_id=n.dependency_lock->>'id'),now()<n.created_at+make_interval(secs=>(n.plan->'budget'->>'maxDurationSeconds')::integer) FROM narration_method_invocations n JOIN production_plans p ON p.id=n.invocation_id WHERE n.invocation_id=$1 AND n.workspace_id=$2 AND n.project_id=$3 AND n.branch_id=$4 AND n.actor_id=$5`, in.InvocationID, scope.WorkspaceID, scope.ProjectID, scope.BranchID, scope.ActorID).Scan(&raw, &draft, &revision, &stage, &control, &enabled, &live)
	if e != nil {
		return out, e
	}
	var plan domain.NarrationMethodInitialPlanV1
	var workspace NarrationMethodWorkspaceV1
	if json.Unmarshal(raw, &plan) != nil || json.Unmarshal(draft, &workspace) != nil {
		return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原旁白输入无法核对")
	}
	check, e := domain.CompileNarrationMethodInitialPlanV1(in.InvocationID, plan.Input, plan.Source, plan.Budget, plan.MaxConcurrent)
	if e != nil || check.Digest != plan.Digest || plan.SourceDigest != in.SourceDigest || plan.Source.Scope != (domain.NarrationMethodScopeV1{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: scope.ActorID}) {
		return out, invocationError("NARRATION_METHOD_UNVERIFIABLE", "原旁白计划或范围不一致")
	}
	if !enabled || !live || control != "" || (stage != "reading" && stage != "audition" && stage != "alignment-mix") || (admit && revision != in.ExpectedRevision) {
		return out, invocationError("NARRATION_SOUND_CONFLICT", "原阶段、安装、期限或修订已变化，未另发声音")
	}
	if plan.Input.OutputMode != "dub" {
		return out, invocationError("NARRATION_SOUND_CONFLICT", "此制作保留原声音，未授权替换配音")
	}
	if workspace.Text == nil || domain.ValidateNarrationTextDraftV1(*workspace.Text, true) != nil {
		return out, invocationError("NARRATION_SOUND_CONFLICT", "请先逐句核对原文和说话人")
	}
	digest, e := domain.NarrationTextDraftDigestV1(*workspace.Text)
	if e != nil || digest != workspace.TextAcceptedDigest {
		return out, invocationError("NARRATION_SOUND_CONFLICT", "本次文字稿尚未明确确认")
	}
	if e = data.VerifyFrozenNarrationMethodSourceTx(r.narrationSourceContext(ctx), tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, plan.Source); e != nil {
		return out, runtimeDomainError(e)
	}
	var docRaw []byte
	var docRevision int64
	e = tx.QueryRow(ctx, `SELECT d.document,d.revision FROM speech_documents d JOIN creative_entities e ON e.id=d.entity_id AND e.workspace_id=d.workspace_id AND e.project_id=d.project_id AND e.branch_id=d.branch_id WHERE d.id=$1 AND d.entity_id=$2 AND d.workspace_id=$3 AND d.project_id=$4 AND d.branch_id=$5 AND e.type='audio'`, plan.SpeechDocumentID, plan.OutputEntityID, scope.WorkspaceID, scope.ProjectID, scope.BranchID).Scan(&docRaw, &docRevision)
	if e != nil {
		return out, e
	}
	if in.Document.ID != plan.SpeechDocumentID || (admit && in.Document.Revision != docRevision) {
		return out, invocationError("NARRATION_SOUND_CONFLICT", "声音稿已经变化，请重新核对")
	}
	var doc domain.SpeechDocument
	if json.Unmarshal(docRaw, &doc) != nil || len(doc.Segments) != len(workspace.Text.Sentences) {
		return out, invocationError("NARRATION_SOUND_CONFLICT", "声音稿未完整对应已确认的原文")
	}
	for i, sentence := range workspace.Text.Sentences {
		s := doc.Segments[i]
		voice, ok := domain.SpeechVoice(doc, s.VoiceVersionID)
		if !ok || s.ID != sentence.ID || s.Text != sentence.Text || voice.RoleID != sentence.SpeakerID || s.PauseAfterMS != sentence.PauseAfterMS {
			return out, invocationError("NARRATION_SOUND_CONFLICT", "原句、说话人或停顿与已确认稿不一致")
		}
	}
	var pending bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM narration_method_actions WHERE invocation_id=$1 AND state='received')`, in.InvocationID).Scan(&pending); e != nil {
		return out, e
	}
	if pending {
		return out, invocationError("NARRATION_SOUND_CONFLICT", "原修改尚未核对，不能依据不确定的文稿制作")
	}
	out = NarrationSoundSourceV1{SchemaVersion: 1, Scope: invocationIdentity(scope), PlanDigest: plan.Digest, SourceDigest: plan.SourceDigest, TextDigest: digest, OutputEntityID: plan.OutputEntityID, Document: in.Document}
	return out, nil
}
func (s *Service) prepareNarrationSound(ctx context.Context, scope Scope, in NarrationSoundRequestV1, source NarrationSoundSourceV1) (Run, error) {
	if e := in.validate(scope); e != nil {
		return Run{}, e
	}
	scope.ObjectIDs = []string{source.OutputEntityID}
	scope.AllowedTools = []string{}
	scope.AllowGeneration = true
	run := Run{ID: domain.NarrationMethodDerivedID(in.MessageID, "run", "sound"), SessionID: in.SessionID, Scope: scope, Mode: "delegate", Budget: in.Budget, State: Queued, Revision: 1, PlanRevision: 1}
	run.ProductionDomain = &ProductionDomainRunV1{SchemaVersion: 1, Kind: domain.NarrationMethodProfileV1, InvocationID: in.InvocationID, OperationID: domain.NarrationMethodDerivedID(in.MessageID, "operation", "sound"), ItemID: narrationSoundItem(in), Generation: in.Generation, SourceDigest: in.SourceDigest}
	var e error
	if in.Kind == "mix" {
		run.Modality = "audio_mix"
		run.Goal = "按已核对字幕和固定原声音进行本地混音"
	} else if in.Kind == "sentence" {
		run.Modality = "speech"
		run.SpeechSegment, e = s.Repo.pinSpeechSegment(ctx, scope, *in.Segment)
		if e != nil {
			return run, e
		}
		f := run.SpeechSegment
		if f.Digest != in.ExpectedAudioDigest {
			return run, invocationError("NARRATION_SOUND_CONFLICT", "实际送读内容与本次核对不一致")
		}
		if e = s.Gateway.ValidateSpeechVoice(f.Voice.Model, f.Voice.Voice); e != nil {
			return run, e
		}
		_, f.ConfigurationID, e = s.Gateway.SpeechConfiguration()
		if e != nil {
			return run, e
		}
		run.Goal = f.Text
		run.Speech = &gateway.SpeechInput{Text: f.Text, Voice: f.Voice.Voice, Language: f.Voice.Language}
		if f.Reading != nil {
			run.Speech.Text = f.SentText
		}
		if e = s.Gateway.Validate(gateway.Request{Modality: "speech", Count: 1, Speech: run.Speech, MaxOutputTokens: run.Budget.MaxOutputTokens, Checkpoint: func(context.Context, gateway.ProviderJob) error { return nil }}); e != nil {
			return run, e
		}
	} else {
		run.Modality = "audio_assembly"
		run.Goal = "按明确采用的原句与停顿本地拼接"
		run.SpeechAssembly, e = s.Repo.pinSpeechAssembly(ctx, scope, in.Document.ID, in.Document.Revision)
		if e != nil {
			return run, e
		}
	}
	f := &NarrationSoundSelectionV1{SchemaVersion: 1, Kind: "narration-sound-selection", Scope: invocationIdentity(scope), Request: in, Source: source, ExecutionDigest: filmExecutionDigest(run)}
	f.Digest = textRevisionHash(f)
	run.NarrationMethodSound = f
	if len(marshal(f)) > 512<<10 {
		return run, invocationError("NARRATION_SOUND_INVALID", "原声音资料过长，未截断")
	}
	return run, validateNarrationSoundRun(run)
}
func narrationSoundPreview(run Run) NarrationSoundPreviewV1 {
	p := NarrationSoundPreviewV1{Selection: *run.NarrationMethodSound, RunID: run.ID, OperationID: run.ProductionDomain.OperationID, ItemID: run.ProductionDomain.ItemID}
	p.Digest = textRevisionHash(p)
	return p
}
func (r *Repository) checkNarrationSoundSourceTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := validateNarrationSoundRun(run); e != nil {
		return e
	}
	f := run.NarrationMethodSound
	if f.Request.Kind == "mix" {
		return checkNarrationFrozenMixTx(ctx, tx, run)
	}
	source, e := r.narrationSoundSourceTx(ctx, tx, run.Scope, f.Request, false)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(source, f.Source) {
		return invocationError("NARRATION_SOUND_CONFLICT", "原声音固定输入已变化")
	}
	return nil
}
func (a *Activities) checkNarrationSoundConfiguration(run Run) error {
	if run.NarrationMethodSound == nil {
		return nil
	}
	if e := validateNarrationSoundRun(run); e != nil {
		return e
	}
	if run.SpeechSegment != nil {
		_, pin, e := a.Gateway.SpeechConfiguration()
		if e != nil {
			return e
		}
		if pin != run.SpeechSegment.ConfigurationID {
			return invocationError("NARRATION_CONFIGURATION_CHANGED", "原声音服务配置已变化")
		}
		return a.Gateway.ValidateSpeechVoice(run.SpeechSegment.Voice.Model, run.SpeechSegment.Voice.Voice)
	}
	return nil
}
