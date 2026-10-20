package httpapi

import (
	"context"
	"encoding/json"
	"math"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/media"
	"orafo/internal/objectstore"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

func audioJobIntegrationRequired(t *testing.T) {
	t.Helper()
	if os.Getenv("ORAFO_AUDIO_JOB_REAL") != "1" {
		t.Skip("requires isolated PostgreSQL, Temporal and Linux FFmpeg")
	}
}
func audioJobAccepted(t *testing.T) (assetSearchHTTPFixture, domain.AudioRenderPlanV1, string) {
	t.Helper()
	audioJobIntegrationRequired(t)
	f, view, r := audioDeliveryHTTPFixture(t)
	snap, e := f.store.SnapshotBranch(context.Background(), f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.AcceptAudioDelivery(context.Background(), f.actor, snap, view.Plan, r); e != nil {
		t.Fatal(e)
	}
	return f, view.Plan, r.ID
}
func audioJobProof(t *testing.T, f assetSearchHTTPFixture, p domain.AudioRenderPlanV1, id string) (data.AudioDeliveryPublication, string) {
	t.Helper()
	ctx := context.Background()
	attempt := domain.ID()
	if ok, e := f.store.ClaimAudioDeliveryAttempt(ctx, id, attempt); e != nil || !ok {
		t.Fatal("claim", ok, e)
	}
	file := filepath.Join(t.TempDir(), "output.wav")
	r, e := media.RenderAudioDeliveryV1(ctx, p, f.api.Media.Resolver(f.actor), file)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := json.Marshal(r)
	if e != nil {
		t.Fatal(e)
	}
	proof := data.AudioDeliveryPublication{ExportID: id, AttemptID: attempt, Plan: p, SHA256: r.Output.SHA256, Size: r.Output.Size, Report: raw}
	if e = data.ValidateAudioDeliveryPublication(proof); e != nil {
		t.Fatal(e)
	}
	return proof, file
}
func audioJobState(t *testing.T, f assetSearchHTTPFixture, id string) (string, int) {
	t.Helper()
	var state string
	var n int
	ctx := context.Background()
	if e := f.store.Pool.QueryRow(ctx, `SELECT state FROM media_exports WHERE id=$1`, id).Scan(&state); e != nil {
		t.Fatal(e)
	}
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE correlation_id=$1`, "audio-delivery:"+id).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return state, n
}
func audioJobCancel(t *testing.T, f assetSearchHTTPFixture, p domain.AudioRenderPlanV1, id string) {
	t.Helper()
	_, e := f.store.CancelAudioDelivery(context.Background(), f.actor, f.project.ID, id, data.AudioDeliveryCancelRequest{ActorID: f.actor.UserID, WorkspaceID: f.actor.WorkspaceID, ExpectedPlanDigest: p.PlanDigest})
	if e != nil {
		t.Fatal(e)
	}
}

// Production DispatchLoop retries transport failures while the committed row
// remains queued. Exercise that boundary instead of requiring one RPC to succeed.
func audioJobDispatch(ctx context.Context, s *data.Store, tc client.Client) error {
	for {
		if e := media.Dispatch(ctx, s, tc); e == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

func TestAudioDeliveryJobRealTemporalFrozenAndDownload(t *testing.T) {
	f, p, id := audioJobAccepted(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	endpoint := os.Getenv("ORAFO_AUDIO_JOB_TEMPORAL")
	if endpoint != "audio-temporal:7233" {
		t.Fatal("isolated Temporal endpoint required")
	}
	tc, e := client.Dial(client.Options{HostPort: endpoint})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	// Start before any worker exists, then simulate loss of the dispatch commit.
	if e = audioJobDispatch(ctx, f.store, tc); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE media_exports SET dispatched_at=NULL WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	if e = audioJobDispatch(ctx, f.store, tc); e != nil {
		t.Fatal("repeat dispatch", e)
	}
	// Accepted source intent survives later edits to the current timeline.
	if _, e = f.store.Pool.Exec(ctx, `UPDATE clips SET volume=0 WHERE project_id=$1`, f.project.ID); e != nil {
		t.Fatal(e)
	}
	w := worker.New(tc, media.AudioDeliveryTaskQueueV1, worker.Options{MaxConcurrentActivityExecutionSize: 1})
	media.RegisterAudioDeliveryV1(w, f.store, f.api.Assets)
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	if e = tc.GetWorkflow(ctx, "orafo-export-"+id, "").Get(ctx, nil); e != nil {
		t.Fatal(e)
	}
	receipt, e := f.store.AudioDelivery(ctx, f.actor, f.project.ID, id)
	if e != nil || receipt.Status != "succeeded" {
		t.Fatal(receipt, e)
	}
	var report media.AudioDeliveryReportV1
	if json.Unmarshal(receipt.Report, &report) != nil {
		t.Fatal("report missing")
	}
	if e = data.ValidateAudioDeliveryReportV1(p, receipt.Report, report.Output.SHA256, report.Output.Size); e != nil {
		t.Fatal(e)
	}
	if report.DecodedSamples != 48048 || report.DurationTick != 1001 || report.Loudness.State == "silent" {
		t.Fatal("accepted PCM intent changed", report)
	}
	a, e := f.store.Asset(ctx, f.actor, receipt.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	if domain.String(a, "mime_type") != "audio/wav" || int64(domain.Number(a, "duration_ms")) != 1001 || domain.Number(a, "width") != 0 || domain.Number(a, "height") != 0 {
		t.Fatal("wrong registered WAV", a)
	}
	response := request(f.api, "GET", receipt.URL, nil, f.cookie, "")
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	if data.Hash(response.Body.String()) != report.Output.SHA256 || int64(response.Body.Len()) != report.Output.Size {
		t.Fatal("download differs from measurement")
	}
	state, n := audioJobState(t, f, id)
	if state != "succeeded" || n != 1 {
		t.Fatal(state, n)
	}
	// Redelivery of a completed activity cannot re-import or change its receipt.
	act := media.AudioDeliveryActivitiesV1{Store: f.store, Assets: f.api.Assets}
	if e = act.Execute(ctx, id, domain.ID()); e != nil {
		t.Fatal(e)
	}
	audioJobCancel(t, f, p, id)
	state, n = audioJobState(t, f, id)
	if state != "succeeded" || n != 1 {
		t.Fatal("late cancel changed success", state, n)
	}
	t.Logf("real Temporal repeat dispatch; samples=%d bytes=%d SHA256=%s asset=%s", report.DecodedSamples, report.Output.Size, report.Output.SHA256, receipt.AssetID)
}

func TestAudioDeliveryJobPublicationFences(t *testing.T) {
	for _, mode := range []string{"cancel", "supersede", "revoked", "archived", "source-changed", "wrong-pcm"} {
		t.Run(mode, func(t *testing.T) {
			f, p, id := audioJobAccepted(t)
			proof, file := audioJobProof(t, f, p, id)
			ctx := context.Background()
			var e error
			switch mode {
			case "cancel":
				audioJobCancel(t, f, p, id)
			case "supersede":
				_, e = f.store.ClaimAudioDeliveryAttempt(ctx, id, domain.ID())
			case "revoked":
				_, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID)
			case "archived":
				_, e = f.store.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, f.project.ID)
			case "source-changed":
				_, e = f.store.Pool.Exec(ctx, `UPDATE assets SET sha256=$2 WHERE id=$1`, p.Sources[0].AssetID, strings.Repeat("f", 64))
			case "wrong-pcm":
				bad := filepath.Join(t.TempDir(), "bad.wav")
				if b, err := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-i", file, "-c:a", "pcm_s16le", bad).CombinedOutput(); err != nil {
					t.Fatal(err, string(b))
				}
				file = bad
				proof.SHA256, proof.Size, e = objectstore.HashFile(file)
				var r media.AudioDeliveryReportV1
				_ = json.Unmarshal(proof.Report, &r)
				r.Output.SHA256 = proof.SHA256
				r.Output.Size = proof.Size
				proof.Report, _ = json.Marshal(r)
			}
			if e != nil {
				t.Fatal(e)
			}
			if _, _, e = f.api.Assets.RegisterAudioDeliveryOutputV1(ctx, f.actor, proof, "blocked.wav", file); e == nil {
				t.Fatal("invalid publication accepted")
			}
			state, n := audioJobState(t, f, id)
			if state == "succeeded" || n != 0 {
				t.Fatal("publication fence leaked command", state, n)
			}
			var count int
			if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM assets WHERE project_id=$1`, f.project.ID).Scan(&count); e != nil || count != 1 {
				t.Fatal("publication fence leaked Asset", count, e)
			}
			if mode == "cancel" || mode == "supersede" {
				if e = f.store.FinalizeAudioDeliveryAttempt(ctx, id, proof.AttemptID, "failed", "late old worker"); e != nil {
					t.Fatal(e)
				}
				after, _ := audioJobState(t, f, id)
				if after != state {
					t.Fatal("late failure changed terminal/new attempt")
				}
			}
		})
	}
}

func TestAudioDeliveryJobCrashSpoolReuseAndFailedFinalizer(t *testing.T) {
	f, p, id := audioJobAccepted(t)
	proof, file := audioJobProof(t, f, p, id)
	dir := filepath.Join(f.api.Assets.Root, "exports", id+".audio-v1", proof.AttemptID)
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "output.wav"), b, 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "report.json"), proof.Report, 0600); e != nil {
		t.Fatal(e)
	}
	act := media.AudioDeliveryActivitiesV1{Store: f.store, Assets: f.api.Assets}
	if e = act.Execute(context.Background(), id, domain.ID()); e != nil {
		t.Fatal(e)
	}
	dirs, e := os.ReadDir(filepath.Dir(dir))
	if e != nil || len(dirs) != 1 {
		t.Fatal("valid crash spool was rerendered", len(dirs), e)
	}
	receipt, e := f.store.AudioDelivery(context.Background(), f.actor, f.project.ID, id)
	if e != nil || receipt.Status != "succeeded" {
		t.Fatal(e, receipt.Status)
	}
	if e = f.store.FinalizeAudioDeliveryAttempt(context.Background(), id, proof.AttemptID, "failed", "late crash"); e != nil {
		t.Fatal(e)
	}
	state, n := audioJobState(t, f, id)
	if state != "succeeded" || n != 1 {
		t.Fatal("late failure overwrote success")
	}
}

func TestAudioDeliveryJobRunningCancelInterruptsFFmpeg(t *testing.T) {
	f, p, id := audioJobAccepted(t)
	real, e := exec.LookPath("ffmpeg")
	if e != nil {
		t.Fatal(e)
	}
	gate := t.TempDir()
	wrapper := filepath.Join(gate, "ffmpeg-gate.sh")
	marker := filepath.Join(gate, "started")
	// Version/filter probes pass through. Only the actual renderer is slowed by
	// FFmpeg's real input read rate, so cancellation must kill that process.
	script := "#!/bin/sh\nfor last; do :; done\ncase \"$last\" in */complete.wav) echo ready > \"$ORAFO_AUDIO_JOB_GATE\"; exec \"$ORAFO_AUDIO_JOB_REAL_FFMPEG\" -readrate 0.01 \"$@\";; esac\nexec \"$ORAFO_AUDIO_JOB_REAL_FFMPEG\" \"$@\"\n"
	if e = os.WriteFile(wrapper, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("ORAFO_FFMPEG", wrapper)
	t.Setenv("ORAFO_AUDIO_JOB_GATE", marker)
	t.Setenv("ORAFO_AUDIO_JOB_REAL_FFMPEG", real)
	act := media.AudioDeliveryActivitiesV1{Store: f.store, Assets: f.api.Assets}
	done := make(chan error, 1)
	go func() { done <- act.Execute(context.Background(), id, domain.ID()) }()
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
			t.Fatal("real FFmpeg did not start")
		}
		time.Sleep(20 * time.Millisecond)
	}
	start := time.Now()
	audioJobCancel(t, f, p, id)
	select {
	case e = <-done:
		if e == nil {
			t.Fatal("cancelled renderer succeeded")
		}
	case <-time.After(6 * time.Second):
		t.Fatal("cancel did not stop real FFmpeg")
	}
	state, n := audioJobState(t, f, id)
	if state != "cancelled" || n != 0 {
		t.Fatal(state, n)
	}
	t.Logf("actual FFmpeg interrupted after persisted cancellation in %s", time.Since(start))
}

func TestAudioDeliveryJobRealTemporalInvalidPlanFails(t *testing.T) {
	f, _, id := audioJobAccepted(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, e := f.store.Pool.Exec(ctx, `UPDATE media_exports SET options=jsonb_set(options,'{renderPlan,output,codec}','"aac"'::jsonb) WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	if os.Getenv("ORAFO_AUDIO_JOB_TEMPORAL") != "audio-temporal:7233" {
		t.Fatal("isolated Temporal required")
	}
	tc, e := client.Dial(client.Options{HostPort: "audio-temporal:7233"})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	w := worker.New(tc, media.AudioDeliveryTaskQueueV1, worker.Options{})
	media.RegisterAudioDeliveryV1(w, f.store, f.api.Assets)
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	if e = audioJobDispatch(ctx, f.store, tc); e != nil {
		t.Fatal(e)
	}
	if e = tc.GetWorkflow(ctx, "orafo-export-"+id, "").Get(ctx, nil); e == nil {
		t.Fatal("corrupt fixed plan succeeded")
	}
	state, n := audioJobState(t, f, id)
	if state != "failed" || n != 0 {
		t.Fatal("failed finalizer missing", state, n)
	}
}

func TestAudioDeliveryJobLargeWAVDedicatedRegistration(t *testing.T) {
	audioJobIntegrationRequired(t)
	f, _, _ := audioDeliveryHTTPFixture(t)
	ctx := context.Background()
	source := filepath.Join(t.TempDir(), "long.flac")
	if b, e := exec.Command("ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=997:sample_rate=48000:duration=601", "-c:a", "flac", source).CombinedOutput(); e != nil {
		t.Fatal(e, string(b))
	}
	file, e := os.Open(source)
	if e != nil {
		t.Fatal(e)
	}
	a, take, e := f.api.Assets.Register(ctx, f.actor, f.project.ID, "", "long.flac", "audio/flac", file)
	file.Close()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE clips SET entity_id=$2,take_id=$3,duration_tick=600000 WHERE project_id=$1`, f.project.ID, take.EntityID, take.ID); e != nil {
		t.Fatal(e)
	}
	snap, p, e := f.api.Media.CompileAudioDelivery(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	id := domain.ID()
	r := data.AudioDeliveryRequest{ID: id, ActorID: f.actor.UserID, WorkspaceID: f.actor.WorkspaceID, BranchID: f.project.BranchID, ExpectedPlanDigest: p.PlanDigest, ExpectedProfileDigest: p.ExecutionProfile.Digest, ProjectRevision: p.Scope.ProjectRevision, BranchHeadRevision: p.Scope.BranchHeadRevision, TimelineRevision: p.Scope.TimelineRevision}
	if _, e = f.store.AcceptAudioDelivery(ctx, f.actor, snap, p, r); e != nil {
		t.Fatal(e)
	}
	proof, output := audioJobProof(t, f, p, id)
	if proof.Size <= assets.MaxUpload || proof.Size > assets.AudioDeliveryMaxBytesV1 || p.Output.AudioSampleCount != 28800000 {
		t.Fatal("large WAV boundary not reached", proof.Size)
	}
	ordinary, e := os.Open(output)
	if e != nil {
		t.Fatal(e)
	}
	_, _, e = f.api.Assets.Register(ctx, f.actor, f.project.ID, "", "ordinary.wav", "audio/wav", ordinary)
	ordinary.Close()
	if e == nil {
		t.Fatal("ordinary 100MiB limit bypassed")
	}
	out, _, e := f.api.Assets.RegisterAudioDeliveryOutputV1(ctx, f.actor, proof, "ten-minutes.wav", output)
	if e != nil {
		t.Fatal(e)
	}
	resolved, e := f.api.Assets.Resolve(ctx, f.actor, out.ID)
	if e != nil {
		t.Fatal(e)
	}
	sha, size, e := objectstore.HashFile(resolved)
	if e != nil || sha != proof.SHA256 || size != proof.Size {
		t.Fatal("stored bytes differ", e)
	}
	measured, e := media.MeasureAudioDeliveryOutputV1(ctx, p, resolved)
	if e != nil || measured.DecodedSamples != 28800000 || math.IsNaN(*measured.Loudness.TruePeakDBTP) {
		t.Fatal("stored WAV decode invalid", e)
	}
	receipt, e := f.store.AudioDelivery(ctx, f.actor, f.project.ID, id)
	if e != nil {
		t.Fatal(e)
	}
	response := request(f.api, "GET", receipt.URL, nil, f.cookie, "")
	if response.Code != 200 || int64(response.Body.Len()) != proof.Size || data.Hash(response.Body.String()) != proof.SHA256 {
		t.Fatal("large download identity mismatch", response.Code)
	}
	t.Logf("source=%s registered=%s size=%d SHA256=%s decodedSamples=%d genericMax=%d", a.ID, out.ID, size, sha, measured.DecodedSamples, assets.MaxUpload)
}
