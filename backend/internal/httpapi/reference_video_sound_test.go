package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/transcription"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
)

type referenceASRFixture struct {
	calls   atomic.Int32
	input   gateway.TranscriptionInput
	unknown bool
}

func (f *referenceASRFixture) ValidateTranscription(gateway.TranscriptionInput) error { return nil }
func (f *referenceASRFixture) Transcribe(_ context.Context, in gateway.TranscriptionInput) (gateway.Transcript, error) {
	f.calls.Add(1)
	f.input = in
	if f.unknown {
		return gateway.Transcript{}, &gateway.Error{Code: "PROVIDER_OUTCOME_UNKNOWN", Message: "local fixture response lost", Certainty: "unknown_outcome"}
	}
	return gateway.Transcript{Text: "测试音轨", Duration: 2, Speakers: 1, Segments: []gateway.TranscriptSegment{{ID: 0, Start: .1, End: 1.9, Speaker: "speaker0", Text: "测试音轨"}}}, nil
}
func referenceSoundRequest(f *referenceHTTPFixture, t *testing.T) domain.ReferenceVideoSoundRequestV1 {
	d := f.review(t).Document
	return domain.ReferenceVideoSoundRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: f.project.BranchID, ExpectedReviewRevision: d.Revision, ExpectedReviewDigest: d.Digest, Kind: "start", Start: &domain.ReferenceVideoSoundStartV1{Language: "zh", Granularity: "sentence"}, Reason: "明确送录这段音轨 <>&\n不作为视觉判断"}
}
func (f *referenceHTTPFixture) soundPreview(t *testing.T, r domain.ReferenceVideoSoundRequestV1) domain.ReferenceVideoSoundPlanV1 {
	var out domain.ReferenceVideoSoundPlanV1
	f.call(t, "POST", f.path()+"/sound-preview", r, &out)
	return out
}
func (f *referenceHTTPFixture) soundApply(t *testing.T, p domain.ReferenceVideoSoundPlanV1) data.ReferenceVideoSoundReceiptV1 {
	var out data.ReferenceVideoSoundReceiptV1
	f.call(t, "POST", f.path()+"/sounds", domain.ReferenceVideoSoundSubmitV1{Request: p.Request, PlanDigest: p.Digest, Confirmed: true}, &out)
	return out
}
func TestReferenceVideoSoundActualAudioFullReceiptAndCorrection(t *testing.T) {
	f := referenceHTTPFixtureAudio(t, true)
	f.execute(t, f.admit(t))
	r := referenceSoundRequest(f, t)
	plan := f.soundPreview(t, r)
	if plan.SourceRange.StartTick != 0 || plan.SourceRange.EndTick != 2000 || plan.ProviderRequests != 1 || len(plan.Changes) != 1 || plan.Changes[0].ResourceType != "transcriptionJob" {
		t.Fatal("actual plan", plan)
	}
	var count int
	ctx := context.Background()
	f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM transcription_jobs`).Scan(&count)
	if count != 0 {
		t.Fatal("preview dispatched")
	}
	rec := f.soundApply(t, plan)
	if rec.State != "accepted" || rec.RequestHash != data.Hash(rec.CanonicalRequest) || rec.CommandHash != data.Hash(rec.CanonicalCommand) {
		t.Fatal(rec)
	}
	var recovered data.ReferenceVideoSoundReceiptV1
	f.call(t, "GET", f.path()+"/sounds/"+r.CommandID+f.query(), nil, &recovered)
	if !reflect.DeepEqual(rec, recovered) {
		t.Fatal("lost response differed")
	}
	asr := &referenceASRFixture{}
	act := &transcription.Activities{Store: f.store, Assets: f.s.Assets, Gateway: asr, SpoolRoot: filepath.Join(t.TempDir(), "spool")}
	if e := act.Execute(ctx, r.CommandID); e != nil {
		t.Fatal(e)
	}
	if e := act.Execute(ctx, r.CommandID); e != nil {
		t.Fatal(e)
	}
	if asr.calls.Load() != 1 || asr.input.DurationMillis != 2000 {
		t.Fatal("duplicate/incorrect audio range", asr.calls.Load(), asr.input.DurationMillis)
	}
	var view harness.ReferenceVideoSoundViewV1
	f.call(t, "GET", f.path()+"/sounds"+f.query(), nil, &view)
	if len(view.Jobs) != 1 || view.Jobs[0].State != "ready" || view.Jobs[0].Document == nil || view.Jobs[0].Document.Segments[0].Alignment != "provider" || view.Jobs[0].Document.Segments[0].Confidence != nil {
		t.Fatal(view)
	}
	segment := view.Jobs[0].Document.Segments[0]
	text := "作者回听校正 <>&"
	correct := r
	correct.CommandID = domain.ID()
	correct.Kind = "correct"
	correct.Start = nil
	correct.Correct = &domain.ReferenceVideoSoundCorrectV1{TranscriptID: r.CommandID, ExpectedRevision: 1, Patches: []domain.TranscriptSegmentPatch{{ID: segment.ID, Text: &text, ConfirmTiming: true}}}
	cp := f.soundPreview(t, correct)
	if cp.ProviderRequests != 0 {
		t.Fatal("correction budget")
	}
	cr := f.soundApply(t, cp)
	if cr.State != "accepted" {
		t.Fatal(cr)
	}
	f.call(t, "GET", f.path()+"/sounds"+f.query(), nil, &view)
	if view.Jobs[0].DocumentRevision != 2 || view.Jobs[0].Document.Segments[0].Text != text || view.Jobs[0].Document.Segments[0].Alignment != "human_checked" {
		t.Fatal(view)
	}
	var original []byte
	f.store.Pool.QueryRow(ctx, `SELECT original_document FROM transcripts WHERE id=$1`, r.CommandID).Scan(&original)
	var d domain.TranscriptDocument
	json.Unmarshal(original, &d)
	if d.Segments[0].Text != "测试音轨" || view.Jobs[0].OriginalDocument == nil || !reflect.DeepEqual(*view.Jobs[0].OriginalDocument, d) {
		t.Fatal("original overwritten")
	}
	f.call(t, "GET", f.path()+"/sounds/"+r.CommandID+f.query(), nil, &recovered)
	if !reflect.DeepEqual(rec, recovered) {
		t.Fatal("historical accepted changed after job progressed")
	}
	referenceWire(t, "sound-plan", plan)
	referenceWire(t, "sound-receipt", rec)
	referenceWire(t, "sound-view", view)
	referenceWire(t, "sound-correction-plan", cp)
	referenceWire(t, "sound-correction-receipt", cr)
}
func TestReferenceVideoSoundConcurrentUnknownAndNoAudio(t *testing.T) {
	f := referenceHTTPFixtureAudio(t, true)
	f.execute(t, f.admit(t))
	r := referenceSoundRequest(f, t)
	plan := f.soundPreview(t, r)
	v := domain.ReferenceVideoSoundSubmitV1{Request: r, PlanDigest: plan.Digest, Confirmed: true}
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, e := f.a.ReferenceVideoLocal.ApplySound(context.Background(), f.p, f.scope, f.in.OperationID, v)
			if e == nil && out.State != "accepted" {
				e = fmt.Errorf("unexpected receipt")
			}
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	asr := &referenceASRFixture{unknown: true}
	act := &transcription.Activities{Store: f.store, Assets: f.s.Assets, Gateway: asr, SpoolRoot: filepath.Join(t.TempDir(), "spool")}
	ctx := context.Background()
	_ = act.Execute(ctx, r.CommandID)
	_ = act.Execute(ctx, r.CommandID)
	if asr.calls.Load() != 1 {
		t.Fatal("unknown repost", asr.calls.Load())
	}
	var view harness.ReferenceVideoSoundViewV1
	f.call(t, "GET", f.path()+"/sounds"+f.query(), nil, &view)
	if len(view.Jobs) != 1 || view.Jobs[0].State != "unknown_outcome" {
		t.Fatal(view)
	}
	r.CommandID = domain.ID()
	rr := request(f.s, "POST", f.path()+"/sound-preview", r, f.cookie, f.csrf)
	var denied domain.Error
	if json.Unmarshal(rr.Body.Bytes(), &denied) != nil || rr.Code != 400 || denied.Code != "outcome_unknown" {
		t.Fatal("unresolved ASR did not retain original typed guard", rr.Code, rr.Body.String())
	}
	referenceWire(t, "sound-unknown", view)
	g := referenceHTTPFixtureNew(t)
	g.execute(t, g.admit(t))
	g.call(t, "GET", g.path()+"/sounds"+g.query(), nil, &view)
	if view.Supported || view.Code != "reference_video_no_audio" || len(view.Jobs) != 0 {
		t.Fatal("no audio fabricated", view)
	}
	rr = request(g.s, "POST", g.path()+"/sound-preview", referenceSoundRequest(g, t), g.cookie, g.csrf)
	if rr.Code == 200 {
		t.Fatal("silent source dispatched")
	}
	referenceWire(t, "sound-no-audio", view)
}

func TestReferenceVideoSoundStalePermissionTransientAndGenericBypass(t *testing.T) {
	f := referenceHTTPFixtureAudio(t, true)
	f.execute(t, f.admit(t))
	r := referenceSoundRequest(f, t)
	plan := f.soundPreview(t, r)
	ctx := context.Background()
	bad := domain.ReferenceVideoSoundSubmitV1{Request: r, PlanDigest: plan.Digest, Confirmed: true, EditLeases: []domain.EditLeaseProof{{ResourceKind: "mask", ResourceID: f.in.Request.Source.EntityID}}}
	rr := request(f.s, "POST", f.path()+"/sounds", bad, f.cookie, f.csrf)
	if rr.Code != 400 {
		t.Fatal("invalid renewable proof", rr.Code)
	}
	var missing data.ReferenceVideoSoundReceiptV1
	f.call(t, "GET", f.path()+"/sounds/"+r.CommandID+f.query(), nil, &missing)
	if missing.State != "not_found" {
		t.Fatal("renewable error permanently rejected")
	}
	rec := f.soundApply(t, plan)
	if rec.State != "accepted" {
		t.Fatal(rec)
	}
	var command domain.Command
	json.Unmarshal([]byte(rec.CanonicalCommand), &command)
	command.CommandID = domain.ID()
	command.CorrelationID = command.CommandID
	if _, e := f.store.Execute(ctx, f.p, command); e == nil {
		t.Fatal("client forged private capability")
	}
	command.Type = "command.undo"
	command.CommandID = domain.ID()
	command.Payload = productHTTPJSON(domain.Row{"commandId": r.CommandID})
	if _, e := f.store.Execute(ctx, f.p, command); e == nil {
		t.Fatal("generic undo removed external task")
	}
	asr := &referenceASRFixture{}
	act := &transcription.Activities{Store: f.store, Assets: f.s.Assets, Gateway: asr, SpoolRoot: filepath.Join(t.TempDir(), "spool")}
	if e := act.Execute(ctx, r.CommandID); e != nil {
		t.Fatal(e)
	}
	r.CommandID = domain.ID()
	stale := f.soundPreview(t, r)
	doc := f.review(t).Document
	var saved data.ReferenceVideoReviewReceiptV1
	f.call(t, "POST", f.path()+"/review", referenceReviewWrite(doc, 0), &saved)
	denied := f.soundApply(t, stale)
	if denied.State != "rejected" || denied.Code != "reference_video_conflict" {
		t.Fatal(denied)
	}
	f.call(t, "GET", f.path()+"/sounds/"+r.CommandID+f.query(), nil, &missing)
	if !reflect.DeepEqual(denied, missing) {
		t.Fatal("durable reject drift")
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	f.call(t, "GET", f.path()+"/sounds/"+rec.CommandID+f.query(), nil, &missing)
	if !reflect.DeepEqual(rec, missing) {
		t.Fatal("lost reply after write permission revoked")
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	rr = request(f.s, "GET", f.path()+"/sounds"+f.query(), nil, f.cookie, f.csrf)
	if rr.Code != 401 && rr.Code != 403 {
		t.Fatal("revoked source leaked", rr.Code)
	}
	referenceWire(t, "sound-not-found", data.ReferenceVideoSoundReceiptV1{Kind: "reference-video-sound-receipt", SchemaVersion: 1, State: "not_found", Scope: rec.Scope, AnalysisID: rec.AnalysisID, CommandID: domain.ID()})
	referenceWire(t, "sound-rejected", denied)
}
