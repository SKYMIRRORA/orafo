package harness

import (
	"context"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func storyEditStep(t *testing.T, f *promptFixture, parent string, edit domain.StoryMethodEditingV1) domain.StoryMethodStepReceiptV1 {
	t.Helper()
	ctx := context.Background()
	request := domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, parent, 4), Operation: domain.StoryMethodStructureOperationV1{Kind: "edit", Editing: &edit}}
	plan, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
	if e != nil {
		t.Fatal("edit preview", edit.Operation.Kind, e)
	}
	twice, e := f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, request)
	if e != nil || !reflect.DeepEqual(plan, twice) {
		t.Fatal("edit preview unstable", edit.Operation.Kind, e)
	}
	if _, e = f.s.ReserveStoryMethodStep(ctx, f.p, f.project.ID, plan); e != nil {
		t.Fatal(e)
	}
	before, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, parent, request.Action.MessageID)
	if e != nil || before.State != "received" {
		t.Fatal("edit recovery before explicit apply", before.State, e)
	}
	var exists bool
	if e = f.s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM commands WHERE id=$1)`, plan.Command.CommandID).Scan(&exists); e != nil || exists {
		t.Fatal("edit GET wrote command", e)
	}
	proofs := storyEditLeaseProofs(t, f, parent, plan.RequiredEditLeases)
	result, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan, EditLeases: proofs})
	if e != nil || result.State != "applied" {
		t.Fatal("edit apply", edit.Operation.Kind, result.State, e)
	}
	recovered, e := f.s.StoryMethodStepReceipt(ctx, f.p, f.project.ID, f.scope.BranchID, parent, request.Action.MessageID)
	if e != nil || !reflect.DeepEqual(result, recovered) {
		t.Fatal("edit original GET mismatch", e)
	}
	replay, e := f.s.ExecuteStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: plan})
	if e != nil || !reflect.DeepEqual(result, replay) {
		t.Fatal("edit same action duplicated", e)
	}
	return result
}

func storyEditLeaseProofs(t *testing.T, f *promptFixture, parent string, needs []domain.LeaseResource) []domain.EditLeaseProof {
	t.Helper()
	proofs := []domain.EditLeaseProof{}
	if len(needs) == 0 {
		return proofs
	}
	ctx := context.Background()
	client := domain.StoryMethodDerivedID(parent, "test-client", "editor")
	secret, token := data.Hash("story-client:"+client), data.Hash("story-lease:"+client)
	var sequence int64
	if e := f.s.Pool.QueryRow(ctx, `SELECT COALESCE((SELECT sequence FROM collaboration_clients WHERE id=$1),0)`, client).Scan(&sequence); e != nil {
		t.Fatal(e)
	}
	if _, e := f.s.HeartbeatPresence(ctx, f.p, f.project.ID, client, domain.PresenceHeartbeat{ClientToken: secret, BranchID: f.scope.BranchID, Sequence: sequence + 1, State: domain.PresenceState{Surface: "timeline", Activity: "viewing", Selection: []string{}}}); e != nil {
		t.Fatal(e)
	}
	for _, need := range needs {
		lease, e := f.s.EditLease(ctx, f.p, f.project.ID, need.ResourceKind, need.ResourceID)
		if e != nil {
			t.Fatal(e)
		}
		receipt, e := f.s.ApplyLeaseAction(ctx, f.p, f.project.ID, need.ResourceKind, need.ResourceID, domain.LeaseAction{OperationID: domain.ID(), Action: "acquire", ClientID: client, ClientToken: secret, Token: token, ExpectedGeneration: lease.Generation})
		if e != nil || receipt.Proof == nil {
			t.Fatal(e)
		}
		proofs = append(proofs, *receipt.Proof)
	}
	return proofs
}

// Called only after the full actual-byte visual chain has reached its fourth
// explicit human gate. No SQL fabrication of accepted groups occurs here.
func storyVerifyEditPrimitives(t *testing.T, f *promptFixture, parent, shot, take string) {
	t.Helper()
	ctx := context.Background()
	before, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, parent)
	if e != nil {
		t.Fatal(e)
	}
	var selection domain.StoryMethodEditContextV1
	if e = f.s.Pool.QueryRow(ctx, `SELECT id::text,revision FROM timelines WHERE project_id=$1 AND branch_id=$2`, f.project.ID, f.scope.BranchID).Scan(&selection.Timeline.ID, &selection.Timeline.Revision); e != nil {
		t.Fatal(e)
	}
	for kind, dst := range map[string]*domain.FilmRevisionRefV1{"video": &selection.VideoTrack, "audio": &selection.AudioTrack, "caption": &selection.CaptionTrack} {
		if e = f.s.Pool.QueryRow(ctx, `SELECT id::text,revision FROM tracks WHERE project_id=$1 AND branch_id=$2 AND kind=$3`, f.project.ID, f.scope.BranchID, kind).Scan(&dst.ID, &dst.Revision); e != nil {
			t.Fatal(e)
		}
	}
	audio, document, voice, segment := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	create := domain.StoryMethodEditingV1{Operation: domain.FilmStepOperationV1{Kind: "auxiliary-create", Target: domain.FilmEntityRefV1{EntityID: audio}, Input: marshal(domain.FilmAuxiliaryCreateInputV1{Type: "audio", Title: "渡口旁白", Content: "本片明确声音原件"})}, Context: &selection}
	invalid := create
	wrong := selection
	wrong.AudioTrack = selection.VideoTrack
	invalid.Context = &wrong
	if _, e = f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, parent, 4), Operation: domain.StoryMethodStructureOperationV1{Kind: "edit", Editing: &invalid}}); e == nil {
		t.Fatal("wrong track role accepted")
	}
	created := storyEditStep(t, f, parent, create)
	if created.Request.Command.Type != "entity.create" {
		t.Fatal("new scheduler or fake audio object")
	}
	target := func(id string) domain.FilmEntityRefV1 {
		var revision int64
		if e = f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, id).Scan(&revision); e != nil {
			t.Fatal(e)
		}
		return domain.FilmEntityRefV1{EntityID: id, Revision: revision}
	}
	steps := []struct {
		kind  string
		input any
	}{
		{"speech-initialize", domain.FilmSpeechInitializeInputV1{DocumentID: document}},
		{"speech-voice-create", domain.FilmSpeechVoiceCreateInputV1{DocumentID: document, Voice: domain.VoiceVersion{ID: voice, RoleID: domain.ID(), Name: "旁白", Provider: "dashscope", Model: "qwen3-tts-flash", Voice: "Cherry", Language: "Chinese"}}},
		{"speech-save", domain.FilmSpeechSaveInputV1{DocumentID: document, Segments: []domain.FilmSpeechSegmentEditV1{{ID: segment, Text: "她在渡口举起伞。", VoiceVersionID: voice, PauseAfterMS: 120}}}},
	}
	for _, step := range steps {
		storyEditStep(t, f, parent, domain.StoryMethodEditingV1{Operation: domain.FilmStepOperationV1{Kind: step.kind, Target: target(audio), Input: marshal(step.input)}})
	}
	usage := domain.FilmUsageUpsertInputV1{UsageID: domain.ID(), TimelineID: selection.Timeline.ID, TrackID: selection.VideoTrack.ID, TakeID: take, DurationTick: 4000, Volume: 0}
	placed := storyEditStep(t, f, parent, domain.StoryMethodEditingV1{Operation: domain.FilmStepOperationV1{Kind: "usage-upsert", Target: target(shot), Input: marshal(usage)}})
	if placed.Request.Command.Type != "clip.upsert" {
		t.Fatal("clip did not use original command")
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM clips WHERE id=$1 AND entity_id=$2 AND take_id=$3 AND timeline_id=$4`, usage.UsageID, shot, take, selection.Timeline.ID).Scan(&n); e != nil || n != 1 {
		t.Fatal("actual selected video not placed", e)
	}
	// Editing an existing clip without fixing its original identity is blocked.
	usage.StartTick = 1
	if _, e = f.s.PreviewStoryMethodStep(ctx, f.p, f.project.ID, domain.StoryMethodStepRequestV1{Action: storyItemAction(t, f, parent, 4), Operation: domain.StoryMethodStructureOperationV1{Kind: "edit", Editing: &domain.StoryMethodEditingV1{Operation: domain.FilmStepOperationV1{Kind: "usage-upsert", Target: target(shot), Input: marshal(usage)}}}}); e == nil {
		t.Fatal("existing usage changed without exact source")
	}
	after, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, parent)
	if e != nil || !reflect.DeepEqual(before.Groups[:4], after.Groups[:4]) || after.Groups[4].State == "accepted" || after.Groups[4].Items[0].EntityID == nil || *after.Groups[4].Items[0].EntityID != audio {
		t.Fatal("edit changed accepted upstream or passed incomplete voice", e)
	}
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE project_id=$1 AND type='script.outline.apply'`, f.project.ID).Scan(&n); e != nil || n != 0 {
		t.Fatal("manual script acquired fake outline origin", e)
	}
	speechScope := f.scope
	speechScope.ObjectIDs = []string{audio}
	speechSelection := SpeechSegmentSelection{DocumentID: document, SegmentID: segment, ExpectedContentRevision: 1, VoiceVersionID: voice}
	pin, e := f.a.Repo.pinSpeechSegment(ctx, speechScope, speechSelection)
	if e != nil {
		t.Fatal(e)
	}
	var revision int64
	if e = f.s.Pool.QueryRow(ctx, `SELECT revision FROM speech_documents WHERE id=$1`, document).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	sound := StoryMethodSoundRequestV1{Action: storyItemAction(t, f, parent, 4), SessionID: domain.ID(), Kind: "speech-segment", Document: domain.FilmRevisionRefV1{ID: document, Revision: revision}, Segment: &speechSelection, ExpectedAudioDigest: pin.Digest, Budget: Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 256, MaxDurationSeconds: 300}}
	sentence := storyActualSoundAndAccept(t, f, parent, sound)
	storyEditStep(t, f, parent, domain.StoryMethodEditingV1{Operation: domain.FilmStepOperationV1{Kind: "speech-adopt", Target: target(audio), Input: marshal(domain.FilmSpeechAdoptInputV1{DocumentID: document, SegmentID: segment, TakeID: sentence.Checker.Request.TakeID})}})
	if e = f.s.Pool.QueryRow(ctx, `SELECT revision FROM speech_documents WHERE id=$1`, document).Scan(&revision); e != nil {
		t.Fatal(e)
	}
	assembly := StoryMethodSoundRequestV1{Action: storyItemAction(t, f, parent, 4), SessionID: domain.ID(), Kind: "speech-assembly", Document: domain.FilmRevisionRefV1{ID: document, Revision: revision}, Budget: Budget{MaxSteps: 1, MaxOutputTokens: 1, MaxDurationSeconds: 300}}
	joined := storyActualSoundAndAccept(t, f, parent, assembly)
	if joined.Checker.DurationMS != 4000 {
		t.Fatal("local assembly pause was not actual PCM duration", joined.Checker.DurationMS)
	}
	voiceUsage := domain.FilmUsageUpsertInputV1{UsageID: domain.ID(), TimelineID: selection.Timeline.ID, TrackID: selection.AudioTrack.ID, TakeID: joined.Checker.Request.TakeID, DurationTick: joined.Checker.DurationMS, Volume: 1}
	storyEditStep(t, f, parent, domain.StoryMethodEditingV1{Operation: domain.FilmStepOperationV1{Kind: "usage-upsert", Target: target(audio), Input: marshal(voiceUsage)}})
	storyVerifyTranscriptAndEditGate(t, f, parent, target(audio), voiceUsage, joined.Checker.AssetID)
}

func storyActualSoundAndAccept(t *testing.T, f *promptFixture, parent string, in StoryMethodSoundRequestV1) StoryMethodCandidateReceiptV1 {
	t.Helper()
	ctx := context.Background()
	preview, e := f.svc.PreviewStoryMethodSound(ctx, f.scope, in)
	if e != nil {
		t.Fatal("sound preview", e)
	}
	request := CreateStoryMethodSoundV1{Request: in, ExpectedPreviewDigest: preview.Digest}
	if in.Kind == "speech-segment" {
		bad := request
		bad.Request.Action.MessageID = domain.ID()
		bad.ExpectedPreviewDigest = strings.Repeat("0", 64)
		rejected, err := f.svc.CreateStoryMethodSound(ctx, f.scope, bad)
		if err != nil || rejected.State != "rejected" || rejected.Code != "STORY_METHOD_SOUND_REJECTED" {
			t.Fatal("stale sound preview not durably rejected", rejected, err)
		}
		original, err := f.a.Repo.StoryMethodSoundReceipt(ctx, f.scope, parent, bad.Request.Action.MessageID)
		if err != nil || !reflect.DeepEqual(rejected, original) {
			t.Fatal("sound rejection original GET", err)
		}
		forged, err := f.svc.prepareStoryMethodSound(ctx, f.scope, in, preview.Selection.Source)
		if err != nil {
			t.Fatal(err)
		}
		forged.Scope.AllowGeneration = false
		forged.StoryMethodSound.ExecutionDigest = filmExecutionDigest(forged)
		forged.StoryMethodSound.Digest = ""
		forged.StoryMethodSound.Digest = textRevisionHash(forged.StoryMethodSound)
		if validateStoryMethodSoundRun(forged) == nil {
			t.Fatal("recomputed hash bypassed sound authority")
		}
	}
	// A complete frozen sound Run must never turn a text/mixed-media request
	// into a free speech allocation, even with recomputed envelope digests.
	for _, mutate := range []func(*Run){func(r *Run) { r.Modality = "text" }, func(r *Run) { r.Budget.MaxImages = 1; r.StoryMethodSound.Request.Budget = r.Budget }} {
		forged, err := f.svc.prepareStoryMethodSound(ctx, f.scope, in, preview.Selection.Source)
		if err != nil {
			t.Fatal(err)
		}
		mutate(&forged)
		forged.StoryMethodSound.ExecutionDigest = filmExecutionDigest(forged)
		forged.StoryMethodSound.Digest = ""
		forged.StoryMethodSound.Digest = textRevisionHash(forged.StoryMethodSound)
		if validateStoryMethodSoundRun(forged) == nil {
			t.Fatal("sound allocation accepted text/mixed-media identity")
		}
	}
	receipt, e := f.svc.CreateStoryMethodSound(ctx, f.scope, request)
	if e != nil || receipt.State != "applied" {
		t.Fatal("sound create", receipt.State, e)
	}
	var provider, speech, tokens, local int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (allocation->>'providerOperations')::int,(allocation->>'speechSegments')::int,(allocation->>'outputTokens')::int,(allocation->>'localOperations')::int FROM story_method_budget_allocations WHERE operation_id=$1`, preview.OperationID).Scan(&provider, &speech, &tokens, &local); e != nil {
		t.Fatal(e)
	}
	if tokens != 0 || in.Kind == "speech-segment" && (provider != 1 || speech != 1 || local != 0) || in.Kind == "speech-assembly" && (provider != 0 || speech != 0 || local != 1) {
		t.Fatal("sound allocation units", provider, speech, tokens, local)
	}
	read, e := f.a.Repo.StoryMethodSoundReceipt(ctx, f.scope, parent, in.Action.MessageID)
	if e != nil || !reflect.DeepEqual(read, receipt) {
		t.Fatal("sound GET", e)
	}
	retry, e := f.svc.CreateStoryMethodSound(ctx, f.scope, request)
	if e != nil || !reflect.DeepEqual(retry, receipt) {
		t.Fatal("sound admission replay", e)
	}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			replay, err := f.svc.CreateStoryMethodSound(ctx, f.scope, request)
			if err != nil || !reflect.DeepEqual(replay, receipt) {
				t.Error("concurrent original sound admission", err)
			}
		}()
	}
	wg.Wait()
	if in.Kind == "speech-segment" {
		pause, err := f.svc.ControlStoryMethodItem(ctx, f.scope, StoryMethodControlV1{Action: storyItemAction(t, f, parent, 4), RunID: preview.RunID, Kind: "pause", Reason: "明确暂停尚未派发的原声音"})
		if err != nil || pause.State != "applied" {
			t.Fatal("sound pause", err)
		}
		resume, err := f.svc.ControlStoryMethodItem(ctx, f.scope, StoryMethodControlV1{Action: storyItemAction(t, f, parent, 4), RunID: preview.RunID, Kind: "resume", Reason: "继续同一声音请求，不创建新身份"})
		if err != nil || resume.State != "applied" {
			t.Fatal("sound same-run resume", resume, err)
		}
	}
	var starts int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_outbox WHERE run_id=$1 AND kind='start'`, preview.RunID).Scan(&starts); e != nil || starts != 0 {
		t.Fatal("sound used a parallel scheduler", starts, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: parent})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal("sound original Production dispatch", tick, e)
	}
	d := tick.Dispatch[0]
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Running, Reason: "explicit workflow state fixture"}); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || result.Outcome != "completed" || len(result.Result.ArtifactRefs) != 1 {
		t.Fatal("actual sound operation", result, e)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Succeeded, Reason: "actual audio bytes stored"}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	cr := StoryMethodCandidateRequestV1{Action: storyItemAction(t, f, parent, 4), RunID: d.RunID, TakeID: strings.TrimPrefix(result.Result.ArtifactRefs[0], "take:")}
	check, e := f.svc.CheckStoryMethodCandidate(ctx, f.scope, cr)
	if e != nil || !check.Ready || check.Role != in.Kind {
		t.Fatal("sound actual bytes checker", check, e)
	}
	accepted, e := f.svc.AcceptStoryMethodCandidate(ctx, f.scope, AcceptStoryMethodCandidateV1{Request: cr, ExpectedCheckerDigest: check.Digest, Reason: "已试听实际声音，明确接收这份候选，尚未替代原声音采用"})
	if e != nil {
		t.Fatal("sound human acceptance", e)
	}
	again, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || !reflect.DeepEqual(again.Result.ArtifactRefs, result.Result.ArtifactRefs) {
		t.Fatal("sound output replay", e)
	}
	return accepted
}
