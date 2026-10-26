package httpapi

import (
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
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// This fixture only substitutes the image supplier. Runtime admission, price,
// Meter, Activities, original asset.import command/event and Sink are real.
// The browser authors the project, candidate, adoption and Timeline usage.
// Trace reads never create or repair records. No Temporal/render worker is used.
type creationTraceRuntime struct {
	api        *Server
	store      *data.Store
	activities *harness.Activities
	images     atomic.Int32
	dir        string
	png        []byte
}

func newCreationTraceRuntime(t *testing.T, dir string) *creationTraceRuntime {
	t.Helper()
	if os.Getenv("ORAFO_TEST_DATABASE_URL") == "" {
		t.Fatal("explicit isolated PostgreSQL required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	t.Setenv("ORAFO_S3_ENDPOINT", "")
	api, store := testAPI(t)
	t.Cleanup(api.Media.Close)
	f := &creationTraceRuntime{api: api, store: store, dir: dir}
	im := image.NewNRGBA(image.Rect(0, 0, 1024, 1024))
	draw.Draw(im, im.Bounds(), &image.Uniform{C: color.NRGBA{R: 49, G: 139, B: 179, A: 255}}, image.Point{}, draw.Src)
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, im); err != nil {
		t.Fatal(err)
	}
	f.png = encoded.Bytes()
	if err := os.WriteFile(filepath.Join(dir, "local-original.png"), f.png, 0600); err != nil {
		t.Fatal(err)
	}
	supplier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/image" {
			http.NotFound(w, r)
			return
		}
		var body domain.Row
		if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&body); err != nil {
			http.Error(w, "invalid local image request", 400)
			return
		}
		n := f.images.Add(1)
		if err := productVisualBrowserWrite(dir, fmt.Sprintf("image-wire-%d.json", n), body); err != nil {
			t.Error(err)
			http.Error(w, "evidence unavailable", 500)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"id": fmt.Sprintf("local-creation-trace-image-%d", n), "data": domain.Row{"image_base64": []string{base64.StdEncoding.EncodeToString(f.png)}}, "base_resp": domain.Row{"status_code": 0}})
		_ = productVisualBrowserWrite(dir, "provider-count.json", domain.Row{"imagePosts": f.images.Load(), "commercialProviderCalls": 0})
	}))
	t.Cleanup(supplier.Close)
	g := &gateway.Gateway{Image: gateway.Channel{Endpoint: supplier.URL + "/image", Model: "image-01", APIKey: "synthetic-local-only", AllowHTTP: true}, ImageProtocol: "minimax", Client: supplier.Client(), DownloadClient: supplier.Client()}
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
			return nil, domain.E("not_found", "original trace source project differs")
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
	return f
}

func (f *creationTraceRuntime) pump(ctx context.Context) error {
	rows, err := f.store.Pool.Query(ctx, `SELECT id FROM runtime_runs WHERE state='queued' AND data->>'modality'='image' ORDER BY created_at,id`)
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
	return nil
}

func (f *creationTraceRuntime) counts(ctx context.Context) (domain.Row, error) {
	var runs, attempts, commands, takes, assets, usage int
	err := f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM commands),(SELECT count(*) FROM takes),(SELECT count(*) FROM assets),(SELECT count(*) FROM provider_usage)`).Scan(&runs, &attempts, &commands, &takes, &assets, &usage)
	return domain.Row{"runs": runs, "attempts": attempts, "commands": commands, "takes": takes, "assets": assets, "billingUsageRows": usage, "imagePosts": f.images.Load(), "commercialProviderCalls": 0}, err
}

func TestCreationTraceBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_TRACE_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated creation trace browser fixture")
	}
	if deadline, ok := t.Deadline(); ok && time.Until(deadline) < 21*time.Minute {
		t.Fatal("fixture requires go test -timeout 30m")
	}
	for _, marker := range []string{"ready.json", "stop"} {
		if _, err := os.Stat(filepath.Join(dir, marker)); err == nil {
			t.Fatal("inspect previous lifecycle marker before restarting", marker)
		}
	}
	f := newCreationTraceRuntime(t, dir)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	origin, address := os.Getenv("ORAFO_TRACE_BROWSER_ORIGIN"), os.Getenv("ORAFO_TRACE_BROWSER_LISTEN")
	if origin == "" {
		origin = "http://127.0.0.1:5308"
	}
	if address == "" {
		address = "127.0.0.1:8908"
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
	public := os.Getenv("ORAFO_TRACE_BROWSER_API")
	if public == "" {
		public = "http://127.0.0.1:8908"
	}
	if err := productVisualBrowserWrite(dir, "ready.json", domain.Row{"api": public, "origin": origin, "listen": listener.Addr().String(), "schema": f.store.Pool.Config().ConnConfig.RuntimeParams["search_path"], "isolatedSchema": true, "execution": "original Runtime/Activities/Meter/Sink with actual asset.import proof; no Temporal or render", "commercialProviderCalls": 0}); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(filepath.Join(dir, "ready.json"))
	t.Log("isolated creation trace browser fixture ready", filepath.Join(dir, "ready.json"))
	ticker, deadline := time.NewTicker(150*time.Millisecond), time.NewTimer(20*time.Minute)
	defer ticker.Stop()
	defer deadline.Stop()
	for {
		select {
		case err := <-serveErrors:
			t.Fatal("fixture HTTP stopped", err)
		case <-deadline.C:
			t.Fatal("isolated creation trace browser fixture timed out")
		case <-ticker.C:
			if _, err := os.Stat(filepath.Join(dir, "stop")); err == nil {
				counts, err := f.counts(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if err := productVisualBrowserWrite(dir, "summary.json", counts); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err := f.pump(ctx); err != nil {
				t.Fatal("original generation failed", err)
			}
		}
	}
}

func TestCreationTraceHTTPActualCandidateAdoptionAndUsagePG(t *testing.T) {
	if os.Getenv("ORAFO_TRACE_HTTP_REAL") != "1" {
		t.Skip("requires explicit isolated creation trace PostgreSQL runtime")
	}
	dir := t.TempDir()
	f := newCreationTraceRuntime(t, dir)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	setup := request(f.api, "POST", "/api/v1/auth/setup", domain.Row{"name": "来源互链独立HTTP验收", "password": "trace-isolated-http-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(session, "csrfToken")
	created := request(f.api, "POST", "/api/v1/projects", domain.Row{"name": "真实候选采用与使用追踪", "kind": "blank"}, cookie, csrf)
	asRow(t, created, 201)
	var project domain.Project
	if err := json.Unmarshal(created.Body.Bytes(), &project); err != nil {
		t.Fatal(err)
	}
	p := data.Principal{UserID: domain.String(domain.DecodeRow(session["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), Role: "owner"}
	hf := assetSearchHTTPFixture{api: f.api, store: f.store, cookie: cookie, csrf: csrf, actor: p, project: project}
	entity, runID := domain.ID(), domain.ID()
	graphicHTTPPostCommand(t, hf, graphicHTTPCommand(hf, "entity.create", domain.Row{"id": entity, "type": "design", "title": "真实原件候选", "content": "隔离技术验收"}, map[string]int64{entity: 0}, []string{entity}, nil))
	w := request(f.api, "POST", "/api/v1/runtime/runs", domain.Row{"id": runID, "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": entity, "goal": "TRACE_PRIVATE_GOAL_NOT_A_PUBLIC_RESULT 创建合成图片", "modality": "image", "mode": "delegate", "size": "1024x1024", "budget": domain.Row{"maxSteps": 1, "maxImages": 1}}, cookie, csrf)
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
	if len(snap.Takes) != 1 || f.images.Load() != 1 {
		t.Fatal("original Sink did not persist one actual candidate")
	}
	take := snap.Takes[0]
	if take["selected"] != false || domain.String(take, "status") != "candidate" {
		t.Fatal("generation automatically adopted", take)
	}
	takeID, assetID := domain.String(take, "id"), domain.String(take, "assetId")
	assetBytes := request(f.api, "GET", "/api/v1/assets/"+assetID+"/file", nil, cookie, "")
	if assetBytes.Code != 200 || !bytes.Equal(assetBytes.Body.Bytes(), f.png) {
		t.Fatal("original candidate bytes differ from the actual supplier")
	}
	traceURL := "/api/v1/runtime/runs/" + runID + "/trace?projectId=" + project.ID + "&branchId=" + project.BranchID
	readTrace := func() domain.Row {
		w := request(f.api, "GET", traceURL, nil, cookie, "")
		trace := asRow(t, w, 200)
		if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
			t.Fatal("private trace is cacheable")
		}
		if strings.Contains(w.Body.String(), "TRACE_PRIVATE_GOAL_NOT_A_PUBLIC_RESULT") || strings.Contains(w.Body.String(), "storage_key") || strings.Contains(w.Body.String(), "storageKey") {
			t.Fatal("trace copied private prompt or physical storage authority")
		}
		identity := domain.DecodeRow(trace["identity"])
		for key, want := range map[string]string{"workspaceId": p.WorkspaceID, "actorId": p.UserID, "projectId": project.ID, "branchId": project.BranchID, "runId": runID} {
			if domain.String(identity, key) != want {
				t.Fatal("trace identity differs", key)
			}
		}
		return trace
	}
	initial := readTrace()
	outputs := initial["outputs"].([]any)
	if len(outputs) != 1 {
		t.Fatal("trace lacks actual registered output", initial)
	}
	output := domain.DecodeRow(outputs[0])
	if domain.String(output, "takeId") != takeID || domain.String(output, "assetId") != assetID || domain.String(output, "entityId") != entity || output["selected"] != false || domain.String(output, "sha256") != fmt.Sprintf("%x", sha256.Sum256(f.png)) {
		t.Fatal("trace output differs from the actual candidate", output)
	}
	if _, ok := output["adoption"]; ok || len(output["usages"].([]any)) != 0 {
		t.Fatal("unadopted unused candidate was relabeled", output)
	}
	registration := domain.DecodeRow(output["registration"])
	var registeredType string
	if err := f.store.Pool.QueryRow(ctx, `SELECT type FROM commands WHERE id=$1`, domain.String(registration, "commandId")).Scan(&registeredType); err != nil || registeredType != "asset.import" || !domain.ValidID(domain.String(registration, "commandId")) || domain.Number(registration, "eventId") < 1 {
		t.Fatal("trace did not reference the real import command/event", err, registration)
	}
	var entityRevision int64
	for _, row := range snap.Entities {
		if domain.String(row, "id") == entity {
			entityRevision = int64(domain.Number(row, "revision"))
		}
	}
	adopt := graphicHTTPCommand(hf, "take.select", domain.Row{"id": takeID}, map[string]int64{takeID: int64(domain.Number(take, "revision")), entity: entityRevision}, []string{entity}, nil)
	graphicHTTPPostCommand(t, hf, adopt)
	planHTTPAsset(t, hf, domain.Asset{ID: assetID})
	before, err := f.counts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	beforeSnapshot := asRow(t, request(f.api, "GET", "/api/v1/projects/"+project.ID+"?branchId="+project.BranchID, nil, cookie, ""), 200)
	final := readTrace()
	for i := 0; i < 3; i++ {
		if !reflect.DeepEqual(final, readTrace()) {
			t.Fatal("read-only trace changed without a source mutation")
		}
	}
	output = domain.DecodeRow(final["outputs"].([]any)[0])
	if output["selected"] != true || domain.String(domain.DecodeRow(output["adoption"]), "commandId") != adopt.CommandID {
		t.Fatal("explicit adoption was not traced to its original command", output)
	}
	usages := output["usages"].([]any)
	if len(usages) != 1 {
		t.Fatal("trace did not expose the actual original usage", output)
	}
	clip := domain.DecodeRow(beforeSnapshot["clips"].([]any)[0])
	usage := domain.DecodeRow(usages[0])
	for key, want := range map[string]string{"usageId": domain.String(clip, "id"), "targetEntityId": entity, "takeId": takeID, "trackId": domain.String(clip, "trackId")} {
		if domain.String(usage, key) != want {
			t.Fatal("usage identity differs", key, usage)
		}
	}
	for _, key := range []string{"revision", "startTick", "sourceInTick", "durationTick", "timebase", "sourceTimebase"} {
		if usage[key] != clip[key] {
			t.Fatal("usage timeline/source interval differs", key)
		}
	}
	if _, ok := final["nodeConversation"]; ok {
		t.Fatal("direct image request was assigned a fabricated conversation")
	}
	if _, ok := final["production"]; ok {
		t.Fatal("direct image request was assigned a fabricated Production")
	}
	asRow(t, request(f.api, "GET", traceURL, nil, nil, ""), 401)
	after, err := f.counts(ctx)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("trace caused a creative mutation or supplier dispatch", err, before, after)
	}
	if !reflect.DeepEqual(beforeSnapshot, asRow(t, request(f.api, "GET", "/api/v1/projects/"+project.ID+"?branchId="+project.BranchID, nil, cookie, ""), 200)) {
		t.Fatal("trace changed the original project")
	}
	if out := os.Getenv("ORAFO_TRACE_HTTP_EVIDENCE"); out != "" {
		if err := os.MkdirAll(out, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, "original-candidate.png"), assetBytes.Body.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		for name, value := range map[string]any{"trace-before-adoption.json": initial, "trace-after-usage.json": final, "read-only-counts.json": domain.Row{"before": before, "after": after}, "source-identities.json": domain.Row{"projectId": project.ID, "branchId": project.BranchID, "runId": runID, "takeId": takeID, "assetId": assetID, "adoptionCommandId": adopt.CommandID, "sha256": fmt.Sprintf("%x", sha256.Sum256(f.png)), "bytes": len(f.png)}} {
			if err := productVisualBrowserWrite(out, name, value); err != nil {
				t.Fatal(err)
			}
		}
	}
}
