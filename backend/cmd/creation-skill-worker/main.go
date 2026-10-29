// creation-skill-worker consumes only the bounded, proposal-only creation skill
// queue. API deployment owns migrations and dispatch; this process starts no
// dispatcher, cleanup loop, production, sandbox, media or transcription worker.
package main

import (
	"bytes"
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/workflows"
)

type creativeActivities interface {
	Inspect(context.Context, string) (harness.Run, error)
	SetState(context.Context, harness.StateChange) (harness.Run, error)
	ExecuteStep(context.Context, harness.StepInput) (harness.StepResult, error)
}

type guardedActivities struct {
	load func(context.Context, string) (harness.Run, error)
	next creativeActivities
}

// Validate the stored Run afresh before every activity, including the two
// orchestration activities that may change state before provider execution.
func (a guardedActivities) check(ctx context.Context, id string) error {
	run, err := a.load(ctx, id)
	if err != nil {
		return err
	}
	if run.ID != id || harness.ValidateCreationSkillRun(run) != nil {
		return temporal.NewNonRetryableApplicationError("This worker only accepts the original bounded creation skill protocol", "CREATION_SKILL_RUN_INVALID", nil)
	}
	return nil
}

func (a guardedActivities) Inspect(ctx context.Context, id string) (harness.Run, error) {
	if err := a.check(ctx, id); err != nil {
		return harness.Run{}, err
	}
	return a.next.Inspect(ctx, id)
}
func (a guardedActivities) SetState(ctx context.Context, in harness.StateChange) (harness.Run, error) {
	if err := a.check(ctx, in.RunID); err != nil {
		return harness.Run{}, err
	}
	return a.next.SetState(ctx, in)
}
func (a guardedActivities) ExecuteStep(ctx context.Context, in harness.StepInput) (harness.StepResult, error) {
	if err := a.check(ctx, in.RunID); err != nil {
		return harness.StepResult{}, err
	}
	return a.next.ExecuteStep(ctx, in)
}

type registrar interface {
	RegisterWorkflowWithOptions(interface{}, workflow.RegisterOptions)
	RegisterActivityWithOptions(interface{}, activity.RegisterOptions)
}

func registerCreative(w registrar, a guardedActivities) {
	w.RegisterWorkflowWithOptions(workflows.Creative, workflow.RegisterOptions{Name: workflows.WorkflowName})
	w.RegisterActivityWithOptions(a.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
	w.RegisterActivityWithOptions(a.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
	w.RegisterActivityWithOptions(a.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
}

func validateGateway(g *gateway.Gateway) error {
	if g != nil {
		for _, c := range g.Capabilities() {
			if c.ID == "text.generate" && c.Available {
				// The real worker's Meter still freezes the complete compiled
				// request. This local check only refuses unpriced configurations.
				_, err := harness.QuoteProvider(g, gateway.Request{Modality: "text", MaxOutputTokens: 8192})
				if err == nil {
					return nil
				}
			}
		}
	}
	return errors.New("a configured, priced text model is required; no provider request was made")
}

func configuredActivities(store *data.Store, assetStore *assets.Service, g *gateway.Gateway, root string) *harness.Activities {
	principal := func(ctx context.Context, workspace, actor, project string) (data.Principal, error) {
		p := data.Principal{WorkspaceID: workspace, UserID: actor}
		err := store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, workspace, actor).Scan(&p.Role)
		if err != nil {
			return p, err
		}
		if p.Role != "owner" && p.Role != "editor" {
			return p, &harness.RuntimeError{Code: "AUTH_REVOKED", Message: "Only an active owner or editor can create candidate artifacts"}
		}
		return p, store.CheckProject(ctx, p, project)
	}
	a := &harness.Activities{Repo: harness.NewRepository(store.Pool), Gateway: g, Meter: store, SpoolRoot: filepath.Join(root, "runtime-spool")}
	a.Authorize = func(ctx context.Context, workspace, actor, project string) error {
		_, err := principal(ctx, workspace, actor, project)
		return err
	}
	a.Repo.SetBriefLoader(func(ctx context.Context, scope harness.Scope) (domain.BriefInputSnapshot, error) {
		return store.ResolveBriefInputs(ctx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	})
	a.Repo.SetBriefLoaderTx(func(c context.Context, tx pgx.Tx, scope harness.Scope) (domain.BriefInputSnapshot, error) {
		return data.ResolveBriefInputsAuthorizedTx(c, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	})
	a.Sink = func(ctx context.Context, run harness.Run, op string, file gateway.Artifact) (string, error) {
		if err := harness.ValidateCreationSkillRun(run); err != nil {
			return "", err
		}
		if op != run.ID+"-step-0001-output-0" || file.MIME != "text/markdown" {
			return "", errors.New("creation skill output must be the original single text candidate")
		}
		p, err := principal(ctx, run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID)
		if err != nil {
			return "", err
		}
		provenance := harness.ArtifactProvenance(run, file.Provenance)
		asset, take, err := assetStore.RegisterOperationInBranchWithProvenance(ctx, p, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), provenance)
		if err != nil {
			return "", err
		}
		if take.ID != "" {
			return "take:" + take.ID, nil
		}
		return "asset:" + asset.ID, nil
	}
	return a
}

func value(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func run(ctx context.Context) error {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	g := gateway.FromEnv()
	if err := validateGateway(g); err != nil {
		return err
	}
	store, err := data.Open(ctx, databaseURL)
	if err != nil {
		return errors.New("database connection unavailable; check DATABASE_URL")
	}
	defer store.Pool.Close()
	// Migrations are deliberately absent: the frozen API deployment applies and
	// verifies them before a worker is allowed to consume newly admitted Runs.
	tc, err := client.Dial(client.Options{HostPort: value("TEMPORAL_ADDRESS", "127.0.0.1:7239"), Namespace: value("TEMPORAL_NAMESPACE", "default")})
	if err != nil {
		return errors.New("Temporal unavailable; check TEMPORAL_ADDRESS and namespace")
	}
	defer tc.Close()
	root := value("ORAFO_DATA_DIR", "data/assets")
	a := configuredActivities(store, &assets.Service{Store: store, Root: root}, g, root)
	w := worker.New(tc, harness.CreationSkillTaskQueue, worker.Options{MaxConcurrentActivityExecutionSize: 1, MaxConcurrentWorkflowTaskExecutionSize: 2, WorkerStopTimeout: 20 * time.Second})
	registerCreative(w, guardedActivities{load: a.Repo.Get, next: a})
	if err := w.Start(); err != nil {
		return errors.New("creation skill worker startup failed")
	}
	defer w.Stop()
	log.Printf("ORAFO creation skill worker ready; queue=%s", harness.CreationSkillTaskQueue)
	<-ctx.Done()
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		log.Fatal(err)
	}
}
