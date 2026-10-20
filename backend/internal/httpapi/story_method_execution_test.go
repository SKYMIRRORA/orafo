package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// This is the real HTTP+PG boundary. A local fail-closed provider records any
// accidental dispatch; the installed definition is the shipped fixed builtin.
func TestStoryMethodExecutionHTTPOriginalAdmissionAndStepDropRecover(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var providerCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		http.Error(w, "no provider call allowed", 500)
	}))
	defer provider.Close()
	channel := func(model string) gateway.Channel {
		return gateway.Channel{Endpoint: provider.URL, Model: model, APIKey: "synthetic-only", AllowHTTP: true}
	}
	g := &gateway.Gateway{Text: channel("mock-text"), Image: channel("image-01"), Video: channel("MiniMax-H3"), Speech: channel("qwen3-tts-flash"), ASR: channel("asr-1.0"), ImageProtocol: "minimax", VideoProtocol: "minimax", SpeechProtocol: "dashscope"}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	var saved harness.Skill
	for _, v := range harness.BuiltinSkills() {
		if v.ID == "orafo.story-short" && v.Version == "0.2.0" {
			saved = v
		}
	}
	if saved.DomainExecution == nil || saved.DomainExecution.Story == nil {
		t.Fatal("shipped Story method unavailable")
	}
	var e error
	install := domain.ID()
	ref := saved.ID + "@" + saved.Version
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
	prefix := "/api/v1/projects/" + f.project.ID
	entity, script := domain.ID(), domain.ID()
	text := "外景·渡口\n\n她举起伞🙂。<>&"
	parsed := domain.ParseScript(text, false)
	for _, cmd := range []domain.Command{textHTTPCommand(f, "entity.create", domain.Row{"id": entity, "type": "script", "title": "人工原稿", "content": text}, nil, nil), textHTTPCommand(f, "script.initialize", domain.Row{"id": script, "entityId": entity, "blocks": parsed.Blocks, "scenes": parsed.Scenes}, []string{entity}, map[string]int64{entity: 1})} {
		asRow(t, request(f.api, "POST", prefix+"/commands", cmd, f.cookie, f.csrf), 200)
	}
	source := domain.StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: script, ScriptRevision: 1}
	sourcePreview, e := f.store.PreviewStoryMethodSource(ctx, f.actor, f.project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: scope.BranchID, Source: source})
	if e != nil {
		t.Fatal(e)
	}
	sourceReceipt, e := f.store.CaptureStoryMethodSource(ctx, f.actor, f.project.ID, domain.StoryMethodSourceCaptureRequestV1{SchemaVersion: 1, SourceID: domain.ID(), BranchID: scope.BranchID, Source: source, ExpectedSnapshotDigest: sourcePreview.SnapshotDigest})
	if e != nil || sourceReceipt.State != "accepted" {
		t.Fatal(e, sourceReceipt)
	}
	base := prefix + "/story-method/"
	createPath, stepPath := base+"invocations", base+"steps"
	var admissionDropped, stepDropped atomic.Bool
	var admissionPOSTs, stepPOSTs atomic.Int32
	var endingPOSTs atomic.Int32
	var endingDropped atomic.Bool
	replies := make(chan []byte, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lose := false
		if r.Method == "POST" && r.URL.Path == createPath {
			admissionPOSTs.Add(1)
			lose = !admissionDropped.Swap(true)
		}
		if r.Method == "POST" && r.URL.Path == stepPath {
			stepPOSTs.Add(1)
			lose = !stepDropped.Swap(true)
		}
		if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/endings") {
			endingPOSTs.Add(1)
			lose = !endingDropped.Swap(true)
		}
		if lose {
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			if rr.Code != 200 {
				t.Errorf("before dropped transport %d %s", rr.Code, rr.Body.String())
			}
			replies <- append([]byte{}, rr.Body.Bytes()...)
			c, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			c.Close()
			return
		}
		f.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	call := func(method, path string, body any, status int) []byte {
		t.Helper()
		b, _ := json.Marshal(body)
		q, _ := http.NewRequest(method, server.URL+path, bytes.NewReader(b))
		q.AddCookie(f.cookie)
		q.Header.Set("Content-Type", "application/json")
		if method != "GET" {
			q.Header.Set("X-CSRF-Token", f.csrf)
		}
		r, e := server.Client().Do(q)
		if status == 0 {
			if e == nil {
				r.Body.Close()
				t.Fatal("response was not dropped")
			}
			return nil
		}
		if e != nil {
			t.Fatal(e)
		}
		defer r.Body.Close()
		b, e = io.ReadAll(r.Body)
		if e != nil || r.StatusCode != status {
			t.Fatalf("%s %s: status %d want%d %s %v", method, path, r.StatusCode, status, b, e)
		}
		if status < 300 && r.Header.Get("Cache-Control") != "private, no-store" {
			t.Fatal("cacheable scope record")
		}
		return b
	}
	decode := func(raw []byte, v any) {
		t.Helper()
		if e := json.Unmarshal(raw, v); e != nil {
			t.Fatal(e)
		}
	}
	wire := func(name string, v any) {
		t.Helper()
		root := os.Getenv("ORAFO_STORY_EXECUTION_WIRE")
		if root == "" {
			return
		}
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
	in := harness.StoryMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.StoryMethodInputV1{Saved: &domain.StoryMethodSourceRefV1{SourceID: sourceReceipt.SourceID, SnapshotDigest: sourceReceipt.SnapshotDigest}, Visual: "video", Sound: "voice", Goal: "保留人工原稿，再明确补齐分镜"}, Budget: domain.StoryMethodBudgetV1{MaxProviderOperations: 100, MaxImages: 36, MaxVideos: 36, MaxSpeechSegments: 28, MaxOutputTokens: 100000, MaxLocalOperations: 100, MaxDurationSeconds: 86400}, MaxConcurrent: 2}
	before := f.state(t)
	var preview harness.StoryMethodPreviewV1
	decode(call("POST", base+"preview", in, 200), &preview)
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("readonly method preview wrote business")
	}
	create := harness.CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	call("POST", createPath, create, 0)
	originalAdmission := <-replies
	admittedState := f.state(t)
	receiptPath := base + "admissions/" + in.InvocationID + "?branchId=" + scope.BranchID
	recovered := call("GET", receiptPath, nil, 200)
	if !bytes.Equal(originalAdmission, recovered) || admissionPOSTs.Load() != 1 || !bytes.Equal(admittedState, f.state(t)) {
		t.Fatal("admission GET changed original or wrote another task")
	}
	var beforeSnapshot, afterSnapshot struct{ Snapshot domain.Snapshot }
	decode(before, &beforeSnapshot)
	decode(admittedState, &afterSnapshot)
	if !reflect.DeepEqual(beforeSnapshot, afterSnapshot) {
		t.Fatal("admission wrote legacy business snapshot")
	}
	before = admittedState
	var admission harness.StoryMethodAdmissionV1
	decode(recovered, &admission)
	if admission.State != "accepted" || !reflect.DeepEqual(admission.Request, &create) {
		t.Fatal("accepted semantic mismatch")
	}
	projectionPath := base + "invocations/" + in.InvocationID + "?branchId=" + scope.BranchID
	var projection harness.StoryMethodInvocationV1
	decode(call("GET", projectionPath, nil, 200), &projection)
	if projection.Admission == nil || projection.Source == nil || len(projection.Groups) != 6 {
		t.Fatal("missing exact original")
	}
	group, item := projection.Groups[0], projection.Groups[0].Items[0]
	block := projection.Source.Document.Blocks[1]
	step := domain.StoryMethodStepRequestV1{Action: domain.StoryMethodActionIdentityV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, GroupID: group.ID, ItemID: item.ID, ExpectedInvocationRevision: projection.Revision, ExpectedGroupRevision: group.Revision, ExpectedItemRevision: item.Revision, Generation: item.Generation, SourceDigest: projection.SourceDigest}, Operation: domain.StoryMethodStructureOperationV1{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: domain.ID(), Text: "保留举伞动作", BlockID: block.ID, Start: 0, End: len([]rune(block.Text)), Disposition: "active"}}}
	var plan domain.StoryMethodStepPlanV1
	decode(call("POST", base+"step-preview", step, 200), &plan)
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("step preview wrote legacy source")
	}
	execution := domain.StoryMethodExecuteStepV1{Plan: plan}
	call("POST", stepPath, execution, 0)
	originalStep := <-replies
	stepReceiptPath := base + "invocations/" + in.InvocationID + "/steps/" + step.Action.MessageID + "?branchId=" + scope.BranchID
	after := f.state(t)
	stepGET := call("GET", stepReceiptPath, nil, 200)
	if !bytes.Equal(originalStep, stepGET) || stepPOSTs.Load() != 1 || !bytes.Equal(after, f.state(t)) {
		t.Fatal("step recovery sent another command")
	}
	var result domain.StoryMethodStepReceiptV1
	decode(stepGET, &result)
	if result.State != "applied" {
		t.Fatal(result)
	}
	bad := create
	bad.Request.InvocationID = domain.ID()
	bad.ExpectedPlanDigest = strings.Repeat("e", 64)
	rejected := call("POST", createPath, bad, 409)
	rejectedGET := call("GET", base+"admissions/"+bad.Request.InvocationID+"?branchId="+scope.BranchID, nil, 200)
	if !bytes.Equal(rejected, rejectedGET) {
		t.Fatal("durable rejection changed")
	}
	missing := call("GET", base+"admissions/"+domain.ID()+"?branchId="+scope.BranchID, nil, 200)
	var history harness.StoryMethodHistoryPageV1
	decode(call("GET", base+"invocations?branchId="+scope.BranchID+"&limit=1", nil, 200), &history)
	if len(history.Items) != 1 || history.Items[0].InvocationID != in.InvocationID {
		t.Fatal("history omitted actual accepted production", history)
	}
	var records harness.StoryMethodRecordsPageV1
	decode(call("GET", base+"invocations/"+in.InvocationID+"/records?branchId="+scope.BranchID, nil, 200), &records)
	if len(records.Records) != 3 {
		t.Fatal("source/admission/step proofs unavailable", records)
	}
	decode(call("GET", projectionPath, nil, 200), &projection)
	ending := harness.StoryMethodEndingRequestV1{SchemaVersion: 1, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedInvocationRevision: projection.Revision, Reason: "保留已保存原稿，结束此片 <>&"}
	endingPath := base + "invocations/" + in.InvocationID + "/endings"
	call("POST", endingPath, ending, 0)
	originalEnding := <-replies
	endingGET := call("GET", endingPath+"/"+ending.MessageID+"?branchId="+scope.BranchID, nil, 200)
	if !bytes.Equal(originalEnding, endingGET) || endingPOSTs.Load() != 1 || !bytes.Equal(after, f.state(t)) {
		t.Fatal("GET did not preserve original ending/business snapshot")
	}
	activities := &harness.Activities{Repo: svc.Repo, Gateway: g}
	ended, e := activities.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || !ended.Done {
		t.Fatal(ended, e)
	}
	var final harness.StoryMethodInvocationV1
	decode(call("GET", projectionPath, nil, 200), &final)
	if final.Lifecycle != "ended" || final.State != harness.Cancelled {
		t.Fatal(final)
	}
	wire("history", history)
	wire("source-receipt", sourceReceipt)
	wire("records", records)
	wire("ending-request", ending)
	wire("ending-receipt", json.RawMessage(endingGET))
	wire("ended-projection", final)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(recovered, call("GET", receiptPath, nil, 200)) || !bytes.Equal(stepGET, call("GET", stepReceiptPath, nil, 200)) {
		t.Fatal("original actor downgrade lost proof")
	}
	call("POST", stepPath, execution, 403)
	if !bytes.Equal(endingGET, call("GET", endingPath+"/"+ending.MessageID+"?branchId="+scope.BranchID, nil, 200)) {
		t.Fatal("viewer lost own ending proof")
	}
	call("POST", endingPath, ending, 403)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	revoked := request(f.api, "GET", projectionPath, nil, f.cookie, "")
	if revoked.Code != 401 && revoked.Code != 403 && revoked.Code != 404 {
		t.Fatal("revoked actor read projection")
	}
	if providerCalls.Load() != 0 {
		t.Fatal("HTTP metadata dispatched provider")
	}
	for name, v := range map[string]any{"preview-request": in, "preview": preview, "create-request": create, "admission": admission, "projection": projection, "step-request": step, "step-plan": plan, "step-execute": execution, "step-receipt": result, "rejected": json.RawMessage(rejectedGET), "not-found": json.RawMessage(missing), "recovery-oracle": domain.Row{"admissionOriginalPOSTs": 1, "stepOriginalPOSTs": 1, "recoveryExtraPOSTs": 0, "providerCalls": providerCalls.Load(), "originalReadAfterViewerDowngrade": true, "revokedReadBlocked": true}} {
		wire(name, v)
	}
}
