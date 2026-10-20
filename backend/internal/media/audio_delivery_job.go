package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/objectstore"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
)

const AudioDeliveryWorkflowNameV1 = "orafo.media.audio-delivery.v1"
const AudioDeliveryTaskQueueV1 = "orafo-audio-delivery-v1"
const audioDeliveryActivityV1 = "AudioDeliveryExecuteV1"
const audioDeliveryFinalizeV1 = "AudioDeliveryFinalizeV1"

type AudioDeliveryActivitiesV1 struct {
	Store  *data.Store
	Assets *assets.Service
}

func RegisterAudioDeliveryV1(w worker.Worker, s *data.Store, a *assets.Service) {
	act := &AudioDeliveryActivitiesV1{s, a}
	w.RegisterWorkflowWithOptions(AudioDeliveryWorkflowV1, workflow.RegisterOptions{Name: AudioDeliveryWorkflowNameV1})
	w.RegisterActivityWithOptions(act.Execute, activity.RegisterOptions{Name: audioDeliveryActivityV1})
	w.RegisterActivityWithOptions(act.Finalize, activity.RegisterOptions{Name: audioDeliveryFinalizeV1})
}

// Workflow-owned retry IDs make failure publication as strictly fenced as
// success publication. Every activity run has one immutable UUID, including replay.
func AudioDeliveryWorkflowV1(ctx workflow.Context, id string) error {
	run := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 50 * time.Minute, HeartbeatTimeout: 30 * time.Second, WaitForCancellation: true, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}})
	var last error
	var attempt string
	for n := 0; n < 3; n++ {
		if e := workflow.SideEffect(ctx, func(workflow.Context) interface{} { return domain.ID() }).Get(&attempt); e != nil {
			return e
		}
		last = workflow.ExecuteActivity(run, audioDeliveryActivityV1, id, attempt).Get(run, nil)
		if last == nil {
			return nil
		}
		var app *temporal.ApplicationError
		if temporal.IsCanceledError(last) || (errors.As(last, &app) && app.NonRetryable()) {
			break
		}
		if n < 2 {
			if e := workflow.Sleep(ctx, time.Duration(2<<n)*time.Second); e != nil {
				last = e
				break
			}
		}
	}
	finalize, _ := workflow.NewDisconnectedContext(ctx)
	finalize = workflow.WithActivityOptions(finalize, workflow.ActivityOptions{StartToCloseTimeout: time.Minute, RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, MaximumInterval: time.Minute}})
	state := "failed"
	if temporal.IsCanceledError(last) {
		state = "cancelled"
	}
	if e := workflow.ExecuteActivity(finalize, audioDeliveryFinalizeV1, id, attempt, state, last.Error()).Get(finalize, nil); e != nil {
		return e
	}
	return last
}
func (a *AudioDeliveryActivitiesV1) Finalize(ctx context.Context, id, attempt, state, message string) error {
	return a.Store.FinalizeAudioDeliveryAttempt(ctx, id, attempt, state, message)
}

func (a *AudioDeliveryActivitiesV1) authorize(ctx context.Context, p *data.Principal, project string) error {
	var status string
	e := a.Store.Pool.QueryRow(ctx, `SELECT m.role,p.status FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE p.id=$1 AND m.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL`, project, p.WorkspaceID, p.UserID).Scan(&p.Role, &status)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if e != nil || !data.CanEdit(*p) || status == "archived" {
		return temporal.NewNonRetryableApplicationError("audio export permission revoked", "AudioAccess", e)
	}
	return a.Store.CheckProject(ctx, *p, project)
}
func verifyAudioDeliverySourcesV1(ctx context.Context, p domain.AudioRenderPlanV1, resolve PlanResolver) error {
	for _, s := range p.Sources {
		file, e := resolve(ctx, s)
		if e != nil {
			return e
		}
		sha, size, e := objectstore.HashFileContext(ctx, file)
		if e != nil {
			return e
		}
		if sha != s.SHA256 || size != s.Size {
			return domain.E("source_changed", "音频原件字节已变化")
		}
		if strings.HasPrefix(s.MIMEType, "image/") {
			continue
		}
		actual, e := ProbeAudioDeliverySourceV1(ctx, s, file)
		if e != nil {
			return e
		}
		if actual.ProbeDigest != s.ProbeDigest {
			return domain.E("source_changed", "音频原件流事实已变化")
		}
	}
	return nil
}

func (a *AudioDeliveryActivitiesV1) Execute(ctx context.Context, id, attempt string) error {
	if !domain.ValidID(id) || !domain.ValidID(attempt) {
		return temporal.NewNonRetryableApplicationError("invalid audio execution identity", "AudioInvalid", nil)
	}
	// Claim before fallible validation so a retry failing during authorization
	// or profile checks still owns the exact attempt used by its finalizer.
	claimed, e := a.Store.ClaimAudioDeliveryAttempt(ctx, id, attempt)
	if e != nil {
		return e
	}
	snap, opt, p, state, e := a.Store.LoadAudioDeliveryExecution(ctx, id)
	if e != nil {
		var invalid *domain.Error
		if !errors.As(e, &invalid) {
			return e
		}
		return temporal.NewNonRetryableApplicationError("fixed audio job unavailable", "AudioInvalid", e)
	}
	if state == "succeeded" {
		_, e = a.Store.AudioDelivery(ctx, p, opt.RenderPlan.Scope.ProjectID, id)
		return e
	}
	if state == "cancelled" {
		return temporal.NewCanceledError("audio delivery cancelled")
	}
	if state != "queued" && state != "running" {
		return temporal.NewNonRetryableApplicationError("audio delivery already terminal", "AudioInvalid", nil)
	}
	if !claimed {
		return temporal.NewCanceledError("audio delivery no longer claimable")
	}
	if e = ValidateAudioRenderSnapshotV1(snap, opt.RenderPlan); e != nil {
		return temporal.NewNonRetryableApplicationError("fixed audio snapshot invalid", "AudioInvalid", e)
	}
	if e = a.authorize(ctx, &p, opt.RenderPlan.Scope.ProjectID); e != nil {
		return e
	}
	profile, e := AudioDeliveryProfileV1(ctx)
	if e != nil {
		return e
	}
	if profile != opt.RenderPlan.ExecutionProfile {
		return temporal.NewNonRetryableApplicationError("fixed audio profile changed", "AudioInvalid", nil)
	}
	execution, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	stopped := make(chan struct{})
	defer func() { cancel(nil); <-stopped }()
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-execution.Done():
				return
			case <-ticker.C:
				check, done := context.WithTimeout(execution, 3*time.Second)
				active, err := a.Store.AudioDeliveryAttemptActive(check, id, attempt)
				done()
				if err != nil {
					cancel(err)
					return
				}
				if !active {
					cancel(domain.E("audio_attempt_superseded", "音频导出已取消、被替代或权限失效"))
					return
				}
				if activity.IsActivity(ctx) {
					activity.RecordHeartbeat(ctx, attempt)
				}
			}
		}
	}()
	service := NewPlanService(a.Store, a.Assets)
	defer service.Close()
	resolve := service.Resolver(p)
	if e = verifyAudioDeliverySourcesV1(execution, opt.RenderPlan, resolve); e != nil {
		return e
	}
	root, e := audioDeliverySpoolRootV1(a.Assets.Root, id)
	if e != nil {
		return e
	}
	output, report, raw, e := findAudioDeliverySpoolV1(execution, root, opt.RenderPlan)
	if e != nil {
		return e
	}
	if output == "" {
		dir := filepath.Join(root, attempt)
		if e = os.Mkdir(dir, 0700); e != nil {
			return e
		}
		output = filepath.Join(dir, "output.wav")
		report, e = RenderAudioDeliveryV1(execution, opt.RenderPlan, resolve, output)
		if e != nil {
			return e
		}
		raw, e = json.Marshal(report)
		if e != nil {
			return e
		}
		if e = writePlanSpoolReport(dir, raw); e != nil {
			return e
		}
	}
	// Re-resolve bytes and stream facts even when the immutable spool was reused.
	if e = verifyAudioDeliverySourcesV1(execution, opt.RenderPlan, resolve); e != nil {
		return e
	}
	if e = a.authorize(execution, &p, opt.RenderPlan.Scope.ProjectID); e != nil {
		return e
	}
	active, e := a.Store.AudioDeliveryAttemptActive(execution, id, attempt)
	if e != nil {
		return e
	}
	if !active {
		return temporal.NewCanceledError("audio attempt no longer active")
	}
	proof := data.AudioDeliveryPublication{ExportID: id, AttemptID: attempt, SHA256: report.Output.SHA256, Size: report.Output.Size, Plan: opt.RenderPlan, Report: raw}
	asset, _, e := a.Assets.RegisterAudioDeliveryOutputV1(execution, p, proof, snap.Project.Name+"-audio.wav", output)
	if e != nil {
		return e
	}
	if asset.SHA256 != proof.SHA256 || asset.Size != proof.Size {
		return fmt.Errorf("registered audio identity differs from measured output")
	}
	return nil
}
