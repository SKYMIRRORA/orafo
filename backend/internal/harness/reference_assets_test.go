package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestReferenceAssetsReachSeedream(t *testing.T) {
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	if os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") != "true" {
		t.Fatal("loopback Seedream requires ORAFO_ALLOW_HTTP_PROVIDER=true")
	}
	left := coloredPNG(t, 32, 40, color.NRGBA{R: 20, G: 40, B: 60, A: 255})
	right := coloredPNG(t, 36, 48, color.NRGBA{R: 200, G: 10, B: 30, A: 255})
	output := coloredPNG(t, 1536, 656, color.NRGBA{R: 1, G: 2, B: 3, A: 255})
	var calls int
	var gotImages []string
	var gotSize string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var body struct {
			Image []string `json:"image"`
			Size  string   `json:"size"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		gotImages, gotSize = body.Image, body.Size
		_ = json.NewEncoder(w).Encode(map[string]any{"model": gateway.SeedreamEditModel, "data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(output)}}})
	}))
	defer server.Close()
	fx := newReferenceFixture(t, seedreamLoopbackGateway(server))
	aID := fx.upload(t, fx.project, fx.target, "ref-a.png", left)
	bID := fx.upload(t, fx.project, fx.target, "ref-b.png", right)
	goal := "雨夜街角，带上这两张参考"
	rec := fx.postRun(t, referenceRunBody(fx, goal, "1536x656", []string{aID, bID}))
	if rec.Code != http.StatusAccepted {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	runID, _ := created["id"].(string)
	if !reflect.DeepEqual(stringList(created["referenceAssetIds"]), []string{aID, bID}) {
		t.Fatalf("create response referenceAssetIds=%v", created["referenceAssetIds"])
	}
	got := fx.getRun(t, runID)
	if !reflect.DeepEqual(stringList(got["referenceAssetIds"]), []string{aID, bID}) {
		t.Fatalf("GET referenceAssetIds=%v", got["referenceAssetIds"])
	}
	listed := fx.listRun(t, runID)
	if !reflect.DeepEqual(stringList(listed["referenceAssetIds"]), []string{aID, bID}) {
		t.Fatalf("list referenceAssetIds=%v", listed["referenceAssetIds"])
	}
	if _, err := fx.a.SetState(context.Background(), StateChange{RunID: runID, State: Running}); err != nil {
		t.Fatal(err)
	}
	step, err := fx.a.ExecuteStep(context.Background(), StepInput{RunID: runID, Step: 1})
	if err != nil || step.Outcome != "completed" {
		t.Fatalf("execute outcome=%s reason=%s err=%v", step.Outcome, step.Reason, err)
	}
	wantImages := []string{dataURI(left), dataURI(right)}
	if calls != 1 || gotSize != "1536x656" || !reflect.DeepEqual(gotImages, wantImages) {
		t.Fatalf("provider calls=%d size=%s images=%d", calls, gotSize, len(gotImages))
	}
	provenance := fx.candidateProvenance(t)
	if !reflect.DeepEqual(stringList(provenance["referenceAssetIds"]), []string{aID, bID}) {
		t.Fatalf("provenance referenceAssetIds=%v", provenance["referenceAssetIds"])
	}
	prompt, _ := provenance["prompt"].(string)
	if !strings.Contains(prompt, goal) || provenance["size"] != "1536x656" || provenance["runId"] != runID || provenance["providerAdapter"] == nil {
		t.Fatalf("provenance dropped adapter fields or generation facts: prompt=%v size=%v runId=%v adapter=%v", provenance["prompt"], provenance["size"], provenance["runId"], provenance["providerAdapter"])
	}
	refs, _ := provenance["submittedReferences"].([]any)
	if len(refs) != 2 {
		t.Fatalf("submittedReferences=%v", provenance["submittedReferences"])
	}
	for i, raw := range refs {
		row, _ := raw.(map[string]any)
		if row["role"] != "object" || int(numberValue(row["index"])) != i+1 {
			t.Fatalf("reference %d role=%v index=%v", i, row["role"], row["index"])
		}
	}
}

func TestReferenceAssetsMustBelongToProject(t *testing.T) {
	t.Setenv("ORAFO_ALLOW_HTTP_PROVIDER", "true")
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("provider was called")
	}))
	defer server.Close()
	fx := newReferenceFixture(t, seedreamLoopbackGateway(server))
	other, err := fx.store.CreateProject(context.Background(), fx.p, "别处的项目", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	foreign := fx.upload(t, other, "", "foreign.png", coloredPNG(t, 32, 40, color.NRGBA{R: 9, G: 9, B: 9, A: 255}))
	rec := fx.postRun(t, referenceRunBody(fx, "雨夜街角", "1024x1024", []string{foreign}))
	code, message := runtimeErrorBody(t, rec)
	if rec.Code != http.StatusBadRequest || code != "IMAGE_REFERENCE_INPUT_INVALID" || !strings.Contains(message, "参考图不可用：") {
		t.Fatalf("status=%d code=%s message=%s", rec.Code, code, message)
	}
	if n := fx.runCount(t); n != 0 {
		t.Fatalf("invalid reference created %d runs", n)
	}
}

func TestReferenceAssetsNeedMultireference(t *testing.T) {
	fx := newReferenceFixture(t, &gateway.Gateway{})
	own := fx.upload(t, fx.project, fx.target, "ref-a.png", coloredPNG(t, 32, 40, color.NRGBA{R: 4, G: 5, B: 6, A: 255}))
	rec := fx.postRun(t, referenceRunBody(fx, "雨夜街角", "1024x1024", []string{own}))
	code, message := runtimeErrorBody(t, rec)
	if rec.Code != http.StatusConflict || code != "CAPABILITY_UNAVAILABLE" || !strings.Contains(message, "参考图出图还没有配置") {
		t.Fatalf("status=%d code=%s message=%s", rec.Code, code, message)
	}
	if n := fx.runCount(t); n != 0 {
		t.Fatalf("unconfigured reference created %d runs", n)
	}
}

type assetReferenceFixture struct {
	svc     *Service
	a       *Activities
	store   *data.Store
	p       data.Principal
	project domain.Project
	target  string
	storage *assets.Service
}

func newReferenceFixture(t *testing.T, g *gateway.Gateway) assetReferenceFixture {
	t.Helper()
	activities, store, principal, project, create := productionFixture(t)
	target := create("参考图出图")
	storage := &assets.Service{Store: store, Root: t.TempDir()}
	load := func(c context.Context, scope Scope, id string) ([]byte, error) {
		if scope.WorkspaceID != principal.WorkspaceID || scope.ActorID != principal.UserID {
			return nil, &RuntimeError{"IMAGE_REFERENCE_INPUT_INVALID", "参考图不可用：参考图必须是本项目的 PNG 或 JPEG 图片"}
		}
		path, err := storage.Resolve(c, principal, id)
		if err != nil {
			return nil, err
		}
		return os.ReadFile(path)
	}
	activities.Gateway = g
	activities.LoadAsset = load
	svc := NewService(store.Pool, nil, g)
	svc.Repo = activities.Repo
	svc.SetAuthorize(func(*http.Request) (string, string, error) { return principal.WorkspaceID, principal.UserID, nil })
	svc.SetProjectAccess(func(c context.Context, workspace, actor, projectID string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: workspace, UserID: actor}, projectID)
	})
	svc.SetAssetLoader(load)
	return assetReferenceFixture{svc: svc, a: activities, store: store, p: principal, project: project, target: target, storage: storage}
}

func (f assetReferenceFixture) upload(t *testing.T, project domain.Project, target, name string, raw []byte) string {
	t.Helper()
	asset, _, err := f.storage.RegisterOperationInBranch(context.Background(), f.p, project.ID, project.BranchID, target, uuid.NewString(), name, "image/png", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return asset.ID
}

func (f assetReferenceFixture) postRun(t *testing.T, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	f.svc.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/runs", bytes.NewReader(raw)))
	return rec
}

func (f assetReferenceFixture) getRun(t *testing.T, id string) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	f.svc.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/runs/"+id, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %d %s", rec.Code, rec.Body.String())
	}
	var run map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil {
		t.Fatal(err)
	}
	return run
}

func (f assetReferenceFixture) listRun(t *testing.T, id string) map[string]any {
	t.Helper()
	rec := httptest.NewRecorder()
	f.svc.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/runs?projectId="+f.project.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list %d %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Runs []map[string]any `json:"runs"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, run := range body.Runs {
		if run["id"] == id {
			return run
		}
	}
	t.Fatalf("run %s missing from list", id)
	return nil
}

func (f assetReferenceFixture) candidateProvenance(t *testing.T) map[string]any {
	t.Helper()
	var raw []byte
	err := f.store.Pool.QueryRow(context.Background(), `SELECT provenance FROM takes WHERE project_id=$1 AND provenance ? 'providerAdapter' ORDER BY created_at DESC LIMIT 1`, f.project.ID).Scan(&raw)
	if err != nil {
		t.Fatal(err)
	}
	var provenance map[string]any
	if err = json.Unmarshal(raw, &provenance); err != nil {
		t.Fatal(err)
	}
	return provenance
}

func (f assetReferenceFixture) runCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM runtime_runs WHERE project_id=$1`, f.project.ID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func referenceRunBody(f assetReferenceFixture, goal, size string, assets []string) map[string]any {
	return map[string]any{
		"id": uuid.NewString(), "projectId": f.project.ID, "branchId": f.project.BranchID, "targetObjectId": f.target,
		"goal": goal, "modality": "image", "mode": "delegate", "size": size,
		"budget":            map[string]any{"maxSteps": 1, "maxImages": 1, "maxOutputTokens": 64, "maxDurationSeconds": 600},
		"referenceAssetIds": assets,
	}
}

func seedreamLoopbackGateway(server *httptest.Server) *gateway.Gateway {
	return &gateway.Gateway{
		ImageEditProtocol:  gateway.SeedreamEditProtocol,
		ImageEditModel:     gateway.SeedreamEditModel,
		ImageEditAPIKey:    "synthetic-edit-key",
		ImageEditEndpoint:  server.URL,
		ImageEditAllowHTTP: os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true",
		Client:             server.Client(),
	}
}

func runtimeErrorBody(t *testing.T, rec *httptest.ResponseRecorder) (string, string) {
	t.Helper()
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
		Code string `json:"code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("error body %s", rec.Body.String())
	}
	if body.Code != "" && body.Error.Code == "" {
		t.Fatalf("runtime error was not wrapped: %s", rec.Body.String())
	}
	return body.Error.Code, body.Error.Message
}

func coloredPNG(t *testing.T, width, height int, c color.NRGBA) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, width, height))
	im.SetNRGBA(0, 0, c)
	var buf bytes.Buffer
	if err := png.Encode(&buf, im); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func dataURI(raw []byte) string {
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw)
}

func stringList(value any) []string {
	items, _ := value.([]any)
	out := make([]string, len(items))
	for i, item := range items {
		out[i], _ = item.(string)
	}
	return out
}

func numberValue(value any) float64 {
	n, _ := value.(float64)
	return n
}
