package workflows

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/protobuf/types/known/durationpb"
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
func TestStoryHistoryLiveEndingKeepsOriginalInFlightRun(t *testing.T) {
	database, address := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if database == "" || address == "" {
		t.Skip("requires isolated PostgreSQL and Temporal")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	admin, e := pgxpool.New(ctx, database)
	if e != nil {
		t.Fatal(e)
	}
	schema := "story_method_live_" + uuid.NewString()[:8]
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

	var textCalls, imageCalls atomic.Int32
	releaseText := make(chan struct{})
	released := false
	defer func() {
		if !released {
			close(releaseText)
		}
	}()
	var picture bytes.Buffer
	if e = png.Encode(&picture, image.NewRGBA(image.Rect(0, 0, 1536, 1024))); e != nil {
		t.Fatal(e)
	}
	suggestion := domain.StoryOutlineSuggestion{SchemaVersion: 1, Title: "潮汐与钟", Synopsis: "修钟人把父亲的钟带回海岛。", Scenes: []domain.StoryOutlineScene{{LocalKey: "scene-a", Heading: "清晨·码头", ActionKey: "action-a", Action: "她抱钟登船。😀"}}, Shots: []domain.StoryOutlineShot{{LocalKey: "shot-a", SceneKey: "scene-a", SourceKey: "action-a", Title: "手与旧钟", Description: "手掌擦去钟面水汽。", DurationSeconds: 4}}, Assumptions: []string{"人物地点均待作者确认"}}
	rawSuggestion, _ := json.Marshal(suggestion)
	call := gateway.ToolCall{ID: "story_original", Type: "function"}
	call.Function.Name = "story_outline_preview"
	call.Function.Arguments = string(rawSuggestion)
	transport := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "image") {
			imageCalls.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(picture.Bytes())}}})
			return
		}
		textCalls.Add(1)
		select {
		case <-releaseText:
		case <-r.Context().Done():
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}, "finish_reason": "tool_calls"}}, "usage": map[string]any{"prompt_tokens": 12, "completion_tokens": 21}})
	}))
	defer transport.Close()
	channel := func(path, model string) gateway.Channel {
		return gateway.Channel{Endpoint: transport.URL + path, Model: model, APIKey: "synthetic-only", AllowHTTP: true}
	}
	g := &gateway.Gateway{Text: channel("/text", "mock-text"), Image: channel("/image", "image-01"), Video: channel("/video", "MiniMax-H3"), Speech: channel("/speech", "qwen3-tts-flash"), ASR: channel("/asr", "asr-1.0"), ImageProtocol: "minimax", VideoProtocol: "minimax", SpeechProtocol: "dashscope", Client: transport.Client()}
	repo := harness.NewRepository(pool)
	repo.ConfigureStoryOutlineStore()
	method := harness.Skill{ID: "test.story-temporal", Version: "0.2.0", Title: "真实领域方法工作流夹具", Description: "原工作流并非第二调度器", Instructions: "只用本次原话，保留每一处人工确认", Status: "published", WhenNotToUse: []string{"不是完整产品质量声明"}, Outputs: []string{"reviewed-script", "reviewed-directions", "reviewed-shot-coverage", "reviewed-timeline", "fixed-delivery-package"}, Capabilities: []string{"text.generate", "image.generate", "image.reference", "video.first_frame", "audio.tts", "audio.asr"}, Tools: []string{}, DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "story-short", Story: &domain.StoryMethodExecutionV1{SchemaVersion: 1, Kind: "story-short", Adapter: "story-short-v1", PackageSHA256: strings.Repeat("a", 64), MaxShots: 36, Stages: domain.StoryMethodStageDefinitionsV1()}}}
	saved, e := repo.SaveSkill(ctx, p.WorkspaceID, project.ID, p.UserID, method, g)
	if e != nil {
		t.Fatal(e)
	}
	installID, ref := domain.ID(), saved.ID+"@"+saved.Version
	var installed harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		pr, e := repo.MethodInstallPreview(ctx, scope, kind, installID, ref, g)
		if e != nil || !pr.Ready {
			t.Fatal(pr, e)
		}
		installed, e = repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: project.ID, InstallID: installID, Kind: kind, TargetRef: ref, ExpectedRevision: pr.ExpectedRevision, PreviewDigest: pr.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	brief, e := repo.StoryOutlineContext(ctx, scope)
	if e != nil {
		t.Fatal(e)
	}
	in := harness.StoryMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: installID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: domain.StoryMethodInputV1{Original: &domain.StoryMethodOriginalIdeaV1{Idea: "修钟人把父亲的钟带回海岛。", BriefID: brief.Brief.BriefID, BriefRevision: brief.Brief.Revision, BriefDigest: brief.BriefDigest}, Visual: "still", Sound: "silent", Goal: "保留原话，明确审阅结构后再制作单镜试样"}, Budget: domain.StoryMethodBudgetV1{MaxProviderOperations: 10, MaxImages: 4, MaxVideos: 0, MaxSpeechSegments: 0, MaxOutputTokens: 10000, MaxLocalOperations: 40, MaxDurationSeconds: 600}, MaxConcurrent: 1}
	preview, e := repo.PreviewStoryMethodInvocation(ctx, scope, in, g)
	if e != nil {
		t.Fatal(e)
	}
	admission, e := repo.CreateStoryMethodInvocation(ctx, scope, harness.CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, g)
	if e != nil || admission.State != "accepted" {
		t.Fatal(e, admission)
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
	acts.LoadAsset = func(c context.Context, _ harness.Scope, id string) ([]byte, error) {
		path, e := assetStore.Resolve(c, p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(path)
	}
	namespace := "story-ending-" + domain.ID()
	nc, e := client.NewNamespaceClient(client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	e = nc.Register(ctx, &workflowservice.RegisterNamespaceRequest{Namespace: namespace, Description: "Synthetic original Story ending", WorkflowExecutionRetentionPeriod: durationpb.New(24 * time.Hour)})
	nc.Close()
	if e != nil {
		t.Fatal(e)
	}
	tc, e := client.DialContext(ctx, client.Options{HostPort: address, Namespace: namespace})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	svc := harness.NewService(pool, tc, g)
	svc.SetAssetLoader(acts.LoadAsset)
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
	view := func() harness.StoryMethodInvocationV1 {
		t.Helper()
		v, e := repo.StoryMethodInvocation(ctx, scope, in.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	itemAction := func(index int) domain.StoryMethodActionIdentityV1 {
		t.Helper()
		v := view()
		gr, it := v.Groups[index], v.Groups[index].Items[0]
		return domain.StoryMethodActionIdentityV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, GroupID: gr.ID, ItemID: it.ID, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: gr.Revision, ExpectedItemRevision: it.Revision, Generation: it.Generation, SourceDigest: v.SourceDigest}
	}
	wait := func(check func(harness.StoryMethodInvocationV1) bool) harness.StoryMethodInvocationV1 {
		t.Helper()
		for {
			v := view()
			if check(v) {
				return v
			}
			_ = svc.DispatchOnce(ctx)
			select {
			case <-ctx.Done():
				t.Fatalf("timeout %s: %+v", ctx.Err(), v)
				return v
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	idea := harness.StoryMethodIdeaRequestV1{Action: itemAction(0), SessionID: domain.ID(), Budget: domain.StoryOutlineBudget{MaxSteps: 1, MaxOutputTokens: 4096, MaxDurationSeconds: 120}}
	ip, e := svc.PreviewStoryMethodIdea(ctx, scope, idea)
	if e != nil {
		t.Fatal(e)
	}
	ir, e := svc.CreateStoryMethodIdea(ctx, scope, harness.CreateStoryMethodIdeaV1{Request: idea, ExpectedPreviewDigest: ip.Digest})
	if e != nil || ir.State != "applied" {
		t.Fatal(e, ir)
	}
	if e = svc.ProductionDispatchOnce(ctx); e != nil {
		t.Fatal(e)
	}
	workflowID := "orafo-plan-" + in.InvocationID
	defer tc.TerminateWorkflow(context.Background(), workflowID, "", "isolated test cleanup")
	defer tc.TerminateWorkflow(context.Background(), "orafo-production-task-"+ip.RunID, "", "isolated test cleanup")
	defer tc.TerminateWorkflow(context.Background(), "orafo-run-"+ip.RunID, "", "isolated test cleanup")
	wait(func(v harness.StoryMethodInvocationV1) bool { return textCalls.Load() == 1 })

	before := view()
	req := harness.StoryMethodEndingRequestV1{SchemaVersion: 1, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedInvocationRevision: before.Revision, Reason: "停止后续制作，保留原外部请求结果"}
	receipt, e := repo.EndStoryMethod(ctx, scope, in.InvocationID, req)
	if e != nil || receipt.State != "accepted" {
		t.Fatal(receipt, e)
	}
	ending := wait(func(v harness.StoryMethodInvocationV1) bool { return v.Lifecycle == "ending" })
	if ending.State == harness.Cancelled || textCalls.Load() != 1 || imageCalls.Load() != 0 {
		t.Fatal("ending erased in-flight work", ending)
	}
	got, e := repo.StoryMethodEndingReceipt(ctx, scope, in.InvocationID, req.MessageID)
	if e != nil || got.CanonicalRequest != receipt.CanonicalRequest || got.RequestHash != receipt.RequestHash {
		t.Fatal(got, e)
	}
	close(releaseText)
	released = true
	final := wait(func(v harness.StoryMethodInvocationV1) bool { return v.Lifecycle == "ended" })
	if final.State != harness.Cancelled || final.Groups[0].State == "accepted" || final.Source != nil || textCalls.Load() != 1 || imageCalls.Load() != 0 {
		t.Fatal("stop fabricated acceptance or new dispatch", final)
	}
	if e = tc.GetWorkflow(ctx, workflowID, "").Get(ctx, nil); e != nil {
		t.Fatal(e)
	}
	var runs, attempts int
	if e = pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs WHERE data->'productionDomain'->>'invocationId'=$1),(SELECT count(*) FROM runtime_attempts WHERE run_id=$2)`, in.InvocationID, ip.RunID).Scan(&runs, &attempts); e != nil || runs != 1 || attempts != 1 {
		t.Fatal("extra child or attempt", runs, attempts, e)
	}
	if root := os.Getenv("ORAFO_STORY_EXECUTION_WIRE"); root != "" {
		dir := filepath.Join(root, t.Name())
		if e = os.MkdirAll(dir, 0755); e != nil {
			t.Fatal(e)
		}
		for name, value := range map[string]any{"ending-request": req, "ending-accepted": receipt, "ending-projection": ending, "ended-projection": final, "oracle": map[string]any{"originalTextPOSTs": textCalls.Load(), "imagePOSTs": imageCalls.Load(), "childRuns": runs, "attempts": attempts, "originalWorkflowCompleted": true}} {
			b, _ := json.MarshalIndent(value, "", "  ")
			if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0644); e != nil {
				t.Fatal(e)
			}
		}
	}
}
