package workflows

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"net/http"
	"net/http/httptest"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Actual DB, Temporal, killed OS worker, FFmpeg files and asset registrations.
// The provider is explicitly a local HTTP contract mock, not model validation.
func TestLiveMediaReceiptsSurviveWorkerProcessKill(t *testing.T) {
	database, address := os.Getenv("ORAFO_TEST_DATABASE_URL"), os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	if database == "" || address == "" {
		t.Skip("actual PG and Temporal required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	admin, e := pgxpool.New(ctx, database)
	if e != nil {
		t.Fatal(e)
	}
	schema := "media_live_" + uuid.NewString()[:8]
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
	session, e := store.Setup(ctx, "media-live-owner", "isolated-test-password")
	if e != nil {
		t.Fatal(e)
	}
	p := session.Principal
	project, e := store.CreateProject(ctx, p, "isolated media recovery", "blank", "")
	if e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	wavPath, videoPath := filepath.Join(root, "fixture.wav"), filepath.Join(root, "fixture.mp4")
	for _, args := range [][]string{{"-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-c:a", "pcm_s16le", wavPath}, {"-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=64x64:r=12:d=4", "-c:v", "libx264", "-pix_fmt", "yuv420p", videoPath}} {
		if output, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput(); err != nil {
			t.Fatalf("actual fixture encoding failed %v: %s", err, output)
		}
	}
	wav, _ := os.ReadFile(wavPath)
	video, _ := os.ReadFile(videoPath)
	var available atomic.Bool
	var speechPosts, videoPosts atomic.Int32
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			if strings.Contains(r.URL.Path, "/multimodal-generation/") {
				speechPosts.Add(1)
				json.NewEncoder(w).Encode(map[string]any{"request_id": "original-speech-ticket", "output": map[string]any{"audio": map[string]any{"url": server.URL + "/audio.wav?signature=fixture-secret"}}})
			} else {
				videoPosts.Add(1)
				json.NewEncoder(w).Encode(map[string]any{"task_id": "original-video-ticket"})
			}
			return
		}
		if !available.Load() {
			w.WriteHeader(503)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v2/query/") {
			json.NewEncoder(w).Encode(map[string]any{"task": map[string]any{"id": "original-video-ticket", "status": "succeeded", "content": map[string]any{"url": server.URL + "/video.mp4"}, "usage": map[string]any{"output_seconds": 4}}})
			return
		}
		if r.URL.Path == "/audio.wav" {
			w.Write(wav)
		} else {
			w.Write(video)
		}
	}))
	defer server.Close()
	tc, e := client.DialContext(ctx, client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	queue := "orafo-media-receipt-test-" + uuid.NewString()
	repo := harness.NewRepository(pool)
	startWorker := func() func() {
		ready := filepath.Join(t.TempDir(), "ready")
		logs, e := os.Create(filepath.Join(t.TempDir(), "worker.log"))
		if e != nil {
			t.Fatal(e)
		}
		cmd := exec.Command(os.Args[0], "-test.run=^TestMediaWorkerProcessHelper$", "-test.v")
		cmd.Env = append(os.Environ(), "ORAFO_TEST_MEDIA_CHILD=true", "ORAFO_TEST_MEDIA_SCHEMA="+schema, "ORAFO_TEST_MEDIA_QUEUE="+queue, "ORAFO_TEST_MEDIA_READY="+ready, "ORAFO_TEST_MEDIA_URL="+server.URL, "ORAFO_TEST_MEDIA_ROOT="+root)
		cmd.Stdout = logs
		cmd.Stderr = logs
		if e = cmd.Start(); e != nil {
			t.Fatal(e)
		}
		var once sync.Once
		stop := func() { once.Do(func() { cmd.Process.Kill(); cmd.Wait(); logs.Close() }) }
		t.Cleanup(stop)
		for {
			if _, e = os.Stat(ready); e == nil {
				break
			}
			select {
			case <-ctx.Done():
				stop()
				t.Fatal("worker startup timeout")
			case <-time.After(50 * time.Millisecond):
			}
		}
		return stop
	}
	stop := startWorker()
	runs := []harness.Run{}
	for _, modality := range []string{"speech", "video"} {
		id := uuid.NewString()
		payload, _ := json.Marshal(domain.Row{"id": id, "type": "note", "title": "真实测试目标", "content": "原文"})
		if _, e = store.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Payload: payload}); e != nil {
			t.Fatal(e)
		}
		run := harness.Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: harness.Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{id}, AllowGeneration: true}, Goal: "Explicit mock media contract", Modality: modality, Mode: "delegate", Budget: harness.Budget{MaxSteps: 1, MaxAudio: 1, MaxVideos: 1, MaxOutputTokens: 1, MaxDurationSeconds: 300}}
		if modality == "speech" {
			run.Speech = &gateway.SpeechInput{Text: "原文", Voice: "Cherry", Language: "Chinese"}
		} else {
			run.Video = &gateway.VideoInput{DurationSeconds: 4, Resolution: "768P", Ratio: "16:9"}
		}
		if e = repo.Create(ctx, run); e != nil {
			t.Fatal(e)
		}
		execution, err := tc.ExecuteWorkflow(ctx, client.StartWorkflowOptions{ID: "media-receipt-test-" + run.ID, TaskQueue: queue}, WorkflowName, CreativeInput{RunID: run.ID})
		if err != nil {
			t.Fatal(err)
		}
		defer tc.TerminateWorkflow(context.Background(), execution.GetID(), "", "isolated test cleanup")
		runs = append(runs, run)
	}
	wait := func(wanted harness.State) {
		t.Helper()
		for {
			all := true
			for _, run := range runs {
				current, err := repo.Get(ctx, run.ID)
				if err != nil {
					t.Fatal(err)
				}
				if current.State != wanted {
					all = false
				}
			}
			if all {
				return
			}
			select {
			case <-ctx.Done():
				for _, v := range runs {
					last, _ := repo.Get(context.Background(), v.ID)
					t.Logf("state modality=%s state=%s reason=%s", v.Modality, last.State, last.Reason)
					rows, _ := repo.Events(context.Background(), v.ID, 0)
					for _, ev := range rows {
						t.Logf("event %s %s", ev.Type, string(ev.Payload))
					}
				}
				t.Fatal("timed out waiting for", wanted)
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	wait(harness.WaitingInput)
	stop()
	available.Store(true)
	messages := []string{}
	for _, run := range runs {
		in := harness.Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "resume", ExpectedPlanRevision: 1}
		receipt, err := repo.AcceptInput(ctx, in)
		if err != nil || receipt.Receipt != "received" {
			t.Fatal("offline worker falsely applied input", err)
		}
		messages = append(messages, in.MessageID)
	}
	stop = startWorker()
	defer stop()
	for i, run := range runs {
		if e = tc.SignalWorkflow(ctx, "media-receipt-test-"+run.ID, "", SignalName, messages[i]); e != nil {
			t.Fatal(e)
		}
	}
	wait(harness.Succeeded)
	if speechPosts.Load() != 1 || videoPosts.Load() != 1 {
		t.Fatal("generation repeated", speechPosts.Load(), videoPosts.Load())
	}
	for i, run := range runs {
		saved, err := repo.Get(ctx, run.ID)
		if err != nil || len(saved.Result.ArtifactRefs) != 1 || saved.Result.ProviderJob == nil || saved.Result.ProviderJob.DownloadURL != "" || saved.Result.ProviderJob.ConfigurationID != "" {
			t.Fatal("candidate or public receipt invalid", err)
		}
		in, err := repo.Input(ctx, messages[i])
		if err != nil || in.Receipt != "applied" {
			t.Fatal("resume receipt missing", err)
		}
	}
	var count, selected int
	pool.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE selected) FROM takes WHERE project_id=$1`, project.ID).Scan(&count, &selected)
	if count != 2 || selected != 0 {
		t.Fatal("candidate count/adoption wrong", count, selected)
	}
	pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts`).Scan(&count)
	if count != 2 {
		t.Fatal("new attempts allocated")
	}
	t.Logf("actual PostgreSQL + Temporal + killed/replaced OS worker: 2 modalities, 2 original tickets, POST speech=%d video=%d, 2 unselected actual-media candidates; HTTP provider mock only", speechPosts.Load(), videoPosts.Load())
}
func TestMediaWorkerProcessHelper(t *testing.T) {
	if os.Getenv("ORAFO_TEST_MEDIA_CHILD") != "true" {
		return
	}
	ctx := context.Background()
	cfg, e := pgxpool.ParseConfig(os.Getenv("ORAFO_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = os.Getenv("ORAFO_TEST_MEDIA_SCHEMA")
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	store := &data.Store{Pool: pool}
	repo := harness.NewRepository(pool)
	url := os.Getenv("ORAFO_TEST_MEDIA_URL")
	root := os.Getenv("ORAFO_TEST_MEDIA_ROOT")
	httpClient := &http.Client{Timeout: 5 * time.Second}
	g := &gateway.Gateway{Speech: gateway.Channel{Endpoint: url + "/speech", Model: "qwen3-tts-flash", APIKey: "mock-only", AllowHTTP: true}, Video: gateway.Channel{Endpoint: url + "/v1", Model: "MiniMax-H3", APIKey: "mock-only", AllowHTTP: true}, SpeechProtocol: "dashscope", VideoProtocol: "minimax", Client: httpClient, DownloadClient: httpClient, PollInterval: time.Millisecond}
	assetStore := &assets.Service{Store: store, Root: filepath.Join(root, "assets")}
	acts := &harness.Activities{Repo: repo, Gateway: g, SpoolRoot: filepath.Join(root, "spool")}
	acts.Authorize = func(c context.Context, ws, actor, project string) error {
		var role string
		if e := pool.QueryRow(c, `SELECT role FROM memberships WHERE workspace_id::text=$1 AND user_id::text=$2 AND disabled_at IS NULL`, ws, actor).Scan(&role); e != nil || role != "owner" && role != "editor" {
			return fmt.Errorf("AUTH_REVOKED")
		}
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	acts.Sink = func(c context.Context, run harness.Run, op string, f gateway.Artifact) (string, error) {
		p := data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID, Role: "owner"}
		_, take, e := assetStore.RegisterOperationInBranchWithProvenance(c, p, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], op, f.Name, f.MIME, bytes.NewReader(f.Data), domain.Row(f.Provenance))
		return "take:" + take.ID, e
	}
	acts.LoadAsset = func(c context.Context, scope harness.Scope, id string) ([]byte, error) {
		path, e := assetStore.Resolve(c, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: "owner"}, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(path)
	}
	tc, e := client.Dial(client.Options{HostPort: os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	w := worker.New(tc, os.Getenv("ORAFO_TEST_MEDIA_QUEUE"), worker.Options{})
	w.RegisterWorkflowWithOptions(Creative, workflow.RegisterOptions{Name: WorkflowName})
	w.RegisterActivityWithOptions(acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
	w.RegisterActivityWithOptions(acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
	w.RegisterActivityWithOptions(acts.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
	if e = w.Start(); e != nil {
		t.Fatal(e)
	}
	defer w.Stop()
	if e = os.WriteFile(os.Getenv("ORAFO_TEST_MEDIA_READY"), []byte("ready"), 0600); e != nil {
		t.Fatal(e)
	}
	select {}
}
