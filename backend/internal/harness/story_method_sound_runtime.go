package harness

import (
	"context"
	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
)

func (s *Service) prepareStoryMethodSound(ctx context.Context, scope Scope, in StoryMethodSoundRequestV1, source domain.StoryMethodSoundSourceV1) (Run, error) {
	if e := in.validate(scope); e != nil {
		return Run{}, e
	}
	scope.ObjectIDs = []string{source.Entity.EntityID}
	scope.AllowedTools = []string{}
	scope.AllowGeneration = true
	run := Run{ID: domain.StoryMethodDerivedID(in.Action.MessageID, "run", "sound"), SessionID: in.SessionID, Scope: scope, Mode: "delegate", Budget: in.Budget, State: Queued, Revision: 1, PlanRevision: 1}
	run.ProductionDomain = &ProductionDomainRunV1{SchemaVersion: 1, Kind: "story-short-v1", InvocationID: in.Action.InvocationID, OperationID: domain.StoryMethodDerivedID(in.Action.MessageID, "operation", "sound"), ItemID: in.Action.ItemID, Generation: in.Action.Generation, SourceDigest: in.Action.SourceDigest}
	var e error
	if in.Kind == "speech-segment" {
		run.Modality = "speech"
		run.SpeechSegment, e = s.Repo.pinSpeechSegment(ctx, scope, *in.Segment)
		if e != nil {
			return run, e
		}
		f := run.SpeechSegment
		if f.Digest != in.ExpectedAudioDigest {
			return run, invocationError("STORY_METHOD_SOURCE_CHANGED", "实际送读内容与本次核对不一致")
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
		run.Goal = "按已明确采用的原句顺序与停顿拼接"
		run.SpeechAssembly, e = s.Repo.pinSpeechAssembly(ctx, scope, in.Document.ID, in.Document.Revision)
		if e != nil {
			return run, e
		}
	}
	f := &StoryMethodSoundSelectionV1{SchemaVersion: 1, Kind: "story-method-sound-selection", Scope: invocationIdentity(scope), Request: in, Source: source, ExecutionDigest: filmExecutionDigest(run)}
	f.Digest = textRevisionHash(f)
	run.StoryMethodSound = f
	if len(marshal(f)) > 256<<10 {
		return run, invocationError("STORY_METHOD_SOUND_INVALID", "本次声音原件过长，请明确分段，未截断")
	}
	return run, validateStoryMethodSoundRun(run)
}
func storyMethodSoundPreview(run Run) StoryMethodSoundPreviewV1 {
	p := StoryMethodSoundPreviewV1{Selection: *run.StoryMethodSound, RunID: run.ID, OperationID: run.ProductionDomain.OperationID}
	p.Digest = textRevisionHash(p)
	return p
}
func (r *Repository) checkStoryMethodSoundTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := checkStoryMethodSoundSourceTx(ctx, tx, run); e != nil {
		return e
	}
	if e := r.checkSpeechSegment(ctx, run); e != nil {
		return e
	}
	return r.checkSpeechAssembly(ctx, run)
}
func checkStoryMethodSoundSourceTx(ctx context.Context, tx pgx.Tx, run Run) error {
	if e := validateStoryMethodSoundRun(run); e != nil {
		return e
	}
	f := run.StoryMethodSound
	source, e := data.ResolveStoryMethodSoundTx(ctx, tx, data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID}, run.Scope.ProjectID, f.Request.Action, f.Request.Document, false)
	if e != nil {
		return e
	}
	if !reflect.DeepEqual(source, f.Source) {
		return invocationError("STORY_METHOD_SOURCE_CHANGED", "声音原稿发生变化，未自动替换原请求")
	}
	return nil
}
func (a *Activities) checkStoryMethodSoundConfiguration(run Run) error {
	if run.StoryMethodSound == nil {
		return nil
	}
	if e := validateStoryMethodSoundRun(run); e != nil {
		return e
	}
	if run.SpeechSegment != nil {
		_, pin, e := a.Gateway.SpeechConfiguration()
		if e != nil {
			return e
		}
		if pin != run.SpeechSegment.ConfigurationID {
			return invocationError("STORY_METHOD_CONFIGURATION_CHANGED", "原声音服务配置已变化")
		}
		return a.Gateway.ValidateSpeechVoice(run.SpeechSegment.Voice.Model, run.SpeechSegment.Voice.Voice)
	}
	return nil
}
