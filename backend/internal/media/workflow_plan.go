package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"os"
	"path/filepath"
	"time"
)

const PlanWorkflowName = "orafo.media.export.plan.v2"
const PlanTaskQueue = "orafo-media-plan-v2"

func ExportRoute(options []byte) (string, string, error) {
	var v struct {
		Kind          string `json:"kind"`
		Mode          string `json:"mode"`
		SchemaVersion int    `json:"schemaVersion"`
	}
	if json.Unmarshal(options, &v) != nil {
		return "", "", domain.E("render_plan_unsupported", "导出版本无法读取")
	}
	if v.Kind != "" {
		if v.Kind == data.RenderKindV6 && v.SchemaVersion == 6 && (v.Mode == "final" || v.Mode == "animatic") {
			return PlanTaskQueueV6, PlanWorkflowNameV6, nil
		}
		if v.Kind == data.RenderKindV5 && v.SchemaVersion == 5 && (v.Mode == "final" || v.Mode == "animatic") {
			return PlanTaskQueueV5, PlanWorkflowNameV5, nil
		}
		if v.Kind == domain.AudioRenderKindV1 && v.SchemaVersion == 1 && v.Mode == "final" {
			return AudioDeliveryTaskQueueV1, AudioDeliveryWorkflowNameV1, nil
		}
		return "", "", domain.E("render_plan_unsupported", "导出类型或音频版本不受支持")
	}
	if v.SchemaVersion == 0 {
		return TaskQueue, WorkflowName, nil
	}
	if v.SchemaVersion == 2 {
		return PlanTaskQueue, PlanWorkflowName, nil
	}
	if v.SchemaVersion == 4 {
		return PlanTaskQueueV4, PlanWorkflowNameV4, nil
	}
	if v.SchemaVersion == 3 {
		return PlanTaskQueueV3, PlanWorkflowNameV3, nil
	}
	return "", "", domain.E("render_plan_unsupported", "导出版本不受支持")
}

type PlanActivities struct {
	Store    *data.Store
	Assets   *assets.Service
	Compiler *PlanCompiler
}

func RegisterPlan(w worker.Worker, s *data.Store, a *assets.Service) {
	act := &PlanActivities{s, a, NewPlanCompiler()}
	w.RegisterWorkflowWithOptions(PlanExportWorkflow, workflow.RegisterOptions{Name: PlanWorkflowName})
	w.RegisterActivityWithOptions(act.Execute, activity.RegisterOptions{Name: "MediaPlanExport"})
	legacy := &Activities{s, a}
	w.RegisterActivityWithOptions(legacy.FinalizeFailure, activity.RegisterOptions{Name: "MediaPlanExportFinalizeFailure"})
}
func PlanExportWorkflow(ctx workflow.Context, id string) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 50 * time.Minute, HeartbeatTimeout: 30 * time.Second, WaitForCancellation: true, RetryPolicy: &temporal.RetryPolicy{InitialInterval: 2 * time.Second, MaximumInterval: 30 * time.Second, MaximumAttempts: 3, NonRetryableErrorTypes: []string{"MediaInvalid", "MediaAccess"}}})
	err := workflow.ExecuteActivity(ctx, "MediaPlanExport", id).Get(ctx, nil)
	if err == nil {
		return nil
	}
	finalize, _ := workflow.NewDisconnectedContext(ctx)
	finalize = workflow.WithActivityOptions(finalize, workflow.ActivityOptions{StartToCloseTimeout: time.Minute, RetryPolicy: &temporal.RetryPolicy{InitialInterval: time.Second, MaximumInterval: time.Minute}})
	state := "failed"
	if temporal.IsCanceledError(err) {
		state = "cancelled"
	}
	if e := workflow.ExecuteActivity(finalize, "MediaPlanExportFinalizeFailure", id, state, err.Error()).Get(finalize, nil); e != nil {
		return e
	}
	return err
}
func (a *PlanActivities) authorize(ctx context.Context, p *data.Principal, project string) error {
	if e := a.Store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, p.WorkspaceID, p.UserID).Scan(&p.Role); e != nil || (p.Role != "owner" && p.Role != "editor") {
		return temporal.NewNonRetryableApplicationError("edit permission revoked", "MediaAccess", e)
	}
	if e := a.Store.CheckProject(ctx, *p, project); e != nil {
		return temporal.NewNonRetryableApplicationError("project permission revoked", "MediaAccess", e)
	}
	// Export publication is also guarded transactionally by RegisterOperation.
	var status string
	if e := a.Store.Pool.QueryRow(ctx, `SELECT status FROM projects WHERE id=$1 AND workspace_id=$2`, project, p.WorkspaceID).Scan(&status); e != nil {
		return e
	}
	if status == "archived" {
		return temporal.NewNonRetryableApplicationError("project archived", "MediaAccess", nil)
	}
	return nil
}
func (a *PlanActivities) Execute(ctx context.Context, id string) error {
	if !domain.ValidID(id) {
		return temporal.NewNonRetryableApplicationError("invalid render ID", "MediaInvalid", nil)
	}
	var workspace, project, actor, state string
	var sb, ob []byte
	if e := a.Store.Pool.QueryRow(ctx, `SELECT workspace_id,project_id,actor_id,state,snapshot,options FROM media_exports WHERE id=$1`, id).Scan(&workspace, &project, &actor, &state, &sb, &ob); e != nil {
		return e
	}
	var opt data.StoredRenderOptions
	snap, decodeErr := domain.DecodeRenderSnapshot(sb)
	snapshotDigest, digestErr := domain.RenderSnapshotDigest(snap)
	if decodeErr != nil || digestErr != nil || domain.ValidateLegacyRenderAudioSnapshot(snap) != nil || json.Unmarshal(ob, &opt) != nil || opt.SchemaVersion != 2 || domain.ValidateRenderPlanIdentity(opt.RenderPlan) != nil || opt.RenderPlan.Scope.SnapshotDigest != snapshotDigest || opt.RenderPlan.Scope.ProjectID != project || opt.RenderPlan.Scope.WorkspaceID != workspace || snap.Project.BranchID != opt.RenderPlan.Scope.BranchID {
		return temporal.NewNonRetryableApplicationError("fixed plan identity invalid", "MediaInvalid", nil)
	}
	if state == "succeeded" {
		return nil
	}
	if state == "cancelled" || state == "failed" {
		return temporal.NewNonRetryableApplicationError("render already terminal", "MediaInvalid", nil)
	}
	p := data.Principal{UserID: actor, WorkspaceID: workspace}
	if e := a.authorize(ctx, &p, project); e != nil {
		return e
	}
	if e := validatePlanForExecution(ctx, opt.RenderPlan, a.Compiler); e != nil {
		return temporal.NewNonRetryableApplicationError("fixed execution profile unavailable", "MediaInvalid", e)
	}
	attempt := domain.ID()
	claimed, e := a.Store.ClaimRenderAttempt(ctx, id, attempt)
	if e != nil {
		return e
	}
	if !claimed {
		if e = a.Store.Pool.QueryRow(ctx, `SELECT state FROM media_exports WHERE id=$1`, id).Scan(&state); e != nil {
			return e
		}
		if state == "succeeded" {
			return nil
		}
		return temporal.NewNonRetryableApplicationError("render already terminal", "MediaInvalid", nil)
	}
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				activity.RecordHeartbeat(ctx, "rendering fixed v2 plan")
			}
		}
	}()
	root, e := planSpoolRoot(a.Assets.Root, id)
	if e != nil {
		return e
	}
	output, report, raw, e := findPlanSpool(ctx, root, opt.RenderPlan)
	if e != nil {
		return e
	}
	service := NewPlanService(a.Store, a.Assets)
	defer service.Close()
	service.Compiler = a.Compiler
	// Integrity/authority applies even when a crash-safe output spool is reused.
	for _, source := range opt.RenderPlan.Sources {
		if _, er := service.Resolver(p)(ctx, source); er != nil {
			return er
		}
	}
	if output == "" {
		attemptRoot := filepath.Join(root, attempt)
		if e = os.Mkdir(attemptRoot, 0700); e != nil {
			return e
		}
		output = filepath.Join(attemptRoot, "output.mp4")
		report, e = RenderFromPlan(ctx, opt.RenderPlan, service.Resolver(p), output, a.Compiler)
		if e != nil {
			if errors.Is(ctx.Err(), context.Canceled) {
				return ctx.Err()
			}
			return e
		}
		raw, e = json.Marshal(report)
		if e != nil {
			return e
		}
		if e = writePlanSpoolReport(attemptRoot, raw); e != nil {
			return e
		}
	}
	if e = a.authorize(ctx, &p, project); e != nil {
		return e
	}
	f, e := os.Open(output)
	if e != nil {
		return e
	}
	defer f.Close()
	publication := data.WithRenderPublication(ctx, data.RenderPublication{ExportID: id, AttemptID: attempt, PlanDigest: opt.RenderPlan.PlanDigest, SHA256: report.Output.SHA256, Size: report.Output.Size, Report: raw})
	asset, _, e := a.Assets.RegisterOperationInBranch(publication, p, project, snap.Project.BranchID, "", "media-export:"+id, snap.Project.Name+"-"+opt.Mode+".mp4", "video/mp4", f)
	if e != nil {
		return e
	}
	if asset.SHA256 != report.Output.SHA256 || asset.Size != report.Output.Size {
		return fmt.Errorf("registered output identity differs from v2 report")
	}
	return nil // Asset import and succeeded/report committed under one attempt fence.
}
