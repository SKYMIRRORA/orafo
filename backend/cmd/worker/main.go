package main

import (
	"bytes"
	"context"
	"github.com/jackc/pgx/v5"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/temporal"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"io"
	"log"
	"orafo/internal/assets"
	"orafo/internal/council"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/opsready"
	"orafo/internal/media"
	"orafo/internal/transcription"
	"orafo/internal/workflows"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	store, e := data.Open(ctx, env("DATABASE_URL", "postgres://orafo:orafo_local_dev@127.0.0.1:55438/orafo?sslmode=disable"))
	if e != nil {
		log.Fatal("database connection unavailable; check DATABASE_URL")
	}
	defer store.Pool.Close()
	autoMigrate, e := data.AutoMigrateEnabled(os.Getenv("ORAFO_AUTO_MIGRATE"))
	if e != nil {
		log.Fatal(e)
	}
	if e = store.PrepareSchema(ctx, env("ORAFO_MIGRATIONS_DIR", "migrations"), autoMigrate); e != nil {
		log.Fatal(e)
	}
	tc, e := client.Dial(client.Options{HostPort: env("TEMPORAL_ADDRESS", "127.0.0.1:7239"), Namespace: env("TEMPORAL_NAMESPACE", "default")})
	if e != nil {
		log.Fatal("Temporal unavailable; check TEMPORAL_ADDRESS and namespace")
	}
	defer tc.Close()
	gw := gateway.FromEnv()
	log.Printf("ops readiness: %s", opsready.FromEnv(os.Getenv).Summary())
	root := env("ORAFO_DATA_DIR", "data/assets")
	assetStore := &assets.Service{Store: store, Root: root}
	principal := func(c context.Context, workspace, actor, project string) (data.Principal, error) {
		p := data.Principal{WorkspaceID: workspace, UserID: actor}
		err := store.Pool.QueryRow(c, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, workspace, actor).Scan(&p.Role)
		if err != nil {
			return p, err
		}
		if p.Role != "owner" && p.Role != "editor" {
			return p, &harness.RuntimeError{Code: "AUTH_REVOKED", Message: "Only an active owner or editor can create candidate artifacts"}
		}
		return p, store.CheckProject(c, p, project)
	}
	imageCap, e := harness.ParseDevImageCap(os.Getenv("ORAFO_DEV_CAP_IMAGES"))
	if e != nil {
		log.Fatal(e)
	}
	act := &harness.Activities{Repo: harness.NewRepository(store.Pool), Gateway: gw, Meter: store, SpoolRoot: filepath.Join(root, "runtime-spool"), DevImageCap: imageCap}
	act.CouncilExternalRead = council.NewExternalObserver().ReadTool
	act.DramaDeveloperAuthorize = func(_ context.Context, _, actor, _ string) error {
		for _, id := range strings.FieldsFunc(os.Getenv("ORAFO_DEVELOPER_USER_IDS"), func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t' }) {
			if domain.ValidID(actor) && strings.ToLower(strings.TrimSpace(id)) == actor {
				return nil
			}
		}
		return &harness.RuntimeError{Code: "AUTH_REVOKED", Message: "专业岗位派发需要当前开发者授权"}
	}
	act.SandboxClient = harness.SandboxClientFromEnv()
	act.SandboxLoadAsset = harness.SandboxAssetLoader(store, assetStore)
	act.SandboxProfileDigest = os.Getenv("ORAFO_SANDBOX_PROFILE_DIGEST")
	act.PythonSandboxClient = harness.PythonSandboxClientFromEnv()
	act.PythonSandboxProfileDigest = os.Getenv("ORAFO_PYTHON_SANDBOX_PROFILE_DIGEST")
	webReadRuntime, e := harness.NewWebReadRuntimeFromEnv(act.Repo)
	if e != nil {
		log.Fatal("public web reader configuration is unavailable or incomplete")
	}
	act.CollaborationTools = harness.NewExecutionCollaborationTools(act.Repo, webReadRuntime, act.PythonSandboxProfileDigest)
	if e = act.ConfigureProductVisualRuntime(ctx, store, assetStore, os.Getenv("ORAFO_PRODUCT_VISUAL_RENDERER_DIR"), os.Getenv("ORAFO_PRODUCT_VISUAL_RENDERER_PROFILE_DIGEST")); e != nil {
		log.Fatal("fixed product visual renderer configuration is unavailable or does not match its declared digest")
	}
	act.ConfigureReferenceVideoLocal(store, assetStore)
	seriesPlans := media.NewPlanService(store, assetStore)
	defer seriesPlans.Close()
	if e = act.ConfigureSeriesAdaptationRuntime(store, assetStore, seriesPlans); e != nil {
		log.Fatal("series adaptation media configuration unavailable")
	}
	if act.ProductVisualLocal != nil {
		act.InterviewLocal = &harness.InterviewLocal{Repo: act.Repo, Store: store, Assets: assetStore, Renderer: act.ProductVisualLocal.Renderer}
	}
	act.Repo.ConfigureTextRevisionStore(store)
	act.Repo.ConfigureStoryOutlineStore()
	act.Repo.ConfigureFilmStore()
	act.Repo.CharacterImageVerifier = assetStore.VerifyCharacterMethodImage
	act.Repo.NarrationAssets = assetStore
	act.Repo.InterviewMediaVerifier = media.InterviewSourceVerifier(assetStore)
	act.Repo.LongVideoMediaVerifier = media.LongVideoSourceVerifier(assetStore)
	if act.ProductVisualLocal != nil {
		act.LongVideoLocal = &harness.LongVideoLocal{Repo: act.Repo, Store: store, Assets: assetStore, Renderer: act.ProductVisualLocal.Renderer, SourceArchiveBuilder: act.ProductVisualLocal.SourceArchiveBuilder}
	}
	act.Repo.NarrationAudioVerifier = media.NarrationSourceVerifier(assetStore)
	act.NarrationLoadAudio = func(c context.Context, scope harness.Scope, id string) ([]byte, error) {
		return assetStore.LoadNarrationAudio(c, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, id)
	}
	act.Repo.ResearchTextLoader = assetStore.LoadResearchMethodText
	act.Authorize = func(c context.Context, workspace, actor, project string) error {
		_, err := principal(c, workspace, actor, project)
		return err
	}
	act.LoadAsset = func(c context.Context, scope harness.Scope, assetID string) ([]byte, error) {
		p, err := principal(c, scope.WorkspaceID, scope.ActorID, scope.ProjectID)
		if err != nil {
			return nil, err
		}
		asset, err := store.Asset(c, p, assetID)
		if err != nil {
			return nil, err
		}
		if domain.String(asset, "project_id") != scope.ProjectID {
			origin, err := harness.AuthorizeShotPropAsset(c, store.Pool, scope, assetID)
			if err != nil || origin != domain.String(asset, "project_id") {
				return nil, &harness.RuntimeError{Code: "EDIT_ASSET_SCOPE", Message: "Asset has no current verified shot prop source"}
			}
			if err := store.CheckProject(c, p, origin); err != nil {
				return nil, err
			}
		}
		filePath, err := assetStore.Resolve(c, p, assetID)
		if err != nil {
			return nil, err
		}
		file, err := os.Open(filePath)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		content, err := io.ReadAll(io.LimitReader(file, (48<<20)+1))
		if err != nil {
			return nil, err
		}
		if len(content) > 48<<20 {
			return nil, &harness.RuntimeError{Code: "IMAGE_INPUT_TOO_LARGE", Message: "Image input exceeds 48 MiB"}
		}
		return content, nil
	}
	act.Sink = guardCreationSkillSink(func(c context.Context, run harness.Run, op string, file gateway.Artifact) (string, error) {
		p, err := principal(c, run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID)
		if err != nil {
			return "", err
		}
		entity := ""
		if len(run.Scope.ObjectIDs) > 0 {
			entity = run.Scope.ObjectIDs[0]
		}
		provenance := harness.ArtifactProvenance(run, file.Provenance)
		asset, take, err := assetStore.RegisterOperationInBranchWithProvenance(c, p, run.Scope.ProjectID, run.Scope.BranchID, entity, op, file.Name, file.MIME, bytes.NewReader(file.Data), provenance)
		if err != nil {
			return "", err
		}
		if take.ID != "" {
			return "take:" + take.ID, nil
		}
		return "asset:" + asset.ID, nil
	})
	w := worker.New(tc, workflows.TaskQueue, worker.Options{MaxConcurrentActivityExecutionSize: 4, MaxConcurrentWorkflowTaskExecutionSize: 8, WorkerStopTimeout: 20 * time.Second})
	act.Repo.SetBriefLoader(func(c context.Context, scope harness.Scope) (domain.BriefInputSnapshot, error) {
		return store.ResolveBriefInputs(c, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	})
	act.Repo.SetBriefLoaderTx(func(c context.Context, tx pgx.Tx, scope harness.Scope) (domain.BriefInputSnapshot, error) {
		return data.ResolveBriefInputsAuthorizedTx(c, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	})
	w.RegisterWorkflowWithOptions(workflows.Creative, workflow.RegisterOptions{Name: workflows.WorkflowName})
	w.RegisterActivityWithOptions(act.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
	w.RegisterActivityWithOptions(act.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
	w.RegisterActivityWithOptions(act.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
	workflows.RegisterProduction(w, act)
	// The API permanently routes bounded creation skills to their own queue.
	// A normal full deployment consumes it too, with the same per-activity
	// original-Run checks as the standalone creation-skill-worker command.
	creationSkillWorker := worker.New(tc, harness.CreationSkillTaskQueue, worker.Options{MaxConcurrentActivityExecutionSize: 1, MaxConcurrentWorkflowTaskExecutionSize: 2, WorkerStopTimeout: 20 * time.Second})
	checkCreationSkill := func(ctx context.Context, id string) error {
		run, err := act.Repo.Get(ctx, id)
		if err != nil {
			return err
		}
		if run.ID != id || harness.ValidateCreationSkillRun(run) != nil {
			return temporal.NewNonRetryableApplicationError("This worker only accepts the original bounded creation skill protocol", "CREATION_SKILL_RUN_INVALID", nil)
		}
		return nil
	}
	creationSkillWorker.RegisterWorkflowWithOptions(workflows.Creative, workflow.RegisterOptions{Name: workflows.WorkflowName})
	creationSkillWorker.RegisterActivityWithOptions(func(ctx context.Context, id string) (harness.Run, error) {
		if err := checkCreationSkill(ctx, id); err != nil {
			return harness.Run{}, err
		}
		return act.Inspect(ctx, id)
	}, activity.RegisterOptions{Name: "RuntimeInspect"})
	creationSkillWorker.RegisterActivityWithOptions(func(ctx context.Context, in harness.StateChange) (harness.Run, error) {
		if err := checkCreationSkill(ctx, in.RunID); err != nil {
			return harness.Run{}, err
		}
		return act.SetState(ctx, in)
	}, activity.RegisterOptions{Name: "RuntimeSetState"})
	creationSkillWorker.RegisterActivityWithOptions(func(ctx context.Context, in harness.StepInput) (harness.StepResult, error) {
		if err := checkCreationSkill(ctx, in.RunID); err != nil {
			return harness.StepResult{}, err
		}
		return act.ExecuteStep(ctx, in)
	}, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
	sandboxControl := worker.New(tc, harness.SandboxTaskQueue, worker.Options{MaxConcurrentActivityExecutionSize: 4, MaxConcurrentWorkflowTaskExecutionSize: 4, WorkerStopTimeout: 10 * time.Second})
	sandboxControl.RegisterWorkflowWithOptions(workflows.Sandbox, workflow.RegisterOptions{Name: harness.SandboxWorkflowName})
	sandboxControl.RegisterActivityWithOptions(act.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
	sandboxControl.RegisterActivityWithOptions(act.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
	sandboxExecute := worker.New(tc, workflows.SandboxExecuteQueue, worker.Options{MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 2, WorkerStopTimeout: 10 * time.Second})
	sandboxExecute.RegisterActivityWithOptions(act.SandboxStep, activity.RegisterOptions{Name: "SandboxStep"})
	sandboxExecute.RegisterActivityWithOptions(act.SandboxStop, activity.RegisterOptions{Name: "SandboxStop"})
	var webReadControl, webReadExecute worker.Worker
	if webReadRuntime != nil && webReadRuntime.Available() {
		webReadControl = worker.New(tc, harness.WebReadTaskQueue, worker.Options{MaxConcurrentActivityExecutionSize: 4, MaxConcurrentWorkflowTaskExecutionSize: 4, WorkerStopTimeout: 10 * time.Second})
		webReadControl.RegisterWorkflowWithOptions(harness.WebReadWorkflow, workflow.RegisterOptions{Name: harness.WebReadWorkflowName})
		webReadControl.RegisterActivityWithOptions(act.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
		webReadControl.RegisterActivityWithOptions(act.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
		webReadExecute = worker.New(tc, harness.WebReadExecuteQueue, worker.Options{MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 2, WorkerStopTimeout: 10 * time.Second})
		webReadExecute.RegisterActivityWithOptions(webReadRuntime.Step, activity.RegisterOptions{Name: "WebReadStep"})
		webReadExecute.RegisterActivityWithOptions(webReadRuntime.Stop, activity.RegisterOptions{Name: "WebReadStop"})
	}
	mediaWorker := worker.New(tc, media.TaskQueue, worker.Options{MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 4, WorkerStopTimeout: 20 * time.Second})
	media.Register(mediaWorker, store, assetStore)
	planWorker := worker.New(tc, media.PlanTaskQueue, worker.Options{MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 4, WorkerStopTimeout: 20 * time.Second})
	media.RegisterPlan(planWorker, store, assetStore)
	planWorkerV3 := worker.New(tc, media.PlanTaskQueueV3, worker.Options{MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 4, WorkerStopTimeout: 20 * time.Second})
	media.RegisterPlanV3(planWorkerV3, store, assetStore)
	planWorkerV4 := worker.New(tc, media.PlanTaskQueueV4, worker.Options{MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 4, WorkerStopTimeout: 20 * time.Second})
	media.RegisterPlanV4(planWorkerV4, store, assetStore)
	planWorkerV5 := worker.New(tc, media.PlanTaskQueueV5, worker.Options{MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 4, WorkerStopTimeout: 20 * time.Second})
	media.RegisterPlanV5(planWorkerV5, store, assetStore)
	planWorkerV6 := worker.New(tc, media.PlanTaskQueueV6, worker.Options{MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 4, WorkerStopTimeout: 20 * time.Second})
	media.RegisterPlanV6(planWorkerV6, store, assetStore)
	audioDeliveryWorker := worker.New(tc, media.AudioDeliveryTaskQueueV1, worker.Options{MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 4, WorkerStopTimeout: 20 * time.Second})
	media.RegisterAudioDeliveryV1(audioDeliveryWorker, store, assetStore)
	transcriptionWorker := worker.New(tc, transcription.TaskQueue, worker.Options{MaxConcurrentActivityExecutionSize: 2, MaxConcurrentWorkflowTaskExecutionSize: 4, WorkerStopTimeout: 20 * time.Second})
	transcription.UseMeter(store)
	transcription.Register(transcriptionWorker, store, assetStore, gw)
	queues := []string{workflows.TaskQueue, harness.CreationSkillTaskQueue, harness.SandboxTaskQueue, workflows.SandboxExecuteQueue, media.TaskQueue, media.PlanTaskQueue, media.PlanTaskQueueV3, media.PlanTaskQueueV4, media.PlanTaskQueueV5, media.PlanTaskQueueV6, media.AudioDeliveryTaskQueueV1, transcription.TaskQueue}
	if webReadControl != nil {
		queues = append(queues, harness.WebReadTaskQueue, harness.WebReadExecuteQueue)
	}
	observation := newWorkerObservation(store, queues)
	// Registered before the Stop defers: stopped is observed only after every
	// successfully started worker has returned from Stop.
	defer observation.record("stopped")
	if e = w.Start(); e != nil {
		observation.startupFailed("worker startup failed")
	}
	defer w.Stop()
	if e = creationSkillWorker.Start(); e != nil {
		observation.startupFailed("creation skill worker startup failed")
	}
	defer creationSkillWorker.Stop()
	if e = sandboxControl.Start(); e != nil {
		observation.startupFailed("sandbox control worker startup failed")
	}
	defer sandboxControl.Stop()
	if e = sandboxExecute.Start(); e != nil {
		observation.startupFailed("sandbox execution worker startup failed")
	}
	defer sandboxExecute.Stop()
	if webReadControl != nil {
		if e = webReadControl.Start(); e != nil {
			observation.startupFailed("public web reader control worker startup failed")
		}
		defer webReadControl.Stop()
		if e = webReadExecute.Start(); e != nil {
			observation.startupFailed("public web reader execution worker startup failed")
		}
		defer webReadExecute.Stop()
		go webReadRuntime.StopRecoveryLoop(ctx)
	}
	if e = mediaWorker.Start(); e != nil {
		observation.startupFailed("media worker startup failed")
	}
	defer mediaWorker.Stop()
	if e = planWorker.Start(); e != nil {
		observation.startupFailed("v2 media plan worker startup failed")
	}
	defer planWorker.Stop()
	if e = planWorkerV3.Start(); e != nil {
		observation.startupFailed("v3 media plan worker startup failed")
	}
	defer planWorkerV3.Stop()
	if e = planWorkerV4.Start(); e != nil {
		observation.startupFailed("v4 media plan worker startup failed")
	}
	defer planWorkerV4.Stop()
	if e = planWorkerV5.Start(); e != nil {
		observation.startupFailed("v5 media plan worker startup failed")
	}
	defer planWorkerV5.Stop()
	if e = planWorkerV6.Start(); e != nil {
		observation.startupFailed("v6 media plan worker startup failed")
	}
	defer planWorkerV6.Stop()
	if e = audioDeliveryWorker.Start(); e != nil {
		observation.startupFailed("audio delivery worker startup failed")
	}
	defer audioDeliveryWorker.Stop()
	if e = transcriptionWorker.Start(); e != nil {
		observation.startupFailed("transcription worker startup failed")
	}
	defer transcriptionWorker.Stop()
	finishObservation := observation.ready(ctx)
	defer finishObservation()
	dispatcher := harness.NewService(store.Pool, tc, gw)
	go dispatcher.DispatchLoop(ctx)
	go dispatcher.ProductionDispatchLoop(ctx)
	go act.PurgeLoop(ctx)
	go act.SandboxStopRecoveryLoop(ctx)
	go act.MeterDriftLoop(ctx)
	go media.DispatchLoop(ctx, store, tc)
	go transcription.DispatchLoop(ctx, store, tc)
	log.Print("ORAFO durable creative worker ready; provider readiness is available through the capability endpoint")
	<-ctx.Done()
}
