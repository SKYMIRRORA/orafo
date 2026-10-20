package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func storySubjectsHTTPFixture(t *testing.T) (assetSearchHTTPFixture, *harness.Service, harness.Scope, harness.StoryMethodInvocationRequestV1, *atomic.Int32) {
	t.Helper()
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	providerCalls := new(atomic.Int32)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		http.Error(w, "no provider call allowed", 500)
	}))
	t.Cleanup(provider.Close)
	channel := func(model string) gateway.Channel {
		return gateway.Channel{Endpoint: provider.URL, Model: model, APIKey: "synthetic-only", AllowHTTP: true}
	}
	g := &gateway.Gateway{Text: channel("mock-text"), Image: channel("image-01"), Video: channel("MiniMax-H3"), Speech: channel("qwen3-tts-flash"), ASR: channel("asr-1.0"), ImageProtocol: "minimax", VideoProtocol: "minimax", SpeechProtocol: "dashscope"}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	var saved harness.Skill
	for _, v := range harness.BuiltinSkills() {
		if v.ID == "orafo.story-short" && v.Version == "0.2.1" {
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
	in := harness.StoryMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.StoryMethodInputV1{Saved: &domain.StoryMethodSourceRefV1{SourceID: sourceReceipt.SourceID, SnapshotDigest: sourceReceipt.SnapshotDigest}, Visual: "video", Sound: "voice", Goal: "保留人工原稿，再明确补齐分镜"}, Budget: domain.StoryMethodBudgetV1{MaxProviderOperations: 100, MaxImages: 36, MaxVideos: 36, MaxSpeechSegments: 28, MaxOutputTokens: 100000, MaxLocalOperations: 100, MaxDurationSeconds: 86400}, MaxConcurrent: 2}

	preview, e := svc.Repo.PreviewStoryMethodInvocation(ctx, scope, in, g)
	if e != nil {
		t.Fatal(e)
	}
	if r, e := svc.Repo.CreateStoryMethodInvocation(ctx, scope, harness.CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, g); e != nil || r.State != "accepted" {
		t.Fatal(r, e)
	}
	return f, svc, scope, in, providerCalls
}
func TestStoryMethodSubjectsHTTPAtomicReopenLostResponseScopedGET(t *testing.T) {
	f, svc, sc, in, calls := storySubjectsHTTPFixture(t)
	ctx := context.Background()
	base := "/api/v1/projects/" + sc.ProjectID + "/story-method/"
	wire := func(name string, raw []byte) {
		t.Helper()
		if root := os.Getenv("ORAFO_STORY_SUBJECT_WIRE"); root != "" {
			root = filepath.Join(root, "http")
			if e := os.MkdirAll(root, 0700); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(filepath.Join(root, name+".json"), raw, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	post := func(path string, body, out any) []byte {
		t.Helper()
		r := request(f.api, "POST", base+path, body, f.cookie, f.csrf)
		if r.Code != 200 {
			t.Fatalf("%s %d %s", path, r.Code, r.Body.String())
		}
		if out != nil {
			if e := json.Unmarshal(r.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
		return append([]byte{}, r.Body.Bytes()...)
	}
	action := func() domain.StoryMethodActionIdentityV1 {
		t.Helper()
		v, e := svc.Repo.StoryMethodInvocation(ctx, sc, in.InvocationID)
		if e != nil {
			t.Fatal(e)
		}
		g := v.Groups[0]
		i := g.Items[0]
		return domain.StoryMethodActionIdentityV1{SchemaVersion: 1, MessageID: domain.ID(), InvocationID: in.InvocationID, BranchID: sc.BranchID, GroupID: g.ID, ItemID: i.ID, Generation: i.Generation, SourceDigest: v.SourceDigest, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: g.Revision, ExpectedItemRevision: i.Revision}
	}
	v, e := svc.Repo.StoryMethodInvocation(ctx, sc, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	block := v.Source.Document.Blocks[1]
	req, proposal := domain.ID(), domain.ID()
	for _, op := range []domain.StoryMethodStructureOperationV1{{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: req, Text: "原话动作", BlockID: block.ID, Start: 0, End: len([]rune(block.Text)), Disposition: "active"}}, {Kind: "shot-propose", Propose: &domain.StoryMethodShotProposeV1{ID: proposal, RequirementID: req, Title: "原镜", Description: block.Text, DurationSeconds: 4}}, {Kind: "shot-apply", Apply: &domain.StoryMethodShotApplyV1{ProposalID: proposal, Confirmed: true}}} {
		var p domain.StoryMethodStepPlanV1
		post("step-preview", domain.StoryMethodStepRequestV1{Action: action(), Operation: op}, &p)
		var r domain.StoryMethodStepReceiptV1
		post("steps", domain.StoryMethodExecuteStepV1{Plan: p}, &r)
		if r.State != "applied" {
			t.Fatal(r)
		}
	}
	a := action()
	var check domain.StoryMethodStructureCheckV1
	post("structure-check", a, &check)
	post("structure-accept", domain.StoryMethodStageReviewV1{Action: a, CheckerDigest: check.Digest, Reason: "明确确认原结构"}, nil)
	reopen := domain.StoryMethodReopenRequestV1{Action: action(), Reason: "原话含道具，明确返回登记"}
	var plan domain.StoryMethodReopenPlanV1
	wire("reopen-preview", post("structure-reopen-preview", reopen, &plan))
	state := f.state(t)
	var original []byte
	var posts atomic.Int32
	lost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts.Add(1)
		rr := httptest.NewRecorder()
		f.api.ServeHTTP(rr, r)
		if rr.Code != 200 {
			t.Errorf("before lost response %d %s", rr.Code, rr.Body.String())
		}
		original = append([]byte{}, rr.Body.Bytes()...)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "9999999")
		w.WriteHeader(200)
		w.Write(original[:16])
	}))
	defer lost.Close()
	b, _ := json.Marshal(domain.ExecuteStoryMethodReopenV1{Plan: plan})
	q, _ := http.NewRequest("POST", lost.URL+base+"structure-reopens", bytes.NewReader(b))
	q.AddCookie(f.cookie)
	q.Header.Set("X-CSRF-Token", f.csrf)
	q.Header.Set("Content-Type", "application/json")
	response, e := lost.Client().Do(q)
	if e != nil {
		t.Fatal(e)
	}
	_, e = io.ReadAll(response.Body)
	response.Body.Close()
	if e == nil {
		t.Fatal("lost response unexpectedly complete")
	}
	if posts.Load() != 1 || !bytes.Equal(state, f.state(t)) {
		t.Fatal("reopen changed legacy business or repeated POST")
	}
	getPath := base + "invocations/" + in.InvocationID + "/structure-reopens/" + reopen.Action.MessageID + "?branchId=" + sc.BranchID
	get := request(f.api, "GET", getPath, nil, f.cookie, "")
	if get.Code != 200 || !bytes.Equal(get.Body.Bytes(), original) || !bytes.Equal(state, f.state(t)) {
		t.Fatal("original GET did not recover exact readonly receipt", get.Code, get.Body.String())
	}
	wire("reopen-applied", original)
	wire("reopen-get", get.Body.Bytes())
	wrong := request(f.api, "GET", base+"invocations/"+domain.ID()+"/structure-reopens/"+reopen.Action.MessageID+"?branchId="+sc.BranchID, nil, f.cookie, "")
	if wrong.Code != 404 {
		t.Fatal("cross invocation proof leaked", wrong.Code)
	}
	missing := request(f.api, "GET", base+"invocations/"+in.InvocationID+"/structure-reopens/"+domain.ID()+"?branchId="+sc.BranchID, nil, f.cookie, "")
	if missing.Code != 200 {
		t.Fatal(missing.Code)
	}
	wire("reopen-not-found", missing.Body.Bytes())
	op := domain.StoryMethodStructureOperationV1{Kind: "subject-associate", Subject: &domain.StoryMethodSubjectV1{Kind: "prop", Create: &domain.StoryMethodSubjectCreateV1{Title: "茶壶", Description: "青色茶壶 <>&😀", Protection: "保留 English 与作者 UUID 346973d4-4619-41e3-ac9b-cc260405cb0e"}, RequirementIDs: []string{req}}}
	var sp domain.StoryMethodStepPlanV1
	wire("subject-preview", post("step-preview", domain.StoryMethodStepRequestV1{Action: action(), Operation: op}, &sp))
	var sr domain.StoryMethodStepReceiptV1
	wire("subject-applied", post("steps", domain.StoryMethodExecuteStepV1{Plan: sp}, &sr))
	if sr.State != "applied" {
		t.Fatal(sr)
	}
	records := request(f.api, "GET", base+"invocations/"+in.InvocationID+"/records?branchId="+sc.BranchID, nil, f.cookie, "")
	if records.Code != 200 {
		t.Fatal(records.Code, records.Body.String())
	}
	wire("records", records.Body.Bytes())
	bad := plan
	bad.Request.Reason = "同原身份改内容"
	bad.Digest = ""
	raw, _ := json.Marshal(bad)
	bad.Digest = domain.ScriptHash(string(raw))
	conflict := request(f.api, "POST", base+"structure-reopens", domain.ExecuteStoryMethodReopenV1{Plan: bad}, f.cookie, f.csrf)
	if conflict.Code == 200 {
		t.Fatal("changed original payload accepted")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if r := request(f.api, "GET", getPath, nil, f.cookie, ""); r.Code != 200 || !bytes.Equal(r.Body.Bytes(), original) {
		t.Fatal("own historical receipt lost after viewer downgrade")
	}
	if r := request(f.api, "POST", base+"structure-reopens", domain.ExecuteStoryMethodReopenV1{Plan: plan}, f.cookie, f.csrf); r.Code != 403 {
		t.Fatal("viewer reopened", r.Code)
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if r := request(f.api, "GET", getPath, nil, f.cookie, ""); r.Code == 200 {
		t.Fatal("revoked actor read proof")
	}
	if calls.Load() != 0 {
		t.Fatal("metadata called provider")
	}
}

func TestStoryMethodReopenHTTPDatabaseUnavailableIsNotAbsence(t *testing.T) {
	f, _, sc, in, _ := storySubjectsHTTPFixture(t)
	if _, e := f.store.Pool.Exec(context.Background(), `ALTER TABLE story_method_actions RENAME TO unavailable_story_method_actions`); e != nil {
		t.Fatal(e)
	}
	path := "/api/v1/projects/" + sc.ProjectID + "/story-method/invocations/" + in.InvocationID + "/structure-reopens/" + domain.ID() + "?branchId=" + sc.BranchID
	r := request(f.api, "GET", path, nil, f.cookie, "")
	if r.Code != 503 || bytes.Contains(r.Body.Bytes(), []byte("not_found")) {
		t.Fatal("database error became absence", r.Code, r.Body.String())
	}
}
