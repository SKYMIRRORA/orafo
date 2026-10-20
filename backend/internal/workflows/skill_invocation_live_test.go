package workflows

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// Real PostgreSQL, Temporal parent/children and media bytes; all provider HTTP
// is private synthetic httptest. This is no claim about model quality.
func TestSkillInvocationLiveTemporalPauseResumeAndWorkerRestart(t *testing.T) {
	database, address := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if database == "" || address == "" {
		t.Skip("requires isolated PostgreSQL and Temporal")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	admin, e := pgxpool.New(ctx, database)
	if e != nil {
		t.Fatal(e)
	}
	schema := "invocation_live_" + uuid.NewString()[:8]
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(database)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer func() {
		pool.Close()
		admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		admin.Close()
	}()
	store := &data.Store{Pool: pool}
	if e = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	session, e := store.Setup(ctx, "invocation-live-owner", "invocation-live-password")
	if e != nil {
		t.Fatal(e)
	}
	p := session.Principal
	project, e := store.CreateProject(ctx, p, "Actual multi-stage test", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	scope := harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID}
	ids := []string{uuid.NewString(), uuid.NewString()}
	for i, id := range ids {
		kind := "note"
		if i == 1 {
			kind = "image"
		}
		payload, _ := json.Marshal(domain.Row{"id": id, "type": kind, "title": "固定方法目标", "content": ""})
		if _, e = store.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Payload: payload}); e != nil {
			t.Fatal(e)
		}
	}
	var textCalls, imageCalls atomic.Int32
	releaseText := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(releaseText)
		}
	}()
	var seenPrompt atomic.Value
	var picture bytes.Buffer
	png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	transport := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "image") {
			imageCalls.Add(1)
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			prompt, _ := body["prompt"].(string)
			seenPrompt.Store(prompt)
			json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(picture.Bytes())}}})
			return
		}
		textCalls.Add(1)
		select {
		case <-releaseText:
		case <-r.Context().Done():
			return
		}
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"ACTUAL ACCEPTED TEXT: 海边灯塔与蓝色屋顶。"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":12}}`))
	}))
	defer transport.Close()
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: transport.URL + "/text", Model: "synthetic-text", APIKey: "test-only", AllowHTTP: true}, Image: gateway.Channel{Endpoint: transport.URL + "/image", Model: "synthetic-image", APIKey: "test-only", AllowHTTP: true}, Client: transport.Client()}
	repo := harness.NewRepository(pool)
	budget := harness.Budget{MaxSteps: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 600}
	ib := budget
	ib.MaxImages = 1
	method := harness.Skill{ID: "project.temporal-fixture", Version: "1.0.0", Status: "published", Title: "实际多阶段验收", Description: "固定文字人审后传递实际文件制作图像", Instructions: "严格保留原目标 {{goal}}", WhenNotToUse: []string{"不是三个领域Skill的完成声明"}, Capabilities: []string{"text.generate", "image.generate"}, Outputs: []string{"outline", "picture"}, Checks: []string{"candidate_registered", "nonempty_output", "image_decode"}, Examples: []harness.MethodExample{{Name: "normal", Goal: "海边灯塔", ExpectValid: true}, {Name: "missing", Goal: "", ExpectValid: false}}, Execution: &harness.MethodExecutionV1{SchemaVersion: 1, Kind: "production-plan", Targets: []harness.MethodTargetV1{{Key: "writing", AllowedObjectTypes: []string{"note"}}, {Key: "picture", AllowedObjectTypes: []string{"image"}}}, Stages: []harness.MethodStageV1{{ID: "outline", Title: "设定", Target: "writing", RoleID: "script_editor", RoleRevision: 1, Recipe: "provider.text", Instructions: "写一段供人核对的设定", DependsOn: []string{}, TextInputs: []harness.MethodStageTextV1{}, Output: "text_candidate", RequiresReview: true, Budget: budget}, {ID: "picture", Title: "画面", Target: "picture", RoleID: "media_producer", RoleRevision: 1, Recipe: "provider.image", Instructions: "按人审文字制作画面", DependsOn: []string{"outline"}, TextInputs: []harness.MethodStageTextV1{{StageID: "outline", Output: "text_candidate"}}, Output: "image_candidate", RequiresReview: true, Budget: ib}}, Results: []harness.MethodResultV1{{Key: "outline", StageID: "outline", Output: "text_candidate"}, {Key: "picture", StageID: "picture", Output: "image_candidate"}}}}
	saved, e := repo.SaveSkill(ctx, p.WorkspaceID, project.ID, p.UserID, method, g)
	if e != nil {
		t.Fatal(e)
	}
	ref := saved.ID + "@" + saved.Version
	installID := uuid.NewString()
	var installed harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		pr, e := repo.MethodInstallPreview(ctx, scope, kind, installID, ref, g)
		if e != nil || !pr.Ready {
			t.Fatal(pr, e)
		}
		installed, e = repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: uuid.NewString(), ProjectID: project.ID, InstallID: installID, Kind: kind, TargetRef: ref, ExpectedRevision: pr.ExpectedRevision, PreviewDigest: pr.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	in := harness.SkillInvocationRequestV1{SchemaVersion: 1, InvocationID: uuid.NewString(), BranchID: project.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: installID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Goal: "海边的实际两阶段结果", Bindings: map[string]harness.Binding{}, Targets: map[string]harness.SkillInvocationTargetV1{"writing": {ObjectID: ids[0], ExpectedRevision: 1}, "picture": {ObjectID: ids[1], ExpectedRevision: 1}}, Budget: harness.Budget{MaxSteps: 3, MaxImages: 2, MaxOutputTokens: 3000, MaxDurationSeconds: 600}, MaxConcurrent: 2}
	preview, e := repo.PreviewSkillInvocation(ctx, scope, in, g)
	if e != nil {
		t.Fatal(e)
	}
	admission, e := repo.CreateSkillInvocation(ctx, scope, harness.CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, g)
	if e != nil || admission.State != "accepted" {
		t.Fatal(admission, e)
	}
	assetStore := &assets.Service{Store: store, Root: t.TempDir()}
	acts := &harness.Activities{Repo: repo, Gateway: g, SpoolRoot: t.TempDir()}
	acts.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	acts.Sink = func(c context.Context, run harness.Run, op string, file gateway.Artifact) (string, error) {
		_, take, e := assetStore.RegisterOperationInBranchWithProvenance(c, p, project.ID, project.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	acts.LoadAsset = func(c context.Context, scope harness.Scope, id string) ([]byte, error) {
		path, e := assetStore.Resolve(c, p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(path)
	}
	tc, e := client.DialContext(ctx, client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	svc := harness.NewService(pool, tc, g)
	makeWorker := func() worker.Worker {
		w := worker.New(tc, TaskQueue, worker.Options{WorkerStopTimeout: time.Second, MaxConcurrentActivityExecutionSize: 8})
		RegisterProduction(w, acts)
		w.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
		w.RegisterActivityWithOptions(acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
		w.RegisterActivityWithOptions(acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
		w.RegisterActivityWithOptions(acts.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
		return w
	}
	w := makeWorker()
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	stopped := false
	defer func() {
		if !stopped {
			w.Stop()
		}
	}()
	if e = svc.ProductionDispatchOnce(ctx); e != nil {
		t.Fatal(e)
	}
	workflowID := "orafo-plan-" + in.InvocationID
	defer tc.TerminateWorkflow(context.Background(), workflowID, "", "isolated test cleanup")
	wait := func(predicate func(harness.ProductionPlan) bool) harness.ProductionPlan {
		t.Helper()
		for {
			current, e := repo.Production(ctx, in.InvocationID)
			if e != nil {
				t.Fatal(e)
			}
			if predicate(current) {
				return current
			}
			_ = svc.DispatchOnce(ctx)
			select {
			case <-ctx.Done():
				t.Fatalf("timeout; last plan %+v", current)
				return current
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	taskFor := func(plan harness.ProductionPlan, stage string) harness.ProductionTask {
		for _, task := range plan.Tasks {
			if task.Spec.LocalID == stage {
				return task
			}
		}
		t.Fatal("stage absent")
		return harness.ProductionTask{}
	}
	submit := func(plan harness.ProductionPlan, stage, kind string) harness.SkillInvocationInputV1 {
		task := taskFor(plan, stage)
		input := harness.SkillInvocationInputV1{SchemaVersion: 1, MessageID: uuid.NewString(), InvocationID: in.InvocationID, Kind: kind, StageID: stage, TaskID: task.ID, Generation: task.Generation, RunID: task.RunID, ExpectedPlanRevision: plan.Revision, ExpectedTaskRevision: task.Revision}
		if kind == "accept" {
			for _, art := range plan.Artifacts {
				if art.TaskID == task.ID && art.Generation == task.Generation && len(art.Refs) == 1 {
					input.ArtifactID = art.ID
					input.Ref = art.Refs[0]
				}
			}
		}
		receipt, e := repo.AcceptSkillInvocationInput(ctx, scope, input)
		if e != nil || receipt.State != "received" {
			t.Fatal(receipt, e)
		}
		return input
	}
	current := wait(func(plan harness.ProductionPlan) bool { return textCalls.Load() == 1 })
	originalRun := taskFor(current, "outline").RunID
	submit(current, "outline", "pause")
	close(releaseText)
	released = true
	current = wait(func(plan harness.ProductionPlan) bool {
		run, e := repo.Get(ctx, originalRun)
		return e == nil && run.State == harness.Paused && taskFor(plan, "outline").State == "paused"
	})
	resume := submit(current, "outline", "resume")
	current = wait(func(plan harness.ProductionPlan) bool { return taskFor(plan, "outline").State == "delivered" })
	if taskFor(current, "outline").RunID != originalRun || textCalls.Load() != 1 || imageCalls.Load() != 0 {
		t.Fatal("resume replaced Run or dispatched twice")
	}
	rr, e := repo.SkillInvocationInput(ctx, scope, in.InvocationID, resume.MessageID)
	if e != nil || rr.State != "applied" {
		t.Fatal(rr, e)
	}
	w.Stop()
	stopped = true
	accepted := submit(current, "outline", "accept")
	// Full receipt remains received while the actual worker is absent.
	rr, e = repo.SkillInvocationInput(ctx, scope, in.InvocationID, accepted.MessageID)
	if e != nil || rr.State != "received" {
		t.Fatal(rr, e)
	}
	w = makeWorker()
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	stopped = false
	current = wait(func(plan harness.ProductionPlan) bool { return taskFor(plan, "picture").State == "delivered" })
	prompt, _ := seenPrompt.Load().(string)
	if !strings.Contains(prompt, "ACTUAL ACCEPTED TEXT: 海边灯塔与蓝色屋顶。") {
		t.Fatal("actual source bytes absent", prompt)
	}
	first, e := repo.SkillInvocation(ctx, scope, in.InvocationID)
	if e != nil || first.PackageState == "complete" || len(first.Results) != 1 {
		t.Fatal(first, e)
	}
	submit(current, "picture", "accept")
	final := wait(func(plan harness.ProductionPlan) bool { return plan.State == harness.Succeeded })
	if e = tc.GetWorkflow(ctx, workflowID, "").Get(ctx, nil); e != nil {
		t.Fatal(e)
	}
	result, e := repo.SkillInvocation(ctx, scope, in.InvocationID)
	if e != nil || result.PackageState != "complete" || len(result.Results) != 2 || len(final.Artifacts) != 2 || textCalls.Load() != 1 || imageCalls.Load() != 1 {
		t.Fatal(result, e, textCalls.Load(), imageCalls.Load())
	}
	var outboxes int
	if e = pool.QueryRow(ctx, `SELECT count(*) FROM production_outbox WHERE plan_id=$1 AND delivered_at IS NOT NULL`, in.InvocationID).Scan(&outboxes); e != nil || outboxes != 1 {
		t.Fatal(outboxes, e)
	}
	children := 0
	history := tc.GetWorkflowHistory(ctx, workflowID, "", false, 0)
	for history.HasNext() {
		event, e := history.Next()
		if e != nil {
			t.Fatal(e)
		}
		if event.GetStartChildWorkflowExecutionInitiatedEventAttributes() != nil {
			children++
		}
	}
	if children != 2 {
		t.Fatal("not two actual child workflows", children)
	}
	t.Log("actual PG + Temporal outbox/parent/two child workflows; same text Run paused/resumed without second POST; worker stopped/recreated during human gate; actual text bytes entered image prompt; two unselected candidate assets; text HTTP=1/image HTTP=1, all synthetic")
}
