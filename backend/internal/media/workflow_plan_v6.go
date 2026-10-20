package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
)

const planActivityV6 = "MediaPlanExportV6"
const planFinalizeV6 = "MediaPlanExportV6Finalize"

type PlanActivitiesV6 struct {
	Store    *data.Store
	Assets   *assets.Service
	Compiler *PlanCompiler
}

func RegisterPlanV6(w worker.Worker, s *data.Store, a *assets.Service) {
	act := &PlanActivitiesV6{s, a, NewPlanCompiler()}
	w.RegisterWorkflowWithOptions(PlanExportWorkflowV6, workflow.RegisterOptions{Name: PlanWorkflowNameV6})
	w.RegisterActivityWithOptions(act.Execute, activity.RegisterOptions{Name: planActivityV6})
	w.RegisterActivityWithOptions(act.Finalize, activity.RegisterOptions{Name: planFinalizeV6})
}

// The workflow, rather than an activity-local random value, owns each attempt
// identity. Both success and terminal failure use the same durable fence.
func PlanExportWorkflowV6(ctx workflow.Context, id string) error {
	run := workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 50 * time.Minute, HeartbeatTimeout: 30 * time.Second, WaitForCancellation: true, RetryPolicy: &temporal.RetryPolicy{MaximumAttempts: 1}})
	var last error
	var attempt string
	for n := 0; n < 3; n++ {
		if e := workflow.SideEffect(ctx, func(workflow.Context) interface{} { return domain.ID() }).Get(&attempt); e != nil {
			return e
		}
		last = workflow.ExecuteActivity(run, planActivityV6, id, attempt).Get(run, nil)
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
	if e := workflow.ExecuteActivity(finalize, planFinalizeV6, id, attempt, state, last.Error()).Get(finalize, nil); e != nil {
		return e
	}
	return last
}

func (a *PlanActivitiesV6) Finalize(ctx context.Context, id, attempt, state, message string) error {
	return a.Store.FinalizeRenderAttemptV6(ctx, id, attempt, state, message)
}

func (a *PlanActivitiesV6) authorize(ctx context.Context, p *data.Principal, project string) error {
	var status string
	e := a.Store.Pool.QueryRow(ctx, `SELECT m.role,p.status FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE p.id=$1 AND m.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL`, project, p.WorkspaceID, p.UserID).Scan(&p.Role, &status)
	if e != nil && !errors.Is(e, pgx.ErrNoRows) {
		return e
	}
	if e != nil || !data.CanEdit(*p) || status == "archived" {
		return temporal.NewNonRetryableApplicationError("v6 export permission revoked", "MediaAccess", e)
	}
	return a.Store.CheckProject(ctx, *p, project)
}

func verifyPlanSourcesV6(ctx context.Context, p domain.RenderPlanV6, resolve PlanResolver, c *PlanCompiler) error {
	for _, s := range p.Sources {
		file, e := resolve(ctx, s)
		if e != nil {
			return e
		}
		if e = verifyPlanSourceV6(ctx, s, file); e != nil {
			return e
		}
		if e = probeIdentityV3(ctx, file, s.MIMEType); e != nil {
			return e
		}
		streams, image, e := c.ProbeSource(ctx, "v6-spool:"+p.Scope.WorkspaceID+":"+s.SHA256+fmt.Sprint(":", s.Size)+":"+p.ExecutionProfile.FFprobeBuildDigest, file, s.MIMEType)
		if e != nil {
			return e
		}
		actual := s
		actual.Streams, actual.Image = streams, image
		if domain.RenderProbeDigestV6(actual) != s.ProbeDigest {
			return domain.E("source_changed", "v6原件流事实已变化")
		}
	}
	return ctx.Err()
}

func (a *PlanActivitiesV6) Execute(ctx context.Context, id, attempt string) error {
	if !data.ValidRenderIDV6(id) || !data.ValidRenderIDV6(attempt) {
		return temporal.NewNonRetryableApplicationError("invalid v6 execution identity", "MediaInvalid", nil)
	}
	claimed, e := a.Store.ClaimRenderAttemptV6(ctx, id, attempt)
	if e != nil {
		return e
	}
	snap, opt, p, state, e := a.Store.LoadRenderPlanExecutionV6(ctx, id)
	if e != nil {
		var invalid *domain.Error
		if errors.As(e, &invalid) {
			return temporal.NewNonRetryableApplicationError("fixed v6 job unavailable", "MediaInvalid", e)
		}
		return e
	}
	if state == "succeeded" {
		_, e = a.Store.RenderReceiptV6(ctx, p, opt.RenderPlan.Scope.ProjectID, id)
		return e
	}
	if state == "cancelled" {
		return temporal.NewCanceledError("v6 export cancelled")
	}
	if state != "queued" && state != "running" {
		return temporal.NewNonRetryableApplicationError("v6 export already terminal", "MediaInvalid", nil)
	}
	if !claimed {
		return temporal.NewCanceledError("v6 export no longer claimable")
	}
	if e = domain.ValidateRenderSnapshotV6(snap, opt.RenderPlan); e != nil {
		return temporal.NewNonRetryableApplicationError("fixed v6 snapshot invalid", "MediaInvalid", e)
	}
	if e = a.authorize(ctx, &p, opt.RenderPlan.Scope.ProjectID); e != nil {
		return e
	}
	if e = validatePlanV6ForExecution(ctx, opt.RenderPlan, a.Compiler); e != nil {
		return temporal.NewNonRetryableApplicationError("fixed v6 execution profile unavailable", "MediaInvalid", e)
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
				active, err := a.Store.RenderAttemptActiveV6(check, id, attempt)
				done()
				if err != nil {
					cancel(err)
					return
				}
				if !active {
					cancel(domain.E("render_attempt_superseded", "v6导出已取消、被替代或权限失效"))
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
	service.Compiler = a.Compiler
	resolve := service.Resolver(p)
	if e = verifyPlanSourcesV6(execution, opt.RenderPlan, resolve, a.Compiler); e != nil {
		return e
	}
	root, e := planSpoolRootV6(a.Assets.Root, id)
	if e != nil {
		return e
	}
	output, report, raw, e := findPlanSpoolV6(execution, root, opt.RenderPlan)
	if e != nil {
		return e
	}
	if output == "" {
		dir := filepath.Join(root, attempt)
		if e = os.Mkdir(dir, 0700); e != nil {
			return e
		}
		output = filepath.Join(dir, "output.mp4")
		report, e = RenderFromPlanV6(execution, opt.RenderPlan, resolve, output, a.Compiler)
		if e != nil {
			return e
		}
		raw, e = json.Marshal(report)
		if e != nil {
			return e
		}
		if e = data.ValidateRenderReportV6(opt.RenderPlan, raw, report.Output.SHA256, report.Output.Size); e != nil {
			return e
		}
		if e = writePlanSpoolReport(dir, raw); e != nil {
			return e
		}
	}
	if e = verifyPlanSourcesV6(execution, opt.RenderPlan, resolve, a.Compiler); e != nil {
		return e
	}
	if e = a.authorize(execution, &p, opt.RenderPlan.Scope.ProjectID); e != nil {
		return e
	}
	active, e := a.Store.RenderAttemptActiveV6(execution, id, attempt)
	if e != nil {
		return e
	}
	if !active {
		return temporal.NewCanceledError("v6 attempt no longer active")
	}
	f, e := os.Open(output)
	if e != nil {
		return e
	}
	defer f.Close()
	publication := data.WithRenderPublicationV6(execution, data.RenderPublicationV6{ExportID: id, AttemptID: attempt, Plan: opt.RenderPlan, SHA256: report.Output.SHA256, Size: report.Output.Size, Report: raw})
	asset, _, e := a.Assets.RegisterOperationInBranch(publication, p, opt.RenderPlan.Scope.ProjectID, opt.RenderPlan.Scope.BranchID, "", "media-export:"+id, snap.Project.Name+"-"+opt.Mode+".mp4", "video/mp4", f)
	if e != nil {
		return e
	}
	if asset.SHA256 != report.Output.SHA256 || asset.Size != report.Output.Size {
		return fmt.Errorf("registered v6 output identity differs from measured output")
	}
	return nil
}
