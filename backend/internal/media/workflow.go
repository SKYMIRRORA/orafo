package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/api/serviceerror"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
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

const WorkflowName = "orafo.media.export.v1"
const TaskQueue = "orafo-media"

type Activities struct {
	Store  *data.Store
	Assets *assets.Service
}

func Register(w worker.Worker, store *data.Store, a *assets.Service) {
	act := &Activities{store, a}
	w.RegisterWorkflowWithOptions(ExportWorkflow, workflow.RegisterOptions{Name: WorkflowName})
	w.RegisterActivityWithOptions(act.Execute, activity.RegisterOptions{Name: "MediaExport"})
	w.RegisterActivityWithOptions(act.FinalizeFailure, activity.RegisterOptions{Name: "MediaExportFinalizeFailure"})
}
func ExportWorkflow(ctx workflow.Context, id string) error {
	ctx = workflow.WithActivityOptions(ctx, workflow.ActivityOptions{StartToCloseTimeout: 50 * time.Minute, HeartbeatTimeout: 30 * time.Second, WaitForCancellation: true, RetryPolicy: &temporal.RetryPolicy{InitialInterval: 2 * time.Second, MaximumInterval: 30 * time.Second, MaximumAttempts: 3, NonRetryableErrorTypes: []string{"MediaInvalid", "MediaAccess"}}})
	err := workflow.ExecuteActivity(ctx, "MediaExport", id).Get(ctx, nil)
	if err == nil {
		return nil
	}
	// Only the workflow knows that retries have ended. An individual failed attempt
	// must not tell the browser that a still-retrying export is terminal.
	finalize, _ := workflow.NewDisconnectedContext(ctx)
	finalize = workflow.WithActivityOptions(finalize, workflow.ActivityOptions{
		StartToCloseTimeout: time.Minute,
		RetryPolicy:         &temporal.RetryPolicy{InitialInterval: time.Second, MaximumInterval: time.Minute},
	})
	state := "failed"
	if temporal.IsCanceledError(err) {
		state = "cancelled"
	}
	if persistErr := workflow.ExecuteActivity(finalize, "MediaExportFinalizeFailure", id, state, err.Error()).Get(finalize, nil); persistErr != nil {
		return persistErr
	}
	return err
}
func (a *Activities) Execute(ctx context.Context, id string) error {
	var workspace, project, actor, state string
	var snapshotBytes, optionsBytes []byte
	if e := a.Store.Pool.QueryRow(ctx, `SELECT workspace_id,project_id,actor_id,state,snapshot,options FROM media_exports WHERE id=$1`, id).Scan(&workspace, &project, &actor, &state, &snapshotBytes, &optionsBytes); e != nil {
		return e
	}
	if state == "succeeded" {
		return nil
	}
	p := data.Principal{UserID: actor, WorkspaceID: workspace}
	if e := a.Store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2`, workspace, actor).Scan(&p.Role); e != nil {
		return temporal.NewNonRetryableApplicationError("workspace membership revoked", "MediaAccess", e)
	}
	if p.Role != "owner" && p.Role != "editor" {
		return temporal.NewNonRetryableApplicationError("edit permission revoked", "MediaAccess", nil)
	}
	if e := a.Store.CheckProject(ctx, p, project); e != nil {
		return temporal.NewNonRetryableApplicationError("project access revoked", "MediaAccess", e)
	}
	var snap domain.Snapshot
	var opt Options
	var envelope struct {
		SchemaVersion int `json:"schemaVersion"`
	}
	if json.Unmarshal(optionsBytes, &envelope) != nil || envelope.SchemaVersion != 0 {
		return temporal.NewNonRetryableApplicationError("v2 plan requires its isolated worker", "MediaInvalid", nil)
	}
	if e := json.Unmarshal(snapshotBytes, &snap); e != nil {
		return e
	}
	if e := json.Unmarshal(optionsBytes, &opt); e != nil {
		return e
	}
	if e := Validate(snap, opt); e != nil {
		a.failed(id, e)
		return temporal.NewNonRetryableApplicationError(e.Error(), "MediaInvalid", e)
	}
	_, e := a.Store.Pool.Exec(ctx, `UPDATE media_exports SET state='running',error='',updated_at=now() WHERE id=$1`, id)
	if e != nil {
		return e
	}
	done := make(chan struct{})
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
				activity.RecordHeartbeat(ctx, "rendering immutable snapshot")
			}
		}
	}()
	defer close(done)
	root, e := filepath.Abs(filepath.Join(a.Assets.Root, "exports"))
	if e != nil {
		return e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return e
	}
	output := filepath.Join(root, id+".mp4")
	reportPath := filepath.Join(root, id+".report.json")
	var report Report
	// A validated output spool survives a worker crash after FFmpeg and before asset registration.
	reportBytes, readErr := os.ReadFile(reportPath)
	if readErr == nil {
		e = json.Unmarshal(reportBytes, &report)
		if e == nil {
			_, e = Probe(ctx, output)
		}
	} else {
		e = readErr
	}
	if e != nil {
		report, e = Render(ctx, snap, func(c context.Context, id string) (string, error) { return a.Assets.Resolve(c, p, id) }, output, opt)
		if e != nil {
			a.failed(id, e)
			if errors.Is(ctx.Err(), context.Canceled) {
				return ctx.Err()
			}
			return e
		}
		reportBytes, _ = json.Marshal(report)
		if e = os.WriteFile(reportPath, reportBytes, 0600); e != nil {
			return e
		}
	}
	// Re-authorize at publication time. Registration uses a stable operation ID, never auto-adopts.
	if e = a.Store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2`, workspace, actor).Scan(&p.Role); e != nil || (p.Role != "owner" && p.Role != "editor") {
		return temporal.NewNonRetryableApplicationError("edit permission revoked before publication", "MediaAccess", e)
	}
	if e = a.Store.CheckProject(ctx, p, project); e != nil {
		return e
	}
	file, e := os.Open(output)
	if e != nil {
		return e
	}
	defer file.Close()
	asset, _, e := a.Assets.RegisterOperationInBranch(ctx, p, project, snap.Project.BranchID, "", "media-export:"+id, snap.Project.Name+"-"+opt.Mode+".mp4", "video/mp4", file)
	if e != nil {
		a.failed(id, e)
		return e
	}
	_, e = a.Store.Pool.Exec(ctx, `UPDATE media_exports SET state='succeeded',asset_id=$2,report=$3,error='',updated_at=now() WHERE id=$1`, id, asset.ID, reportBytes)
	return e
}
func (a *Activities) failed(id string, err error) {
	ctx, c := context.WithTimeout(context.Background(), 5*time.Second)
	defer c()
	msg := err.Error()
	if len(msg) > 1800 {
		msg = msg[:1800]
	}
	a.Store.Pool.Exec(ctx, `UPDATE media_exports SET error=$2,updated_at=now() WHERE id=$1 AND state IN ('queued','running') AND COALESCE(options->>'schemaVersion','0') NOT IN ('5','6') AND COALESCE(options->>'kind','') NOT IN ('render-plan-v5','render-plan-v6')`, id, msg)
}

func (a *Activities) FinalizeFailure(ctx context.Context, id, state, message string) error {
	if len(message) > 1800 {
		message = message[:1800]
	}
	_, err := a.Store.Pool.Exec(ctx, `UPDATE media_exports SET state=$2,error=$3,updated_at=now() WHERE id=$1 AND state IN ('queued','running') AND COALESCE(options->>'schemaVersion','0') NOT IN ('5','6') AND COALESCE(options->>'kind','') NOT IN ('render-plan-v5','render-plan-v6')`, id, state, message)
	return err
}

// Dispatch transports committed export intent. Temporal owns all execution/retry authority.
func Dispatch(ctx context.Context, store *data.Store, tc client.Client) error {
	if tc == nil {
		return nil
	}
	tx, e := store.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var id string
	var options []byte
	e = tx.QueryRow(ctx, `SELECT id,options FROM media_exports WHERE dispatched_at IS NULL AND state='queued' ORDER BY created_at FOR UPDATE SKIP LOCKED LIMIT 1`).Scan(&id, &options)
	if errors.Is(e, pgx.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	call, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	queue, name, e := ExportRoute(options)
	if e != nil {
		return e
	}
	_, e = tc.ExecuteWorkflow(call, client.StartWorkflowOptions{ID: "orafo-export-" + id, TaskQueue: queue}, name, id)
	var started *serviceerror.WorkflowExecutionAlreadyStarted
	if errors.As(e, &started) {
		e = nil
	}
	if e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `UPDATE media_exports SET dispatched_at=now() WHERE id=$1`, id); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func DispatchLoop(ctx context.Context, store *data.Store, tc client.Client) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		if err := Dispatch(ctx, store, tc); err != nil && ctx.Err() == nil {
			_ = fmt.Sprint(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
