package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"

	"orafo/internal/artboard"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/skills"
)

// Actual loopback HTTP, original auth/CSRF, PG admission, fixed renderer and
// operation recovery. The provider is a tripwire, never a mock result source.
func TestSeriesAdaptationHTTPOriginalAdmissionActionsAndRenderRecovery(t *testing.T) {
	testSeriesAdaptationHTTPOriginalAdmissionActionsAndRenderRecovery(t, false)
}
func TestSeriesAdaptationHTTPCompleteEditablePackageLostPublicationAndParent(t *testing.T) {
	testSeriesAdaptationHTTPOriginalAdmissionActionsAndRenderRecovery(t, true)
}
func TestSeriesAdaptationHTTPActualVideoFrameEditablePackageAndImport(t *testing.T) {
	testSeriesAdaptationHTTPOriginalAdmissionActionsAndRenderRecovery(t, true, true)
}
func testSeriesAdaptationHTTPOriginalAdmissionActionsAndRenderRecovery(t *testing.T, publish bool, frameMode ...bool) {
	fromFrame := len(frameMode) == 1 && frameMode[0]
	dir := os.Getenv("ORAFO_ARTBOARD_RENDERER_DIR")
	if dir == "" {
		t.Skip("fixed local Canvas runtime required")
	}
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var providerCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		http.Error(w, "provider must not be called", 500)
	}))
	defer provider.Close()
	ch := func(model string) gateway.Channel {
		return gateway.Channel{Endpoint: provider.URL, Model: model, APIKey: "synthetic-only", AllowHTTP: true}
	}
	g := &gateway.Gateway{Text: ch("gpt-4.1-mini"), Speech: ch("qwen3-tts-flash"), ASR: ch("asr-1.0"), SpeechProtocol: "dashscope"}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	renderer := artboard.Renderer{NodePath: "/usr/local/bin/node", Directory: dir}
	profile, e := renderer.Profile(ctx)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.api.ConfigureProductVisualMethods(ctx, dir, profile.Digest); e != nil {
		t.Fatal(e)
	}
	if e = f.api.ConfigureSeriesAdaptationMethods(); e != nil {
		t.Fatal(e)
	}
	pkg, e := skills.SeriesAdaptation()
	if e != nil {
		t.Fatal(e)
	}
	instructions, e := fs.ReadFile(skills.SeriesAdaptationFS(), "SKILL.md")
	if e != nil {
		t.Fatal(e)
	}
	// Explicit project method copied from the immutable real package. The
	// unfinished whole-method catalog entry remains unavailable to users.
	skill := harness.Skill{ID: "test.series-http", Version: pkg.Metadata.Version, Title: pkg.Metadata.Title, Description: pkg.Metadata.Description, Status: "published", Instructions: string(instructions), WhenNotToUse: pkg.Metadata.WhenNotToUse, Inputs: []harness.Variable{}, RequiredInputs: []string{}, Tools: []string{}, Steps: []harness.MethodStep{}, Capabilities: []string{"text.generate", "audio.tts", "audio.asr"}, Outputs: []string{"frozen-master", "confirmed-adaptation-plans", "accepted-actual-samples", "adopted-variant-outputs", "fixed-editable-multiversion-package"}, DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "series-adaptation", SeriesAdaptation: &pkg.Definition}}
	skill, e = svc.Repo.SaveSkill(ctx, f.actor.WorkspaceID, f.project.ID, f.actor.UserID, skill, g)
	if e != nil {
		t.Fatal(e)
	}
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	install, ref := domain.ID(), skill.ID+"@"+skill.Version
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, e := svc.Repo.MethodInstallPreview(ctx, scope, kind, install, ref, g)
		if e != nil {
			t.Fatal(e)
		}
		enabled, e = svc.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: scope.ProjectID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	board := domain.SeriesDesignDocumentV1{Width: 640, Height: 480, Background: "#ffffff", Elements: []domain.SeriesDesignLayerV1{{ID: domain.ID(), Type: "text", X: 20, Y: 20, Width: 560, Height: 160, Opacity: 1, Text: "作者原文 <>&\n完整保留。", FontFamily: profile.Fonts[0].ID, FontSize: 32, FontWeight: 400, LineHeight: 1.3, Color: "#111111"}}}
	boardRaw, _ := json.Marshal(board)
	entity := domain.ID()
	if _, e = f.store.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,properties) VALUES($1,$2,$3,$4,'design','独立原作品',$5)`, entity, scope.WorkspaceID, scope.ProjectID, scope.BranchID, boardRaw); e != nil {
		t.Fatal(e)
	}
	digest, e := domain.SeriesDesignDocumentDigestV1(board)
	if e != nil {
		t.Fatal(e)
	}
	in := harness.SeriesAdaptationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, MaxConcurrent: 1, Input: domain.SeriesAdaptationInputV1{SchemaVersion: 1, Goal: "保留原文，调整为方形。", SourceLanguage: "zh", Source: domain.SeriesMasterSelectionV1{Kind: "design", Design: &domain.SeriesDesignSelectionV1{EntityID: entity, Revision: 1, DocumentSHA256: digest}}, Budget: domain.SeriesAdaptationBudgetV1{MaxBoardRenders: 2, MaxCommands: 20, MaxRedosPerVariant: 1, WallTimeSeconds: 600}, Variants: []domain.SeriesVariantSpecV1{{Key: domain.ID(), Title: "原文方版", Kind: "graphic", Width: 640, Height: 640, TextLanguage: "zh", AudioPolicy: "none", Format: "png", SafeArea: domain.SeriesSafeAreaV1{MinFontPixels: 16}, Specification: domain.SeriesSpecificationV1{Kind: "project-custom", Label: "作者明确规格", Revision: "1"}}}}}
	if fromFrame {
		video := filepath.Join(t.TempDir(), "own-cover-source.mp4")
		bin := os.Getenv("ORAFO_FFMPEG")
		if bin == "" {
			bin = "ffmpeg"
		}
		cmd := exec.CommandContext(ctx, bin, "-v", "error", "-y", "-f", "lavfi", "-i", "color=red:s=160x120:r=25:d=1", "-f", "lavfi", "-i", "color=blue:s=160x120:r=25:d=1", "-filter_complex", "[0:v][1:v]concat=n=2:v=1:a=0[v]", "-map", "[v]", "-c:v", "libx264", "-threads", "1", "-pix_fmt", "yuv420p", video)
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
		originalID := domain.ID()
		if _, e = f.store.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title) VALUES($1,$2,$3,$4,'video','自制原片')`, originalID, scope.WorkspaceID, scope.ProjectID, scope.BranchID); e != nil {
			t.Fatal(e)
		}
		bytesOnDisk, e := os.ReadFile(video)
		if e != nil {
			t.Fatal(e)
		}
		asset, take, e := f.api.Assets.RegisterOperationInBranch(ctx, f.actor, scope.ProjectID, scope.BranchID, originalID, domain.ID(), "自制原片.mp4", "video/mp4", bytes.NewReader(bytesOnDisk))
		if e != nil {
			t.Fatal(e)
		}
		var entityRevision, takeRevision int64
		if e = f.store.Pool.QueryRow(ctx, `SELECT e.revision,t.revision FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE t.id=$1`, take.ID).Scan(&entityRevision, &takeRevision); e != nil {
			t.Fatal(e)
		}
		in.Input.Source = domain.SeriesMasterSelectionV1{Kind: "media", Media: &domain.SeriesMediaSelectionV1{EntityID: originalID, EntityRevision: entityRevision, TakeID: take.ID, TakeRevision: takeRevision, AssetID: asset.ID, SHA256: asset.SHA256, Range: domain.SeriesTimeRangeV1{EndTick: 2000, Timebase: 1000}}}
		in.Input.Variants[0].Kind = "cover"
	}
	base := "/api/v1/projects/" + scope.ProjectID + "/series-adaptations"
	var dropAdmission, dropAction, dropRender atomic.Bool
	var dropPublication atomic.Bool
	var posts atomic.Int32
	lost := make(chan []byte, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lose := false
		if r.Method == "POST" {
			posts.Add(1)
			switch r.URL.Path {
			case base:
				lose = !dropAdmission.Swap(true)
			case base + "/" + in.InvocationID + "/actions":
				lose = !dropAction.Swap(true)
			case base + "/" + in.InvocationID + "/boards":
				lose = !dropRender.Swap(true)
			case base + "/" + in.InvocationID + "/steps":
				lose = dropPublication.Swap(false)
			}
		}
		if lose {
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			if rr.Code != 200 {
				t.Errorf("before lost response %d %s", rr.Code, rr.Body.String())
			}
			lost <- append([]byte{}, rr.Body.Bytes()...)
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			conn.Close()
			return
		}
		f.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	call := func(method, path string, body any, status int) []byte {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, server.URL+path, bytes.NewReader(b))
		req.AddCookie(f.cookie)
		req.Header.Set("Content-Type", "application/json")
		if method != "GET" {
			req.Header.Set("X-CSRF-Token", f.csrf)
		}
		r, e := server.Client().Do(req)
		if status == 0 {
			if e == nil {
				r.Body.Close()
				t.Fatal("response not lost")
			}
			return nil
		}
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, e = io.ReadAll(r.Body)
		if e != nil || r.StatusCode != status {
			t.Fatalf("%s %s: %d want%d %s %v", method, path, r.StatusCode, status, b, e)
		}
		return b
	}
	decode := func(raw []byte, v any) {
		t.Helper()
		if e := json.Unmarshal(raw, v); e != nil {
			t.Fatal(e, string(raw))
		}
	}
	wire := func(name string, v any) {
		t.Helper()
		if root := os.Getenv("ORAFO_SERIES_HTTP_WIRE"); root != "" {
			dir := filepath.Join(root, t.Name())
			if e := os.MkdirAll(dir, 0755); e != nil {
				t.Fatal(e)
			}
			b, e := json.MarshalIndent(v, "", "  ")
			if e != nil {
				t.Fatal(e)
			}
			if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0644); e != nil {
				t.Fatal(e)
			}
		}
	}
	path := base + "/" + in.InvocationID
	query := "?branchId=" + scope.BranchID
	var missing harness.SeriesAdaptationAdmissionV1
	decode(call("GET", path+"/admission"+query, nil, 200), &missing)
	if missing.State != "not_found" {
		t.Fatal(missing)
	}
	wire("admission-not-found", missing)
	before := f.state(t)
	var preview harness.SeriesAdaptationPreviewV1
	decode(call("POST", base+"/preview", in, 200), &preview)
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("preview wrote")
	}
	wire("preview", preview)
	create := harness.CreateSeriesAdaptationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	call("POST", base, create, 0)
	original := <-lost
	priorPosts := posts.Load()
	got := call("GET", path+"/admission"+query, nil, 200)
	if !bytes.Equal(original, got) || posts.Load() != priorPosts {
		t.Fatal("GET changed original accepted receipt or sent POST")
	}
	wire("admission-accepted", json.RawMessage(got))
	var v harness.SeriesAdaptationInvocationV1
	read := func() { decode(call("GET", path+query, nil, 200), &v) }
	read()
	wire("projection-initial", v)
	action := func(kind string) harness.SeriesAdaptationActionV1 {
		return harness.SeriesAdaptationActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, OperationID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, MasterDigest: v.Plan.MasterDigest, Kind: kind, Confirmed: kind != "variant-save"}
	}
	a := action("source-confirm")
	call("POST", path+"/actions", a, 0)
	original = <-lost
	got = call("GET", path+"/actions/"+a.OperationID+query, nil, 200)
	if !bytes.Equal(original, got) {
		t.Fatal("action GET changed original")
	}
	wire("action-applied", json.RawMessage(got))
	read()
	stale := a
	stale.OperationID = domain.ID()
	wire("action-rejected", json.RawMessage(call("POST", path+"/actions", stale, 409)))
	a = action("matrix-confirm")
	a.MatrixDigest = v.Plan.MatrixDigest
	rules := []domain.SeriesProtectionV1{}
	a.Protections = &rules
	call("POST", path+"/actions", a, 200)
	read()
	board.Width, board.Height = 640, 640
	draft := domain.SeriesVariantDraftV1{SchemaVersion: 1, VariantKey: v.Variants[0].Key, MasterDigest: v.Plan.MasterDigest, TargetText: []domain.SeriesTextUnitV1{}, Alignment: []domain.SeriesAlignmentLinkV1{}, Omitted: []domain.SeriesOmittedUnitV1{}, Pieces: []domain.SeriesTimePieceV1{}, Visuals: []domain.SeriesPieceVisualV1{}, Captions: []domain.SeriesCaptionPlacementV1{}, Board: &board, EmbeddedText: "editable-only", EmbeddedTextConfirmed: true}
	for _, s := range v.Plan.TextUnits {
		u := s.Unit
		draft.TargetText = append(draft.TargetText, u)
		draft.Alignment = append(draft.Alignment, domain.SeriesAlignmentLinkV1{ID: domain.ID(), Source: []domain.SeriesUnitRefV1{{ID: u.ID, Revision: u.Revision, TextSHA256: u.TextSHA256}}, Target: []domain.SeriesUnitRefV1{{ID: u.ID, Revision: u.Revision, TextSHA256: u.TextSHA256}}, MeaningConfirmed: true})
	}
	if fromFrame {
		tick := int64(1500)
		visual := domain.DefaultClipVisual()
		draft.FrameTick = &tick
		draft.FrameVisual = &visual
		draft.EmbeddedText = "none-observed"
		id, e := domain.SeriesFrameAssetIdentityV1(v.Plan, draft, v.Variants[0].Spec)
		if e != nil {
			t.Fatal(e)
		}
		board.Elements = []domain.SeriesDesignLayerV1{{ID: domain.SeriesAdaptationDerivedIDV1(v.InvocationID, "frame-layer", draft.VariantKey), Type: "image", Width: 640, Height: 640, Opacity: 1, AssetID: id}}
	}
	a = action("variant-save")
	a.VariantKey = draft.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.Draft = &draft
	call("POST", path+"/actions", a, 200)
	read()
	a = action("variant-confirm")
	a.VariantKey = draft.VariantKey
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.ExpectedDraftDigest = v.Variants[0].Check.PlanDigest
	call("POST", path+"/actions", a, 200)
	read()
	step := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, OperationID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, VariantKey: draft.VariantKey, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].AcceptedPlanDigest, Kind: "output-create"}
	var stepPlan domain.SeriesStepPlanV1
	decode(call("POST", path+"/step-preview", step, 200), &stepPlan)
	wire("step-preview", stepPlan)
	var stepReceipt domain.SeriesStepReceiptV1
	decode(call("POST", path+"/steps", domain.SeriesExecuteStepV1{Plan: stepPlan, EditLeases: []domain.EditLeaseProof{}}, 200), &stepReceipt)
	if stepReceipt.State != "applied" {
		t.Fatal(stepReceipt)
	}
	wire("step-applied", stepReceipt)
	read()
	render := harness.SeriesBoardRenderRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, OperationID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, VariantKey: draft.VariantKey, ExpectedVariantRevision: v.Variants[0].Revision, ExpectedPlanDigest: v.Variants[0].AcceptedPlanDigest, Generation: 1}
	var rp harness.SeriesBoardRenderPreviewV1
	beforeRenderPreview := f.state(t)
	decode(call("POST", path+"/board-preview", render, 200), &rp)
	if !bytes.Equal(beforeRenderPreview, f.state(t)) {
		t.Fatal("frame/board preview changed business rows")
	}
	wire("board-preview", rp)
	call("POST", path+"/boards", harness.CreateSeriesBoardRenderV1{Preview: rp}, 0)
	original = <-lost
	got = call("GET", path+"/boards/"+render.OperationID+query, nil, 200)
	if !bytes.Equal(original, got) {
		t.Fatal("render GET changed original")
	}
	wire("board-accepted", json.RawMessage(got))
	read()
	wire("projection-queued", v)
	if len(v.BoardGenerations) != 1 || v.Variants[0].Candidate != nil || v.Usage.BoardRenders != 1 {
		t.Fatal("acceptance was mistaken for render success", v)
	}
	var generations, attempts int
	if e = f.store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM series_adaptation_generations),(SELECT count(*) FROM runtime_attempts)`).Scan(&generations, &attempts); e != nil || generations != 1 || attempts != 0 || providerCalls.Load() != 0 {
		t.Fatal(generations, attempts, e)
	}
	// Execute through the original local Production activity. Staging a package
	// remains separate from both human review and actual publication.
	act := &harness.Activities{Repo: svc.Repo, Gateway: g, SeriesLocal: f.api.SeriesLocal, SpoolRoot: t.TempDir()}
	act.LoadAsset = func(c context.Context, s harness.Scope, id string) ([]byte, error) {
		file, e := f.api.Assets.Resolve(c, f.actor, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(file)
	}
	act.Sink = func(c context.Context, r harness.Run, op string, a gateway.Artifact) (string, error) {
		_, take, e := f.api.Assets.RegisterOperationInBranchWithProvenance(c, f.actor, r.Scope.ProjectID, r.Scope.BranchID, r.Scope.ObjectIDs[0], op, a.Name, a.MIME, bytes.NewReader(a.Data), domain.Row(a.Provenance))
		return "take:" + take.ID, e
	}
	tick, e := act.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if _, e = act.ProductionExecuteLocal(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	read()
	wire("projection-delivered", v)
	packageRequest := domain.SeriesPackageRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, PackageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, MasterDigest: v.Plan.MasterDigest}
	if _, e = f.api.SeriesLocal.PrepareSeriesPackage(ctx, scope, packageRequest); e == nil {
		t.Fatal("unreviewed/unadopted candidate became complete package")
	}
	candidate := v.Variants[0].Candidate
	if candidate == nil {
		t.Fatal("actual candidate absent")
	}
	candidateDigest, _ := domain.SeriesBoardCandidateDigestV1(*candidate)
	a = action("candidate-review")
	a.VariantKey = v.Variants[0].Key
	a.ExpectedVariantRevision = v.Variants[0].Revision
	a.CandidateReview = &domain.SeriesCandidateDecisionV1{CandidateDigest: candidateDigest, Decision: "pass", ContentConfirmed: true, LayoutConfirmed: true, SafeAreaConfirmed: true, Notes: "隔离夹具实际候选的显式人工决定，不是供应商质量声明"}
	call("POST", path+"/actions", a, 200)
	read()
	adopt := step
	adopt.OperationID = domain.ID()
	adopt.ExpectedRevision = v.Revision
	adopt.Kind = "candidate-adopt"
	adopt.Candidate = candidate
	var adoption domain.SeriesStepPlanV1
	decode(call("POST", path+"/step-preview", adopt, 200), &adoption)
	provenRaw, _ := json.Marshal(httpLeaseCommand(t, f.api, f.cookie, f.csrf, adoption.Command))
	var proven domain.Command
	decode(provenRaw, &proven)
	call("POST", path+"/steps", domain.SeriesExecuteStepV1{Plan: adoption, EditLeases: proven.EditLeases}, 200)
	read()
	wire("projection-adopted", v)
	packageRequest.ExpectedRevision = v.Revision
	beforePackage := f.state(t)
	prepared, e := f.api.SeriesLocal.PrepareSeriesPackage(ctx, scope, packageRequest)
	if e != nil {
		t.Fatal("actual complete editable package staging", e)
	}
	if !bytes.Equal(beforePackage, f.state(t)) {
		t.Fatal("staging published Asset/Take or changed business state")
	}
	wire("package-plan", prepared.Plan)
	again, e := f.api.SeriesLocal.PrepareSeriesPackage(ctx, scope, packageRequest)
	if e != nil || !reflect.DeepEqual(again, prepared) {
		t.Fatal("same fixed package changed bytes", e)
	}
	archivePath, e := f.api.Assets.Path(domain.String(prepared.Asset, "storage_key"))
	if e != nil {
		t.Fatal(e)
	}
	archive, e := zip.OpenReader(archivePath)
	if e != nil {
		t.Fatal(e)
	}
	defer archive.Close()
	var sourceZIP []byte
	for _, entry := range archive.File {
		if entry.Name == "versions/"+v.Variants[0].Key+"/source.orafo.zip" {
			r, e := entry.Open()
			if e != nil {
				t.Fatal(e)
			}
			sourceZIP, e = io.ReadAll(r)
			r.Close()
			if e != nil {
				t.Fatal(e)
			}
		}
	}
	if len(sourceZIP) == 0 || len(archive.File) != 8 {
		t.Fatal("complete package source/manifest missing")
	}
	importedRow := asRow(t, importRequest(f.api, sourceZIP, "从实际固定多版包导入", domain.ID(), f.cookie, f.csrf), 201)
	importedProject := domain.String(domain.DecodeRow(importedRow["project"]), "id")
	snapshot, e := f.store.Snapshot(ctx, f.actor, importedProject)
	if e != nil || len(snapshot.Entities) != 1 {
		t.Fatal("actual archive import", e)
	}
	var editable domain.SeriesDesignDocumentV1
	raw, _ := json.Marshal(snapshot.Entities[0]["properties"])
	decode(raw, &editable)
	if fromFrame {
		if len(snapshot.Assets) != 1 || editable.Elements[0].Type != "image" || domain.String(snapshot.Assets[0], "mimeType") != "image/png" || editable.Elements[0].AssetID != domain.String(snapshot.Assets[0], "id") {
			t.Fatal("actual frame asset not imported and rewired", snapshot.Assets, editable.Elements)
		}
		file, e := f.api.Assets.Resolve(ctx, f.actor, editable.Elements[0].AssetID)
		if e != nil {
			t.Fatal(e)
		}
		raw, e := os.ReadFile(file)
		if e != nil || domain.ScriptHash(string(raw)) != domain.String(snapshot.Assets[0], "sha256") {
			t.Fatal("actual imported frame bytes differ", e)
		}
		actualFrame, e := png.Decode(bytes.NewReader(raw))
		if e != nil {
			t.Fatal(e)
		}
		red, green, blue, _ := actualFrame.At(320, 320).RGBA()
		if blue < 60000 || red > 2000 || green > 2000 {
			t.Fatal("imported original frame is not the actual 1500ms blue frame", red, green, blue)
		}
		wire("imported-frame-pixels", domain.Row{"timeMS": 1500, "centerRGB16": []uint32{red, green, blue}, "sha256": domain.ScriptHash(string(raw)), "size": len(raw)})
		editable.Elements[0].Width = 320
	} else {
		if editable.Elements[0].Text != board.Elements[0].Text {
			t.Fatal("original text changed in editable source")
		}
		editable.Elements[0].Text = "在真实导入工程中明确改字"
	}
	payload, _ := json.Marshal(domain.Row{"id": snapshot.Entities[0]["id"], "properties": editable})
	command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: scope.WorkspaceID, ProjectID: importedProject, BranchID: snapshot.Project.BranchID, Actor: domain.Actor{Kind: "user", ID: scope.ActorID}, Type: "entity.update", Scope: domain.Scope{EntityIDs: []string{domain.String(snapshot.Entities[0], "id")}}, ExpectedRevisions: map[string]int64{domain.String(snapshot.Entities[0], "id"): int64(domain.Number(snapshot.Entities[0], "revision"))}, Payload: payload}
	if _, e = f.store.Execute(ctx, f.actor, command); e != nil {
		t.Fatal(e)
	}
	snapshot, e = f.store.Snapshot(ctx, f.actor, importedProject)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ = json.Marshal(snapshot.Entities[0]["properties"])
	var afterEdit domain.SeriesDesignDocumentV1
	decode(raw, &afterEdit)
	if afterEdit.Elements[0].Text != editable.Elements[0].Text {
		t.Fatal("imported edit not durable")
	}
	if fromFrame && afterEdit.Elements[0].Width != 320 {
		t.Fatal("imported frame editing not durable")
	}
	if fromFrame {
		layer := afterEdit.Elements[0]
		file, e := f.api.Assets.Resolve(ctx, f.actor, layer.AssetID)
		if e != nil {
			t.Fatal(e)
		}
		pixels, e := os.ReadFile(file)
		if e != nil {
			t.Fatal(e)
		}
		request := artboard.Request{SchemaVersion: 1, RenderID: domain.ID(), ProfileDigest: profile.Digest, Board: artboard.Board{Width: afterEdit.Width, Height: afterEdit.Height, Background: afterEdit.Background, Elements: []artboard.Layer{{ID: layer.ID, Type: "image", X: layer.X, Y: layer.Y, Width: layer.Width, Height: layer.Height, Opacity: layer.Opacity, Rotation: layer.Rotation, AssetID: layer.AssetID}}}, Images: []artboard.Image{{AssetID: layer.AssetID, SHA256: domain.ScriptHash(string(pixels)), MIMEType: "image/png", Width: 640, Height: 640, Orientation: 1, Bytes: pixels}}, Fonts: []artboard.FontSelection{}, ProtectedImages: []artboard.ProtectedImage{}}
		rerendered, e := renderer.Render(ctx, request)
		if e != nil || rerendered.SHA256 == candidate.SHA256 || rerendered.Width != 640 || rerendered.Height != 640 {
			t.Fatal("import/edit/actual rerender did not produce changed pixels", e)
		}
		wire("import-edit-rerender", domain.Row{"originalFrameSHA256": domain.ScriptHash(string(pixels)), "originalCandidateSHA256": candidate.SHA256, "editedOutputSHA256": rerendered.SHA256, "width": rerendered.Width, "height": rerendered.Height, "assetId": layer.AssetID})
	}
	export := request(f.api, "GET", "/api/v1/projects/"+importedProject+"/export?format=zip", nil, f.cookie, "")
	if export.Code != 200 {
		t.Fatal(export.Code, export.Body.String())
	}
	if publish {
		var actual harness.PreparedSeriesPackageV1
		decode(call("POST", path+"/package-preview", packageRequest, 200), &actual)
		wire("package-preview", actual)
		publishRequest := domain.SeriesStepRequestV1{SchemaVersion: 1, InvocationID: in.InvocationID, OperationID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, ExpectedPlanDigest: actual.Plan.Digest, Kind: "package-publish", Package: &domain.SeriesPackageAcceptanceV1{Plan: actual.Plan, ArchiveSHA256: actual.ArchiveSHA256, ArchiveSize: actual.ArchiveSize}}
		if _, e = f.store.PreviewSeriesAdaptationStep(ctx, f.actor, scope.ProjectID, publishRequest); e == nil {
			t.Fatal("client proof published without server-prepared context")
		}
		bad := publishRequest
		clone, _ := json.Marshal(publishRequest.Package)
		var changed domain.SeriesPackageAcceptanceV1
		decode(clone, &changed)
		changed.ArchiveSHA256 = domain.ScriptHash("not the archive")
		bad.Package = &changed
		if _, e = f.api.SeriesLocal.SeriesPackageStepContext(ctx, scope, bad); e == nil {
			t.Fatal("client substituted package bytes")
		}
		var publication domain.SeriesStepPlanV1
		decode(call("POST", path+"/step-preview", publishRequest, 200), &publication)
		wire("package-step-preview", publication)
		// The original asset.import primitive also creates assetMetadata. Its
		// precise companion identity is part of the atomic publication proof.
		metadataIndex := -1
		for index, change := range publication.Changes {
			if change.ResourceType == "assetMetadata" {
				metadataIndex = index
			}
		}
		if metadataIndex < 0 {
			t.Fatal("actual asset.import omitted its metadata companion")
		}
		beforeInvalid := f.state(t)
		for _, scenario := range []struct {
			mutate  func(*domain.SeriesStepPlanV1)
			message string
		}{
			{func(v *domain.SeriesStepPlanV1) {
				v.Changes = append(v.Changes[:metadataIndex], v.Changes[metadataIndex+1:]...)
			}, "完整包发布变更组不完整"},
			{func(v *domain.SeriesStepPlanV1) { v.Changes[metadataIndex].After["asset_id"] = domain.ID() }, "固定包必须包含自己的原始素材资料"},
			{func(v *domain.SeriesStepPlanV1) { v.Changes[metadataIndex].After["display_name"] = "另一份素材" }, "固定包必须包含自己的原始素材资料"},
			{func(v *domain.SeriesStepPlanV1) {
				delete(v.Command.ExpectedRevisions, v.Changes[metadataIndex].ResourceID)
			}, "固定包实际输出身份不一致"},
		} {
			b, _ := json.Marshal(publication)
			var altered domain.SeriesStepPlanV1
			decode(b, &altered)
			scenario.mutate(&altered)
			altered.Digest = ""
			b, _ = json.Marshal(altered)
			altered.Digest = domain.ScriptHash(string(b))
			_, e = f.store.ReserveSeriesAdaptationStep(ctx, f.actor, scope.ProjectID, altered)
			var failure *domain.Error
			if !errors.As(e, &failure) || failure.Code != "series_action_conflict" || failure.Message != scenario.message {
				t.Fatalf("metadata guard must reject before context or persistence: want=%s got=%v", scenario.message, e)
			}
		}
		if !bytes.Equal(beforeInvalid, f.state(t)) {
			t.Fatal("invalid publication metadata changed business state")
		}
		dropPublication.Store(true)
		call("POST", path+"/steps", domain.SeriesExecuteStepV1{Plan: publication, EditLeases: []domain.EditLeaseProof{}}, 0)
		saved := <-lost
		postCount := posts.Load()
		recovered := call("GET", path+"/steps/"+publishRequest.OperationID+query, nil, 200)
		wire("package-step-before-dropped-transport", json.RawMessage(saved))
		wire("package-step-recovered", json.RawMessage(recovered))
		if !bytes.Equal(saved, recovered) || posts.Load() != postCount {
			t.Fatalf("package recovery changed original receipt or POSTed: before=%s after=%s posts=%d/%d", saved, recovered, postCount, posts.Load())
		}
		var fixed domain.SeriesStepReceiptV1
		decode(recovered, &fixed)
		if fixed.State != "applied" || fixed.Result == nil || len(fixed.Result.Changes) != 5 {
			t.Fatal("complete package original command not applied", fixed.State)
		}
		read()
		if v.Stage != "complete" || len(v.Packages) != 1 || v.Packages[0].SHA256 != actual.ArchiveSHA256 {
			t.Fatal("fixed package projection missing")
		}
		beforeRepeat := f.state(t)
		repeated := call("POST", path+"/steps", domain.SeriesExecuteStepV1{Plan: publication, EditLeases: []domain.EditLeaseProof{}}, 200)
		if !bytes.Equal(recovered, repeated) || !bytes.Equal(beforeRepeat, f.state(t)) {
			t.Fatal("same original package publication changed business state")
		}
		file, e := f.api.Assets.Resolve(ctx, f.actor, v.Packages[0].AssetID)
		if e != nil {
			t.Fatal(e)
		}
		actualBytes, e := os.ReadFile(file)
		if e != nil || domain.ScriptHash(string(actualBytes)) != actual.ArchiveSHA256 {
			t.Fatal("published actual package download differs", e)
		}
		// Publication was authorized and committed. A later role downgrade must
		// not grant another dispatch or prevent observing that original outcome.
		if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID); e != nil {
			t.Fatal(e)
		}
		tick, e = act.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID})
		if e != nil || !tick.Done || len(tick.Dispatch) != 0 {
			t.Fatal("original parent not completed", tick, e)
		}
		read()
		if v.RunState != harness.Succeeded {
			t.Fatal("parent state not actual success")
		}
		wire("projection-complete", v)
		// Exercise the actual scoped HTTP history routes as the original actor
		// after downgrade. The list is metadata; the proof remains its full GET.
		beforeHistory := f.state(t)
		var history harness.SeriesHistoryPageV1
		decode(call("GET", base+"/history"+query+"&limit=1", nil, 200), &history)
		if len(history.Items) != 1 || history.Items[0].InvocationID != in.InvocationID || !history.Items[0].HasCompletePackage || !history.Items[0].IsOriginalActor {
			t.Fatal("actual HTTP original history missing", history)
		}
		var index harness.SeriesHistoryRecordsV1
		decode(call("GET", path+"/records"+query+"&limit=50", nil, 200), &index)
		if !domain.ValidSHA256(index.RecordsDigest) || len(index.Records) < 4 || index.NextCursor != "" {
			t.Fatal("actual HTTP original index incomplete", index)
		}
		foundPublication := false
		for _, record := range index.Records {
			if record.ID == publishRequest.OperationID {
				if record.Kind != "step" || record.State != "applied" || record.RequestHash != fixed.RequestHash {
					t.Fatal("index changed original publication")
				}
				foundPublication = true
			}
		}
		if !foundPublication {
			t.Fatal("history omitted original full publication GET")
		}
		if !bytes.Equal(beforeHistory, f.state(t)) || posts.Load() != postCount+1 {
			t.Fatal("history GET changed state or submitted a new command")
		}
		wrong := request(f.api, "GET", base+"/history?branchId="+domain.ID(), nil, f.cookie, "")
		if wrong.Code == 200 {
			t.Fatal("history HTTP crossed branch")
		}
		unauthorized := request(f.api, "GET", base+"/history"+query, nil, nil, "")
		if unauthorized.Code != 401 {
			t.Fatal("history HTTP omitted original authentication", unauthorized.Code)
		}
		wire("actual-http-history", history)
		wire("actual-http-record-index", index)
		settled := f.state(t)
		if tick, e = act.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID}); e != nil || !tick.Done || len(tick.Dispatch) != 0 || !bytes.Equal(settled, f.state(t)) {
			t.Fatal("replayed parent finish changed accepted package", tick, e)
		}
	} else {
		// A newer current head does not replace the fixed master; a changed current
		// adaptation does invalidate this old package before any publication.
		a = action("variant-save")
		var modified domain.SeriesVariantDraftV1
		raw, _ = json.Marshal(v.Variants[0].Draft)
		decode(raw, &modified)
		modified.Board.Elements[0].Y++
		a.VariantKey = v.Variants[0].Key
		a.ExpectedVariantRevision = v.Variants[0].Revision
		a.Draft = &modified
		call("POST", path+"/actions", a, 200)
		read()
		packageRequest.ExpectedRevision = v.Revision
		if _, e = f.api.SeriesLocal.PrepareSeriesPackage(ctx, scope, packageRequest); e == nil {
			t.Fatal("changed adaptation reused an old complete package")
		}
	}
	if providerCalls.Load() != 0 {
		t.Fatal("local complete package invoked provider")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID); e != nil {
		t.Fatal(e)
	}
	read()
	if v.Admission == nil || !reflect.DeepEqual(v.Admission.Request, &create) {
		t.Fatal("same actor viewer lost original proof")
	}
	call("POST", path+"/board-preview", render, 403)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID); e != nil {
		t.Fatal(e)
	}
	call("GET", path+"/admission"+query, nil, 401)
}
