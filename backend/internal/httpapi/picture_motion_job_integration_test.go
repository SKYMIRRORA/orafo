package httpapi

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"orafo/internal/objectstore"
)

func motionJobRequired(t *testing.T) {
	t.Helper()
	if os.Getenv("ORAFO_PICTURE_MOTION_JOB_REAL") != "1" {
		t.Skip("requires independent V5 PostgreSQL/Temporal/FFmpeg runtime")
	}
	if os.Getenv("ORAFO_PICTURE_MOTION_JOB_TEMPORAL") != "audio-temporal:7233" || os.Getenv("ORAFO_PICTURE_MOTION_JOB_NAMESPACE") != "picture-motion-jobs-20260927-v1" {
		t.Fatal("independent V5 namespace required")
	}
}
func motionJobAccepted(t *testing.T, duration int64) (assetSearchHTTPFixture, domain.RenderPlanV5, string) {
	t.Helper()
	motionJobRequired(t)
	f, snap, p := motionPlanHTTPFixture(t)
	ctx := context.Background()
	if duration != 1000 {
		if _, e := f.store.Pool.Exec(ctx, `UPDATE clips SET duration_tick=$2,picture_motion=jsonb_set(picture_motion,'{basisDurationTick}',to_jsonb($2::bigint)) WHERE project_id=$1`, f.project.ID, duration); e != nil {
			t.Fatal(e)
		}
		var e error
		snap, p, e = f.api.Media.CompileV5(ctx, f.actor, f.project.ID, f.project.BranchID, media.Options{Mode: "final", Width: 160, Height: 160})
		if e != nil {
			t.Fatal(e)
		}
	}
	id := domain.ID()
	if _, e := f.store.AcceptRenderPlanV5(ctx, f.actor, id, snap, p, motionIdentity(p)); e != nil {
		t.Fatal(e)
	}
	return f, p, id
}
func motionJobState(t *testing.T, f assetSearchHTTPFixture, id string) (string, int) {
	t.Helper()
	ctx := context.Background()
	var state string
	var n int
	if e := f.store.Pool.QueryRow(ctx, `SELECT state FROM media_exports WHERE id=$1`, id).Scan(&state); e != nil {
		t.Fatal(e)
	}
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE correlation_id=$1`, "media-export:"+id).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return state, n
}
func motionJobCancel(t *testing.T, f assetSearchHTTPFixture, p domain.RenderPlanV5, id string) {
	t.Helper()
	if _, e := f.store.CancelRenderV5(context.Background(), f.actor, f.project.ID, id, data.RenderCancelRequestV5{ActorID: f.actor.UserID, WorkspaceID: f.actor.WorkspaceID, BranchID: f.project.BranchID, ExpectedPlanDigest: p.PlanDigest}); e != nil {
		t.Fatal(e)
	}
}
func motionJobClient(t *testing.T) client.Client {
	t.Helper()
	motionJobRequired(t)
	tc, e := client.Dial(client.Options{HostPort: os.Getenv("ORAFO_PICTURE_MOTION_JOB_TEMPORAL"), Namespace: os.Getenv("ORAFO_PICTURE_MOTION_JOB_NAMESPACE")})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(tc.Close)
	return tc
}
func motionJobSave(t *testing.T, name string, v any) {
	t.Helper()
	root := os.Getenv("ORAFO_PICTURE_MOTION_JOB_EVIDENCE")
	if root == "" {
		return
	}
	dir := filepath.Join(root, t.Name())
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	raw, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name), raw, 0600); e != nil {
		t.Fatal(e)
	}
}

func TestPictureMotionJobRealTemporalFrozenDownload8040(t *testing.T) {
	f, p, id := motionJobAccepted(t, 8040)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	tc := motionJobClient(t)
	if e := audioJobDispatch(ctx, f.store, tc); e != nil {
		t.Fatal(e)
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE media_exports SET dispatched_at=NULL WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	if e := audioJobDispatch(ctx, f.store, tc); e != nil {
		t.Fatal("repeat dispatch", e)
	}
	// The accepted plan must remain executable after a new current timeline edit.
	if _, e := f.store.Pool.Exec(ctx, `UPDATE clips SET picture_motion=NULL,visual=NULL WHERE project_id=$1`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	w := worker.New(tc, media.PlanTaskQueueV5, worker.Options{MaxConcurrentActivityExecutionSize: 1})
	media.RegisterPlanV5(w, f.store, f.api.Assets)
	if e := w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	if e := tc.GetWorkflow(ctx, "orafo-export-"+id, "").Get(ctx, nil); e != nil {
		t.Fatal(e)
	}
	r, e := f.store.RenderReceiptV5(ctx, f.actor, f.project.ID, id)
	if e != nil || domain.String(r, "status") != "succeeded" {
		t.Fatal("receipt", e, r)
	}
	var raw []byte
	var assetID string
	if e = f.store.Pool.QueryRow(ctx, `SELECT report,asset_id FROM media_exports WHERE id=$1`, id).Scan(&raw, &assetID); e != nil {
		t.Fatal(e)
	}
	var report media.PlanReportV5
	if e = json.Unmarshal(raw, &report); e != nil {
		t.Fatal(e)
	}
	if e = data.ValidateRenderReportV5(p, raw, report.Output.SHA256, report.Output.Size); e != nil {
		t.Fatal(e)
	}
	asset, e := f.store.Asset(ctx, f.actor, assetID)
	if e != nil {
		t.Fatal(e)
	}
	if int64(domain.Number(asset, "duration_ms")) != 8040 || report.Frames != 201 || report.Audio.IntendedSamples != 385920 {
		t.Fatal("8.040s was truncated during generic asset registration", asset, report)
	}
	file, e := f.api.Assets.Resolve(ctx, f.actor, assetID)
	if e != nil {
		t.Fatal(e)
	}
	sha, size, e := objectstore.HashFile(file)
	if e != nil || sha != report.Output.SHA256 || size != report.Output.Size {
		t.Fatal("registered byte identity differs", e)
	}
	url := domain.String(r, "url")
	response := request(f.api, "GET", url, nil, f.cookie, "")
	if response.Code != 200 || domain.RenderDigest(response.Body.Bytes()) != domain.RenderDigest(mustReadMotionJob(t, file)) {
		t.Fatal("download does not serve measured file", response.Code, url)
	}
	before, n := motionJobState(t, f, id)
	if before != "succeeded" || n != 1 {
		t.Fatal(before, n)
	}
	if e = (&media.Activities{Store: f.store, Assets: f.api.Assets}).FinalizeFailure(ctx, id, "failed", "late legacy finalizer"); e != nil {
		t.Fatal(e)
	}
	if e = f.store.FinalizeRenderAttemptV5(ctx, id, domain.ID(), "failed", "wrong late attempt"); e != nil {
		t.Fatal(e)
	}
	motionJobCancel(t, f, p, id)
	after, n := motionJobState(t, f, id)
	if after != before || n != 1 {
		t.Fatal("late terminal write changed success", after, n)
	}
	motionJobSave(t, "accepted-plan.json", p)
	motionJobSave(t, "report.json", report)
	motionJobSave(t, "same-source.json", domain.Row{"assetId": assetID, "sha256": sha, "size": size, "durationMs": 8040, "renderId": id, "namespace": os.Getenv("ORAFO_PICTURE_MOTION_JOB_NAMESPACE")})
}
func mustReadMotionJob(t *testing.T, file string) []byte {
	t.Helper()
	b, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	return b
}

func TestPictureMotionJobRunningCancelInterruptsFFmpeg(t *testing.T) {
	f, p, id := motionJobAccepted(t, 1000)
	real, e := exec.LookPath("ffmpeg")
	if e != nil {
		t.Fatal(e)
	}
	gate := t.TempDir()
	wrapper, marker := filepath.Join(gate, "ffmpeg-gate.sh"), filepath.Join(gate, "started")
	script := "#!/bin/sh\nfor last; do :; done\ncase \"$last\" in */output.mp4) echo $$ > \"$ORAFO_MOTION_JOB_GATE\"; exec \"$ORAFO_MOTION_JOB_REAL_FFMPEG\" -readrate 0.01 \"$@\";; esac\nexec \"$ORAFO_MOTION_JOB_REAL_FFMPEG\" \"$@\"\n"
	if e = os.WriteFile(wrapper, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("ORAFO_FFMPEG", wrapper)
	t.Setenv("ORAFO_MOTION_JOB_GATE", marker)
	t.Setenv("ORAFO_MOTION_JOB_REAL_FFMPEG", real)
	act := media.PlanActivitiesV5{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	defer stop()
	done := make(chan error, 1)
	attempt := domain.ID()
	go func() { done <- act.Execute(ctx, id, attempt) }()
	deadline := time.Now().Add(10 * time.Second)
	for {
		select {
		case e = <-done:
			t.Fatal("renderer stopped before gate", e)
		default:
		}
		if _, e = os.Stat(marker); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("actual FFmpeg did not start")
		}
		time.Sleep(20 * time.Millisecond)
	}
	start := time.Now()
	motionJobCancel(t, f, p, id)
	select {
	case e = <-done:
		if e == nil {
			t.Fatal("cancelled renderer succeeded")
		}
	case <-time.After(6 * time.Second):
		t.Fatal("real FFmpeg not interrupted")
	}
	state, n := motionJobState(t, f, id)
	if state != "cancelled" || n != 0 {
		t.Fatal("cancel published asset", state, n)
	}
	if e = act.Finalize(context.Background(), id, attempt, "failed", "late cancellation response"); e != nil {
		t.Fatal(e)
	}
	if e = (&media.Activities{Store: f.store, Assets: f.api.Assets}).FinalizeFailure(context.Background(), id, "failed", "legacy late response"); e != nil {
		t.Fatal(e)
	}
	state, n = motionJobState(t, f, id)
	if state != "cancelled" || n != 0 {
		t.Fatal("late finalizer overwrote cancel", state, n)
	}
	motionJobSave(t, "cancellation.json", domain.Row{"cancelToStoppedMs": time.Since(start).Milliseconds(), "state": state, "publicationCount": n})
}

func TestPictureMotionJobCrashSpoolAndFailureFence(t *testing.T) {
	f, p, id := motionJobAccepted(t, 1000)
	ctx := context.Background()
	attempt := domain.ID()
	if ok, e := f.store.ClaimRenderAttemptV5(ctx, id, attempt); e != nil || !ok {
		t.Fatal(e)
	}
	dir := filepath.Join(f.api.Assets.Root, "exports", id+".v5", attempt)
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	report, e := media.RenderFromPlanV5(ctx, p, f.api.Media.Resolver(f.actor), filepath.Join(dir, "output.mp4"), f.api.Media.Compiler)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(report)
	if e = os.WriteFile(filepath.Join(dir, "report.json"), raw, 0600); e != nil {
		t.Fatal(e)
	}
	act := media.PlanActivitiesV5{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}
	if e = act.Execute(ctx, id, domain.ID()); e != nil {
		t.Fatal(e)
	}
	dirs, e := os.ReadDir(filepath.Dir(dir))
	if e != nil || len(dirs) != 1 {
		t.Fatal("complete fixed spool re-rendered", e, len(dirs))
	}
	if e = act.Finalize(ctx, id, attempt, "failed", "old crash"); e != nil {
		t.Fatal(e)
	}
	state, n := motionJobState(t, f, id)
	if state != "succeeded" || n != 1 {
		t.Fatal(state, n)
	}
}

func TestPictureMotionJobRealTemporalInvalidPlanFails(t *testing.T) {
	f, _, id := motionJobAccepted(t, 1000)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, e := f.store.Pool.Exec(ctx, `UPDATE media_exports SET options=jsonb_set(options,'{renderPlan,executionProfile,motionExecutor}','"sendcmd"'::jsonb) WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	tc := motionJobClient(t)
	w := worker.New(tc, media.PlanTaskQueueV5, worker.Options{})
	media.RegisterPlanV5(w, f.store, f.api.Assets)
	if e := w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	if e := audioJobDispatch(ctx, f.store, tc); e != nil {
		t.Fatal(e)
	}
	if e := tc.GetWorkflow(ctx, "orafo-export-"+id, "").Get(ctx, nil); e == nil {
		t.Fatal("corrupt fixed plan succeeded")
	}
	state, n := motionJobState(t, f, id)
	if state != "failed" || n != 0 {
		t.Fatal("strict failed finalizer missing", state, n)
	}
}
