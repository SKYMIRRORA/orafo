package harness

import (
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"reflect"
	"sync"
	"testing"
)

func interviewSyntheticAudioReview(t *testing.T, v interviewFixture, service *media.PlanService, audioOperation string) data.InterviewAudioReviewReceiptV1 {
	t.Helper()
	f, ctx := v.f, v.ctx
	preview, e := f.s.PreviewInterviewAudioReview(ctx, f.p, f.project.ID, data.InterviewAudioReviewPreviewRequestV1{SchemaVersion: 1, InvocationID: v.input.InvocationID, BranchID: v.input.BranchID, OperationID: domain.ID(), AudioOperationID: audioOperation}, service.CompileAudioDelivery)
	if e != nil {
		t.Fatal("actual WAV independent audition preview", e)
	}
	in := data.InterviewAudioReviewRequestV1{Plan: preview, HeardEntireAudio: false, AcknowledgedCheckIDs: []string{}}
	for _, check := range preview.Checks {
		in.AcknowledgedCheckIDs = append(in.AcknowledgedCheckIDs, check.ID)
	}
	before := interviewBusinessHashes(t, f)
	if _, e = f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, in, service.CompileAudioDelivery); e == nil {
		t.Fatal("unheard audio silently acknowledged")
	}
	in.HeardEntireAudio = true
	missing := in
	missing.AcknowledgedCheckIDs = append([]string{}, in.AcknowledgedCheckIDs[1:]...)
	if _, e = f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, missing, service.CompileAudioDelivery); e == nil {
		t.Fatal("incomplete source cuts silently acknowledged")
	}
	forged := in
	forged.Plan.Request.OperationID = domain.ID()
	forged.Plan.SHA256 = data.Hash("wrong actual audio bytes")
	forged.Plan.Digest = ""
	forged.Plan.Digest = domain.InterviewMethodHash(forged.Plan)
	if refused, e := f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, forged, service.CompileAudioDelivery); e != nil || refused.State != "rejected" || refused.Revision != 0 || refused.RequestHash == "" {
		t.Fatal("borrowed WAV did not retain an explicit rejection", e, refused)
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("invalid independent reviews changed data")
	}
	out, e := f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, in, service.CompileAudioDelivery)
	if e != nil || out.State != "applied" || out.Request == nil || out.Request.Plan.Digest != preview.Digest {
		t.Fatal("synthetic independent review transaction", e, out)
	}
	before = interviewBusinessHashes(t, f)
	replay, e := f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, in, nil)
	if e != nil || !reflect.DeepEqual(out, replay) || !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("original audition review lost or repeated", e)
	}
	interviewTestWire(t, "synthetic-audition-"+preview.SequenceKey, domain.Row{"syntheticDeclaration": true, "actualHumanListening": false, "assistantActuallyHeardAudio": false, "receipt": out})
	return out
}

func interviewAudioFixture(t *testing.T) (interviewFixture, *media.PlanService, data.InterviewMethodAudioPlanV1) {
	t.Helper()
	v := newInterviewFixture(t, false)
	f := v.f
	interviewAdmit(t, v)
	interviewComplete(t, v)
	r := interviewSaveReview(t, v)
	plan, e := f.s.PreviewInterviewMethodAdoption(v.ctx, f.p, f.project.ID, interviewAction(r, "adopt"))
	if e != nil {
		t.Fatal(e)
	}
	if receipt, e := f.s.AdoptInterviewMethod(v.ctx, f.p, f.project.ID, plan, nil); e != nil || receipt.State != "applied" {
		t.Fatal(e, receipt)
	}
	service := media.NewPlanService(f.s, v.files)
	t.Cleanup(service.Close)
	before := interviewBusinessHashes(t, f)
	audio, e := f.s.PreviewInterviewMethodAudio(v.ctx, f.p, f.project.ID, data.InterviewMethodAudioPreviewRequestV1{SchemaVersion: 1, InvocationID: v.input.InvocationID, BranchID: v.input.BranchID, OperationID: domain.ID(), SequenceKey: "program"}, service.CompileAudioDelivery)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("audio preview changed original business state")
	}
	return v, service, audio
}

func TestInterviewMethodPGOriginalAudioConcurrentAdmissionRecoveryAndCurrentAuthority(t *testing.T) {
	v, service, plan := interviewAudioFixture(t)
	f, ctx := v.f, v.ctx
	rows := make([]data.InterviewMethodAudioReceiptV1, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	for i := range rows {
		go func(i int) {
			defer wg.Done()
			rows[i], errs[i] = f.s.AcceptInterviewMethodAudio(ctx, f.p, f.project.ID, plan, service.CompileAudioDelivery)
		}(i)
	}
	wg.Wait()
	for i, row := range rows {
		if errs[i] != nil || row.State != "accepted" || row.JobID != plan.OriginalRequest.ID || row.Audio == nil || row.Audio.Status != "queued" {
			t.Fatal("same original audio operation diverged", i, errs[i], row)
		}
	}
	var jobs, bindings int
	if e := f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM media_exports WHERE id=$1),(SELECT count(*) FROM interview_method_audio_actions WHERE operation_id=$2)`, plan.OriginalRequest.ID, plan.Request.OperationID).Scan(&jobs, &bindings); e != nil || jobs != 1 || bindings != 1 {
		t.Fatal("not exactly one atomic original job", e, jobs, bindings)
	}
	r := interviewCurrent(t, v)
	if r.Revision != plan.Sequence.MethodRevision+1 {
		t.Fatal("concurrent replay changed method revision", r.Revision)
	}
	paused, e := f.s.InterviewMethodAction(ctx, f.p, f.project.ID, interviewAction(r, "pause"))
	if e != nil || paused.State != "applied" {
		t.Fatal(e, paused)
	}
	before := interviewBusinessHashes(t, f)
	// Nil compiler proves unknown recovery does not create or recompile a job.
	restored, e := f.s.AcceptInterviewMethodAudio(ctx, f.p, f.project.ID, plan, nil)
	if e != nil || !reflect.DeepEqual(restored, rows[0]) {
		t.Fatal("original audio receipt lost after pause", e)
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("recovery mutated business state")
	}
	changed := plan
	maxPeak := -1.0
	changed.Request.Targets.MaxTruePeakDBTP = &maxPeak
	changed.OriginalRequest.Targets = changed.Request.Targets
	changed.Digest = ""
	changed.Digest = domain.InterviewMethodHash(changed)
	if _, e = f.s.AcceptInterviewMethodAudio(ctx, f.p, f.project.ID, changed, nil); e == nil {
		t.Fatal("same audio action accepted different target")
	}
	foreign := f.p
	foreign.UserID = domain.ID()
	if _, e = f.s.InterviewMethodAudio(ctx, foreign, f.project.ID, v.input.BranchID, v.input.InvocationID, plan.Request.OperationID); e == nil {
		t.Fatal("foreign actor read original audio")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1 AND workspace_id=$2`, f.p.UserID, f.p.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.InterviewMethodAudio(ctx, f.p, f.project.ID, v.input.BranchID, v.input.InvocationID, plan.Request.OperationID); e == nil {
		t.Fatal("revoked member read original audio")
	}
	interviewTestWire(t, "concurrent-original-audio-receipts", rows)
	interviewTestWire(t, "paused-original-audio-recovery", restored)
}

func TestInterviewMethodPGOriginalAudioCannotBorrowIndependentJobOrChangeCurrentMethod(t *testing.T) {
	v, service, plan := interviewAudioFixture(t)
	f, ctx := v.f, v.ctx
	snap, render, e := service.CompileAudioDelivery(ctx, f.p, f.project.ID, plan.Sequence.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	borrowed, e := f.s.AcceptAudioDelivery(ctx, f.p, snap, render, plan.OriginalRequest)
	if e != nil {
		t.Fatal(e)
	}
	rejected, e := f.s.AcceptInterviewMethodAudio(ctx, f.p, f.project.ID, plan, service.CompileAudioDelivery)
	if e != nil || rejected.State != "rejected" || rejected.Code != "idempotency_conflict" || rejected.JobID != "" || rejected.Audio != nil {
		t.Fatal("borrowed unbound job became method success", e, rejected)
	}
	old, e := f.s.AudioDelivery(ctx, f.p, f.project.ID, borrowed.ID)
	if e != nil || !reflect.DeepEqual(old, borrowed) {
		t.Fatal("rejection changed independent original job", e)
	}
	before := interviewBusinessHashes(t, f)
	replay, e := f.s.AcceptInterviewMethodAudio(ctx, f.p, f.project.ID, plan, nil)
	if e != nil || !reflect.DeepEqual(replay, rejected) {
		t.Fatal("rejected audio action not stable", e)
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("rejected replay wrote state")
	}
	next := plan.Request
	next.OperationID = domain.ID()
	next.SequenceKey = "e1"
	second, e := f.s.PreviewInterviewMethodAudio(ctx, f.p, f.project.ID, next, service.CompileAudioDelivery)
	if e != nil {
		t.Fatal(e)
	}
	r := interviewCurrent(t, v)
	if out, e := f.s.InterviewMethodAction(ctx, f.p, f.project.ID, interviewAction(r, "pause")); e != nil || out.State != "applied" {
		t.Fatal(e, out)
	}
	stopped, e := f.s.AcceptInterviewMethodAudio(ctx, f.p, f.project.ID, second, service.CompileAudioDelivery)
	if e != nil || stopped.State != "rejected" || stopped.Code != "interview_method_stopped" || stopped.JobID != "" {
		t.Fatal("paused method created new audio", e, stopped)
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM media_exports WHERE id=$1`, second.OriginalRequest.ID).Scan(&count); e != nil || count != 0 {
		t.Fatal("stopped method leaked job", e, count)
	}
	interviewTestWire(t, "borrowed-job-rejected", rejected)
	interviewTestWire(t, "paused-next-audio-rejected", stopped)
}

func TestInterviewMethodPGOriginalAudioAtomicRollbackWhenOriginalJobInsertFails(t *testing.T) {
	v, service, plan := interviewAudioFixture(t)
	f, ctx := v.f, v.ctx
	// Synthetic schema-local fault at the final original insertion; no production
	// data or worker is modified. Both method revision and binding must roll back.
	_, e := f.s.Pool.Exec(ctx, `CREATE FUNCTION interview_test_export_fault() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic original job insertion unavailable'; END $$; CREATE TRIGGER interview_test_export_fault BEFORE INSERT ON media_exports FOR EACH ROW EXECUTE FUNCTION interview_test_export_fault()`)
	if e != nil {
		t.Fatal(e)
	}
	before := interviewBusinessHashes(t, f)
	if _, e = f.s.AcceptInterviewMethodAudio(ctx, f.p, f.project.ID, plan, service.CompileAudioDelivery); e == nil {
		t.Fatal("original insert fault was hidden")
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("original job failure left orphan method binding or revision")
	}
	if _, e = f.s.Pool.Exec(ctx, `DROP TRIGGER interview_test_export_fault ON media_exports; DROP FUNCTION interview_test_export_fault()`); e != nil {
		t.Fatal(e)
	}
	out, e := f.s.AcceptInterviewMethodAudio(ctx, f.p, f.project.ID, plan, service.CompileAudioDelivery)
	if e != nil || out.State != "accepted" || out.Audio == nil {
		t.Fatal("same fixed original retry failed", e, out)
	}
	interviewTestWire(t, "original-job-atomic-retry", out)
}
