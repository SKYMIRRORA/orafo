package harness

import (
	"orafo/internal/domain"
	"orafo/internal/media"
	"path/filepath"
	"testing"
)

func TestInterviewMethodPGActualVideoSourceKeepsOriginalPictureUsageAndCutsRealAudio(t *testing.T) {
	v := newInterviewMediaFixture(t, false, true)
	f, ctx := v.f, v.ctx
	interviewAdmit(t, v)
	interviewComplete(t, v)
	r := interviewSaveReview(t, v)
	plan, e := f.s.PreviewInterviewMethodAdoption(ctx, f.p, f.project.ID, interviewAction(r, "adopt"))
	if e != nil {
		t.Fatal(e)
	}
	if plan.Interview.Paper.TrackKind != "video" || len(plan.Interview.Excerpts) != 1 || plan.Interview.Excerpts[0].Paper.TrackKind != "video" {
		t.Fatal("video was relabeled as an audio-only source")
	}
	receipt, e := f.s.AdoptInterviewMethod(ctx, f.p, f.project.ID, plan, nil)
	if e != nil || receipt.State != "applied" {
		t.Fatal(e, receipt)
	}
	snapshot, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, plan.Interview.ProgramBranchID)
	if e != nil {
		t.Fatal(e)
	}
	sourceID := domain.InterviewMethodID(v.input.InvocationID, "source-entity")
	found := false
	for _, entity := range snapshot.Entities {
		if domain.String(entity, "id") == sourceID {
			found = domain.String(entity, "type") == "video"
		}
	}
	if !found || len(snapshot.Clips) != 3 {
		t.Fatal("original video source entity/usage lost")
	}
	service := media.NewPlanService(f.s, v.files)
	t.Cleanup(service.Close)
	_, audio, e := service.CompileAudioDelivery(ctx, f.p, f.project.ID, plan.Interview.ProgramBranchID)
	if e != nil {
		t.Fatal(e)
	}
	output := filepath.Join(t.TempDir(), "video-original-cut.wav")
	report, e := media.RenderAudioDeliveryV1(ctx, audio, service.Resolver(f.p), output)
	if e != nil {
		t.Fatal(e)
	}
	interviewCheckActualRegions(t, interviewPCM24(t, output))
	interviewTestWire(t, "video-source-program", snapshot)
	interviewTestWire(t, "video-source-cut-audio-report", report)
	if v.calls.Load() != 1 {
		t.Fatal("video cut repeated semantic provider")
	}
}
