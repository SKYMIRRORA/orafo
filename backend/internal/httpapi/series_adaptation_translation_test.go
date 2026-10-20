package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/skills"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSeriesTranslationHTTPFixedPreviewLostAdmissionOriginalGETAndDurableConflict(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var providerCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		http.Error(w, "no dispatch in this admission test", 500)
	}))
	defer provider.Close()
	channel := func(model string) gateway.Channel {
		return gateway.Channel{Endpoint: provider.URL, Model: model, APIKey: "synthetic-only", AllowHTTP: true}
	}
	g := &gateway.Gateway{Text: channel("local-text"), Speech: channel("qwen3-tts-flash"), ASR: channel("asr-1.0"), SpeechProtocol: "dashscope"}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	// No renderer is exercised by a text admission. This explicit synthetic font
	// verifier is only the source fixture, never an image/render success claim.
	svc.Repo.SeriesFontVerifier = func(_ context.Context, id string) (domain.SeriesFontProofV1, error) {
		return domain.SeriesFontProofV1{FontID: id, SHA256: strings.Repeat("f", 64)}, nil
	}
	pkg, e := skills.SeriesAdaptation()
	if e != nil {
		t.Fatal(e)
	}
	instructions, e := fs.ReadFile(skills.SeriesAdaptationFS(), "SKILL.md")
	if e != nil {
		t.Fatal(e)
	}
	skill := harness.Skill{ID: "test.series-translation-http", Version: pkg.Metadata.Version, Title: pkg.Metadata.Title, Description: pkg.Metadata.Description, Status: "published", Instructions: string(instructions), WhenNotToUse: pkg.Metadata.WhenNotToUse, Inputs: []harness.Variable{}, RequiredInputs: []string{}, Tools: []string{}, Steps: []harness.MethodStep{}, Capabilities: []string{"text.generate", "audio.tts", "audio.asr"}, Outputs: []string{"frozen-master", "confirmed-adaptation-plans", "accepted-actual-samples", "adopted-variant-outputs", "fixed-editable-multiversion-package"}, DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "series-adaptation", SeriesAdaptation: &pkg.Definition}}
	skill, e = svc.Repo.SaveSkill(ctx, f.actor.WorkspaceID, f.project.ID, f.actor.UserID, skill, g)
	if e != nil {
		t.Fatal(e)
	}
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	install, ref := domain.ID(), skill.ID+"@"+skill.Version
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, err := svc.Repo.MethodInstallPreview(ctx, scope, kind, install, ref, g)
		if err != nil {
			t.Fatal(err)
		}
		enabled, err = svc.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: scope.ProjectID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, g)
		if err != nil {
			t.Fatal(err)
		}
	}
	board := domain.SeriesDesignDocumentV1{Width: 640, Height: 480, Background: "#ffffff", Elements: []domain.SeriesDesignLayerV1{{ID: domain.ID(), Type: "text", X: 20, Y: 20, Width: 560, Height: 160, Opacity: 1, Text: "作者原文 ORAFO <>&\n🙂", FontFamily: "noto-sans-sc-v1", FontSize: 32, FontWeight: 400, LineHeight: 1.3, Color: "#111111"}}}
	boardRaw, _ := json.Marshal(board)
	entity := domain.ID()
	if _, e = f.store.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,properties) VALUES($1,$2,$3,$4,'design','独立合成原稿',$5)`, entity, scope.WorkspaceID, scope.ProjectID, scope.BranchID, boardRaw); e != nil {
		t.Fatal(e)
	}
	digest, e := domain.SeriesDesignDocumentDigestV1(board)
	if e != nil {
		t.Fatal(e)
	}
	in := harness.SeriesAdaptationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, MaxConcurrent: 1, Input: domain.SeriesAdaptationInputV1{SchemaVersion: 1, Goal: "忠实改为英语，保留作者原事实。", SourceLanguage: "zh", Source: domain.SeriesMasterSelectionV1{Kind: "design", Design: &domain.SeriesDesignSelectionV1{EntityID: entity, Revision: 1, DocumentSHA256: digest}}, Budget: domain.SeriesAdaptationBudgetV1{MaxTextRequests: 2, MaxOutputTokens: 2048, MaxBoardRenders: 2, MaxCommands: 20, MaxRedosPerVariant: 1, WallTimeSeconds: 600}, Variants: []domain.SeriesVariantSpecV1{{Key: domain.ID(), Title: "英语方版", Kind: "graphic", Width: 640, Height: 640, TextLanguage: "en", AudioPolicy: "none", Format: "png", SafeArea: domain.SeriesSafeAreaV1{MinFontPixels: 16}, Specification: domain.SeriesSpecificationV1{Kind: "project-custom", Label: "作者明确规格", Revision: "1"}}}}}
	p, e := svc.Repo.PreviewSeriesAdaptationInvocation(ctx, scope, in, g)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = svc.Repo.CreateSeriesAdaptationInvocation(ctx, scope, harness.CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}, g); e != nil {
		t.Fatal(e)
	}
	v, e := svc.Repo.SeriesAdaptationInvocation(ctx, scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	for _, kind := range []string{"source-confirm", "matrix-confirm"} {
		action := harness.SeriesAdaptationActionV1{SchemaVersion: 1, InvocationID: v.InvocationID, OperationID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, MasterDigest: v.Plan.MasterDigest, Kind: kind, Confirmed: true}
		if kind == "matrix-confirm" {
			action.MatrixDigest = v.Plan.MatrixDigest
			rules := []domain.SeriesProtectionV1{}
			action.Protections = &rules
		}
		if _, e = svc.Repo.ApplySeriesAdaptationAction(ctx, scope, action); e != nil {
			t.Fatal(e)
		}
		v, e = svc.Repo.SeriesAdaptationInvocation(ctx, scope, in.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
	}
	base := "/api/v1/projects/" + scope.ProjectID + "/series-adaptations/" + in.InvocationID
	var lose atomic.Bool
	var posts atomic.Int32
	lost := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == base+"/translations" {
			posts.Add(1)
			if !lose.Swap(true) {
				rr := httptest.NewRecorder()
				f.api.ServeHTTP(rr, r)
				if rr.Code != 200 {
					t.Errorf("before lost response: %d %s", rr.Code, rr.Body.String())
				}
				lost <- append([]byte{}, rr.Body.Bytes()...)
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				conn.Close()
				return
			}
		}
		f.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	call := func(method, path string, body any, status int) []byte {
		t.Helper()
		raw, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, server.URL+path, bytes.NewReader(raw))
		req.AddCookie(f.cookie)
		req.Header.Set("Content-Type", "application/json")
		if method != "GET" {
			req.Header.Set("X-CSRF-Token", f.csrf)
		}
		res, err := server.Client().Do(req)
		if status == 0 {
			if err == nil {
				res.Body.Close()
				t.Fatal("response not lost")
			}
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err = io.ReadAll(res.Body)
		if err != nil || res.StatusCode != status {
			t.Fatalf("%s %s: %d want%d %s %v", method, path, res.StatusCode, status, raw, err)
		}
		return raw
	}
	write := func(name string, raw []byte) {
		t.Helper()
		if dir := os.Getenv("ORAFO_SERIES_TRANSLATION_WIRE"); dir != "" {
			dir = filepath.Join(dir, t.Name())
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name+".json"), raw, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	req := harness.SeriesTranslationRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, OperationID: domain.ID(), SessionID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, VariantKey: v.Variants[0].Key, ExpectedVariantRevision: v.Variants[0].Revision, MasterDigest: v.Plan.MasterDigest, Generation: 1, Budget: harness.Budget{MaxSteps: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 300}}
	var preview harness.SeriesTranslationPreviewV1
	raw := call("POST", base+"/translation-preview", req, 200)
	write("preview", raw)
	if e = json.Unmarshal(raw, &preview); e != nil {
		t.Fatal(e)
	}
	// Two original previews are valid at this revision; only one can reserve it.
	other := req
	other.OperationID = domain.ID()
	var stale harness.SeriesTranslationPreviewV1
	if e = json.Unmarshal(call("POST", base+"/translation-preview", other, 200), &stale); e != nil {
		t.Fatal(e)
	}
	body := harness.CreateSeriesTranslationV1{Preview: preview}
	b, _ := json.Marshal(body)
	write("request", b)
	call("POST", base+"/translations", body, 0)
	original := <-lost
	write("post-before-lost", original)
	get := base + "/translations/" + req.OperationID + "?branchId=" + scope.BranchID
	raw = call("GET", get, nil, 200)
	write("get-accepted", raw)
	if !bytes.Equal(original, raw) || posts.Load() != 1 {
		t.Fatal("GET recovery changed original or repeated POST")
	}
	if !bytes.Equal(original, call("POST", base+"/translations", body, 200)) {
		t.Fatal("same ID changed receipt")
	}
	rejected := call("POST", base+"/translations", harness.CreateSeriesTranslationV1{Preview: stale}, 409)
	write("post-rejected", rejected)
	if !bytes.Equal(rejected, call("GET", base+"/translations/"+other.OperationID+"?branchId="+scope.BranchID, nil, 200)) {
		t.Fatal("rejected original GET differs")
	}
	write("not-found", call("GET", base+"/translations/"+domain.ID()+"?branchId="+scope.BranchID, nil, 200))
	var count int
	if e = f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM series_adaptation_generations WHERE invocation_id=$1 AND kind='translation'`, in.InvocationID).Scan(&count); e != nil || count != 1 || providerCalls.Load() != 0 {
		t.Fatal("admission dispatched or duplicated", count, e)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(original, call("GET", get, nil, 200)) {
		t.Fatal("viewer original receipt changed")
	}
	call("POST", base+"/translations", body, 403)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID); e != nil {
		t.Fatal(e)
	}
	call("GET", get, nil, 401)
}
