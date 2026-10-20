package httpapi

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func TestStoryMethodImportHTTPActualOriginalDropGETAndRevokedEdit(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var pngBytes bytes.Buffer
	png.Encode(&pngBytes, image.NewRGBA(image.Rect(0, 0, 1536, 1024)))
	var providerCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"image_base64": []string{base64.StdEncoding.EncodeToString(pngBytes.Bytes())}}})
	}))
	defer provider.Close()
	ch := func(model string) gateway.Channel {
		return gateway.Channel{Endpoint: provider.URL, Model: model, APIKey: "synthetic-only", AllowHTTP: true}
	}
	g := &gateway.Gateway{Text: ch("mock-text"), Image: ch("image-01"), Video: ch("MiniMax-H3"), Speech: ch("qwen3-tts-flash"), ASR: ch("asr-1.0"), ImageProtocol: "minimax", VideoProtocol: "minimax", SpeechProtocol: "dashscope", Client: provider.Client()}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	a := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir()}
	a.Authorize = func(c context.Context, w, u, p string) error {
		return f.store.CheckProject(c, data.Principal{WorkspaceID: w, UserID: u}, p)
	}
	a.LoadAsset = func(c context.Context, s harness.Scope, id string) ([]byte, error) {
		p, e := f.api.Assets.Resolve(c, f.actor, id)
		if e != nil {
			return nil, e
		}
		return os.ReadFile(p)
	}
	svc.SetAssetLoader(a.LoadAsset)
	a.Sink = func(c context.Context, r harness.Run, op string, file gateway.Artifact) (string, error) {
		_, take, e := f.api.Assets.RegisterOperationInBranchWithProvenance(c, f.actor, r.Scope.ProjectID, r.Scope.BranchID, r.Scope.ObjectIDs[0], op, file.Name, file.MIME, bytes.NewReader(file.Data), domain.Row(file.Provenance))
		return "take:" + take.ID, e
	}
	install, ref := domain.ID(), "orafo.story-short@0.2.4"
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
	char, entity, script := domain.ID(), domain.ID(), domain.ID()
	text := "外景·渡口\n\n她举起伞。"
	parsed := domain.ParseScript(text, false)
	parsed.Blocks[1].SpeakerEntityID = char
	for _, c := range []domain.Command{textHTTPCommand(f, "entity.create", domain.Row{"id": char, "type": "character", "title": "渡口女孩", "content": "短发，深蓝雨伞"}, nil, nil), textHTTPCommand(f, "entity.create", domain.Row{"id": entity, "type": "script", "title": "真实HTTP原稿", "content": text}, nil, nil), textHTTPCommand(f, "script.initialize", domain.Row{"id": script, "entityId": entity, "blocks": parsed.Blocks, "scenes": parsed.Scenes}, []string{entity}, map[string]int64{entity: 1})} {
		if _, e := f.store.Execute(ctx, f.actor, c); e != nil {
			t.Fatal(e)
		}
	}
	selection := domain.StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: script, ScriptRevision: 1}
	create := func(sel domain.StoryMethodSourceSelectionV1) string {
		p, e := f.store.PreviewStoryMethodSource(ctx, f.actor, f.project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: scope.BranchID, Source: sel})
		if e != nil {
			t.Fatal(e)
		}
		c, e := f.store.CaptureStoryMethodSource(ctx, f.actor, f.project.ID, domain.StoryMethodSourceCaptureRequestV1{SchemaVersion: 1, SourceID: domain.ID(), BranchID: scope.BranchID, Source: sel, ExpectedSnapshotDigest: p.SnapshotDigest})
		if e != nil {
			t.Fatal(e)
		}
		in := harness.StoryMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.StoryMethodInputV1{Saved: &domain.StoryMethodSourceRefV1{SourceID: c.SourceID, SnapshotDigest: c.SnapshotDigest}, Visual: "still", Sound: "silent", Goal: "明确保留同一原稿与实际身份"}, Budget: domain.StoryMethodBudgetV1{MaxProviderOperations: 12, MaxImages: 6, MaxOutputTokens: 65536, MaxLocalOperations: 100, MaxDurationSeconds: 14400}, MaxConcurrent: 1}
		pv, e := svc.Repo.PreviewStoryMethodInvocation(ctx, scope, in, g)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = svc.Repo.CreateStoryMethodInvocation(ctx, scope, harness.CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: pv.PlanDigest}, g); e != nil {
			t.Fatal(e)
		}
		return in.InvocationID
	}
	action := func(parent string, index int) domain.StoryMethodActionIdentityV1 {
		v, e := svc.Repo.StoryMethodInvocation(ctx, scope, parent)
		if e != nil {
			t.Fatal(e)
		}
		gr := v.Groups[index]
		it := gr.Items[0]
		return domain.StoryMethodActionIdentityV1{SchemaVersion: 1, InvocationID: parent, MessageID: domain.ID(), BranchID: scope.BranchID, GroupID: gr.ID, ItemID: it.ID, Generation: it.Generation, ExpectedInvocationRevision: v.Revision, ExpectedGroupRevision: gr.Revision, ExpectedItemRevision: it.Revision, SourceDigest: v.SourceDigest}
	}
	acceptStructure := func(parent string) {
		q := action(parent, 0)
		c, e := f.store.CheckStoryMethodStructure(ctx, f.actor, f.project.ID, q)
		if e != nil || !c.Ready {
			t.Fatal(c, e)
		}
		if _, e = f.store.AcceptStoryMethodStructure(ctx, f.actor, f.project.ID, domain.StoryMethodStageReviewV1{Action: q, CheckerDigest: c.Digest, Reason: "独立核对原文镜头对应"}); e != nil {
			t.Fatal(e)
		}
	}
	old := create(selection)
	reqID, proposal := domain.ID(), domain.ID()
	for _, op := range []domain.StoryMethodStructureOperationV1{{Kind: "requirement-upsert", Requirement: &domain.StoryMethodRequirementV1{ID: reqID, Text: "举起伞", BlockID: parsed.Blocks[1].ID, Start: 1, End: 4, Disposition: "active"}}, {Kind: "shot-propose", Propose: &domain.StoryMethodShotProposeV1{ID: proposal, RequirementID: reqID, Title: "举伞", Description: "女孩举起伞", DurationSeconds: 4}}, {Kind: "shot-apply", Apply: &domain.StoryMethodShotApplyV1{ProposalID: proposal, Confirmed: true}}} {
		q := domain.StoryMethodStepRequestV1{Action: action(old, 0), Operation: op}
		p, e := f.store.PreviewStoryMethodStep(ctx, f.actor, f.project.ID, q)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.store.ExecuteStoryMethodStep(ctx, f.actor, f.project.ID, domain.StoryMethodExecuteStepV1{Plan: p}); e != nil {
			t.Fatal(e)
		}
	}
	acceptStructure(old)
	media := harness.StoryMethodMediaRequestV1{Action: action(old, 1), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: char, Revision: 1}, Generation: harness.StoryMethodMediaGenerationV1{Kind: "image", Prompt: "女孩短发，持深蓝雨伞，单个清晰方向。", Size: "1536x1024"}, Budget: harness.Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1000, MaxDurationSeconds: 300}}
	pv, e := svc.PreviewStoryMethodMedia(ctx, scope, media)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = svc.CreateStoryMethodMedia(ctx, scope, harness.CreateStoryMethodMediaV1{Request: media, ExpectedPreviewDigest: pv.Digest}); e != nil {
		t.Fatal(e)
	}
	tick, e := a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: old})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	dispatch := tick.Dispatch[0]
	if _, e = a.SetState(ctx, harness.StateChange{RunID: dispatch.RunID, State: harness.Running, Reason: "explicit workflow-state fixture"}); e != nil {
		t.Fatal(e)
	}
	result, e := a.ExecuteStep(ctx, harness.StepInput{RunID: dispatch.RunID, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	if _, e = a.SetState(ctx, harness.StateChange{RunID: dispatch.RunID, State: harness.Succeeded, Reason: "real mock original stored"}); e != nil {
		t.Fatal(e)
	}
	if _, e = a.ProductionFinish(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	cq := harness.StoryMethodCandidateRequestV1{Action: action(old, 1), RunID: dispatch.RunID, TakeID: strings.TrimPrefix(result.Result.ArtifactRefs[0], "take:")}
	checked, e := svc.CheckStoryMethodCandidate(ctx, scope, cq)
	if e != nil {
		t.Fatal(e)
	}
	original, e := svc.AcceptStoryMethodCandidate(ctx, scope, harness.AcceptStoryMethodCandidateV1{Request: cq, ExpectedCheckerDigest: checked.Digest, Reason: "原计划明确查看实际图片"})
	if e != nil {
		t.Fatal(e)
	}
	originalView, e := svc.Repo.StoryMethodInvocation(ctx, scope, old)
	if e != nil {
		t.Fatal(e)
	}
	next := create(originalView.Source.Source)
	acceptStructure(next)
	q := domain.StoryMethodImportRequestV1{Action: action(next, 1), Source: domain.StoryMethodImportSelectionV1{InvocationID: old, ResultID: original.ResultID, RunID: cq.RunID, TakeID: cq.TakeID}}
	prefix := "/api/v1/projects/" + f.project.ID + "/story-method/"
	var check domain.StoryMethodImportCheckV1
	response := request(f.api, "POST", prefix+"candidate-import-check", q, f.cookie, f.csrf)
	asRow(t, response, 200)
	if e = json.Unmarshal(response.Body.Bytes(), &check); e != nil {
		t.Fatal(e)
	}
	accept := domain.AcceptStoryMethodImportV1{Request: q, ExpectedCheckerDigest: check.Digest, Reason: "新计划重新核对这份原图 <>&\n确认适合当前原稿"}
	var posts atomic.Int32
	originalBytes := make(chan []byte, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == prefix+"candidate-imports" {
			posts.Add(1)
			rec := httptest.NewRecorder()
			f.api.ServeHTTP(rec, r)
			if rec.Code != 200 {
				t.Errorf("actual POST %d %s", rec.Code, rec.Body.String())
			}
			originalBytes <- append([]byte{}, rec.Body.Bytes()...)
			c, _, e := w.(http.Hijacker).Hijack()
			if e == nil {
				c.Close()
			}
			return
		}
		f.api.ServeHTTP(w, r)
	}))
	defer server.Close()
	send := func(method, path string, body any) ([]byte, int, error) {
		raw, _ := json.Marshal(body)
		r, e := http.NewRequest(method, server.URL+path, bytes.NewReader(raw))
		if e != nil {
			return nil, 0, e
		}
		r.AddCookie(f.cookie)
		r.Header.Set("X-CSRF-Token", f.csrf)
		r.Header.Set("Content-Type", "application/json")
		resp, e := server.Client().Do(r)
		if e != nil {
			return nil, 0, e
		}
		defer resp.Body.Close()
		b, e := io.ReadAll(resp.Body)
		return b, resp.StatusCode, e
	}
	if _, _, e = send("POST", prefix+"candidate-imports", accept); e == nil {
		t.Fatal("did not drop real accepted response")
	}
	want := <-originalBytes
	path := prefix + "invocations/" + next + "/imports/" + q.Action.MessageID + "?branchId=" + scope.BranchID
	got, status, e := send("GET", path, nil)
	if e != nil || status != 200 || !bytes.Equal(want, got) || posts.Load() != 1 || providerCalls.Load() != 1 {
		t.Fatal("GET did not recover original exact receipt", status, e, string(got))
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE workspace_id=$1 AND user_id=$2`, scope.WorkspaceID, scope.ActorID); e != nil {
		t.Fatal(e)
	}
	readOnly, status, e := send("GET", path, nil)
	if e != nil || status != 200 || !bytes.Equal(got, readOnly) {
		t.Fatal("read permission lost original actor receipt", status, e)
	}
	blocked := request(f.api, "POST", prefix+"candidate-import-check", q, f.cookie, f.csrf)
	if blocked.Code != 403 {
		t.Fatal("viewer could check new write", blocked.Code, blocked.Body.String())
	}
	if dir := os.Getenv("ORAFO_FILM_HTTP_WIRE_DIR"); dir != "" {
		if e = os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		for name, v := range map[string]any{"http-import-check": check, "http-import-request": accept} {
			b, _ := json.MarshalIndent(v, "", "  ")
			if e = os.WriteFile(filepath.Join(dir, name+".json"), b, 0600); e != nil {
				t.Fatal(e)
			}
		}
		if e = os.WriteFile(filepath.Join(dir, "http-import-recovered.json"), got, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
