package harness

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func mediaUsageAttempt(run Run, step, seconds int) Attempt {
	operation := fmt.Sprintf("%s-step-%04d", run.ID, step)
	kind := "wan-video"
	if run.Modality == "speech" {
		kind = "dashscope-tts"
	}
	return Attempt{RunID: run.ID, Step: step, OperationID: operation, Request: gateway.Request{OperationID: operation, Modality: run.Modality}, Result: gateway.Result{ProviderRequestID: "original-job", Outcome: "confirmed_succeeded", ProviderJob: &gateway.ProviderJob{ID: "original-job", Kind: kind, ConfigurationID: strings.Repeat("a", 64), OutputSeconds: seconds}}}
}

func TestMediaUsageOriginalReceiptReplayAndUnknown(t *testing.T) {
	a, _, p, project, _ := productionFixture(t)
	ctx := context.Background()
	run := Run{ID: uuid.NewString(), Modality: "video", Scope: Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID}}
	attempt := mediaUsageAttempt(run, 1, 6)
	for i := 0; i < 2; i++ {
		if err := a.recordReportedTextUsage(ctx, run, attempt); err != nil {
			t.Fatal(err)
		}
	}
	totals, err := a.Repo.usageTotals(ctx, p.WorkspaceID, project.ID)
	if err != nil || totals.VideoSeconds != 6 || totals.SpeechSeconds != 0 {
		t.Fatalf("totals=%+v err=%v", totals, err)
	}
	for _, outcome := range []string{"accepted", "unknown_outcome", "confirmed_failed", ""} {
		attempt = mediaUsageAttempt(run, 2, 6)
		attempt.Result.Outcome = outcome
		if err := a.recordReportedTextUsage(ctx, run, attempt); err != nil {
			t.Fatal(err)
		}
	}
	attempt = mediaUsageAttempt(run, 2, 0)
	if err := a.recordReportedTextUsage(ctx, run, attempt); err != nil {
		t.Fatal(err)
	}
	run.Modality = "speech"
	run.ID = uuid.NewString()
	attempt = mediaUsageAttempt(run, 1, 4)
	if err := a.recordReportedTextUsage(ctx, run, attempt); err != nil {
		t.Fatal(err)
	}
	totals, err = a.Repo.usageTotals(ctx, p.WorkspaceID, project.ID)
	if err != nil || totals.VideoSeconds != 6 || totals.SpeechSeconds != 4 {
		t.Fatalf("unconfirmed duration recorded: %+v %v", totals, err)
	}
	other, err := a.Repo.usageTotals(ctx, uuid.NewString(), "")
	if err != nil || other.VideoSeconds != 0 || other.SpeechSeconds != 0 {
		t.Fatalf("workspace leak: %+v %v", other, err)
	}
}

func TestMediaUsageRejectsCrossRunOrUnboundReceiptIdentity(t *testing.T) {
	a, _, p, project, _ := productionFixture(t)
	ctx := context.Background()
	run := Run{ID: uuid.NewString(), Modality: "video", Scope: Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID}}
	for name, alter := range map[string]func(*Attempt){
		"different-run":       func(a *Attempt) { a.RunID = uuid.NewString() },
		"missing-run":         func(a *Attempt) { a.RunID = "" },
		"zero-step":           func(a *Attempt) { a.Step = 0 },
		"different-step":      func(a *Attempt) { a.Step = 2 },
		"arbitrary-operation": func(a *Attempt) { a.OperationID = uuid.NewString() },
		"request-operation":   func(a *Attempt) { a.Request.OperationID = uuid.NewString() },
		"request-modality":    func(a *Attempt) { a.Request.Modality = "speech" },
		"missing-account":     func(a *Attempt) { a.Result.ProviderJob.ConfigurationID = "" },
		"missing-kind":        func(a *Attempt) { a.Result.ProviderJob.Kind = "" },
		"another-receipt":     func(a *Attempt) { a.Result.ProviderRequestID = "different-job" },
		"missing-receipt":     func(a *Attempt) { a.Result.ProviderJob = nil },
	} {
		attempt := mediaUsageAttempt(run, 1, 9)
		alter(&attempt)
		if err := a.recordReportedTextUsage(ctx, run, attempt); err != nil {
			t.Fatal(name, err)
		}
	}
	var count int
	if err := a.Repo.Pool.QueryRow(ctx, `SELECT count(*) FROM provider_usage WHERE run_id=$1::uuid`, run.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("unbound receipt wrote usage", count, err)
	}
	if err := a.recordReportedTextUsage(ctx, run, mediaUsageAttempt(run, 1, 6)); err != nil {
		t.Fatal(err)
	}
	totals, err := a.Repo.usageTotals(ctx, p.WorkspaceID, project.ID)
	if err != nil || totals.VideoSeconds != 6 {
		t.Fatal(totals, err)
	}
}

func TestMediaUsageMeasurementsRemainSeparateForUnmeasuredProject(t *testing.T) {
	a, store, p, first, _ := productionFixture(t)
	ctx := context.Background()
	second, err := store.CreateProject(ctx, p, "尚未采集媒体的项目", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	run := Run{ID: uuid.NewString(), Modality: "video", Scope: Scope{WorkspaceID: p.WorkspaceID, ProjectID: first.ID}}
	if err = a.recordReportedTextUsage(ctx, run, mediaUsageAttempt(run, 1, 6)); err != nil {
		t.Fatal(err)
	}
	svc := NewService(store.Pool, nil, a.Gateway)
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(func(c context.Context, workspace, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: workspace, UserID: actor}, project)
	})
	workspace := getUsage(t, svc, "/usage")
	if workspace.ProjectMeasurements != nil || workspace.Measurements.VideoSeconds.CountingPolicy != "provider_reported_only" || workspace.Measurements.SpeechSeconds.CountingPolicy != "not_collected" {
		t.Fatal(workspace)
	}
	measured := getUsage(t, svc, "/usage?projectId="+first.ID)
	if measured.ProjectMeasurements == nil || measured.Project.VideoSeconds != 6 || measured.ProjectMeasurements.VideoSeconds.CountingPolicy != "provider_reported_only" {
		t.Fatal(measured)
	}
	unmeasured := getUsage(t, svc, "/usage?projectId="+second.ID)
	if unmeasured.ProjectMeasurements == nil || unmeasured.Project.VideoSeconds != 0 || unmeasured.Used.VideoSeconds != 6 || unmeasured.Measurements.VideoSeconds.CountingPolicy != "provider_reported_only" || unmeasured.ProjectMeasurements.VideoSeconds.CountingPolicy != "not_collected" || unmeasured.ProjectMeasurements.VideoSeconds.Certainty != "unknown" {
		t.Fatal("workspace receipt marked empty project as measured", unmeasured)
	}
}
