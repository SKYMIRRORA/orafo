package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"sync/atomic"
	"testing"
)

func storyReferenceHTTPSetup(t *testing.T) (assetSearchHTTPFixture, *harness.Service, harness.Scope, harness.StoryMethodInvocationRequestV1, *atomic.Int32) {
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
	g := &gateway.Gateway{ImageEditProtocol: gateway.SeedreamEditProtocol, ImageEditModel: gateway.SeedreamEditModel, ImageEditEndpoint: provider.URL, ImageEditAPIKey: "synthetic-only", ImageEditAllowHTTP: true, Text: channel("mock-text"), Image: channel("image-01"), Video: channel("MiniMax-H3"), Speech: channel("qwen3-tts-flash"), ASR: channel("asr-1.0"), ImageProtocol: "minimax", VideoProtocol: "minimax", SpeechProtocol: "dashscope"}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	var saved harness.Skill
	for _, v := range harness.BuiltinSkills() {
		if v.ID == "orafo.story-short" && v.Version == "0.2.5" {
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
