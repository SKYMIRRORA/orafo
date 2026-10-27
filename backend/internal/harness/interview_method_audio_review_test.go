package harness

import (
	"context"
	"errors"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"reflect"
	"sync"
	"testing"
)

func TestInterviewMethodPGAudioReviewTracksActualSavedGainAndPreservesHistoricalReview(t *testing.T) {
	v, service, plan := interviewAudioFixture(t)
	f, ctx := v.f, v.ctx
	admitted, e := f.s.AcceptInterviewMethodAudio(ctx, f.p, f.project.ID, plan, service.CompileAudioDelivery)
	if e != nil || admitted.State != "accepted" {
		t.Fatal(e, admitted)
	}
	worker := media.AudioDeliveryActivitiesV1{Store: f.s, Assets: v.files}
	if e = worker.Execute(ctx, admitted.JobID, domain.ID()); e != nil {
		t.Fatal(e)
	}
	approved := interviewSyntheticAudioReview(t, v, service, plan.Request.OperationID)
	stale, e := f.s.PreviewInterviewAudioReview(ctx, f.p, f.project.ID, data.InterviewAudioReviewPreviewRequestV1{SchemaVersion: 1, InvocationID: v.input.InvocationID, BranchID: v.input.BranchID, OperationID: domain.ID(), AudioOperationID: plan.Request.OperationID}, service.CompileAudioDelivery)
	if e != nil {
		t.Fatal(e)
	}
	acknowledgement := data.InterviewAudioReviewRequestV1{Plan: stale, HeardEntireAudio: true, AcknowledgedCheckIDs: []string{}}
	for _, check := range stale.Checks {
		acknowledgement.AcknowledgedCheckIDs = append(acknowledgement.AcknowledgedCheckIDs, check.ID)
	}
	if _, e = f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, acknowledgement, nil); e == nil {
		t.Fatal("unavailable compiler silently reviewed audio")
	}
	unknownCompiler := func(context.Context, data.Principal, string, string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
		return domain.Snapshot{}, domain.AudioRenderPlanV1{}, errors.Join(domain.E("interview_audio_changed", "synthetic incomplete verification"), context.DeadlineExceeded)
	}
	if _, e = f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, acknowledgement, unknownCompiler); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal("incomplete verification became a rejection", e)
	}
	storageFault := errors.New("synthetic audio verifier storage unavailable")
	unknownCompiler = func(context.Context, data.Principal, string, string) (domain.Snapshot, domain.AudioRenderPlanV1, error) {
		return domain.Snapshot{}, domain.AudioRenderPlanV1{}, errors.Join(domain.E("interview_audio_changed", "synthetic incomplete verification"), storageFault)
	}
	if _, e = f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, acknowledgement, unknownCompiler); !errors.Is(e, storageFault) {
		t.Fatal("incomplete file verification became a rejection", e)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, e = f.s.ReviewInterviewAudio(cancelled, f.p, f.project.ID, acknowledgement, service.CompileAudioDelivery); e == nil {
		t.Fatal("cancelled review became known")
	}
	preEdit, e := f.s.InterviewAudioReview(ctx, f.p, f.project.ID, v.input.BranchID, v.input.InvocationID, stale.Request.OperationID)
	if e != nil || preEdit.State != "not_found" {
		t.Fatal("infrastructure failure became a saved rejection", e, preEdit)
	}
	snapshot, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, plan.Sequence.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	var first domain.Row
	for _, clip := range snapshot.Clips {
		if domain.Number(clip, "startTick") == 0 {
			first = clip
		}
	}
	if first == nil {
		t.Fatal("original retained first clip missing")
	}
	patch := domain.Row{}
	for _, key := range []string{"id", "timelineId", "entityId", "takeId", "kind", "trackId", "startTick", "sourceInTick", "durationTick", "sourceTimebase", "timebase", "playbackRate"} {
		patch[key] = first[key]
	}
	patch["volume"] = 0.5
	command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: plan.Sequence.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: "clip.upsert", Scope: domain.Scope{EntityIDs: []string{domain.String(first, "entityId")}, UsageIDs: []string{domain.String(first, "id")}}, ExpectedRevisions: map[string]int64{domain.String(first, "id"): int64(domain.Number(first, "revision"))}, Payload: marshal(patch)}
	needs, e := f.s.RequiredEditLeases(ctx, f.p, command)
	if e != nil {
		t.Fatal(e)
	}
	cutFixture := &promptFixture{a: f.a, s: f.s, p: f.p, project: f.project, scope: f.scope, svc: f.svc}
	cutFixture.scope.BranchID = plan.Sequence.BranchID
	command.EditLeases = storyEditLeaseProofs(t, cutFixture, command.CommandID, needs.Required)
	if _, e = f.s.Execute(ctx, f.p, command); e != nil {
		t.Fatal("original current programme gain edit", e)
	}
	before := interviewBusinessHashes(t, f)
	// Failed storage must keep the outcome unknown; a stale preview alone is
	// not a receipt until its exact declaration commits successfully.
	if _, e = f.s.Pool.Exec(ctx, `CREATE FUNCTION interview_review_fault() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic review write unavailable'; END $$; CREATE TRIGGER interview_review_fault BEFORE INSERT ON interview_method_audio_review_rejections FOR EACH ROW EXECUTE FUNCTION interview_review_fault()`); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, acknowledgement, service.CompileAudioDelivery); e == nil {
		t.Fatal("failed rejection storage became a terminal receipt")
	}
	unknown, e := f.s.InterviewAudioReview(ctx, f.p, f.project.ID, v.input.BranchID, v.input.InvocationID, stale.Request.OperationID)
	if e != nil || unknown.State != "not_found" {
		t.Fatal("uncommitted rejection became known", e, unknown)
	}
	if _, e = f.s.Pool.Exec(ctx, `DROP TRIGGER interview_review_fault ON interview_method_audio_review_rejections;DROP FUNCTION interview_review_fault()`); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	receipts := make([]data.InterviewAudioReviewReceiptV1, 2)
	errs := make([]error, 2)
	for i := range receipts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			receipts[i], errs[i] = f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, acknowledgement, service.CompileAudioDelivery)
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil || receipts[i].State != "rejected" || receipts[i].Code != "interview_audio_changed" || receipts[i].Request == nil || !reflect.DeepEqual(*receipts[i].Request, acknowledgement) || receipts[i].RecordedAt == nil || receipts[i].Revision != 0 {
			t.Fatal("old WAV gained approval or lost rejection", err, receipts[i])
		}
	}
	if !reflect.DeepEqual(receipts[0], receipts[1]) {
		t.Fatal("concurrent stale review receipts differ")
	}
	retained, e := f.s.InterviewAudioReview(ctx, f.p, f.project.ID, v.input.BranchID, v.input.InvocationID, stale.Request.OperationID)
	if e != nil || !reflect.DeepEqual(retained, receipts[0]) {
		t.Fatal("original rejection GET differs", e)
	}
	replay, e := f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, acknowledgement, nil)
	if e != nil || !reflect.DeepEqual(replay, retained) {
		t.Fatal("exact rejected request needs a compiler again", e)
	}
	otherBody := acknowledgement
	otherBody.AcknowledgedCheckIDs = append([]string{}, acknowledgement.AcknowledgedCheckIDs...)
	otherBody.AcknowledgedCheckIDs[0], otherBody.AcknowledgedCheckIDs[1] = otherBody.AcknowledgedCheckIDs[1], otherBody.AcknowledgedCheckIDs[0]
	if _, e = f.s.ReviewInterviewAudio(ctx, f.p, f.project.ID, otherBody, nil); e == nil {
		t.Fatal("rejected review identity accepted a different complete body")
	}
	var rejectionRows int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM interview_method_audio_review_rejections WHERE operation_id=$1`, stale.Request.OperationID).Scan(&rejectionRows); e != nil || rejectionRows != 1 {
		t.Fatal("rejection rows", e, rejectionRows)
	}
	if _, e = f.s.PreviewInterviewAudioReview(ctx, f.p, f.project.ID, stale.Request, service.CompileAudioDelivery); e == nil {
		t.Fatal("changed actual programme accepted old WAV as current")
	}
	historical, e := f.s.InterviewAudioReview(ctx, f.p, f.project.ID, v.input.BranchID, v.input.InvocationID, approved.OperationID)
	if e != nil || !reflect.DeepEqual(historical, approved) {
		t.Fatal("edit destroyed historical actual file review", e)
	}
	if !reflect.DeepEqual(before, interviewBusinessHashes(t, f)) {
		t.Fatal("stale audition modified domain state")
	}
	next := plan.Request
	next.OperationID = domain.ID()
	revised, e := f.s.PreviewInterviewMethodAudio(ctx, f.p, f.project.ID, next, service.CompileAudioDelivery)
	firstGain := -1.0
	for _, usage := range revised.Render.Usages {
		if usage.Program.StartTick == 0 {
			firstGain = usage.GainLinear
		}
	}
	if e != nil || firstGain != 0.5 || revised.Render.PlanDigest == plan.Render.PlanDigest {
		t.Fatal("real gain edit not available for explicit new sound production", e)
	}
	interviewTestWire(t, "old-review-retained-after-real-gain-edit", approved)
	interviewTestWire(t, "revised-gain-original-audio-preview", revised)
	interviewTestWire(t, "stale-gain-review-rejection", retained)
}
