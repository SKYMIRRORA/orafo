package httpapi

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/harness"
)

func (x *narrationRegenFixture) decodeAudio(asset, format, codec string) []byte {
	x.t.Helper()
	file, e := x.f.api.Assets.Resolve(x.ctx, x.f.actor, asset)
	if e != nil {
		x.t.Fatal(e)
	}
	cmd := exec.CommandContext(x.ctx, "ffmpeg", "-v", "error", "-i", file, "-map", "0:a:0", "-f", format, "-acodec", codec, "-")
	b, e := cmd.Output()
	if e != nil {
		x.t.Fatal("decode actual original audio", e)
	}
	return b
}
func (x *narrationRegenFixture) mix(generation int, expectedPCM []byte) (harness.NarrationSoundPreviewV1, harness.NarrationSoundResultV1) {
	x.t.Helper()
	assembled, proof := x.sound("assembly", 0, generation, nil)
	if proof.Candidate == nil || proof.AlignedOriginal == nil {
		x.t.Fatal("original assembly/padding publication missing")
	}
	actual := x.decodeAudio(proof.Candidate.AssetID, "s16le", "pcm_s16le")
	if !bytes.Equal(actual, expectedPCM) {
		x.t.Fatalf("complete assembly PCM differs: actual %d expected %d", len(actual), len(expectedPCM))
	}
	var pin domain.NarrationMethodMediaPinV1
	if e := x.f.store.Pool.QueryRow(x.ctx, `SELECT e.id::text,e.revision,e.title,t.id::text,t.revision,a.id::text,a.sha256,a.size,a.mime_type,a.name,a.duration_ms FROM takes t JOIN assets a ON a.id=t.asset_id JOIN creative_entities e ON e.id=t.entity_id WHERE t.id=$1`, proof.Candidate.TakeID).Scan(&pin.EntityID, &pin.EntityRevision, &pin.EntityTitle, &pin.TakeID, &pin.TakeRevision, &pin.AssetID, &pin.SHA256, &pin.Size, &pin.MIMEType, &pin.Name, &pin.DurationMS); e != nil {
		x.t.Fatal(e)
	}
	pin.EndMS = proof.AlignedOriginal.Padding.DurationMS
	p, mixed := x.sound("mix", 0, generation, &harness.NarrationMixInputV1{AssemblyOperationID: assembled.OperationID, Subtitles: x.picks, Choices: domain.NarrationMixChoicesV1{Mode: "dub", OriginalSound: "excluded", Layers: []domain.NarrationMixLayerV1{{Role: "primary", Source: pin, GainLinear: .5}}}})
	if mixed.Mix == nil || mixed.Mix.Report.Output.SHA256 != mixed.Mix.SHA256 {
		x.t.Fatal("actual rendered fixed mix missing")
	}
	decoded := x.decodeAudio(mixed.Mix.AssetID, "s24le", "pcm_s24le")
	if len(decoded) != int(pin.EndMS*48*2*3) {
		x.t.Fatalf("mix decoded sample count differs: %d", len(decoded))
	}
	x.step(domain.NarrationStepOperationV1{Kind: "mix-adopt", Mix: &domain.NarrationMixAcceptanceV1{OperationID: p.OperationID, TakeID: mixed.Mix.TakeID, PlanDigest: p.Selection.Source.Mix.Digest, Listened: true, SubtitlesChecked: true}})
	x.save("mix-generation-"+string(rune('0'+generation)), domain.Row{"preview": p, "result": mixed, "assemblyPCMSHA256": domain.ScriptHash(string(actual)), "mixedPCMSHA256": domain.ScriptHash(string(decoded)), "humanReview": "explicit synthetic transaction fixture, not an audition"})
	return p, mixed
}

func TestNarrationRegenerationLiveSecondSentenceActualASROffsetsAndOriginalImport(t *testing.T) {
	x := newNarrationRegenFixture(t)
	var originals [3]harness.NarrationSoundResultV1
	var alignments [3]domain.NarrationMethodTranscriptSnapshotV1
	for i := 0; i < 3; i++ {
		p, proof := x.sound("sentence", i, 1, nil)
		x.adopt(i, p, proof)
		alignments[i] = x.align(i, p, proof)
		originals[i] = proof
	}
	if x.posts.Load() != 3 || x.asr.calls.Load() != 3 {
		t.Fatal("initial sentences not exactly three original provider operations")
	}
	beforeDoc, _ := x.speech()
	beforeSub := x.subtitles()
	if len(beforeSub.Cues) != 3 {
		t.Fatal("expected three complete original cues")
	}
	initialPCM := []byte{}
	for i := 0; i < 3; i++ {
		initialPCM = append(initialPCM, narrationRegenWAV(narrationRegenDurations[i], i+1)[44:]...)
		initialPCM = append(initialPCM, make([]byte, 200*48)...)
	}
	oldMixPlan, oldMix := x.mix(1, initialPCM)
	oldMixPCM := x.decodeAudio(oldMix.Mix.AssetID, "s24le", "pcm_s24le")
	x.save("before-regeneration", domain.Row{"speech": beforeDoc, "subtitles": beforeSub, "alignments": alignments, "mix": oldMix, "ttsCalls": x.posts.Load(), "asrCalls": x.asr.calls.Load()})

	parts := []domain.FilmSpeechSegmentEditV1{}
	for _, part := range beforeDoc.Segments {
		parts = append(parts, domain.FilmSpeechSegmentEditV1{ID: part.ID, Text: part.Text, VoiceVersionID: part.VoiceVersionID, PauseAfterMS: part.PauseAfterMS})
	}
	parts[1].Text = narrationRegenTexts[3]
	changed := x.step(domain.NarrationStepOperationV1{Kind: "speech-revise", Revise: &domain.NarrationSpeechRevisionV1{Segments: parts, Confirmed: true}})
	impact := changed.Request.SpeechImpact
	if impact == nil || !reflect.DeepEqual(impact.AudioInputChanged, []string{parts[1].ID}) || !reflect.DeepEqual(impact.AlignmentNeedsReview, []string{parts[1].ID}) || !reflect.DeepEqual(impact.RetainedAudio, []string{parts[0].ID, parts[2].ID}) {
		t.Fatal("wrong actual one-sentence impact", impact)
	}
	afterEdit, _ := x.speech()
	if afterEdit.Segments[1].SelectedTakeID != beforeDoc.Segments[1].SelectedTakeID || !reflect.DeepEqual(afterEdit.Segments[0], beforeDoc.Segments[0]) || !reflect.DeepEqual(afterEdit.Segments[2], beforeDoc.Segments[2]) {
		t.Fatal("edit replaced or changed unaffected adoption")
	}
	if x.posts.Load() != 3 || x.asr.calls.Load() != 3 {
		t.Fatal("editing dispatched provider")
	}
	v := x.read()
	oldSelection := domain.NarrationSubtitleRequestV1{SchemaVersion: 1, InvocationID: x.invocation, BranchID: x.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Selection: x.picks}
	rejected := request(x.f.api, "POST", x.base+"subtitles", oldSelection, x.f.cookie, x.f.csrf)
	if rejected.Code < 400 || rejected.Code >= 500 {
		t.Fatal("stale timing not rejected", rejected.Code, rejected.Body.String())
	}
	staleMixRequest := domain.NarrationStepRequestV1{SchemaVersion: 1, InvocationID: x.invocation, MessageID: domain.ID(), BranchID: x.scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Operation: domain.NarrationStepOperationV1{Kind: "mix-adopt", Mix: &domain.NarrationMixAcceptanceV1{OperationID: oldMixPlan.OperationID, TakeID: oldMix.Mix.TakeID, PlanDigest: oldMixPlan.Selection.Source.Mix.Digest, Listened: true, SubtitlesChecked: true}}}
	rejected = request(x.f.api, "POST", x.base+"step-preview", staleMixRequest, x.f.cookie, x.f.csrf)
	if rejected.Code < 400 || rejected.Code >= 500 {
		t.Fatal("old mix became current after edit", rejected.Code, rejected.Body.String())
	}

	var secondPlan harness.NarrationSoundPreviewV1
	var second harness.NarrationSoundResultV1
	t.Run("generation2_changes_only_middle_sentence", func(t *testing.T) {
		parent := x.t
		x.t = t
		defer func() { x.t = parent }()
		secondPlan, second = x.sound("sentence", 1, 2, nil)
		if second.Candidate == nil || second.Candidate.Samples != 2100*24 || second.Candidate.TakeID == originals[1].Candidate.TakeID || second.Candidate.PCMSHA256 == originals[1].Candidate.PCMSHA256 {
			t.Fatal("not a new different-length actual candidate")
		}
		d, _ := x.speech()
		if d.Segments[1].SelectedTakeID != originals[1].Candidate.TakeID {
			t.Fatal("generation auto-adopted new candidate")
		}
		x.adopt(1, secondPlan, second)
		x.w.Stop()
		x.w = nil
		x.startWorker()
		x.align(1, secondPlan, second)
		if x.posts.Load() != 4 || x.asr.calls.Load() != 4 {
			t.Fatal("regeneration dispatched unrelated TTS/ASR")
		}
	})
	if t.Failed() {
		return
	}
	updated := x.read()
	current, _ := x.speech()
	for _, i := range []int{0, 2} {
		if !reflect.DeepEqual(current.Segments[i], beforeDoc.Segments[i]) {
			t.Fatal("unaffected sentence changed")
		}
		if !bytes.Equal(x.decodeAudio(originals[i].Candidate.AssetID, "s16le", "pcm_s16le"), narrationRegenWAV(narrationRegenDurations[i], i+1)[44:]) {
			t.Fatal("unaffected complete original PCM changed")
		}
		found := false
		for _, a := range updated.CurrentAlignments {
			if a.Transcript != nil && a.Transcript.ID == alignments[i].ID {
				found = true
				if !reflect.DeepEqual(*a.Transcript, alignments[i]) {
					t.Fatal("unaffected original subtitle changed")
				}
			}
		}
		if !found {
			t.Fatal("unaffected alignment disappeared")
		}
	}
	afterSub := x.subtitles()
	if afterSub.Cues[0] != beforeSub.Cues[0] || afterSub.Cues[2].StartTick != beforeSub.Cues[2].StartTick+900 || afterSub.Cues[2].EndTick != beforeSub.Cues[2].EndTick+900 || afterSub.Cues[2].SourceStartMS != beforeSub.Cues[2].SourceStartMS || afterSub.Cues[2].SourceEndMS != beforeSub.Cues[2].SourceEndMS || afterSub.Cues[2].TranscriptID != beforeSub.Cues[2].TranscriptID || afterSub.OutputDurationMS != beforeSub.OutputDurationMS+900 {
		t.Fatal("offsets did not follow real replacement length", beforeSub, afterSub)
	}

	t.Run("same_input_explicit_redo_not_cached_or_auto_adopted", func(t *testing.T) {
		parent := x.t
		x.t = t
		defer func() { x.t = parent }()
		thirdPlan, third := x.sound("sentence", 1, 3, nil)
		if third.Candidate == nil || thirdPlan.OperationID == secondPlan.OperationID || thirdPlan.RunID == secondPlan.RunID || thirdPlan.Selection.Request.ExpectedAudioDigest != secondPlan.Selection.Request.ExpectedAudioDigest || third.Candidate.AssetID == second.Candidate.AssetID || third.Candidate.PCMSHA256 == second.Candidate.PCMSHA256 || third.Candidate.Samples != 2200*24 || x.posts.Load() != 5 {
			t.Fatal("same input explicit redo reused an old operation or audio")
		}
		d, _ := x.speech()
		if d.Segments[1].SelectedTakeID != second.Candidate.TakeID || x.asr.calls.Load() != 4 {
			t.Fatal("new unadopted candidate changed current audio or ran ASR")
		}
		x.save("same-input-generation3", domain.Row{"preview": thirdPlan, "result": third, "selectedTakeRemains": second.Candidate.TakeID, "ttsCalls": 5, "asrCalls": 4})
	})
	if t.Failed() {
		return
	}
	finalPCM := []byte{}
	for _, n := range []int{1, 4, 3} {
		finalPCM = append(finalPCM, narrationRegenWAV(narrationRegenDurations[n-1], n)[44:]...)
		finalPCM = append(finalPCM, make([]byte, 200*48)...)
	}
	_, mixed := x.mix(2, finalPCM)
	if !bytes.Equal(x.decodeAudio(oldMix.Mix.AssetID, "s24le", "pcm_s24le"), oldMixPCM) {
		t.Fatal("new mix changed old saved mix bytes")
	}
	if x.posts.Load() != 5 || x.asr.calls.Load() != 4 {
		t.Fatal("local assembly or mix called provider")
	}
	x.save("after-regeneration", domain.Row{"speech": current, "subtitles": afterSub, "originalSubtitles": beforeSub, "mix": mixed, "ttsCalls": 5, "asrCalls": 4})
	x.regenerationArchiveImport(mixed, afterSub)
	v = x.wait(func(v harness.NarrationMethodInvocationV1) bool {
		return v.Stage == "complete" && v.RunState == harness.Succeeded
	})
	x.asr.mu.Lock()
	sources := append([]domain.Row{}, x.asr.sources...)
	x.asr.mu.Unlock()
	x.save("completed", domain.Row{"invocation": v, "ttsCalls": x.posts.Load(), "asrCalls": x.asr.calls.Load(), "asrSubmittedSources": sources, "actualTemporal": true, "providerBoundary": "explicit loopback", "actualUserListening": false})
	if x.wireDir != "" {
		b, _ := json.MarshalIndent(v, "", "  ")
		if e := os.WriteFile(filepath.Join(x.wireDir, "completed-invocation.json"), b, 0644); e != nil {
			t.Fatal(e)
		}
	}
}
