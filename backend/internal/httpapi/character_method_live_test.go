package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"go.temporal.io/api/workflowservice/v1"
	"go.temporal.io/sdk/activity"
	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
	"go.temporal.io/sdk/workflow"
	"google.golang.org/protobuf/types/known/durationpb"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"orafo/internal/workflows"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

type characterHTTPProvider struct {
	t     *testing.T
	live  bool
	calls atomic.Int32
	refs  atomic.Int32
	first []byte
}

func newCharacterHTTPProvider(t *testing.T, live bool) *characterHTTPProvider {
	return &characterHTTPProvider{t: t, live: live}
}
func (p *characterHTTPProvider) serve(w http.ResponseWriter, r *http.Request) {
	if !p.live {
		p.t.Error("preview/admission/control made provider request")
		w.WriteHeader(500)
		return
	}
	n := p.calls.Add(1)
	var body struct {
		Width   int `json:"width"`
		Height  int `json:"height"`
		Subject []struct {
			Type string `json:"type"`
			File string `json:"image_file"`
		} `json:"subject_reference"`
	}
	if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
		p.t.Error(e)
	}
	if body.Width != 1024 || body.Height != 1024 {
		p.t.Error("actual provider dimensions missing")
	}
	if n > 1 {
		if len(body.Subject) != 1 || body.Subject[0].File != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(p.first) {
			p.t.Error("selected actual baseline bytes not used")
		}
		p.refs.Add(1)
	}
	im := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	for y := 0; y < 1024; y++ {
		for x := 0; x < 1024; x++ {
			im.SetRGBA(x, y, color.RGBA{uint8(n * 25), uint8(x % 255), uint8(y % 255), 255})
		}
	}
	var raw bytes.Buffer
	if e := png.Encode(&raw, im); e != nil {
		p.t.Error(e)
	}
	if n == 1 {
		p.first = append([]byte{}, raw.Bytes()...)
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"id": "explicit-synthetic-character-live", "base_resp": map[string]any{"status_code": 0}, "data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(raw.Bytes())}}})
}

// Actual HTTP, per-test PG schema, new Temporal namespace, original Production
// and Creative workflows, actual PNG/ZIP. Human review declarations here are
// synthetic transaction fixtures, not a claim about model/visual consistency.
func completeCharacterHTTPLive(t *testing.T, s *Server, store *data.Store, g *gateway.Gateway, p data.Principal, scope harness.Scope, in harness.CharacterMethodInvocationRequestV1, base string, cookie *http.Cookie, csrf string, provider *characterHTTPProvider) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	namespace := "character-package-" + domain.ID()
	address := os.Getenv("ORAFO_TEST_TEMPORAL_ADDRESS")
	nc, e := client.NewNamespaceClient(client.Options{HostPort: address})
	if e != nil {
		t.Fatal(e)
	}
	e = nc.Register(ctx, &workflowservice.RegisterNamespaceRequest{Namespace: namespace, Description: "Explicit isolated synthetic character-package acceptance", WorkflowExecutionRetentionPeriod: durationpb.New(24 * time.Hour)})
	nc.Close()
	if e != nil {
		t.Fatal(e)
	}
	tc, e := client.DialContext(ctx, client.Options{HostPort: address, Namespace: namespace})
	if e != nil {
		t.Fatal(e)
	}
	defer tc.Close()
	s.DomainMethods.Temporal = tc
	acts := &harness.Activities{Repo: s.DomainMethods.Repo, Gateway: g, SpoolRoot: t.TempDir()}
	acts.Authorize = func(c context.Context, ws, actor, project string) error {
		return store.CheckProject(c, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}
	acts.Sink = func(c context.Context, run harness.Run, op string, file gateway.Artifact) (string, error) {
		_, take, e := s.Assets.RegisterOperationInBranchWithProvenance(c, p, scope.ProjectID, scope.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	acts.LoadAsset = func(c context.Context, _ harness.Scope, id string) ([]byte, error) {
		path, e := s.Assets.Resolve(c, p, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(path)
	}
	s.DomainMethods.SetAssetLoader(acts.LoadAsset)
	startWorker := func() worker.Worker {
		w := worker.New(tc, workflows.TaskQueue, worker.Options{WorkerStopTimeout: time.Second, MaxConcurrentActivityExecutionSize: 4})
		workflows.RegisterProduction(w, acts)
		w.RegisterWorkflowWithOptions(workflows.Creative, workflow.RegisterOptions{Name: workflows.WorkflowName})
		w.RegisterActivityWithOptions(acts.Inspect, activity.RegisterOptions{Name: "RuntimeInspect"})
		w.RegisterActivityWithOptions(acts.SetState, activity.RegisterOptions{Name: "RuntimeSetState"})
		w.RegisterActivityWithOptions(acts.ExecuteStep, activity.RegisterOptions{Name: "RuntimeExecuteStep"})
		if e := w.Start(); e != nil {
			t.Fatal(e)
		}
		return w
	}
	w := startWorker()
	defer func() { w.Stop() }()
	workflowID := "orafo-plan-" + in.InvocationID
	completed := false
	defer func() {
		if !completed {
			_ = tc.CancelWorkflow(context.Background(), workflowID, "")
		}
	}()
	path := base + "/invocations/" + in.InvocationID
	query := "?branchId=" + scope.BranchID
	post := func(suffix string, input, out any) {
		t.Helper()
		resp := request(s, "POST", path+suffix, input, cookie, csrf)
		row := asRow(t, resp, 200)
		if state := domain.String(row, "state"); state == "rejected" {
			t.Fatalf("%s rejected: %s", suffix, resp.Body.String())
		}
		if out != nil {
			if e = json.Unmarshal(resp.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
	}
	read := func() harness.CharacterMethodViewV1 {
		t.Helper()
		resp := request(s, "GET", path+query, nil, cookie, "")
		asRow(t, resp, 200)
		var view harness.CharacterMethodViewV1
		if e = json.Unmarshal(resp.Body.Bytes(), &view); e != nil {
			t.Fatal(e)
		}
		return view
	}
	action := func() domain.CharacterMethodActionV1 {
		v := read()
		return domain.CharacterMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.SourceDigest}
	}
	post("/control", harness.CharacterMethodControlV1{Action: action(), Kind: "resume", Reason: "resume the original paused synthetic Run"}, nil)
	if e = s.DomainMethods.ProductionDispatchOnce(ctx); e != nil {
		t.Fatal(e)
	}
	waitCandidate := func(item string) harness.CharacterMethodGenerationViewV1 {
		t.Helper()
		for {
			view := read()
			for _, v := range view.Items {
				if v.ID == item && len(v.Generations) > 0 {
					g := v.Generations[len(v.Generations)-1]
					if g.State == "candidate" {
						return g
					}
					if g.State == "unknown" || g.State == "failed" || g.State == "cancelled" {
						t.Fatalf("candidate %s %s: %s", item, g.State, g.Reason)
					}
				}
			}
			select {
			case <-ctx.Done():
				t.Fatal("actual workflow candidate timeout", ctx.Err())
			case <-time.After(150 * time.Millisecond):
			}
		}
	}
	initial := read()
	directionID := ""
	for _, item := range initial.Items {
		if item.Kind == "direction" && item.Key == in.Input.Directions[0].ID {
			directionID = item.ID
		}
	}
	if directionID == "" {
		t.Fatal("original direction item missing")
	}
	direction := waitCandidate(directionID)
	if direction.Result == nil || direction.Result.Image == nil || provider.calls.Load() != 1 {
		t.Fatal("actual original direction result missing")
	}
	// Stop and restart only this test worker, with no provider in flight. The
	// persisted parent/child identities and original candidate survive unchanged.
	w.Stop()
	w = startWorker()
	again := read()
	same := false
	for _, item := range again.Items {
		if item.ID == directionID && len(item.Generations) == 1 && item.Generations[0].RunID == direction.RunID {
			same = true
		}
	}
	if !same || provider.calls.Load() != 1 {
		t.Fatal("worker restart replaced original direction")
	}
	post("/stage", harness.CharacterMethodStageRequestV1{Action: action(), Kind: "direction.select", ItemID: directionID, Generation: 1, ImageSHA256: direction.Result.Image.SHA256, Reason: "Explicit simulated human selection over synthetic PNG"}, nil)
	a := action()
	var plan domain.CharacterMethodViewPlanV1
	post("/view-plan-preview", a, &plan)
	post("/stage", harness.CharacterMethodStageRequestV1{Action: a, Kind: "view-plan.confirm", ExpectedPlanDigest: plan.Digest, Reason: "Confirm originally declared five slots and full budget"}, nil)
	runIDs := []string{direction.RunID}
	for _, slot := range plan.Slots {
		item := domain.CharacterMethodDerivedID(in.InvocationID, "item/view", slot.Slot.Key)
		media := harness.CharacterMethodMediaRequestV1{Action: action(), SessionID: domain.ID(), ItemID: item, Generation: 1}
		var preview harness.CharacterMethodMediaPreviewV1
		post("/media-preview", media, &preview)
		var accepted harness.CharacterMethodMediaReceiptV1
		post("/media", harness.CreateCharacterMethodMediaV1{Request: media, ExpectedPreviewDigest: preview.Digest}, &accepted)
		proof := waitCandidate(item)
		if proof.Result == nil || proof.Result.Candidate == nil {
			t.Fatal("real PNG candidate absent")
		}
		runIDs = append(runIDs, proof.RunID)
		review := domain.CharacterMethodReviewV1{ID: domain.ID(), ReviewerID: p.UserID, Candidate: *proof.Result.Candidate, IdentityVersionID: plan.Source.Identity.VersionID, IdentityContentHash: plan.Source.Identity.ContentHash, ComparedBaseline: plan.Request.Direction.Candidate, Decision: "accepted"}
		for _, key := range domain.CharacterMethodCheckKeysV1() {
			check := domain.CharacterMethodHumanCheckV1{Key: key, Visibility: "visible", State: "pass", Reason: "Explicit synthetic transaction human-check declaration"}
			if key == "identity.bodyDescription" || key == "identity.identityDescription" {
				check.Visibility = "undeclared"
				check.State = "not_applicable"
				check.Reason = "Original identity unknown; no image inference"
			}
			review.Checks = append(review.Checks, check)
		}
		post("/stage", harness.CharacterMethodStageRequestV1{Action: action(), Kind: "view.review", ItemID: item, Generation: 1, Review: &review, Reason: "Explicit synthetic fixture declaration, not model-quality evidence"}, nil)
	}
	if v := read(); v.Stage != "package" || v.UsedBudget.Images != 6 || provider.calls.Load() != 6 || provider.refs.Load() != 5 {
		t.Fatal("real image/human review accounting", v.Stage, v.UsedBudget)
	}
	a = action()
	var preview data.CharacterMethodPackagePreviewV1
	post("/package-preview", CharacterMethodPackagePreviewHTTPV1{Action: a, Name: "Synthetic fixed original character", Version: "1.0.0"}, &preview)
	publish := CharacterMethodPackageHTTPV1{Request: domain.CharacterMethodPackageRequestV1{Action: a, Name: preview.Manifest.Name, Version: preview.Manifest.Version, ExpectedManifestDigest: preview.Manifest.Digest}}
	var published, replay data.CharacterMethodPackageReceiptV1
	post("/package", publish, &published)
	post("/package", publish, &replay)
	if published.State != "applied" || replay.AssetID != published.AssetID || replay.CommandID != published.CommandID || replay.RequestHash != published.RequestHash {
		t.Fatal("actual publication original replay mismatch")
	}
	packagePath := base + "/packages/" + published.PackageID
	manifestResp := request(s, "GET", packagePath+query, nil, cookie, "")
	asRow(t, manifestResp, 200)
	download := request(s, "GET", packagePath+"/file"+query, nil, cookie, "")
	if download.Code != 200 {
		t.Fatal("download", download.Code, download.Body.String())
	}
	sum := sha256.Sum256(download.Body.Bytes())
	if hex.EncodeToString(sum[:]) != published.SHA256 || int64(download.Body.Len()) != published.Size {
		t.Fatal("actual downloaded ZIP mismatch")
	}
	archive, e := zip.NewReader(bytes.NewReader(download.Body.Bytes()), int64(download.Body.Len()))
	if e != nil {
		t.Fatal(e)
	}
	images := 0
	for _, f := range archive.File {
		if len(f.Name) > 7 && f.Name[:7] == "images/" {
			images++
		}
	}
	if images != 5 {
		t.Fatal("ZIP missing actual fixed images", images)
	}
	// Download detects changed physical bytes instead of serving a success body.
	actualPath, e := s.Assets.Resolve(ctx, p, published.AssetID)
	if e != nil {
		t.Fatal(e)
	}
	originalBytes, e := os.ReadFile(actualPath)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(actualPath, []byte("explicit synthetic corruption"), 0600); e != nil {
		t.Fatal(e)
	}
	corrupt := request(s, "GET", packagePath+"/file"+query, nil, cookie, "")
	if corrupt.Code == 200 {
		t.Fatal("corrupted ZIP served")
	}
	if e = os.WriteFile(actualPath, originalBytes, 0600); e != nil {
		t.Fatal(e)
	}
	target := domain.ID()
	payload, _ := json.Marshal(domain.Row{"id": target, "type": "shot", "title": "Synthetic fixed package target"})
	cmd := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: p.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Type: "entity.create", Payload: payload}
	asRow(t, request(s, "POST", "/api/v1/projects/"+scope.ProjectID+"/commands", cmd, cookie, csrf), 200)
	var sourceRevision int64
	if e = store.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, preview.Manifest.Source.Character.ID).Scan(&sourceRevision); e != nil {
		t.Fatal(e)
	}
	reuse := data.CharacterMethodReuseRequestV1{SchemaVersion: 1, CommandID: domain.ID(), BranchID: scope.BranchID, PackageID: published.PackageID, ManifestDigest: published.ManifestDigest, ImageTakeID: preview.Manifest.Entries[0].Candidate.Image.TakeID, SourceRevision: sourceRevision, TargetEntityID: target, TargetRevision: 1, Reason: "Explicit original fixed image reuse"}
	reuseResp := request(s, "POST", packagePath+"/reuse", reuse, cookie, csrf)
	asRow(t, reuseResp, 200)
	reuseGet := request(s, "GET", packagePath+"/reuse/"+reuse.CommandID+query, nil, cookie, "")
	var reuseReceipt data.CharacterMethodReuseReceiptV1
	if e = json.Unmarshal(reuseGet.Body.Bytes(), &reuseReceipt); e != nil || reuseGet.Code != 200 || reuseReceipt.State != "applied" || reuseReceipt.Result == nil || reuseReceipt.Result.CommandID != reuse.CommandID {
		t.Fatal("actual reuse recovery GET", reuseGet.Code, reuseReceipt, e)
	}
	asRow(t, request(s, "GET", packagePath+"/reuse/"+reuse.CommandID+query, nil, nil, ""), 401)
	asRow(t, request(s, "GET", base+"/packages/"+domain.ID()+"/reuse/"+reuse.CommandID+query, nil, cookie, ""), 404)

	if e = tc.GetWorkflow(ctx, workflowID, "").Get(ctx, nil); e != nil {
		t.Fatal("original Production workflow not complete", e)
	}
	completed = true
	var runs, attempts, packages, references int
	if e = store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM character_method_generations WHERE invocation_id=$1),(SELECT count(*) FROM runtime_attempts WHERE run_id=ANY($2)),(SELECT count(*) FROM character_method_packages WHERE invocation_id=$1),(SELECT count(*) FROM reference_bindings WHERE id=$3)`, in.InvocationID, runIDs, domain.CharacterMethodDerivedID(reuse.CommandID, "reference", "fixed-package")).Scan(&runs, &attempts, &packages, &references); e != nil || runs != 6 || attempts != 6 || packages != 1 || references != 1 || provider.calls.Load() != 6 {
		t.Fatal(runs, attempts, packages, references, e)
	}
	// Both actual workflow levels are present; these are not manually executed
	// Activities dressed up as a workflow result.
	history := tc.GetWorkflowHistory(ctx, workflowID, "", false, 0)
	events := 0
	for history.HasNext() {
		event, e := history.Next()
		if e != nil {
			t.Fatal(e)
		}
		if event.GetStartChildWorkflowExecutionInitiatedEventAttributes() != nil {
			events++
		}
	}
	if events != 6 {
		t.Fatal("original parent child history count", events)
	}
	if dir := os.Getenv("ORAFO_CHARACTER_WIRE_DIR"); dir != "" {
		dir = filepath.Join(dir, t.Name())
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		for name, raw := range map[string][]byte{"package-view": manifestResp.Body.Bytes(), "reuse-post": reuseResp.Body.Bytes(), "reuse-get": reuseGet.Body.Bytes()} {
			if e = os.WriteFile(filepath.Join(dir, name+".json"), raw, 0600); e != nil {
				t.Fatal(e)
			}
		}
		record, _ := json.MarshalIndent(domain.Row{"namespace": namespace, "taskQueue": workflows.TaskQueue, "workflowId": workflowID, "runIds": runIDs, "actualParentChildStarts": events, "actualRuns": runs, "actualAttempts": attempts, "localProviderPOSTs": provider.calls.Load(), "actualBinaryReferences": provider.refs.Load(), "packages": packages, "reuseReferences": references, "zipSHA256": published.SHA256, "zipBytes": published.Size, "workerRestart": true, "realProviderCalls": 0, "quality": "synthetic human declarations only"}, "", "  ")
		if e = os.WriteFile(filepath.Join(dir, "temporal-result.json"), record, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
