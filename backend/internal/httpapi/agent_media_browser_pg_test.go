package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// Explicit opt-in real API/session/PG/Runtime/Assets fixture. Only the media
// supplier is deterministic loopback. SELFTEST=1 exercises all three real HTTP
// admissions and archived files; HOLD=1 then keeps the fixture for a browser.
// Stop requires the matching fixtureId/controlToken in the private stop.json,
// or a token-protected literal-loopback control request. Nothing touches main.
func TestAgentMediaBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_AGENT_MEDIA_BROWSER_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated agent media browser fixture")
	}
	if os.Getenv("ORAFO_AGENT_MEDIA_BROWSER_HOLD") == "1" {
		if deadline, ok := t.Deadline(); ok && time.Until(deadline) < 26*time.Minute {
			t.Fatal("long-lived fixture requires go test -timeout 30m so its own 25m deadline can run cleanup")
		}
	}
	if os.Getenv("ORAFO_TEST_DATABASE_URL") == "" {
		t.Fatal("isolated PostgreSQL URL required")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ready, stop := filepath.Join(dir, "browser-ready.json"), filepath.Join(dir, "stop.json")
	for _, file := range []string{ready, stop} {
		if _, err := os.Stat(file); err == nil {
			t.Fatal("existing fixture lifecycle marker; inspect before starting", file)
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:8898")
	if err != nil {
		t.Fatal("exclusive fixture port unavailable", err)
	}
	defer listener.Close()
	write := func(name string, value any) error {
		raw, err := json.MarshalIndent(value, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dir, name), append(raw, '\n'), 0600)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cleanupAdmin, err := pgxpool.New(ctx, os.Getenv("ORAFO_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	var schema string
	// Registered before testAPI: its cleanup drops the schema first, then this
	// final verification reports any actual residue rather than hiding DROP errors.
	t.Cleanup(func() {
		defer cleanupAdmin.Close()
		var exists bool
		err := cleanupAdmin.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM pg_namespace WHERE nspname=$1)`, schema).Scan(&exists)
		_ = write("cleanup.json", domain.Row{"schema": schema, "remaining": exists, "checked": err == nil})
		if err != nil || exists {
			t.Errorf("owned fixture schema cleanup failed: exists=%v err=%v", exists, err)
		}
	})
	api, store := testAPI(t)
	schema = store.Pool.Config().ConnConfig.RuntimeParams["search_path"]
	pngData, wavData, mp4Data := agentMediaBrowserFiles(t, dir)
	var imagePosts, speechPosts, videoPosts, gets atomic.Int32
	var nextImageUnknown, nextSpeechPending atomic.Bool
	var pending sync.Map
	var developerGranted atomic.Bool
	developerGranted.Store(true)
	var wiresMu sync.Mutex
	wires := []domain.Row{}
	record := func(modality, method, path string, n int32) {
		wiresMu.Lock()
		defer wiresMu.Unlock()
		wires = append(wires, domain.Row{"modality": modality, "method": method, "path": path, "ordinal": n, "supplier": "test-local-fixture"})
		if err := write("wire-events.json", wires); err != nil {
			t.Error(err)
		}
	}
	var supplier *httptest.Server
	supplier = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				http.Error(w, "invalid local media request", 400)
				return
			}
			switch r.URL.Path {
			case "/image":
				n := imagePosts.Add(1)
				record("image", r.Method, r.URL.Path, n)
				if nextImageUnknown.Swap(false) {
					c, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					c.Close()
					return
				}
				json.NewEncoder(w).Encode(domain.Row{"id": fmt.Sprintf("test-local-image-%d", n), "data": domain.Row{"image_base64": []string{base64.StdEncoding.EncodeToString(pngData)}}, "base_resp": domain.Row{"status_code": 0}})
			case "/speech/api/v1/services/aigc/multimodal-generation/generation":
				n := speechPosts.Add(1)
				record("speech", r.Method, r.URL.Path, n)
				input, _ := body["input"].(map[string]any)
				if strings.TrimSpace(domain.String(input, "text")) == "" {
					http.Error(w, "actual spoken text missing", 400)
					return
				}
				path := fmt.Sprintf("/fixture/audio/%d.wav", n)
				if nextSpeechPending.Swap(false) {
					pending.Store(path, true)
				}
				json.NewEncoder(w).Encode(domain.Row{"request_id": fmt.Sprintf("test-local-speech-%d", n), "output": domain.Row{"audio": domain.Row{"url": supplier.URL + path}}})
			case "/v2/video_generation":
				n := videoPosts.Add(1)
				record("video", r.Method, r.URL.Path, n)
				json.NewEncoder(w).Encode(domain.Row{"task_id": fmt.Sprintf("test-local-video-%d", n)})
			default:
				http.Error(w, "unregistered local media route", 400)
			}
			return
		}
		if r.Method != "GET" {
			http.Error(w, "method unavailable", 405)
			return
		}
		gets.Add(1)
		switch {
		case strings.HasPrefix(r.URL.Path, "/v2/query/"):
			id := r.URL.Query().Get("task_id")
			if id == "" {
				id = fmt.Sprintf("test-local-video-%d", videoPosts.Load())
			}
			json.NewEncoder(w).Encode(domain.Row{"task": domain.Row{"id": id, "status": "succeeded", "content": domain.Row{"url": supplier.URL + "/fixture/video/original.mp4"}, "usage": domain.Row{"output_seconds": 4}}})
		case strings.HasPrefix(r.URL.Path, "/fixture/audio/"):
			if _, blocked := pending.Load(r.URL.Path); blocked {
				http.Error(w, "original ticket not readable yet", 503)
				return
			}
			w.Header().Set("Content-Type", "audio/wav")
			w.Write(wavData)
		case r.URL.Path == "/fixture/video/original.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			w.Write(mp4Data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer supplier.Close()
	g := &gateway.Gateway{Image: gateway.Channel{Endpoint: supplier.URL + "/image", Model: "image-01", APIKey: "test-local-only", AllowHTTP: true}, ImageProtocol: "minimax", Speech: gateway.Channel{Endpoint: supplier.URL + "/speech", Model: "qwen3-tts-flash", APIKey: "test-local-only", AllowHTTP: true}, SpeechProtocol: "dashscope", SpeechVoice: "Cherry", Video: gateway.Channel{Endpoint: supplier.URL, Model: "MiniMax-H3", APIKey: "test-local-only", AllowHTTP: true}, VideoProtocol: "minimax", Client: supplier.Client(), DownloadClient: supplier.Client(), PollInterval: time.Millisecond}
	svc := harness.NewService(store.Pool, nil, g)
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		p, ok := Principal(r)
		if !ok {
			return "", "", domain.E("forbidden", "login required")
		}
		return p.WorkspaceID, p.UserID, nil
	})
	authorize := func(c context.Context, ws, actor, project string) error {
		var role string
		err := store.Pool.QueryRow(c, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, ws, actor).Scan(&role)
		if err != nil || role != "owner" && role != "editor" {
			return &harness.RuntimeError{Code: "AUTH_REVOKED", Message: "isolated current author permission required"}
		}
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	svc.SetProjectAccess(authorize)
	svc.SetDramaDeveloperAuthorize(func(r *http.Request) error {
		session, ok := Session(r)
		if !ok || !session.Developer {
			return domain.E("forbidden", "current developer grant required")
		}
		return nil
	})
	loadBrief := func(c context.Context, scope harness.Scope) (domain.BriefInputSnapshot, error) {
		return store.ResolveBriefInputs(c, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, scope.ProjectID, scope.BranchID, scope.ObjectIDs)
	}
	svc.SetBriefLoader(loadBrief)
	loadAsset := func(c context.Context, scope harness.Scope, id string) ([]byte, error) {
		file, err := api.Assets.Resolve(c, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID}, id)
		if err != nil {
			return nil, err
		}
		return os.ReadFile(file)
	}
	svc.SetAssetLoader(loadAsset)
	activities := &harness.Activities{Repo: svc.Repo, Gateway: g, Meter: store, SpoolRoot: filepath.Join(dir, "spool"), Authorize: authorize, LoadAsset: loadAsset}
	activities.DramaDeveloperAuthorize = func(c context.Context, ws, actor, project string) error {
		if !developerGranted.Load() {
			return &harness.RuntimeError{Code: "AUTH_REVOKED", Message: "isolated current developer grant revoked"}
		}
		return authorize(c, ws, actor, project)
	}
	activities.Sink = func(c context.Context, run harness.Run, op string, file gateway.Artifact) (string, error) {
		if err := authorize(c, run.Scope.WorkspaceID, run.Scope.ActorID, run.Scope.ProjectID); err != nil {
			return "", err
		}
		principal := data.Principal{WorkspaceID: run.Scope.WorkspaceID, UserID: run.Scope.ActorID, Role: "owner"}
		_, take, err := api.Assets.RegisterOperationInBranchWithProvenance(c, principal, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), harness.ArtifactProvenance(run, file.Provenance))
		return "take:" + take.ID, err
	}
	api.Runtime, api.DomainMethods, api.Gateway = svc.Handler(), svc, g
	origin := "http://127.0.0.1:5300"
	api.AllowedOrigins[origin] = true
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "媒体制作隔离验收", "password": "agent-media-test-local-only"}, nil, "")
	session := asRow(t, setup, http.StatusCreated)
	cookies := setup.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("actual isolated session missing")
	}
	cookie := cookies[0]
	userID := domain.String(session["user"].(map[string]any), "id")
	api.developerUserIDs = map[string]bool{userID: true}
	session = asRow(t, request(api, "GET", "/api/v1/auth/session", nil, cookie, ""), 200)
	csrf := domain.String(session, "csrfToken")
	call := func(method, path string, body any, want int, out any) {
		t.Helper()
		response := request(api, method, path, body, cookie, csrf)
		if response.Code != want {
			t.Fatalf("real fixture %s %s: %d %s", method, path, response.Code, response.Body.String())
		}
		if out != nil {
			if err := json.Unmarshal(response.Body.Bytes(), out); err != nil {
				t.Fatal(err)
			}
		}
	}
	var project domain.Project
	call("POST", "/api/v1/projects", domain.Row{"name": "实际媒体候选隔离测试", "kind": "blank", "description": "test-local fixture，非真实供应商内容质量验收"}, 201, &project)
	principal := data.Principal{WorkspaceID: domain.String(session["workspace"].(map[string]any), "id"), UserID: userID, Role: "owner"}
	targets := map[string]string{}
	for _, c := range []struct{ persona, modality, title string }{{"art", "image", "图片制作测试对象"}, {"voice_director", "speech", "配音制作测试对象"}, {"shot_execution", "video", "视频制作测试对象"}} {
		target := domain.ID()
		targets[c.persona] = target
		payload, _ := json.Marshal(domain.Row{"id": target, "type": "note", "title": c.title, "content": "测试原件：清晨灯塔旁的海岸，木门前一盏暖灯。此资料并不授权新费用或自动采用。"})
		if _, err := store.Execute(ctx, principal, domain.Command{CommandID: domain.ID(), CorrelationID: domain.ID(), Type: "entity.create", SchemaVersion: 1, WorkspaceID: principal.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: userID}, Payload: payload}); err != nil {
			t.Fatal(err)
		}
		persona, ok := creativeteam.PersonaByID(c.persona)
		if !ok {
			t.Fatal(c.persona)
		}
		definition := persona.Definition
		op, _ := creativeteam.MediaOperationFor(c.persona, c.modality)
		definition.OperationIDs = append(definition.OperationIDs, op)
		definition.Limits = creativeteam.HardLimits()
		definition.MediaLimits = &creativeteam.MediaLimits{MaxDurationSeconds: 60}
		switch c.modality {
		case "image":
			definition.MediaLimits.MaxImages = 1
		case "speech":
			definition.MediaLimits.MaxSpeechCharacters = 600
		case "video":
			definition.MediaLimits.MaxVideoSeconds = 6
		}
		definition.ProfessionalPrompt += "\n此修订仅作test-local媒体链验证，结果仍须人工审阅，不自动采用。"
		var saved creativeteam.CommandReceipt
		body, _ := json.Marshal(definition)
		call("POST", "/api/v1/developer/creative-team/documents", creativeteam.SaveInput{CommandID: domain.ID(), Kind: creativeteam.DefinitionKind, Key: c.persona, Document: body}, 200, &saved)
		for _, action := range []string{"validate", "stage", "activate"} {
			var result creativeteam.CommandReceipt
			call("POST", "/api/v1/developer/creative-team/documents/definition/"+c.persona+"/actions", creativeteam.ActionInput{CommandID: domain.ID(), Action: action, Revision: saved.Ref.Revision, Digest: saved.Ref.Digest}, 200, &result)
			if action == "activate" && !result.Enabled {
				t.Fatal("real media definition not active", c.persona)
			}
		}
	}
	fixtureID, controlToken := domain.ID(), domain.ID()
	revoked := New(store, api.Assets)
	revoked.Runtime, revoked.DomainMethods, revoked.Gateway = svc.Handler(), svc, g
	revoked.developerUserIDs = map[string]bool{}
	revoked.AllowedOrigins[origin] = true
	var active atomic.Pointer[Server]
	active.Store(api)
	counts := func() (domain.Row, error) {
		var prepares, runs, attempts, takes, selected, holds, inflight int64
		err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_agent_prepares WHERE request->>'kind'='agent_media/v1'),(SELECT count(*) FROM runtime_runs WHERE data ? 'agentMedia'),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM takes),(SELECT count(*) FROM takes WHERE selected),(SELECT count(*) FROM billing_holds),(SELECT count(*) FROM billing_inflight)`).Scan(&prepares, &runs, &attempts, &takes, &selected, &holds, &inflight)
		return domain.Row{"prepares": prepares, "runs": runs, "attempts": attempts, "takes": takes, "selected": selected, "holds": holds, "inflight": inflight, "imagePosts": imagePosts.Load(), "speechPosts": speechPosts.Load(), "videoPosts": videoPosts.Load(), "gets": gets.Load(), "developer": developerGranted.Load(), "supplier": "test-local-fixture"}, err
	}
	stopRequested := make(chan struct{}, 1)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/__agent-media-fixture/") {
			host, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil || host != "127.0.0.1" || r.Host != "127.0.0.1:8898" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Fixture-Control")), []byte(controlToken)) != 1 {
				http.Error(w, "fixture control denied", 403)
				return
			}
			if r.URL.Path != "/__agent-media-fixture/state" && r.Method != "POST" {
				http.Error(w, "POST required", 405)
				return
			}
			switch r.URL.Path {
			case "/__agent-media-fixture/state":
				if r.Method != "GET" {
					http.Error(w, "GET required", 405)
					return
				}
			case "/__agent-media-fixture/revoke":
				developerGranted.Store(false)
				active.Store(revoked)
			case "/__agent-media-fixture/restore":
				developerGranted.Store(true)
				active.Store(api)
			case "/__agent-media-fixture/unknown-next-image":
				nextImageUnknown.Store(true)
			case "/__agent-media-fixture/pending-next-speech":
				nextSpeechPending.Store(true)
			case "/__agent-media-fixture/retrieve-ready":
				pending.Range(func(key, value any) bool { pending.Delete(key); return true })
			case "/__agent-media-fixture/stop":
				select {
				case stopRequested <- struct{}{}:
				default:
				}
			default:
				http.NotFound(w, r)
				return
			}
			value, err := counts()
			if err != nil {
				http.Error(w, "isolated state unavailable", 500)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(value)
			return
		}
		active.Load().ServeHTTP(w, r)
	})
	server := &http.Server{Handler: handler}
	go server.Serve(listener)
	defer server.Close()
	workerErrors := make(chan error, 1)
	var wg sync.WaitGroup
	wg.Add(1)
	defer func() { cancel(); wg.Wait() }()
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(80 * time.Millisecond)
		defer ticker.Stop()
		fail := func(err error) {
			select {
			case workerErrors <- err:
			default:
			}
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			rows, err := store.Pool.Query(ctx, `SELECT id FROM runtime_runs WHERE data ? 'agentMedia' AND state NOT IN ('succeeded','failed','cancelled') ORDER BY created_at,id`)
			if err != nil {
				if ctx.Err() == nil {
					fail(err)
				}
				return
			}
			ids := []string{}
			for rows.Next() {
				var id string
				if err = rows.Scan(&id); err != nil {
					break
				}
				ids = append(ids, id)
			}
			rows.Close()
			if err != nil {
				fail(err)
				return
			}
			for _, id := range ids {
				run, err := activities.Repo.ApplyInputs(ctx, id)
				if err != nil {
					fail(err)
					return
				}
				if run.State != harness.Queued && run.State != harness.Running {
					continue
				}
				if run.AgentMedia == nil {
					fail(fmt.Errorf("durable media binding lost"))
					return
				}
				if run.State == harness.Queued {
					if _, err = activities.Repo.Transition(ctx, id, harness.Running, ""); err != nil {
						fail(err)
						return
					}
				}
				result, err := activities.ExecuteStep(ctx, harness.StepInput{RunID: id, Step: 1})
				if err != nil {
					fail(err)
					return
				}
				state := harness.WaitingInput
				switch result.Outcome {
				case "completed":
					state = harness.Succeeded
				case "failed":
					state = harness.Failed
				case "requires_input", "unknown_outcome", "blocked", "requires_approval":
				default:
					fail(fmt.Errorf("unexpected actual media result: %s %s", result.Outcome, result.Reason))
					return
				}
				if _, err = activities.Repo.Transition(ctx, id, state, result.Reason); err != nil {
					fail(err)
					return
				}
			}
		}
	}()
	if os.Getenv("ORAFO_AGENT_MEDIA_BROWSER_SELFTEST") == "1" {
		proof := []domain.Row{}
		for _, c := range []struct {
			persona, modality string
			bytes             []byte
		}{{"art", "image", pngData}, {"voice_director", "speech", wavData}, {"shot_execution", "video", mp4Data}} {
			in := harness.AgentMediaPrepareRequestV1{SchemaVersion: 1, Kind: harness.AgentMediaKindV1, CommandID: domain.ID(), RunID: domain.ID(), PersonaID: c.persona, ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: targets[c.persona], ExpectedRevision: 1, Modality: c.modality, Goal: "测试本地媒体候选，不采用"}
			switch c.modality {
			case "image":
				in.Size = "1024x1024"
			case "speech":
				in.Speech = &gateway.SpeechInput{Text: "这是可听的本地链路测试。", Voice: "Cherry", Language: "Chinese"}
			case "video":
				in.Video = &gateway.VideoInput{DurationSeconds: 4, Resolution: "768P", Ratio: "16:9"}
			}
			var prep struct {
				InputDigest string `json:"inputDigest"`
				QuoteDigest string `json:"quoteDigest"`
			}
			call("POST", "/api/v1/runtime/developer-agent-media/v1/prepare", in, 201, &prep)
			call("POST", "/api/v1/runtime/developer-agent-media/v1/admit?projectId="+project.ID+"&branchId="+project.BranchID, harness.AgentMediaAdmitRequestV1{PrepareCommandID: in.CommandID, InputDigest: prep.InputDigest, QuoteDigest: prep.QuoteDigest}, 202, nil)
			deadline := time.Now().Add(30 * time.Second)
			for {
				run, err := activities.Repo.Get(ctx, in.RunID)
				if err != nil {
					t.Fatal(err)
				}
				if run.State == harness.Succeeded {
					break
				}
				if run.State == harness.Failed || run.State == harness.WaitingInput {
					t.Fatal("selftest actual media did not complete", run.State, run.Reason)
				}
				if time.Now().After(deadline) {
					t.Fatal("media selftest timed out")
				}
				select {
				case err := <-workerErrors:
					t.Fatal(err)
				case <-time.After(50 * time.Millisecond):
				}
			}
			var result struct {
				Files []harness.AgentMediaFileV1 `json:"files"`
			}
			call("GET", "/api/v1/runtime/developer-agent-media/v1/runs/"+in.RunID+"?projectId="+project.ID+"&branchId="+project.BranchID, nil, 200, &result)
			if len(result.Files) != 1 || result.Files[0].SHA256 != fmt.Sprintf("%x", sha256.Sum256(c.bytes)) {
				t.Fatal("selftest archived original file metadata missing", c.modality)
			}
			response := request(api, "GET", result.Files[0].URL, nil, cookie, "")
			if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), c.bytes) {
				t.Fatal("actual authenticated original file route failed", response.Code)
			}
			proof = append(proof, domain.Row{"modality": c.modality, "runId": in.RunID, "inputDigest": prep.InputDigest, "file": result.Files[0], "actualFileRoute": true})
		}
		baseline, err := counts()
		if err != nil {
			t.Fatal(err)
		}
		if err := write("selftest.json", domain.Row{"passed": true, "baseline": baseline, "files": proof, "commercialRequests": 0}); err != nil {
			t.Fatal(err)
		}
		if os.Getenv("ORAFO_AGENT_MEDIA_BROWSER_HOLD") != "1" {
			return
		}
	}
	baseline, err := counts()
	if err != nil {
		t.Fatal(err)
	}
	info := domain.Row{"api": "http://127.0.0.1:8898", "webOrigin": origin, "fixtureId": fixtureID, "controlToken": controlToken, "controlBase": "/__agent-media-fixture", "schema": schema, "supplier": "test-local-fixture", "commercialRequests": 0, "session": session, "csrfToken": csrf, "cookie": domain.Row{"name": cookie.Name, "value": cookie.Value, "domain": "127.0.0.1", "path": "/", "httpOnly": true, "sameSite": "Lax"}, "projectId": project.ID, "branchId": project.BranchID, "targetObjectId": targets["art"], "targets": targets, "personas": []string{"art", "voice_director", "shot_execution"}, "baseline": baseline, "fixtureSeconds": 4}
	if err := write("fixture.json", info); err != nil {
		t.Fatal(err)
	}
	if err := write("browser-ready.json", info); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(ready)
	t.Log("isolated media browser fixture ready; private evidence file written")
	deadline := time.NewTimer(25 * time.Minute)
	defer deadline.Stop()
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	finish := func() {
		value, err := counts()
		if err != nil {
			t.Fatal(err)
		}
		if err := write("final-counts.json", value); err != nil {
			t.Fatal(err)
		}
	}
	for {
		select {
		case err := <-workerErrors:
			_ = write("worker-error.json", domain.Row{"error": err.Error()})
			t.Fatal(err)
		case <-deadline.C:
			t.Fatal("isolated media fixture timed out")
		case <-stopRequested:
			finish()
			return
		case <-ticker.C:
			raw, err := os.ReadFile(stop)
			if err == nil {
				var value struct {
					FixtureID    string `json:"fixtureId"`
					ControlToken string `json:"controlToken"`
				}
				if json.Unmarshal(raw, &value) == nil && value.FixtureID == fixtureID && subtle.ConstantTimeCompare([]byte(value.ControlToken), []byte(controlToken)) == 1 {
					finish()
					return
				}
			}
		}
	}
}

func agentMediaBrowserFiles(t *testing.T, dir string) ([]byte, []byte, []byte) {
	t.Helper()
	pixels := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			pixels.SetRGBA(x, y, color.RGBA{R: uint8(20 + x/8), G: uint8(60 + y/12), B: 140, A: 255})
		}
	}
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, pixels); err != nil {
		t.Fatal(err)
	}
	wav := make([]byte, 44+24000*4*2)
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:8], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(wav[16:20], 16)
	binary.LittleEndian.PutUint16(wav[20:22], 1)
	binary.LittleEndian.PutUint16(wav[22:24], 1)
	binary.LittleEndian.PutUint32(wav[24:28], 24000)
	binary.LittleEndian.PutUint32(wav[28:32], 48000)
	binary.LittleEndian.PutUint16(wav[32:34], 2)
	binary.LittleEndian.PutUint16(wav[34:36], 16)
	copy(wav[36:], "data")
	binary.LittleEndian.PutUint32(wav[40:44], uint32(len(wav)-44))
	for i := 0; i < 24000*4; i++ {
		binary.LittleEndian.PutUint16(wav[44+i*2:], uint16(int16(6000*math.Sin(2*math.Pi*440*float64(i)/24000))))
	}
	video := filepath.Join(dir, "test-local-original.mp4")
	cmd := exec.Command("ffmpeg", "-nostdin", "-hide_banner", "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=0x287c6d:s=320x180:r=10:d=4", "-f", "lavfi", "-i", "sine=frequency=660:sample_rate=24000:duration=4", "-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p", "-c:a", "aac", "-t", "4", "-movflags", "+faststart", video)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("required local media fixture encode: %v %s", err, output)
	}
	mp4, err := os.ReadFile(video)
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range map[string][]byte{"test-local-original.png": imageBytes.Bytes(), "test-local-original.wav": wav} {
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{filepath.Join(dir, "test-local-original.wav"), video} {
		cmd := exec.Command("ffmpeg", "-nostdin", "-hide_banner", "-v", "error", "-i", file, "-f", "null", "-")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("required full local fixture decode: %v %s", err, output)
		}
	}
	return imageBytes.Bytes(), wav, mp4
}
