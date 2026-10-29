package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"go.temporal.io/api/enums/v1"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/media"
)

// Media generation invokes the original Activities and Sink against a loopback
// supplier. Export has a separate, real Temporal worker and the production
// compiler/admission/dispatch/publication path. The browser authors all records;
// this fixture never inserts clips, Takes, render results or receipts with SQL.
type timelineEditingRuntime struct {
	api        *Server
	store      *data.Store
	activities *harness.Activities
	temporal   client.Client
	images     atomic.Int32
	videos     atomic.Int32
	dir        string
}

func newTimelineEditingRuntime(t *testing.T, dir string) *timelineEditingRuntime {
	t.Helper()
	if os.Getenv("ORAFO_TEST_DATABASE_URL") == "" || os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS") == "" || os.Getenv("ORAFO_TEST_TEMPORAL_NAMESPACE") == "" {
		t.Fatal("explicit isolated PostgreSQL and Temporal address/namespace required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	t.Setenv("ORAFO_S3_ENDPOINT", "")
	api, store := testAPI(t)
	t.Cleanup(api.Media.Close)
	f := &timelineEditingRuntime{api: api, store: store, dir: dir}
	_, wavData, mp4Data := agentMediaBrowserFiles(t, dir)
	var supplier *httptest.Server
	supplier = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			var body domain.Row
			if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&body); err != nil {
				http.Error(w, "invalid local media request", 400)
				return
			}
			switch r.URL.Path {
			case "/image":
				n := f.images.Add(1)
				if err := productVisualBrowserWrite(dir, fmt.Sprintf("image-wire-%d.json", n), body); err != nil {
					t.Error(err)
					http.Error(w, "evidence unavailable", 500)
					return
				}
				// Real distinct pixels make the usage replacement observable in
				// decoded output, rather than only through changed row identities.
				im := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
				draw.Draw(im, im.Bounds(), &image.Uniform{C: color.NRGBA{R: uint8(35 + n*40%180), G: uint8(70 + n*15%140), B: 140, A: 255}}, image.Point{}, draw.Src)
				var encoded bytes.Buffer
				if err := png.Encode(&encoded, im); err != nil {
					t.Error(err)
					http.Error(w, "local PNG encoding unavailable", 500)
					return
				}
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("image-original-%d.png", n)), encoded.Bytes(), 0600); err != nil {
					t.Error(err)
					http.Error(w, "local PNG evidence unavailable", 500)
					return
				}
				_ = json.NewEncoder(w).Encode(domain.Row{"id": fmt.Sprintf("local-timeline-image-%d", n), "data": domain.Row{"image_base64": []string{base64.StdEncoding.EncodeToString(encoded.Bytes())}}, "base_resp": domain.Row{"status_code": 0}})
			case "/v2/video_generation":
				n := f.videos.Add(1)
				if err := productVisualBrowserWrite(dir, fmt.Sprintf("video-wire-%d.json", n), body); err != nil {
					t.Error(err)
					http.Error(w, "evidence unavailable", 500)
					return
				}
				_ = json.NewEncoder(w).Encode(domain.Row{"task_id": fmt.Sprintf("local-timeline-video-%d", n)})
			default:
				http.Error(w, "unregistered local supplier route", 400)
			}
			_ = productVisualBrowserWrite(dir, "provider-count.json", domain.Row{"imagePosts": f.images.Load(), "videoPosts": f.videos.Load(), "commercialProviderCalls": 0})
			return
		}
		if r.Method != http.MethodGet {
			http.Error(w, "method unavailable", 405)
			return
		}
		switch {
		case strings.HasPrefix(r.URL.Path, "/v2/query/"):
			id := r.URL.Query().Get("task_id")
			if id == "" {
				id = fmt.Sprintf("local-timeline-video-%d", f.videos.Load())
			}
			_ = json.NewEncoder(w).Encode(domain.Row{"task": domain.Row{"id": id, "status": "succeeded", "content": domain.Row{"url": supplier.URL + "/fixture/video/original.mp4"}, "usage": domain.Row{"output_seconds": 4}}})
		case r.URL.Path == "/fixture/video/original.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(mp4Data)
		case r.URL.Path == "/fixture/audio/original.wav":
			w.Header().Set("Content-Type", "audio/wav")
			_, _ = w.Write(wavData)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(supplier.Close)
	g := &gateway.Gateway{Image: gateway.Channel{Endpoint: supplier.URL + "/image", Model: "image-01", APIKey: "synthetic-local-only", AllowHTTP: true}, ImageProtocol: "minimax", Video: gateway.Channel{Endpoint: supplier.URL, Model: "MiniMax-H3", APIKey: "synthetic-local-only", AllowHTTP: true}, VideoProtocol: "minimax", Client: supplier.Client(), DownloadClient: supplier.Client(), PollInterval: time.Millisecond}
	svc := harness.NewService(store.Pool, nil, g)
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		p, ok := Principal(r)
		if !ok {
			return "", "", domain.E("forbidden", "verified creator session required")
		}
		return p.WorkspaceID, p.UserID, nil
	})
	principal := func(ctx context.Context, scope harness.Scope) (data.Principal, error) {
		p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}
		if err := store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, p.WorkspaceID, p.UserID).Scan(&p.Role); err != nil {
			return p, err
		}
		if !data.CanEdit(p) {
			return p, domain.E("forbidden", "current creator permission revoked")
		}
		return p, store.CheckProject(ctx, p, scope.ProjectID)
	}
	authorize := func(ctx context.Context, workspace, actor, project string) error {
		_, err := principal(ctx, harness.Scope{WorkspaceID: workspace, ActorID: actor, ProjectID: project})
		return err
	}
	svc.SetProjectAccess(authorize)
	load := func(ctx context.Context, scope harness.Scope, id string) ([]byte, error) {
		p, err := principal(ctx, scope)
		if err != nil {
			return nil, err
		}
		a, err := store.Asset(ctx, p, id)
		if err != nil || domain.String(a, "project_id") != scope.ProjectID {
			return nil, domain.E("not_found", "original timeline source project differs")
		}
		path, err := api.Assets.Resolve(ctx, p, id)
		if err != nil {
			return nil, err
		}
		return os.ReadFile(path)
	}
	svc.SetAssetLoader(load)
	svc.SetBriefLoader(func(ctx context.Context, scope harness.Scope) (domain.BriefInputSnapshot, error) {
		p, err := principal(ctx, scope)
		if err != nil {
			return domain.BriefInputSnapshot{}, err
		}
		return store.ResolveBriefInputs(ctx, p, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	})
	f.activities = &harness.Activities{Repo: svc.Repo, Gateway: g, Meter: store, Authorize: authorize, LoadAsset: load, SpoolRoot: filepath.Join(dir, "generation-spool")}
	f.activities.Sink = func(ctx context.Context, run harness.Run, operation string, file gateway.Artifact) (string, error) {
		p, err := principal(ctx, run.Scope)
		if err != nil {
			return "", err
		}
		if len(run.Scope.ObjectIDs) != 1 {
			return "", domain.E("invalid_argument", "one original output target required")
		}
		_, take, err := api.Assets.RegisterOperationInBranchWithProvenance(ctx, p, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], operation, file.Name, file.MIME, bytes.NewReader(file.Data), harness.ArtifactProvenance(run, file.Provenance))
		if err != nil {
			return "", err
		}
		return "take:" + take.ID, nil
	}
	api.Runtime, api.Gateway = svc.Handler(), g
	tc, err := client.Dial(client.Options{HostPort: os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS"), Namespace: os.Getenv("ORAFO_TEST_TEMPORAL_NAMESPACE")})
	if err != nil {
		t.Fatal(err)
	}
	f.temporal = tc
	t.Cleanup(tc.Close)
	for _, version := range []int{2, 3, 4, 5} {
		var queue string
		switch version {
		case 2:
			queue = media.PlanTaskQueue
		case 3:
			queue = media.PlanTaskQueueV3
		case 4:
			queue = media.PlanTaskQueueV4
		case 5:
			queue = media.PlanTaskQueueV5
		}
		w := worker.New(tc, queue, worker.Options{Identity: "isolated-timeline-" + store.Pool.Config().ConnConfig.RuntimeParams["search_path"], MaxConcurrentActivityExecutionSize: 1})
		switch version {
		case 2:
			media.RegisterPlan(w, store, api.Assets)
		case 3:
			media.RegisterPlanV3(w, store, api.Assets)
		case 4:
			media.RegisterPlanV4(w, store, api.Assets)
		case 5:
			media.RegisterPlanV5(w, store, api.Assets)
		}
		if err := w.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(w.Stop)
	}
	timelineEditingRenderHandlers(f)
	return f
}

func (f *timelineEditingRuntime) pump(ctx context.Context) error {
	rows, err := f.store.Pool.Query(ctx, `SELECT id FROM runtime_runs WHERE state='queued' AND data->>'modality' IN ('image','video') ORDER BY created_at,id`)
	if err != nil {
		return err
	}
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := f.activities.Repo.ApplyInputs(ctx, id); err != nil {
			return err
		}
		if _, err := f.activities.Repo.Transition(ctx, id, harness.Running, ""); err != nil {
			return err
		}
		out, err := f.activities.ExecuteStep(ctx, harness.StepInput{RunID: id, Step: 1})
		if err != nil {
			return err
		}
		state := harness.Failed
		switch out.Outcome {
		case "completed":
			state = harness.Succeeded
		case "requires_input":
			state = harness.WaitingInput
		case "unknown_outcome":
			state = harness.WaitingExternal
		}
		if _, err := f.activities.Repo.Transition(ctx, id, state, out.Reason); err != nil {
			return err
		}
	}
	return media.Dispatch(ctx, f.store, f.temporal)
}

// This is test-server wiring of cmd/api.configureMedia's existing primitives,
// not a replacement renderer. Explicit versions keep their original admission,
// receipt and task queue. Fresh admissions check the actual private Temporal.
func timelineEditingRenderHandlers(f *timelineEditingRuntime) {
	api, store, tc := f.api, f.store, f.temporal
	api.RenderV5Ready = func(ctx context.Context) error {
		for _, kind := range []enums.TaskQueueType{enums.TASK_QUEUE_TYPE_WORKFLOW, enums.TASK_QUEUE_TYPE_ACTIVITY} {
			r, err := tc.DescribeTaskQueue(ctx, media.PlanTaskQueueV5, kind)
			if err != nil || r == nil {
				return domain.E("capability_unavailable", "original private V5 worker unavailable")
			}
			fresh := false
			for _, p := range r.Pollers {
				if p != nil && p.Identity != "" && p.LastAccessTime != nil && p.LastAccessTime.CheckValid() == nil {
					age := time.Since(p.LastAccessTime.AsTime())
					fresh = fresh || age >= -5*time.Second && age <= 90*time.Second
				}
			}
			if !fresh {
				return domain.E("capability_unavailable", "original private V5 poller unavailable")
			}
		}
		_, err := api.Media.Compiler.ProfileV5(ctx)
		return err
	}
	api.RenderHandler = func(w http.ResponseWriter, r *http.Request) {
		p, ok := Principal(r)
		if !ok {
			return
		}
		if !data.CanEdit(p) || p.TokenScope == "read" {
			fail(w, r, domain.E("forbidden", "current editor required"))
			return
		}
		var in struct {
			ID            string `json:"id"`
			SchemaVersion int    `json:"schemaVersion"`
			data.RenderRequestIdentity
		}
		if err := decode(w, r, &in); err != nil {
			fail(w, r, err)
			return
		}
		if !domain.ValidID(in.ID) || !domain.ValidID(in.BranchID) || !domain.ValidSHA256(in.ExpectedPlanDigest) || in.SchemaVersion < 2 || in.SchemaVersion > 5 {
			fail(w, r, domain.E("invalid_argument", "explicit original plan identity/version required"))
			return
		}
		if in.SchemaVersion == 5 {
			api.AcceptRenderV5(w, r, in.ID, in.RenderRequestIdentity)
			return
		}
		project := chi.URLParam(r, "projectID")
		var prior *data.ExistingRender
		var err error
		switch in.SchemaVersion {
		case 4:
			prior, err = store.FindRenderRequestV4(r.Context(), p, project, in.ID, in.RenderRequestIdentity)
		case 3:
			prior, err = store.FindRenderRequestV3(r.Context(), p, project, in.ID, in.RenderRequestIdentity)
		default:
			prior, err = store.FindRenderRequest(r.Context(), p, project, in.ID, in.RenderRequestIdentity)
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		reply := func(v data.ExistingRender) {
			body := domain.DecodeRow(v)
			body["statusUrl"] = "/api/v1/projects/" + project + "/render/" + v.ID
			w.Header().Set("Cache-Control", "no-store")
			respond(w, 202, body)
		}
		if prior != nil {
			reply(*prior)
			return
		}
		if _, err := tc.CheckHealth(r.Context(), &client.CheckHealthRequest{}); err != nil {
			fail(w, r, domain.E("dependency_unavailable", "private Temporal unavailable"))
			return
		}
		options := media.Options{Mode: in.Mode, Width: in.Width, Height: in.Height}
		var accepted data.ExistingRender
		switch in.SchemaVersion {
		case 4:
			snap, plan, e := api.Media.CompileV4(r.Context(), p, project, in.BranchID, options)
			if e != nil {
				fail(w, r, e)
				return
			}
			accepted, err = store.AcceptRenderPlanV4(r.Context(), p, in.ID, snap, plan, in.RenderRequestIdentity)
		case 3:
			snap, plan, e := api.Media.CompileV3(r.Context(), p, project, in.BranchID, options)
			if e != nil {
				fail(w, r, e)
				return
			}
			accepted, err = store.AcceptRenderPlanV3(r.Context(), p, in.ID, snap, plan, in.RenderRequestIdentity)
		default:
			snap, plan, e := api.Media.Compile(r.Context(), p, project, in.BranchID, options)
			if e != nil {
				fail(w, r, e)
				return
			}
			accepted, err = store.AcceptRenderPlan(r.Context(), p, in.ID, snap, plan, in.RenderRequestIdentity)
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		reply(accepted)
	}
	api.RenderStatusHandler = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		p, ok := Principal(r)
		if !ok {
			return
		}
		project, id := chi.URLParam(r, "projectID"), chi.URLParam(r, "exportID")
		if err := store.CheckProject(r.Context(), p, project); err != nil {
			fail(w, r, err)
			return
		}
		if !domain.ValidID(id) {
			fail(w, r, domain.E("invalid_argument", "invalid export identity"))
			return
		}
		var version int
		if err := store.Pool.QueryRow(r.Context(), `SELECT COALESCE((options->>'schemaVersion')::int,2) FROM media_exports WHERE id=$1 AND workspace_id=$2 AND project_id=$3 UNION ALL SELECT 5 FROM render_plan_v5_admissions WHERE id=$1 AND workspace_id=$2 AND project_id=$3 LIMIT 1`, id, p.WorkspaceID, project).Scan(&version); err != nil {
			fail(w, r, domain.E("not_found", "original export unavailable"))
			return
		}
		if version == 5 {
			out, err := store.RenderReceiptV5(r.Context(), p, project, id)
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
			return
		}
		var state, asset, reason, digest, branch string
		var report []byte
		var revision int64
		err := store.Pool.QueryRow(r.Context(), `SELECT state,COALESCE(asset_id::text,''),error,COALESCE(report,'{}'::jsonb),(snapshot->'project'->>'revision')::bigint,COALESCE(options->'renderPlan'->>'planDigest',''),COALESCE(snapshot->'project'->>'branchId','') FROM media_exports WHERE id=$1 AND workspace_id=$2 AND project_id=$3 AND COALESCE(options->>'kind','')<>'audio-render'`, id, p.WorkspaceID, project).Scan(&state, &asset, &reason, &report, &revision, &digest, &branch)
		if err != nil {
			fail(w, r, domain.E("render_plan_unavailable", "original export temporarily unverifiable"))
			return
		}
		out := domain.Row{"id": id, "status": state, "error": reason, "report": json.RawMessage(report), "snapshotRevision": revision, "planDigest": digest, "branchId": branch}
		if state == "succeeded" {
			out["assetId"], out["url"] = asset, "/api/v1/assets/"+asset+"/file"
		}
		if err := store.CheckProject(r.Context(), p, project); err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	}
}

func TestTimelineEditingBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_TIMELINE_EDITING_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated Timeline browser fixture")
	}
	if deadline, ok := t.Deadline(); ok && time.Until(deadline) < 31*time.Minute {
		t.Fatal("fixture requires go test -timeout 40m")
	}
	for _, marker := range []string{"ready.json", "stop"} {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			t.Fatal("inspect previous lifecycle marker before restarting", marker)
		}
	}
	f := newTimelineEditingRuntime(t, dir)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	origin, address := os.Getenv("ORAFO_TIMELINE_EDITING_BROWSER_ORIGIN"), os.Getenv("ORAFO_TIMELINE_EDITING_BROWSER_LISTEN")
	if origin == "" {
		origin = "http://127.0.0.1:5280"
	}
	if address == "" {
		address = "0.0.0.0:8880"
	}
	f.api.AllowedOrigins[origin] = true
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: f.api, ReadHeaderTimeout: 10 * time.Second}
	defer server.Close()
	serveErrors := make(chan error, 1)
	go func() { serveErrors <- server.Serve(listener) }()
	public := os.Getenv("ORAFO_TIMELINE_EDITING_BROWSER_API")
	if public == "" {
		public = "http://127.0.0.1:8880"
	}
	if err := productVisualBrowserWrite(dir, "ready.json", domain.Row{"api": public, "origin": origin, "listen": listener.Addr().String(), "schema": f.store.Pool.Config().ConnConfig.RuntimeParams["search_path"], "isolatedSchema": true, "execution": "generation original Activities/Sink; export real Temporal production workers v2/v3/v4/v5", "temporalNamespace": os.Getenv("ORAFO_TEST_TEMPORAL_NAMESPACE"), "commercialProviderCalls": 0, "fixtureSeconds": 4}); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(filepath.Join(dir, "ready.json"))
	t.Log("isolated Timeline editing browser fixture ready", filepath.Join(dir, "ready.json"))
	ticker, deadline := time.NewTicker(150*time.Millisecond), time.NewTimer(30*time.Minute)
	defer ticker.Stop()
	defer deadline.Stop()
	for {
		select {
		case err := <-serveErrors:
			t.Fatal("fixture HTTP stopped", err)
		case <-deadline.C:
			t.Fatal("isolated Timeline browser fixture timed out")
		case <-ticker.C:
			if _, err := os.Stat(filepath.Join(dir, "stop")); err == nil {
				var runs, takes, selected, exports, outputs, usage int
				if err := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM takes),(SELECT count(*) FROM takes WHERE selected),(SELECT count(*) FROM media_exports),(SELECT count(*) FROM media_exports WHERE state='succeeded'),(SELECT count(*) FROM provider_usage)`).Scan(&runs, &takes, &selected, &exports, &outputs, &usage); err != nil {
					t.Fatal(err)
				}
				if err := productVisualBrowserWrite(dir, "summary.json", domain.Row{"runs": runs, "takes": takes, "selected": selected, "exports": exports, "actualOutputs": outputs, "billingUsageRows": usage, "imagePosts": f.images.Load(), "videoPosts": f.videos.Load(), "commercialProviderCalls": 0}); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err := f.pump(ctx); err != nil {
				t.Fatal("original execution/dispatch failed", err)
			}
		}
	}
}

// An independent low-resolution HTTP smoke test exercises the same candidate,
// usage, receipt, actual Temporal output and portable archive path as the UI.
// The browser retains the product's normal 1080p output setting.
func TestTimelineEditingHTTPActualCandidateRenderAndArchivePG(t *testing.T) {
	if os.Getenv("ORAFO_TIMELINE_EDITING_HTTP_REAL") != "1" {
		t.Skip("requires explicit isolated Timeline PostgreSQL/Temporal/FFmpeg runtime")
	}
	dir := t.TempDir()
	f := newTimelineEditingRuntime(t, dir)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	setup := request(f.api, "POST", "/api/v1/auth/setup", domain.Row{"name": "时间线独立HTTP验收", "password": "timeline-isolated-http-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(session, "csrfToken")
	created := request(f.api, "POST", "/api/v1/projects", domain.Row{"name": "原候选到真实成片", "kind": "blank"}, cookie, csrf)
	asRow(t, created, 201)
	var project domain.Project
	if err := json.Unmarshal(created.Body.Bytes(), &project); err != nil {
		t.Fatal(err)
	}
	p := data.Principal{UserID: domain.String(domain.DecodeRow(session["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), Role: "owner"}
	hf := assetSearchHTTPFixture{api: f.api, store: f.store, cookie: cookie, csrf: csrf, actor: p, project: project}
	entity := domain.ID()
	graphicHTTPPostCommand(t, hf, graphicHTTPCommand(hf, "entity.create", domain.Row{"id": entity, "type": "design", "title": "原生制作目标", "content": "隔离合成图像"}, map[string]int64{entity: 0}, []string{entity}, nil))
	runID := domain.ID()
	w := request(f.api, "POST", "/api/v1/runtime/runs", domain.Row{"id": runID, "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": entity, "goal": "创建一张合成颜色画面，结果保留候选", "modality": "image", "mode": "delegate", "size": "1024x1024", "budget": domain.Row{"maxSteps": 1, "maxImages": 1}}, cookie, csrf)
	if w.Code != 200 && w.Code != 202 {
		t.Fatal("original runtime admission", w.Code, w.Body.String())
	}
	if err := f.pump(ctx); err != nil {
		t.Fatal(err)
	}
	snap, err := f.store.SnapshotBranch(ctx, p, project.ID, project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	var take, asset string
	for _, row := range snap.Takes {
		if domain.String(row, "entityId") == entity {
			if row["selected"] == true || domain.String(row, "status") == "accepted" {
				t.Fatal("generation adopted a candidate")
			}
			take, asset = domain.String(row, "id"), domain.String(row, "assetId")
		}
	}
	if take == "" || f.images.Load() != 1 {
		t.Fatal("original Sink did not persist exactly one candidate")
	}
	// The usage's explicit Take is independent of node adoption.
	planHTTPAsset(t, hf, domain.Asset{ID: asset})
	capID := domain.ID()
	graphicHTTPPostCommand(t, hf, graphicHTTPCommand(hf, "caption.upsert", domain.Row{"id": capID, "text": "原固定字幕", "startTick": 0, "endTick": 1000, "timebase": 1000}, map[string]int64{capID: 0}, nil, nil))
	base := "/api/v1/projects/" + project.ID
	compiled := request(f.api, "GET", base+"/render-plan?branchId="+project.BranchID+"&mode=final&width=320&height=180", nil, cookie, "")
	asRow(t, compiled, 200)
	var plan domain.RenderPlanResponse
	if err := json.Unmarshal(compiled.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	id := domain.ID()
	body := domain.Row{"id": id, "schemaVersion": 2, "branchId": project.BranchID, "mode": "final", "width": 320, "height": 180, "expectedPlanDigest": plan.Plan.PlanDigest}
	asRow(t, request(f.api, "POST", base+"/render", body, cookie, csrf), 202)
	changed := domain.DecodeRow(body)
	changed["width"] = 640
	asRow(t, request(f.api, "POST", base+"/render", changed, cookie, csrf), 409)
	if w := request(f.api, "GET", base+"/render-plan?branchId="+domain.ID()+"&mode=final&width=320&height=180", nil, cookie, ""); w.Code < 400 {
		t.Fatal("unrelated branch admitted source render plan", w.Code)
	}
	var status domain.Row
	for ctx.Err() == nil {
		if err := f.pump(ctx); err != nil {
			t.Fatal(err)
		}
		status = asRow(t, request(f.api, "GET", base+"/render/"+id, nil, cookie, ""), 200)
		if domain.String(status, "status") == "succeeded" {
			break
		}
		if domain.String(status, "status") == "failed" {
			t.Fatal("actual Temporal render failed", status)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if domain.String(status, "status") != "succeeded" {
		t.Fatal("actual Temporal output timeout", ctx.Err(), status)
	}
	output := request(f.api, "GET", domain.String(status, "url"), nil, cookie, "")
	if output.Code != 200 {
		t.Fatal(output.Code, output.Body.String())
	}
	asRow(t, request(f.api, "GET", domain.String(status, "url"), nil, nil, ""), 401)
	report := domain.DecodeRow(status["report"])
	fileProof := domain.DecodeRow(report["output"])
	digest := fmt.Sprintf("%x", sha256.Sum256(output.Body.Bytes()))
	if digest != domain.String(fileProof, "sha256") {
		t.Fatal("HTTP output SHA differs from publication")
	}
	path := filepath.Join(dir, "actual-http-final.mp4")
	if err := os.WriteFile(path, output.Body.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	probe, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries", "stream=width,height", "-of", "json", path).CombinedOutput()
	if err != nil || !bytes.Contains(probe, []byte(`"width": 320`)) || !bytes.Contains(probe, []byte(`"height": 180`)) {
		t.Fatal("actual decoder dimensions", err, string(probe))
	}
	paired := request(f.api, "GET", base+"/render/"+id+"/subtitles?branchId="+project.BranchID+"&expectedPlanDigest="+plan.Plan.PlanDigest, nil, cookie, "")
	if paired.Code != 200 || !strings.Contains(paired.Body.String(), "原固定字幕") {
		t.Fatal("original fixed SRT", paired.Code, paired.Body.String())
	}
	// Same original export ID returns its original result without a second row.
	asRow(t, request(f.api, "POST", base+"/render", body, cookie, csrf), 202)
	var count int
	if err := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM media_exports WHERE project_id=$1`, project.ID).Scan(&count); err != nil || count != 1 {
		t.Fatal("export replay duplicate", count, err)
	}
	zipOut := request(f.api, "GET", base+"/export?branchId="+project.BranchID+"&format=zip", nil, cookie, "")
	if zipOut.Code != 200 {
		t.Fatal("portable ZIP", zipOut.Code, zipOut.Body.String())
	}
	z, err := zip.NewReader(bytes.NewReader(zipOut.Body.Bytes()), int64(zipOut.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	if len(z.File) < 2 {
		t.Fatal("ZIP did not carry project and actual source")
	}
	var imported bytes.Buffer
	multipartBody := multipart.NewWriter(&imported)
	part, err := multipartBody.CreateFormFile("file", "timeline-original.orafo.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(zipOut.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := multipartBody.WriteField("name", "原时间线便携回开"); err != nil {
		t.Fatal(err)
	}
	if err := multipartBody.Close(); err != nil {
		t.Fatal(err)
	}
	importRequest := httptest.NewRequest("POST", "/api/v1/projects/import", &imported)
	importRequest.AddCookie(cookie)
	importRequest.Header.Set("Content-Type", multipartBody.FormDataContentType())
	importRequest.Header.Set("X-CSRF-Token", csrf)
	importRequest.Header.Set("Idempotency-Key", domain.ID())
	importResponse := httptest.NewRecorder()
	f.api.ServeHTTP(importResponse, importRequest)
	importedProject := domain.DecodeRow(asRow(t, importResponse, 201)["project"])
	opened := asRow(t, request(f.api, "GET", "/api/v1/projects/"+domain.String(importedProject, "id"), nil, cookie, ""), 200)
	if len(opened["clips"].([]any)) != 1 || len(opened["captions"].([]any)) != 1 {
		t.Fatal("ordinary imported project lost timeline", opened)
	}
	for _, row := range opened["clips"].([]any) {
		clip := domain.DecodeRow(row)
		if !domain.ValidID(domain.String(clip, "takeId")) {
			t.Fatal("portable usage lost source Take", clip)
		}
		found := false
		for _, value := range opened["takes"].([]any) {
			take := domain.DecodeRow(value)
			if domain.String(take, "id") == domain.String(clip, "takeId") {
				found = true
			}
		}
		if !found {
			t.Fatal("imported usage references absent Take", clip)
		}
	}
	current, err := f.store.SnapshotBranch(ctx, p, project.ID, project.BranchID)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range current.Takes {
		if domain.String(row, "id") == take && row["selected"] == true {
			t.Fatal("usage/export silently adopted source candidate")
		}
	}
	if err := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE project_id=$1`, domain.String(importedProject, "id")).Scan(&count); err != nil || count != 0 {
		t.Fatal("archive copied runnable generation history", count, err)
	}
	if out := os.Getenv("ORAFO_TIMELINE_EDITING_HTTP_EVIDENCE"); out != "" {
		if err := os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		for name, raw := range map[string][]byte{"actual-http-final.mp4": output.Body.Bytes(), "fixed-original-subtitles.srt": paired.Body.Bytes(), "source.orafo.zip": zipOut.Body.Bytes(), "actual-ffprobe.json": probe} {
			if err := os.WriteFile(filepath.Join(out, name), raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := productVisualBrowserWrite(out, "reopened-snapshot.json", opened); err != nil {
			t.Fatal(err)
		}
		if err := productVisualBrowserWrite(out, "timeline-http.json", domain.Row{"projectId": project.ID, "branchId": project.BranchID, "originalRunId": runID, "candidateTakeId": take, "originalAssetId": asset, "exportId": id, "outputSha256": digest, "planDigest": plan.Plan.PlanDigest, "zipEntries": len(z.File), "importedProjectId": importedProject["id"], "generation": "original Activities and Sink", "export": "actual Temporal production workflow", "commercialProviderCalls": 0}); err != nil {
			t.Fatal(err)
		}
	}
}
