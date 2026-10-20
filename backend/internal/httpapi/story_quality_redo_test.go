package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"orafo/internal/assets"
	"orafo/internal/data"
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
func TestStoryQualityRedoHTTPActualTwoSubjectsLostResponseOriginalGET(t *testing.T) {
	testStoryQualityRedoHTTP(t, false)
}
func TestStoryMediaBudgetHTTPLegacyTokensImageRedoAndGET(t *testing.T) {
	testStoryQualityRedoHTTP(t, true)
}
func TestStoryQualityBudgetExhaustedHTTPRejectAndOriginalRecovery(t *testing.T) {
	testStoryQualityRedoHTTP(t, false, false, true)
}
func testStoryQualityRedoHTTP(t *testing.T, legacyTokens bool, promptValidationOnly ...bool) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var providerCalls atomic.Int32
	var pngBytes bytes.Buffer
	if e := png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 1024, 1024))); e != nil {
		t.Fatal(e)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(domain.Row{"base_resp": domain.Row{"status_code": 0}, "data": domain.Row{"image_base64": []string{base64.StdEncoding.EncodeToString(pngBytes.Bytes())}}})
	}))
	defer provider.Close()
	channel := func(model string) gateway.Channel {
		return gateway.Channel{Endpoint: provider.URL + "/v1/image_generation", Model: model, APIKey: "synthetic-only", AllowHTTP: true}
	}
	g := &gateway.Gateway{Text: channel("mock-text"), Image: channel("image-01"), Video: channel("MiniMax-H3"), Speech: channel("qwen3-tts-flash"), ASR: channel("asr-1.0"), Client: provider.Client(), ImageProtocol: "minimax", VideoProtocol: "minimax", SpeechProtocol: "dashscope"}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	var saved harness.Skill
	for _, v := range harness.BuiltinSkills() {
		if v.ID == "orafo.story-short" && v.Version == "0.2.3" {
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

	call := func(method, path string, in, out any, status int) []byte {
		t.Helper()
		rr := request(f.api, method, path, in, f.cookie, f.csrf)
		if rr.Code != status {
			t.Fatalf("%s %s %d: %s", method, path, rr.Code, rr.Body.String())
		}
		if out != nil {
			if e := json.Unmarshal(rr.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
		return append([]byte{}, rr.Body.Bytes()...)
	}
	writeWire := func(name string, v any) {
		t.Helper()
		dir := os.Getenv("ORAFO_STORY_EXECUTION_WIRE")
		if dir == "" {
			return
		}
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		b, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name+".json"), b, 0600); e != nil {
			t.Fatal(e)
		}
	}
	in := harness.StoryMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.StoryMethodInputV1{Saved: &domain.StoryMethodSourceRefV1{SourceID: sourceReceipt.SourceID, SnapshotDigest: sourceReceipt.SnapshotDigest}, Visual: "still", Sound: "silent", Goal: "原角色方向保留，只拒绝未接受的场景方向"}, Budget: domain.StoryMethodBudgetV1{MaxProviderOperations: 8, MaxImages: 8, MaxOutputTokens: 8000, MaxLocalOperations: 100, MaxDurationSeconds: 7200}, MaxConcurrent: 1}
	if len(promptValidationOnly) > 1 && promptValidationOnly[1] {
		in.Budget.MaxImages = 2
		in.Budget.MaxProviderOperations = 2
	}
	var preview harness.StoryMethodPreviewV1
	call("POST", base+"preview", in, &preview, 200)
	call("POST", base+"invocations", harness.CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, nil, 200)
	projectionURL := base + "invocations/" + in.InvocationID + "?branchId=" + scope.BranchID
	projection := func() harness.StoryMethodInvocationV1 {
		var v harness.StoryMethodInvocationV1
		call("GET", projectionURL, nil, &v, 200)
		return v
	}
	action := func(group int, itemID string) domain.StoryMethodActionIdentityV1 {
		v := projection()
		g := v.Groups[group]
		it := g.Items[0]
		for _, candidate := range g.Items {
			if candidate.ID == itemID {
				it = candidate
			}
		}
		return domain.StoryMethodActionIdentityV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, GroupID: g.ID, ItemID: it.ID, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: g.Revision, ExpectedItemRevision: it.Revision, Generation: it.Generation, SourceDigest: v.SourceDigest}
	}
	step := func(group int, item string, op domain.StoryMethodStructureOperationV1) {
		var plan domain.StoryMethodStepPlanV1
		call("POST", base+"step-preview", domain.StoryMethodStepRequestV1{Action: action(group, item), Operation: op}, &plan, 200)
		call("POST", base+"steps", domain.StoryMethodExecuteStepV1{Plan: plan}, nil, 200)
	}
	v := projection()
	b := v.Source.Document.Blocks[1]
	requirement, proposal := domain.ID(), domain.ID()
	for _, op := range []domain.StoryMethodStructureOperationV1{
		{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: requirement, Text: b.Text, BlockID: b.ID, Start: 0, End: len([]rune(b.Text)), Disposition: "active"}},
		{Kind: "shot-propose", Propose: &domain.StoryMethodShotProposeV1{ID: proposal, RequirementID: requirement, Title: "原镜头", Description: "她在渡口举起伞", DurationSeconds: 4}},
		{Kind: "shot-apply", Apply: &domain.StoryMethodShotApplyV1{ProposalID: proposal, Confirmed: true}},
		{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: "character", Create: &domain.StoryMethodSubjectCreateV1{Title: "已采用角色", Description: "灰衣女孩", Protection: "衣服灰色"}, RequirementIDs: []string{requirement}}},
		{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: "location", Create: &domain.StoryMethodSubjectCreateV1{Title: "待核对茶壶屋", Description: "茶壶屋", Protection: "壶嘴左，把手右"}, RequirementIDs: []string{requirement}}},
	} {
		step(0, "", op)
	}
	a := action(0, "")
	var structure domain.StoryMethodStructureCheckV1
	call("POST", base+"structure-check", a, &structure, 200)
	if !structure.Ready {
		t.Fatal(structure)
	}
	call("POST", base+"structure-accept", domain.StoryMethodStageReviewV1{Action: a, CheckerDigest: structure.Digest, Reason: "明确两类主体及原镜映射"}, nil, 200)
	store := &assets.Service{Store: f.store, Root: t.TempDir()}
	activities := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir(), Authorize: func(ctx context.Context, ws, actor, project string) error {
		return f.store.CheckProject(ctx, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}}
	activities.Sink = func(ctx context.Context, run harness.Run, op string, file gateway.Artifact) (string, error) {
		_, take, e := store.RegisterOperationInBranchWithProvenance(ctx, f.actor, run.Scope.ProjectID, run.Scope.BranchID, run.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	activities.LoadAsset = func(ctx context.Context, sc harness.Scope, id string) ([]byte, error) {
		path, e := store.Resolve(ctx, f.actor, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(path)
	}
	svc.SetAssetLoader(activities.LoadAsset)
	v = projection()
	if len(v.Groups[1].Items) != 2 {
		t.Fatal("actual two subjects missing")
	}
	var control harness.StoryMethodControlV1
	var acceptedSibling harness.StoryMethodItemV1
	var acceptedTake string
	var legacyOperation string
	var legacyRow []byte
	var originalBudget []byte
	for index, item := range v.Groups[1].Items {
		mediaRequest := harness.StoryMethodMediaRequestV1{Action: action(1, item.ID), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: *item.EntityID, Revision: 1}, Generation: harness.StoryMethodMediaGenerationV1{Kind: "image", Prompt: "合成测试原图，不是实际质量验收", Size: "1024x1024"}, Budget: harness.Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
		if legacyTokens {
			mediaRequest.Budget.MaxOutputTokens = 4096
		}
		if len(promptValidationOnly) > 0 && promptValidationOnly[0] {
			assertStoryMediaPromptHTTP(t, f, base, mediaRequest, &providerCalls)
			return
		}
		var mp harness.StoryMethodMediaPreviewV1
		call("POST", base+"media-preview", mediaRequest, &mp, 200)
		call("POST", base+"media", harness.CreateStoryMethodMediaV1{Request: mediaRequest, ExpectedPreviewDigest: mp.Digest}, nil, 200)
		tick, e := activities.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID})
		if e != nil || len(tick.Dispatch) != 1 {
			t.Fatal(tick, e)
		}
		if _, e = svc.Repo.Transition(ctx, mp.RunID, harness.Running, ""); e != nil {
			t.Fatal(e)
		}
		result, e := activities.ExecuteStep(ctx, harness.StepInput{RunID: mp.RunID, Step: 1})
		if e != nil || result.Outcome != "completed" {
			t.Fatal(result, e)
		}
		if _, e = svc.Repo.Transition(ctx, mp.RunID, harness.Succeeded, ""); e != nil {
			t.Fatal(e)
		}
		if _, e = activities.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
			t.Fatal(e)
		}
		take := strings.TrimPrefix(result.Result.ArtifactRefs[0], "take:")
		cr := harness.StoryMethodCandidateRequestV1{Action: action(1, item.ID), RunID: mp.RunID, TakeID: take}
		var check harness.StoryMethodCandidateCheckV1
		call("POST", base+"candidate-check", cr, &check, 200)
		if index == 0 {
			var accepted harness.StoryMethodCandidateReceiptV1
			call("POST", base+"candidate-accept", harness.AcceptStoryMethodCandidateV1{Request: cr, ExpectedCheckerDigest: check.Digest, Reason: "合成人工检查，明确接受这一份"}, &accepted, 200)
			step(1, item.ID, domain.StoryMethodStructureOperationV1{Kind: "take-select", Adopt: &domain.StoryMethodAdoptV1{ResultID: accepted.ResultID}})
			acceptedTake = take
			acceptedSibling = projection().Groups[1].Items[0]
			if legacyTokens {
				// Synthetic preexisting allocation with only100 textual tokens left.
				// No production migration or request is permitted to rewrite it.
				legacyOperation = mp.OperationID
				if _, e = f.store.Pool.Exec(ctx, `UPDATE story_method_budget_allocations SET allocation=jsonb_set(allocation,'{outputTokens}','7900'::jsonb),state='consumed' WHERE operation_id=$1`, legacyOperation); e != nil {
					t.Fatal(e)
				}
				if e = f.store.Pool.QueryRow(ctx, `SELECT to_jsonb(b) FROM story_method_budget_allocations b WHERE operation_id=$1`, legacyOperation).Scan(&legacyRow); e != nil {
					t.Fatal(e)
				}
				if e = f.store.Pool.QueryRow(ctx, `SELECT budget FROM story_method_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&originalBudget); e != nil {
					t.Fatal(e)
				}
			}

		} else {
			control = harness.StoryMethodControlV1{Action: cr.Action, RunID: mp.RunID, Kind: "reject-candidate-redo", Reason: "壶嘴方向不符；保留原图 <>&😀", CandidateTakeID: take, ExpectedCheckerDigest: check.Digest}
		}
	}
	var exhaustedOriginal []byte
	if len(promptValidationOnly) > 1 && promptValidationOnly[1] {
		if e = f.store.Pool.QueryRow(ctx, `SELECT jsonb_build_object('budget',budget,'allocations',(SELECT jsonb_agg(to_jsonb(b) ORDER BY operation_id) FROM story_method_budget_allocations b WHERE invocation_id=$1)) FROM story_method_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&exhaustedOriginal); e != nil {
			t.Fatal(e)
		}
	}
	originalState := f.state(t)
	before := projection()
	var originalReply []byte
	var posts atomic.Int32
	lost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == base+"controls" {
			posts.Add(1)
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			if rr.Code != 200 {
				t.Errorf("control %d %s", rr.Code, rr.Body.String())
			}
			originalReply = append([]byte{}, rr.Body.Bytes()...)
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				conn.Close()
			}
			return
		}
		f.api.ServeHTTP(w, r)
	}))
	defer lost.Close()
	body, _ := json.Marshal(control)
	q, _ := http.NewRequest("POST", lost.URL+base+"controls", bytes.NewReader(body))
	q.AddCookie(f.cookie)
	q.Header.Set("Content-Type", "application/json")
	q.Header.Set("X-CSRF-Token", f.csrf)
	reply, err := lost.Client().Do(q)
	if err == nil {
		reply.Body.Close()
		t.Fatal("expected deliberate lost response")
	}
	var receipt harness.StoryMethodControlReceiptV1
	getURL := base + "invocations/" + in.InvocationID + "/controls/" + control.Action.MessageID + "?branchId=" + scope.BranchID
	recovered := call("GET", getURL, nil, &receipt, 200)
	if !bytes.Equal(recovered, originalReply) || posts.Load() != 1 || receipt.State != "applied" || receipt.RejectedCandidate == nil {
		t.Fatal("lost response recovery differs")
	}
	if !bytes.Equal(originalState, f.state(t)) {
		t.Fatal("rejection/GET changed business or produced Run")
	}
	after := projection()
	if !reflect.DeepEqual(acceptedSibling, after.Groups[1].Items[0]) || !reflect.DeepEqual(before.Groups[0], after.Groups[0]) || after.Groups[1].Items[1].Generation != 2 {
		t.Fatal("accepted sibling/upstream changed")
	}
	if len(promptValidationOnly) > 1 && promptValidationOnly[1] {
		item := after.Groups[1].Items[1]
		next := harness.StoryMethodMediaRequestV1{Action: action(1, item.ID), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: *item.EntityID, Revision: 1}, Generation: harness.StoryMethodMediaGenerationV1{Kind: "image", Prompt: "预算用尽后不能额外派发", Size: "1024x1024"}, Budget: harness.Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
		for _, v := range []struct {
			path string
			body any
		}{{"media-preview", next}, {"media", harness.CreateStoryMethodMediaV1{Request: next, ExpectedPreviewDigest: strings.Repeat("a", 64)}}} {
			raw := call("POST", base+v.path, v.body, nil, 409)
			if !bytes.Contains(raw, []byte("STORY_METHOD_BUDGET_EXCEEDED")) {
				t.Fatal("future media not budget blocked", string(raw))
			}
		}
		var actual []byte
		if e = f.store.Pool.QueryRow(ctx, `SELECT jsonb_build_object('budget',budget,'allocations',(SELECT jsonb_agg(to_jsonb(b) ORDER BY operation_id) FROM story_method_budget_allocations b WHERE invocation_id=$1)) FROM story_method_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&actual); e != nil || !bytes.Equal(actual, exhaustedOriginal) {
			t.Fatal("old budget/allocation changed", e)
		}
		if !bytes.Equal(originalState, f.state(t)) {
			t.Fatal("next blocked media changed business")
		}
	}
	var selected bool
	if e = f.store.Pool.QueryRow(ctx, `SELECT selected FROM takes WHERE id=$1`, acceptedTake).Scan(&selected); e != nil || !selected {
		t.Fatal("accepted sibling no longer adopted", e)
	}
	badScope := strings.Replace(getURL, "branchId="+scope.BranchID, "branchId="+domain.ID(), 1)
	denied := request(f.api, "GET", badScope, nil, f.cookie, "")
	if denied.Code != 503 || !strings.Contains(denied.Body.String(), "BRANCH_UNAVAILABLE") || strings.Contains(denied.Body.String(), "rejectedCandidate") {
		t.Fatal("unavailable branch did not fail closed", denied.Code)
	}
	outside := request(f.api, "GET", strings.Replace(getURL, in.InvocationID, domain.ID(), 1), nil, f.cookie, "")
	if outside.Code != 404 {
		t.Fatal("outside invocation scope", outside.Code)
	}
	var records harness.StoryMethodRecordsPageV1
	call("GET", base+"invocations/"+in.InvocationID+"/records?branchId="+scope.BranchID, nil, &records, 200)
	missing := call("GET", base+"invocations/"+in.InvocationID+"/controls/"+domain.ID()+"?branchId="+scope.BranchID, nil, nil, 200)
	if legacyTokens {
		var got, budget []byte
		if e = f.store.Pool.QueryRow(ctx, `SELECT to_jsonb(b) FROM story_method_budget_allocations b WHERE operation_id=$1`, legacyOperation).Scan(&got); e != nil || !bytes.Equal(got, legacyRow) {
			t.Fatal("old allocation changed or refunded", e)
		}
		if e = f.store.Pool.QueryRow(ctx, `SELECT budget FROM story_method_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&budget); e != nil || !bytes.Equal(budget, originalBudget) {
			t.Fatal("original budget changed", e)
		}
		var used int
		if e = f.store.Pool.QueryRow(ctx, `SELECT sum((allocation->>'outputTokens')::int) FROM story_method_budget_allocations WHERE invocation_id=$1`, in.InvocationID).Scan(&used); e != nil || used != 7900 {
			t.Fatal("new media reserved text tokens", used, e)
		}
	}
	if providerCalls.Load() != 2 {
		t.Fatal("quality rejection sent provider", providerCalls.Load())
	}
	for name, value := range map[string]any{"control-request": control, "control-applied": receipt, "control-not-found": json.RawMessage(missing), "projection-before": before, "projection-after": after, "records": records} {
		writeWire(name, value)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	call("POST", base+"controls", control, nil, 403)
	if !bytes.Equal(recovered, call("GET", getURL, nil, nil, 200)) {
		t.Fatal("viewer original recovery changed")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	revoked := request(f.api, "GET", getURL, nil, f.cookie, "")
	if revoked.Code != 401 && revoked.Code != 403 && revoked.Code != 404 {
		t.Fatal("revoked read")
	}
}
