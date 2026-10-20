package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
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

	"go.temporal.io/sdk/testsuite"
)

// The gate holds only the first real FFmpeg output attempt. A separate activity
// environment can claim and render the same export while that attempt is alive.
func planFFmpegGate(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	real, e := exec.LookPath("ffmpeg")
	if e != nil {
		t.Fatal(e)
	}
	source := `package main
import("os";"os/exec";"path/filepath";"time")
func main(){args:=os.Args[1:];root:=os.Getenv("ORAFO_TEST_ATTEMPT_GATE");if len(args)>0&&filepath.Base(args[len(args)-1])=="output.mp4"{f,e:=os.OpenFile(filepath.Join(root,"first-output"),os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600);if e==nil{f.WriteString(args[len(args)-1]);f.Close();deadline:=time.Now().Add(30*time.Second);for{if _,e=os.Stat(filepath.Join(root,"release"));e==nil{break};if time.Now().After(deadline){os.Exit(90)};time.Sleep(10*time.Millisecond)}}};c:=exec.Command(os.Getenv("ORAFO_TEST_REAL_FFMPEG"),args...);c.Stdin=os.Stdin;c.Stdout=os.Stdout;c.Stderr=os.Stderr;if e:=c.Run();e!=nil{if x,ok:=e.(*exec.ExitError);ok{os.Exit(x.ExitCode())};os.Exit(91)}}`
	file, bin := filepath.Join(root, "main.go"), filepath.Join(root, "ffmpeg-gate.exe")
	if e = os.WriteFile(file, []byte(source), 0600); e != nil {
		t.Fatal(e)
	}
	if out, err := exec.Command("go", "build", "-o", bin, file).CombinedOutput(); err != nil {
		t.Fatalf("build loopback gate: %v %s", err, out)
	}
	t.Setenv("ORAFO_FFMPEG", bin)
	t.Setenv("ORAFO_TEST_REAL_FFMPEG", real)
	t.Setenv("ORAFO_TEST_ATTEMPT_GATE", root)
	release := filepath.Join(root, "release")
	t.Cleanup(func() { _ = os.WriteFile(release, []byte("release"), 0600) })
	return root, release
}

func TestRenderPlanConcurrentAttemptsCannotTruncateOrPublishAfterSuccess(t *testing.T) {
	f := planHTTPFixture(t)
	gate, release := planFFmpegGate(t)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	plan := getPlanHTTP(t, f).Plan
	snap, e := f.store.Snapshot(ctx, f.actor, f.project.ID)
	if e != nil {
		t.Fatal(e)
	}
	id := domain.ID()
	if _, e = f.store.AcceptRenderPlan(ctx, f.actor, id, snap, plan, data.RenderRequestIdentity{BranchID: f.project.BranchID, Mode: "final", Width: 160, Height: 160}); e != nil {
		t.Fatal(e)
	}
	var suite testsuite.WorkflowTestSuite
	first, second := suite.NewTestActivityEnvironment(), suite.NewTestActivityEnvironment()
	a := &media.PlanActivities{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}
	b := &media.PlanActivities{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}
	first.RegisterActivity(a.Execute)
	second.RegisterActivity(b.Execute)
	oldDone := make(chan error, 1)
	go func() { _, err := first.ExecuteActivity(a.Execute, id); oldDone <- err }()
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, e = os.Stat(filepath.Join(gate, "first-output")); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("first real FFmpeg did not reach gate")
		}
		time.Sleep(10 * time.Millisecond)
	}
	var oldAttempt string
	if e = f.store.Pool.QueryRow(ctx, `SELECT report->>'executionAttempt' FROM media_exports WHERE id=$1`, id).Scan(&oldAttempt); e != nil || !domain.ValidID(oldAttempt) {
		t.Fatal("first attempt not claimed", e)
	}
	if _, e = second.ExecuteActivity(b.Execute, id); e != nil {
		t.Fatal("new attempt failed", e)
	}
	var reportBytes []byte
	var assetID, state string
	if e = f.store.Pool.QueryRow(ctx, `SELECT state,asset_id,report FROM media_exports WHERE id=$1`, id).Scan(&state, &assetID, &reportBytes); e != nil || state != "succeeded" {
		t.Fatal("new attempt did not publish", e)
	}
	var report media.PlanReport
	if e = json.Unmarshal(reportBytes, &report); e != nil {
		t.Fatal(e)
	}
	spool := filepath.Join(f.api.Assets.Root, "exports", id+".v2")
	dirs, e := os.ReadDir(spool)
	if e != nil || len(dirs) != 2 {
		t.Fatal("attempts did not have unique directories", e, len(dirs))
	}
	var currentOutput string
	for _, dir := range dirs {
		if dir.Name() != oldAttempt {
			currentOutput = filepath.Join(spool, dir.Name(), "output.mp4")
		}
	}
	sha, size, e := objectstore.HashFileContext(ctx, currentOutput)
	if e != nil || sha != report.Output.SHA256 || size != report.Output.Size {
		t.Fatal("new spool proof differs", e)
	}
	before := f.state(t)
	if e = os.WriteFile(release, []byte("release"), 0600); e != nil {
		t.Fatal(e)
	}
	select {
	case err := <-oldDone:
		if err == nil || !strings.Contains(err.Error(), "导出尝试已失效") {
			t.Fatalf("old attempt published or bypassed original-command replay fence: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("old activity did not finish")
	}
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("superseded activity changed domain/commands")
	}
	afterSHA, afterSize, e := objectstore.HashFileContext(ctx, currentOutput)
	if e != nil || sha != afterSHA || size != afterSize {
		t.Fatal("old activity truncated new spool", e)
	}
	var finalAsset, finalState string
	var finalReport []byte
	if e = f.store.Pool.QueryRow(ctx, `SELECT state,asset_id,report FROM media_exports WHERE id=$1`, id).Scan(&finalState, &finalAsset, &finalReport); e != nil || finalState != state || finalAsset != assetID || !bytes.Equal(finalReport, reportBytes) {
		t.Fatal("old activity rewrote newer publication", e)
	}
	t.Logf("two actual FFmpeg attempts; new output %s/%d unchanged, older %s rejected; one stable Asset/report", sha, size, oldAttempt)
}

func TestRenderPlanSupersededOrCancelledAttemptRollsBackWholeImport(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		name := "new-owner-before-publication"
		if terminal {
			name = "cancelled-before-publication"
		}
		t.Run(name, func(t *testing.T) {
			f := planHTTPFixture(t)
			gate, release := planFFmpegGate(t)
			ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
			defer cancel()
			plan := getPlanHTTP(t, f).Plan
			snap, e := f.store.Snapshot(ctx, f.actor, f.project.ID)
			if e != nil {
				t.Fatal(e)
			}
			id := domain.ID()
			if _, e = f.store.AcceptRenderPlan(ctx, f.actor, id, snap, plan, data.RenderRequestIdentity{BranchID: f.project.BranchID, Mode: "final", Width: 160, Height: 160}); e != nil {
				t.Fatal(e)
			}
			before := f.state(t)
			var suite testsuite.WorkflowTestSuite
			env := suite.NewTestActivityEnvironment()
			a := &media.PlanActivities{Store: f.store, Assets: f.api.Assets, Compiler: media.NewPlanCompiler()}
			env.RegisterActivity(a.Execute)
			done := make(chan error, 1)
			go func() { _, err := env.ExecuteActivity(a.Execute, id); done <- err }()
			deadline := time.Now().Add(15 * time.Second)
			for {
				if _, e = os.Stat(filepath.Join(gate, "first-output")); e == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("actual FFmpeg did not reach gate")
				}
				time.Sleep(10 * time.Millisecond)
			}
			newAttempt := domain.ID()
			wantState := "running"
			if terminal {
				wantState = "cancelled"
				_, e = f.store.Pool.Exec(ctx, `UPDATE media_exports SET state='cancelled' WHERE id=$1`, id)
			} else {
				var claimed bool
				claimed, e = f.store.ClaimRenderAttempt(ctx, id, newAttempt)
				if e == nil && !claimed {
					t.Fatal("new owner did not claim")
				}
			}
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(release, []byte("release"), 0600); e != nil {
				t.Fatal(e)
			}
			select {
			case err := <-done:
				if err == nil || !strings.Contains(err.Error(), "导出尝试已失效") {
					t.Fatalf("old attempt not refused: %v", err)
				}
			case <-ctx.Done():
				t.Fatal("old activity did not stop")
			}
			if !bytes.Equal(before, f.state(t)) {
				t.Fatal("guard did not roll back Asset/Take/entity/placement/revision/command")
			}
			var state, attempt string
			var hasAsset bool
			if e = f.store.Pool.QueryRow(ctx, `SELECT state,report->>'executionAttempt',asset_id IS NOT NULL FROM media_exports WHERE id=$1`, id).Scan(&state, &attempt, &hasAsset); e != nil || state != wantState || hasAsset || (!terminal && attempt != newAttempt) {
				t.Fatal("old attempt changed its successor or terminal state", e)
			}
		})
	}
}
