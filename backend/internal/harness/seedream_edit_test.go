package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func seedreamHarnessPNG(t *testing.T, w, h int, kind string) []byte {
	t.Helper()
	im := image.NewNRGBA64(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			v := color.NRGBA64{R: 1234, G: 23456, B: 45678, A: 65535}
			if kind == "mask" {
				v = color.NRGBA64{A: 65535}
				if x >= w/4 && x < w/2 && y >= h/4 && y < h/2 {
					v = color.NRGBA64{R: 65535, G: 65535, B: 65535, A: 65535}
				}
			}
			if kind == "raw" {
				v = color.NRGBA64{R: 60001, G: 333, B: 1001, A: 65535}
			}
			im.SetNRGBA64(x, y, v)
		}
	}
	var b bytes.Buffer
	if e := png.Encode(&b, im); e != nil {
		t.Fatal(e)
	}
	return b.Bytes()
}
func seedreamProtectedFixture(t *testing.T, url string, dimension ...int) (*Service, *data.Store, data.Principal, Scope, ProtectedImageRunRequest, map[string][]byte) {
	t.Helper()
	ctx := context.Background()
	a, s, p, project, create := productionFixture(t)
	target := create("真实导入原图的局部编辑测试")
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID}
	storage := &assets.Service{Store: s, Root: t.TempDir()}
	side := 1024
	if len(dimension) > 0 {
		side = dimension[0]
	}
	sourceBytes := seedreamHarnessPNG(t, side, side, "source")
	maskBytes := seedreamHarnessPNG(t, side, side, "mask")
	original, take, e := storage.RegisterOperationInBranch(ctx, p, project.ID, project.BranchID, target, domain.ID(), "synthetic-original.png", "image/png", bytes.NewReader(sourceBytes))
	if e != nil {
		t.Fatal(e)
	}
	mask, e := storage.RegisterAuxiliaryInBranch(ctx, p, project.ID, project.BranchID, original.ID, domain.ID(), "synthetic-mask.png", bytes.NewReader(maskBytes))
	if e != nil {
		t.Fatal(e)
	}
	svc := NewService(s.Pool, nil, &gateway.Gateway{ImageEditProtocol: gateway.SeedreamEditProtocol, ImageEditModel: gateway.SeedreamEditModel, ImageEditAPIKey: "synthetic-edit-key", ImageEditEndpoint: url, ImageEditAllowHTTP: true})
	svc.Repo = a.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetStoryOutlineReauthenticate(func(*http.Request, bool) (string, string, error) { return p.WorkspaceID, p.UserID, nil })
	svc.SetProjectAccess(func(c context.Context, ws, actor, proj string) error {
		return s.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, proj)
	})
	svc.SetAssetLoader(func(c context.Context, sc Scope, id string) ([]byte, error) {
		if sc.WorkspaceID != scope.WorkspaceID || sc.ProjectID != scope.ProjectID || sc.ActorID != scope.ActorID {
			return nil, errors.New("outside authorized scope")
		}
		path, e := storage.Resolve(c, p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(path)
	})
	in := ProtectedImageRunRequest{AdmissionVersion: 1, ID: domain.ID(), SessionID: domain.ID(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, Goal: "只修这个细节，保留背景 <>&\n😀", Modality: "image", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 500, MaxDurationSeconds: 900}, Size: fmt.Sprintf("%dx%d", side, side), ImageEdit: ImageEditRequest{SourceAssetID: original.ID, SourceTakeID: take.ID, MaskAssetID: mask.ID}}
	return svc, s, p, scope, in, map[string][]byte{original.ID: sourceBytes, mask.ID: maskBytes}
}

func TestSeedreamProtectedHTTPOriginalPlanAndPGRecoveryRawPixels(t *testing.T) {
	ctx := context.Background()
	var providerCalls atomic.Int32
	rawPNG := seedreamHarnessPNG(t, 1024, 1024, "raw")
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		json.NewEncoder(w).Encode(domain.Row{"model": gateway.SeedreamEditModel, "data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(rawPNG)}}, "usage": domain.Row{"output_tokens": 4096, "total_tokens": 4096, "generated_images": 1, "input_images": 1}})
	}))
	defer provider.Close()
	svc, s, p, scope, in, files := seedreamProtectedFixture(t, provider.URL)
	handler := svc.Handler()
	posts := 0
	reply := make(chan []byte, 1)
	httpserver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == "/runs" {
			posts++
			rr := httptest.NewRecorder()
			handler.ServeHTTP(rr, r)
			if rr.Code != 202 {
				t.Errorf("admit %d %s", rr.Code, rr.Body.String())
			}
			reply <- rr.Body.Bytes()
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			conn.Close()
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer httpserver.Close()
	response, e := httpserver.Client().Post(httpserver.URL+"/runs", "application/json", bytes.NewReader(marshal(in)))
	if e == nil {
		response.Body.Close()
		t.Fatal("expected lost response")
	}
	original := <-reply
	var post ProtectedImageRunResponse
	if json.Unmarshal(original, &post) != nil || post.Admission.State != "accepted" {
		t.Fatal(string(original))
	}
	response, e = httpserver.Client().Get(httpserver.URL + "/projects/" + scope.ProjectID + "/branches/" + scope.BranchID + "/run-admissions/" + in.ID)
	if e != nil {
		t.Fatal(e)
	}
	got, _ := io.ReadAll(response.Body)
	response.Body.Close()
	var admission RunAdmission
	if response.StatusCode != 200 || json.Unmarshal(got, &admission) != nil || !reflect.DeepEqual(admission, post.Admission) || posts != 1 || admission.FrozenImageEdit.ProviderPlan == nil {
		t.Fatal("original GET or plan changed")
	}
	protectedWire(t, "seedream-run-request", in)
	protectedWire(t, "seedream-post202", post)
	protectedWire(t, "seedream-get-accepted", admission)
	a := &Activities{Repo: svc.Repo, Gateway: svc.Gateway, SpoolRoot: t.TempDir(), Authorize: func(c context.Context, ws, actor, project string) error {
		return s.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}, LoadAsset: svc.loadAsset}
	if _, e = svc.Repo.Transition(ctx, in.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	svc.Gateway.ImageEditEndpoint = provider.URL + "/different-route"
	blocked, e := a.ExecuteStep(ctx, StepInput{RunID: in.ID, Step: 1})
	if e != nil || blocked.Outcome != "requires_input" || !strings.Contains(blocked.Reason, "CONFIGURATION_CHANGED") || providerCalls.Load() != 0 {
		t.Fatal(blocked, e)
	}
	var attempts int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, in.ID).Scan(&attempts); e != nil || attempts != 0 {
		t.Fatal(attempts, e)
	}
	svc.Gateway.ImageEditEndpoint = provider.URL
	a.Sink = func(context.Context, Run, string, gateway.Artifact) (string, error) {
		return "", errors.New("synthetic sink interrupted")
	}
	first, e := a.ExecuteStep(ctx, StepInput{RunID: in.ID, Step: 1})
	if e != nil || first.Outcome != "requires_input" || providerCalls.Load() != 1 {
		t.Fatal(first, e, providerCalls.Load())
	}
	op := in.ID + "-step-0001"
	spoolBefore, e := os.ReadFile(a.spoolPath(op))
	if e != nil {
		t.Fatal(e)
	}
	spool, e := a.loadSpool(op)
	if e != nil || len(spool.Artifacts) != 1 || !bytes.Equal(spool.Artifacts[0].Data, rawPNG) || spool.OutputTokens != 4096 {
		t.Fatal("provider raw/usage lost", e)
	}
	store := &assets.Service{Store: s, Root: t.TempDir()}
	fresh := *a
	var saved gateway.Artifact
	var savedAsset domain.Asset
	var sinkError error
	fresh.Sink = func(c context.Context, r Run, id string, f gateway.Artifact) (string, error) {
		saved = f
		asset, take, err := store.RegisterOperationInBranchWithProvenance(c, p, r.Scope.ProjectID, r.Scope.BranchID, r.Scope.ObjectIDs[0], id, f.Name, f.MIME, bytes.NewReader(f.Data), domain.Row(f.Provenance))
		savedAsset = asset
		sinkError = err
		return "take:" + take.ID, err
	}
	// Already received output resumes original registration even if current route
	// is different; it does not start another provider request.
	svc.Gateway.ImageEditEndpoint = provider.URL + "/new-route"
	second, e := fresh.ExecuteStep(ctx, StepInput{RunID: in.ID, Step: 1})
	if e != nil || second.Outcome != "completed" || providerCalls.Load() != 1 {
		t.Fatal(second, e, sinkError)
	}
	spoolAfter, e := os.ReadFile(a.spoolPath(op))
	if e != nil || !bytes.Equal(spoolBefore, spoolAfter) {
		t.Fatal("raw spool overwritten")
	}
	if saved.Provenance["providerRawSHA256"] != imageHash(rawPNG) || saved.Provenance["compositeSHA256"] != imageHash(saved.Data) || saved.Provenance["localComposite"] != true || saved.Provenance["providerMaskSupported"] != false || imageHash(rawPNG) == imageHash(saved.Data) {
		t.Fatal("raw/composite provenance confused")
	}
	src, _, _ := image.Decode(bytes.NewReader(files[in.ImageEdit.SourceAssetID]))
	out, _, _ := image.Decode(bytes.NewReader(saved.Data))
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			if x >= 256 && x < 512 && y >= 256 && y < 512 {
				continue
			}
			sr, sg, sb, sa := src.At(x, y).RGBA()
			r, g, b, alpha := out.At(x, y).RGBA()
			if sr != r || sg != g || sb != b || sa != alpha {
				t.Fatalf("protected RGBA16 changed at %d,%d", x, y)
			}
		}
	}
	var actual int
	if e = s.Pool.QueryRow(ctx, `SELECT actual_output_tokens FROM runtime_budget WHERE operation_id=$1`, op).Scan(&actual); e != nil || actual != 4096 {
		t.Fatal("reported use discarded", actual, e)
	}
	if _, e = svc.Repo.RunAdmission(ctx, scope, in.ID); e != nil {
		t.Fatal("historical GET required current route", e)
	}
	protectedWire(t, "seedream-composite-provenance", saved.Provenance)
	protectedWire(t, "seedream-result-asset", savedAsset)
}
func TestSeedreamProtectedUnknownAndLegacyNoSilentMigration(t *testing.T) {
	for _, kind := range []string{"unknown", "legacy"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			calls := 0
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				c, _, _ := w.(http.Hijacker).Hijack()
				c.Close()
			}))
			defer provider.Close()
			svc, s, _, sc, in, _ := seedreamProtectedFixture(t, provider.URL)
			if kind == "legacy" {
				svc.Gateway = &gateway.Gateway{Image: gateway.Channel{Endpoint: provider.URL + "/generations", Model: "legacy", APIKey: "synthetic", AllowHTTP: true}}
			}
			got, e := svc.createProtectedImageRun(ctx, sc, in)
			if e != nil {
				t.Fatal(e)
			}
			if kind == "legacy" {
				svc.Gateway = &gateway.Gateway{ImageEditProtocol: gateway.SeedreamEditProtocol, ImageEditModel: gateway.SeedreamEditModel, ImageEditAPIKey: "synthetic-edit-key", ImageEditEndpoint: provider.URL, ImageEditAllowHTTP: true}
			}
			if _, e = svc.Repo.Transition(ctx, in.ID, Running, ""); e != nil {
				t.Fatal(e)
			}
			a := &Activities{Repo: svc.Repo, Gateway: svc.Gateway, SpoolRoot: t.TempDir(), Authorize: func(context.Context, string, string, string) error { return nil }, LoadAsset: svc.loadAsset}
			one, e := a.ExecuteStep(ctx, StepInput{RunID: in.ID, Step: 1})
			if e != nil {
				t.Fatal(e)
			}
			two, e := a.ExecuteStep(ctx, StepInput{RunID: in.ID, Step: 1})
			if e != nil {
				t.Fatal(e)
			}
			if kind == "unknown" {
				if calls != 1 || one.Outcome != "unknown_outcome" || two.Outcome != one.Outcome {
					t.Fatal(calls, one, two)
				}
			} else {
				if calls != 0 || one.Outcome != "requires_input" || got.Admission.FrozenImageEdit.ProviderPlan != nil {
					t.Fatal("old run migrated", calls, one)
				}
				var n int
				s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, in.ID).Scan(&n)
				if n != 0 {
					t.Fatal("old run gained attempt")
				}
			}
		})
	}
}

func TestSeedreamProtectedSmallSourceDurableRejectAndTemporaryConfigNotRejected(t *testing.T) {
	ctx := context.Background()
	svc, s, _, sc, in, _ := seedreamProtectedFixture(t, "http://127.0.0.1:1/edit", 64)
	post := httptest.NewRecorder()
	q := httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(in)))
	svc.Handler().ServeHTTP(post, q)
	if post.Code != 409 || !strings.Contains(post.Body.String(), "IMAGE_EDIT_SIZE_UNSUPPORTED") {
		t.Fatal(post.Code, post.Body.String())
	}
	original, e := svc.Repo.RunAdmission(ctx, sc, in.ID)
	if e != nil || original.State != "rejected" || original.Code != "IMAGE_EDIT_INVALID" {
		t.Fatal(original, e)
	}
	protectedWire(t, "seedream-small-source-rejected", original)
	var n int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, in.ID).Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	svc.Gateway.ImageEditAPIKey = ""
	in.ID = domain.ID()
	if _, e = svc.createProtectedImageRun(ctx, sc, in); e == nil {
		t.Fatal("incomplete configuration accepted")
	}
	absent, e := svc.Repo.RunAdmission(ctx, sc, in.ID)
	if e != nil || absent.State != "not_found" {
		t.Fatal("temporary configuration permanently rejected", absent, e)
	}
}
func TestSeedreamProtectedConcurrentIdentityOneRunAndPlan(t *testing.T) {
	ctx := context.Background()
	svc, s, _, sc, in, _ := seedreamProtectedFixture(t, "http://127.0.0.1:1/edit")
	var wg sync.WaitGroup
	results := make([]ProtectedImageRunResponse, 4)
	errs := make([]error, 4)
	for i := range results {
		wg.Add(1)
		go func(i int) { defer wg.Done(); results[i], errs[i] = svc.createProtectedImageRun(ctx, sc, in) }(i)
	}
	wg.Wait()
	for i := range results {
		if errs[i] != nil || results[i].Admission.State != "accepted" || !reflect.DeepEqual(results[0], results[i]) {
			t.Fatal(i, errs[i])
		}
	}
	var n int
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, in.ID).Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_outbox WHERE run_id=$1`, in.ID).Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
}
func TestSeedreamProtectedWrongDimensionHeldOriginalRawWithoutRetry(t *testing.T) {
	ctx := context.Background()
	calls := 0
	raw := seedreamHarnessPNG(t, 640, 480, "raw")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		json.NewEncoder(w).Encode(domain.Row{"data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(raw)}}})
	}))
	defer server.Close()
	svc, s, _, sc, in, _ := seedreamProtectedFixture(t, server.URL)
	if _, e := svc.createProtectedImageRun(ctx, sc, in); e != nil {
		t.Fatal(e)
	}
	if _, e := svc.Repo.Transition(ctx, in.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	sinks := 0
	a := &Activities{Repo: svc.Repo, Gateway: svc.Gateway, SpoolRoot: t.TempDir(), Authorize: func(context.Context, string, string, string) error { return nil }, LoadAsset: svc.loadAsset, Sink: func(context.Context, Run, string, gateway.Artifact) (string, error) { sinks++; return "", nil }}
	for i := 0; i < 2; i++ {
		got, e := a.ExecuteStep(ctx, StepInput{RunID: in.ID, Step: 1})
		if e != nil || got.Outcome != "requires_input" || !strings.Contains(got.Reason, "EDIT_OUTPUT_HELD") {
			t.Fatal(got, e)
		}
	}
	if calls != 1 || sinks != 0 {
		t.Fatal("held output posted/registered again", calls, sinks)
	}
	spool, e := a.loadSpool(in.ID + "-step-0001")
	if e != nil || len(spool.Artifacts) != 1 || !bytes.Equal(raw, spool.Artifacts[0].Data) {
		t.Fatal("raw returned image lost", e)
	}
	var n int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, in.ID).Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
}

func TestSeedreamProtectedIsolatedGoalIgnoresUnconsumedMemoryAndKeepsDedicatedPin(t *testing.T) {
	ctx := context.Background()
	var calls atomic.Int32
	raw := seedreamHarnessPNG(t, 1024, 1024, "raw")
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var payload map[string]any
		if json.NewDecoder(r.Body).Decode(&payload) != nil {
			t.Error("bad JSON")
		}
		prompt, _ := payload["prompt"].(string)
		if strings.Contains(prompt, "PRIVATE MEMORY") {
			t.Error("unconsumed memory reached image provider")
		}
		json.NewEncoder(w).Encode(domain.Row{"data": []domain.Row{{"b64_json": base64.StdEncoding.EncodeToString(raw)}}})
	}))
	defer provider.Close()
	svc, s, _, scope, in, _ := seedreamProtectedFixture(t, provider.URL)
	bad := map[string]any{}
	_ = json.Unmarshal(marshal(in), &bad)
	bad["skillRef"] = "unrelated-method@1.0.0"
	rr := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rr, httptest.NewRequest("POST", "/runs", bytes.NewReader(marshal(bad))))
	if rr.Code != 400 {
		t.Fatal("additional skill accepted", rr.Code, rr.Body.String())
	}
	before, e := svc.Repo.RunAdmission(ctx, scope, in.ID)
	if e != nil || before.State != "not_found" {
		t.Fatal(before, e)
	}
	memoryTestCreate(t, svc.Repo, scope, "tone", "PRIVATE MEMORY one", nil)
	memoryTestCreate(t, svc.Repo, scope, "tone", "PRIVATE MEMORY two", nil)
	readScope := scope
	readScope.ObjectIDs = []string{in.TargetObjectID}
	record := memoryTestRetrieve(t, svc.Repo, readScope, defaultMemoryQuery(readScope, "explicit-separate-query", in.Goal))
	if record.State != "blocked" {
		t.Fatal("fixture must prove actual unrelated memory conflict", record.State)
	}
	post, e := svc.createProtectedImageRun(ctx, scope, in)
	if e != nil {
		t.Fatal(e)
	}
	if post.Run.SkillRef != "" || post.Run.Method != nil || post.Run.FrozenPrompt != nil || post.Run.ContextPolicy != nil || post.Run.Brief != nil {
		t.Fatal("closed editing admission gained unrelated context")
	}
	if _, e = svc.Repo.Transition(ctx, in.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	a := &Activities{Repo: svc.Repo, Gateway: svc.Gateway, LoadAsset: svc.loadAsset, SpoolRoot: t.TempDir(), Authorize: func(c context.Context, ws, actor, project string) error {
		return s.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}, Sink: func(context.Context, Run, string, gateway.Artifact) (string, error) {
		return "", errors.New("test sink unavailable")
	}}
	result, e := a.ExecuteStep(ctx, StepInput{RunID: in.ID, Step: 1})
	if e != nil || calls.Load() != 1 {
		t.Fatal("unconsumed context blocked isolated image edit", result, e, calls.Load())
	}
	attempt, e := svc.Repo.Attempt(ctx, in.ID+"-step-0001")
	if e != nil {
		t.Fatal(e)
	}
	// MethodConfigurationID is a transient admission guard (json:"-"). The
	// durable original plan is in Request.ImageEdit and was checked under lock.
	if attempt.Request.ImageEdit == nil || !reflect.DeepEqual(attempt.Request.ImageEdit.ProviderPlan, post.Admission.FrozenImageEdit.ProviderPlan) || len(attempt.Request.Messages) != 1 || attempt.Request.Messages[0].Content != in.Goal || attempt.Render.MemoryRetrieval != nil || len(attempt.Render.MemoryIDs) != 0 {
		t.Fatal("dedicated original configuration or instruction changed")
	}
	var retrievals int
	if e = s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_memory_retrievals WHERE run_id=$1`, in.ID).Scan(&retrievals); e != nil || retrievals != 0 {
		t.Fatal("unused material retrieval persisted", retrievals, e)
	}
}
