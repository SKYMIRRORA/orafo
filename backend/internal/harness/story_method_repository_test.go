package harness

import (
	"context"
	"reflect"
	"strings"
	"sync"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/gateway"
)

// This fixture tests transaction semantics with explicit synthetic channels.
// Public builtin/package registration is tested separately once assembled;
// saving this test definition is not evidence of a shipped method source.
func storyMethodPGFixture(t *testing.T, configure ...func(*promptFixture)) (*promptFixture, StoryMethodInvocationRequestV1) {
	t.Helper()
	f := newPromptFixture(t)
	ctx := context.Background()
	endpoint := f.a.Gateway.Text.Endpoint
	f.a.Gateway.Image = gateway.Channel{Endpoint: endpoint, Model: "image-01", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.ImageProtocol = "minimax"
	f.a.Gateway.Video = gateway.Channel{Endpoint: endpoint, Model: "MiniMax-H3", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.VideoProtocol = "minimax"
	f.a.Gateway.Speech = gateway.Channel{Endpoint: endpoint, Model: "qwen3-tts-flash", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.SpeechProtocol = "dashscope"
	f.a.Gateway.ASR = gateway.Channel{Endpoint: endpoint, Model: "asr-1.0", APIKey: "synthetic-only", AllowHTTP: true}
	for _, change := range configure {
		change(f)
	}
	skill := Skill{ID: "test.story-short", Version: "0.2.0", Title: "领域方法事务夹具", Description: "合成安装与准入测试", Instructions: "不调用真实供应商，不伪称完整方法已交付", Status: "published", WhenNotToUse: []string{"真实制作"}, Outputs: []string{"reviewed-script", "reviewed-directions", "reviewed-shot-coverage", "reviewed-timeline", "fixed-delivery-package"}, Capabilities: append([]string{}, storyMethodCapabilities...), Tools: []string{}, DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "story-short", Story: &domain.StoryMethodExecutionV1{SchemaVersion: 1, Kind: "story-short", Adapter: "story-short-v1", PackageSHA256: strings.Repeat("a", 64), MaxShots: 36, Stages: domain.StoryMethodStageDefinitionsV1()}}}
	saved, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, skill, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	install := domain.ID()
	methodApply(t, f, methodPreviewCommand(t, f, "install.add", install, methodRef(saved)))
	enabled := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", install, methodRef(saved)))
	entity, id := domain.ID(), domain.ID()
	text := "外景·渡口\n\n她举起伞🙂。<>&"
	d := domain.ParseScript(text, false)
	for _, v := range []struct {
		kind    string
		payload domain.Row
		scope   []string
		revs    map[string]int64
	}{
		{"entity.create", domain.Row{"id": entity, "type": "script", "title": "手工原稿", "content": text}, nil, nil},
		{"script.initialize", domain.Row{"id": id, "entityId": entity, "blocks": d.Blocks, "scenes": d.Scenes}, []string{entity}, map[string]int64{entity: 1}},
	} {
		c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Type: v.kind, Payload: marshal(v.payload), Scope: domain.Scope{EntityIDs: v.scope}, ExpectedRevisions: v.revs}
		if _, e = f.s.Execute(ctx, f.p, c); e != nil {
			t.Fatal(e)
		}
	}
	source := domain.StoryMethodSourceSelectionV1{Kind: "saved-script", ScriptDocumentID: id, ScriptRevision: 1}
	preview, e := f.s.PreviewStoryMethodSource(ctx, f.p, f.project.ID, domain.StoryMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Source: source})
	if e != nil {
		t.Fatal(e)
	}
	proof, e := f.s.CaptureStoryMethodSource(ctx, f.p, f.project.ID, domain.StoryMethodSourceCaptureRequestV1{SchemaVersion: 1, SourceID: domain.ID(), BranchID: f.project.BranchID, Source: source, ExpectedSnapshotDigest: preview.SnapshotDigest})
	if e != nil || proof.State != "accepted" {
		t.Fatal(proof, e)
	}
	return f, StoryMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.project.BranchID, SkillRef: methodRef(saved), MethodSelection: MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.StoryMethodInputV1{Saved: &domain.StoryMethodSourceRefV1{SourceID: proof.SourceID, SnapshotDigest: proof.SnapshotDigest}, Visual: "video", Sound: "voice", Goal: "保留手工原稿，补齐实际分镜后逐阶段制作"}, Budget: domain.StoryMethodBudgetV1{MaxProviderOperations: 100, MaxImages: 36, MaxVideos: 36, MaxSpeechSegments: 28, MaxOutputTokens: 100000, MaxLocalOperations: 100, MaxDurationSeconds: 86400}, MaxConcurrent: 2}
}

func TestStoryMethodPGAdmissionOriginalProofConcurrentAndNoEmptySuccess(t *testing.T) {
	f, in := storyMethodPGFixture(t)
	ctx := context.Background()
	preview, e := f.a.Repo.PreviewStoryMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if preview.Source == nil || preview.Source.Original.Content != "外景·渡口\n\n她举起伞🙂。<>&" || len(preview.Expansion.Groups[0].Blockers) == 0 {
		t.Fatal("manual original or missing shots lost")
	}
	request := CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	errors := make(chan error, 6)
	wg := sync.WaitGroup{}
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := f.a.Repo.CreateStoryMethodInvocation(ctx, f.scope, request, f.a.Gateway)
			if e == nil && v.State != "accepted" {
				e = invocationError("TEST", "not accepted")
			}
			errors <- e
		}()
	}
	wg.Wait()
	close(errors)
	for e := range errors {
		if e != nil {
			t.Fatal(e)
		}
	}
	receipt, e := f.a.Repo.StoryMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || receipt.State != "accepted" || !reflect.DeepEqual(receipt.Preview, &preview) {
		t.Fatal(receipt, e)
	}
	var plans, outboxes, runs, tasks, groups int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_plans),(SELECT count(*) FROM production_outbox),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM production_tasks),(SELECT count(*) FROM story_method_groups)`).Scan(&plans, &outboxes, &runs, &tasks, &groups); e != nil {
		t.Fatal(e)
	}
	if plans != 1 || outboxes != 1 || runs != 1 || tasks != 0 || groups != 6 {
		t.Fatal("duplicate or fake children", plans, outboxes, runs, tasks, groups)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || tick.Done || len(tick.Dispatch) != 0 {
		t.Fatal("empty legacy tasks marked story complete", tick, e)
	}
	current, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || current.State != WaitingInput || current.Admission == nil || len(current.Groups) != 6 {
		t.Fatal(current, e)
	}
	modified := request
	modified.Request.Input.Goal = "换一份原话"
	if _, e = f.a.Repo.CreateStoryMethodInvocation(ctx, f.scope, modified, f.a.Gateway); e == nil {
		t.Fatal("same ID changed input")
	}
	again, e := f.a.Repo.StoryMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(receipt, again) {
		t.Fatal("GET original changed", e)
	}
}

func TestStoryMethodPGRejectedIDCannotBecomeOrdinaryProduction(t *testing.T) {
	f, in := storyMethodPGFixture(t)
	ctx := context.Background()
	request := CreateStoryMethodInvocationV1{Request: in, ExpectedPlanDigest: strings.Repeat("f", 64)}
	receipt, e := f.a.Repo.CreateStoryMethodInvocation(ctx, f.scope, request, f.a.Gateway)
	if e != nil || receipt.State != "rejected" || receipt.Preview != nil {
		t.Fatal(receipt, e)
	}
	budget := Budget{MaxSteps: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 900}
	spec := ProductionSpec{Goal: "旧入口不得占用已拒绝原身份", MaxConcurrent: 1, Budget: budget, Tasks: []ProductionTaskSpec{{LocalID: "one", RoleID: "script_editor", RoleRevision: 1, Recipe: "provider.text", TargetObjectID: f.scope.ObjectIDs[0], Goal: "已有领域来源", DependsOn: []string{}, RequiresReview: true, Budget: budget}}}
	if _, e = f.a.Repo.CreateProduction(ctx, in.InvocationID, f.scope, spec); e == nil {
		t.Fatal("rejected method identity reused")
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans`).Scan(&count); e != nil || count != 0 {
		t.Fatal(count, e)
	}
	again, e := f.a.Repo.StoryMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(receipt, again) {
		t.Fatal("rejected proof changed", e)
	}
}
