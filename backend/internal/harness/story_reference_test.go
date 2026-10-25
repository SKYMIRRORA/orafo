package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"reflect"
	"strings"
	"sync"
	"testing"
)

type storyReferenceHTTPFixture struct {
	mu     sync.Mutex
	bodies []map[string]any
	raw    []byte
	server *httptest.Server
	status int
}

func storyReferenceHTTP(t *testing.T) *storyReferenceHTTPFixture {
	t.Helper()
	legacy := domainImageHTTP(t)
	v := &storyReferenceHTTPFixture{raw: legacy.raw, status: 200}
	v.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]any
		if e := json.NewDecoder(r.Body).Decode(&b); e != nil {
			t.Error(e)
		}
		v.mu.Lock()
		v.bodies = append(v.bodies, b)
		status := v.status
		v.mu.Unlock()
		if status != 200 {
			http.Error(w, "synthetic lost response", status)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": gateway.SeedreamEditModel, "data": []map[string]string{{"b64_json": base64.StdEncoding.EncodeToString(v.raw)}}, "usage": map[string]int{"output_tokens": 37}})
	}))
	t.Cleanup(v.server.Close)
	return v
}
func (v *storyReferenceHTTPFixture) configure(t *testing.T, f *promptFixture) {
	t.Helper()
	legacy := domainImageHTTP(t)
	legacy.configure(t, f)
	g := f.a.Gateway
	g.ImageEditProtocol = gateway.SeedreamEditProtocol
	g.ImageEditModel = gateway.SeedreamEditModel
	g.ImageEditAPIKey = "synthetic-edit-only"
	g.ImageEditEndpoint = v.server.URL
	g.ImageEditAllowHTTP = true
	g.Client = v.server.Client()
}
func storyReferenceAdmit(t *testing.T, f *promptFixture, r StoryMethodMediaRequestV1) StoryMethodMediaPreviewV1 {
	t.Helper()
	p, e := f.svc.PreviewStoryMethodMedia(context.Background(), f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	if p.Selection.Source.ImageContext != domain.StorySeedreamVisualContextV1 || p.Selection.ReferenceProviderPlan == nil {
		t.Fatal("new policy missing")
	}
	receipt, e := f.svc.CreateStoryMethodMedia(context.Background(), f.scope, CreateStoryMethodMediaV1{Request: r, ExpectedPreviewDigest: p.Digest})
	if e != nil || receipt.State != "applied" {
		t.Fatal(receipt, e)
	}
	get, e := f.a.Repo.StoryMethodMediaReceipt(context.Background(), f.scope, r.Action.InvocationID, r.Action.MessageID)
	if e != nil || !bytes.Equal(marshal(receipt), marshal(get)) {
		t.Fatal("original GET diverged", e)
	}
	domainImageWireSave(t, "seedream-media-preview-"+r.Action.MessageID, p)
	domainImageWireSave(t, "seedream-media-receipt-"+r.Action.MessageID, get)
	return p
}
func storyReferenceExecute(t *testing.T, f *promptFixture, parent, runID string) (StepResult, Attempt) {
	t.Helper()
	ctx := context.Background()
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: parent})
	if e != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != runID {
		t.Fatal(tick, e)
	}
	if _, e = f.a.Repo.Transition(ctx, runID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: runID, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	attempt, e := f.a.Repo.Attempt(ctx, fmt.Sprintf("%s-step-%04d", runID, 1))
	if e != nil || attempt.Render.Compiler != storyReferenceCompilerV1 {
		t.Fatal(attempt, e)
	}
	if _, e = f.a.Repo.Transition(ctx, runID, Succeeded, ""); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, tick.Dispatch[0]); e != nil {
		t.Fatal(e)
	}
	return result, attempt
}
func storyReferenceBind(t *testing.T, f *promptFixture, target, kind string, raw []byte) domain.FilmRevisionRefV1 {
	t.Helper()
	ctx := context.Background()
	entity, binding := domain.ID(), domain.ID()
	command := func(kind string, payload any, revs map[string]int64) {
		entityIDs := []string{entity, target}
		if kind == "entity.create" {
			// Creating this new source does not read the existing shot. The prop
			// receipt guard requires revisions for every existing scoped object.
			entityIDs = []string{entity}
		}
		c := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: entityIDs}, Type: kind, Payload: marshal(payload), ExpectedRevisions: revs}
		if _, e := f.s.Execute(ctx, f.p, c); e != nil {
			t.Fatal(kind, e)
		}
	}
	command("entity.create", domain.Row{"id": entity, "type": kind, "title": "DO_NOT_SEND_SOURCE_TITLE " + kind, "content": "DO_NOT_SEND_FREE_DESCRIPTION"}, nil)
	scope := f.scope
	scope.ObjectIDs = []string{entity}
	ref, e := f.a.Sink(ctx, Run{Scope: scope}, domain.ID(), gateway.Artifact{Name: "fixed.png", MIME: "image/png", Data: raw})
	if e != nil {
		t.Fatal(e)
	}
	var rev int64
	if e = f.s.Pool.QueryRow(ctx, `SELECT revision FROM creative_entities WHERE id=$1`, entity).Scan(&rev); e != nil {
		t.Fatal(e)
	}
	if kind == "prop" {
		// The shot prop contract requires an explicit accepted take before a
		// fixed binding is frozen. Generation itself must not select this source.
		take := strings.TrimPrefix(ref, "take:")
		var takeRevision int64
		if e = f.s.Pool.QueryRow(ctx, `SELECT revision FROM takes WHERE id=$1`, take).Scan(&takeRevision); e != nil {
			t.Fatal(e)
		}
		selectCommand := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{entity}}, Type: "take.select", Payload: marshal(domain.Row{"id": take}), ExpectedRevisions: map[string]int64{entity: rev, take: takeRevision}}
		if _, e = f.s.Execute(ctx, f.p, selectCommand); e != nil {
			t.Fatal(e)
		}
		var selected bool
		var status string
		if e = f.s.Pool.QueryRow(ctx, `SELECT e.revision,t.selected,t.status FROM creative_entities e JOIN takes t ON t.entity_id=e.id WHERE e.id=$1 AND t.id=$2`, entity, take).Scan(&rev, &selected, &status); e != nil || !selected || status != "accepted" {
			t.Fatal("explicit source adoption did not apply", selected, status, e)
		}
	}
	spec := domain.ReferenceSpec{SourceEntityID: entity, TargetEntityID: target, Name: "明确固定 " + kind, Role: map[string]string{"character": "identity", "location": "scene", "prop": "object"}[kind], VersionPolicy: "fixed", SourceRevision: rev, TakeID: strings.TrimPrefix(ref, "take:"), Polarity: "include", Origin: "manual", Status: "confirmed", Range: domain.ReferenceRange{Kind: "whole"}}
	command("reference.bind", domain.Row{"id": binding, "spec": spec}, map[string]int64{entity: rev})
	return domain.FilmRevisionRefV1{ID: binding, Revision: 1}
}

func TestStoryReferencePGZeroDirectionThreeOrderedSampleAndCandidate(t *testing.T) {
	ctx := context.Background()
	wire := storyReferenceHTTP(t)
	f, in, r := storyReferenceFixture(t, "character", func(f *promptFixture) { wire.configure(t, f) })
	r.Generation.Prompt = "灰背景，单人物全身，无字。<>& 😀"
	p := storyReferenceAdmit(t, f, r)
	result, attempt := storyReferenceExecute(t, f, in.InvocationID, p.RunID)
	if len(attempt.Request.Messages) != 1 || attempt.Request.Messages[0].Content != r.Generation.Prompt || attempt.Request.ImageReferencePlan == nil || attempt.Request.ImageReferencePlan.ConfigurationDigest != p.Selection.ConfigurationID {
		t.Fatal("fixed direction material/config drift")
	}
	accepted := domainImageAcceptStory(t, f, in.InvocationID, 1, p.RunID, result)
	storyAdoptActualResult(t, f, in.InvocationID, 1, accepted.ResultID)
	storyAcceptActualGroup(t, f, in.InvocationID, 1)
	verifyStorySampleChoice(t, f, in.InvocationID)
	view, e := f.a.Repo.StoryMethodInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	shot := view.Source.OrderedShots[0].Entity
	refs := []domain.FilmRevisionRefV1{}
	for _, kind := range []string{"prop", "character", "location"} {
		refs = append(refs, storyReferenceBind(t, f, shot.ID, kind, wire.raw))
	}
	r = StoryMethodMediaRequestV1{Action: storyItemAction(t, f, in.InvocationID, 2), SessionID: domain.ID(), Target: domain.FilmEntityRefV1{EntityID: shot.ID, Revision: shot.Revision}, Generation: StoryMethodMediaGenerationV1{Kind: "image", Prompt: "中景，人物在圆柱邮筒旁投信。", Size: "1024x1024", ReferenceSet: &domain.StoryReferenceSelectionV1{SchemaVersion: 1, Bindings: refs}}, Budget: Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 4096, MaxDurationSeconds: 300}}
	for _, bad := range []*domain.StoryReferenceSelectionV1{nil, {SchemaVersion: 1, Bindings: []domain.FilmRevisionRefV1{}}, {SchemaVersion: 1, Bindings: refs[:2]}} {
		copy := r
		copy.Generation.ReferenceSet = bad
		if _, e = f.svc.PreviewStoryMethodMedia(ctx, f.scope, copy); e == nil {
			t.Fatal("omitted active references accepted")
		}
	}
	p2 := storyReferenceAdmit(t, f, r)
	result2, a2 := storyReferenceExecute(t, f, in.InvocationID, p2.RunID)
	if len(p2.Selection.Source.ReferenceSet.Images) != 3 || a2.Request.ImageReferencePlan == nil || a2.Request.Reference != nil {
		t.Fatal("new fixed input not used")
	}
	wire.mu.Lock()
	bodies := append([]map[string]any{}, wire.bodies...)
	wire.mu.Unlock()
	if len(bodies) != 2 {
		t.Fatal("unexpected POST count", len(bodies))
	}
	images := bodies[1]["image"].([]any)
	if len(images) != 3 {
		t.Fatal("references omitted")
	}
	for i, x := range p2.Selection.Source.ReferenceSet.Images {
		if x.Image.BindingID != refs[i].ID || images[i] != "data:image/png;base64,"+base64.StdEncoding.EncodeToString(wire.raw) {
			t.Fatal("fixed byte/order changed")
		}
	}
	prompt := bodies[1]["prompt"].(string)
	for _, forbidden := range []string{in.InvocationID, shot.ID, "DO_NOT_SEND", domainImageHistorySentinel, p2.Selection.Source.Target.Content} {
		if forbidden != "" && strings.Contains(prompt, forbidden) {
			t.Fatal("nonvisual metadata in prompt", forbidden)
		}
	}
	if !strings.Contains(prompt, "参考图1用于道具") || !strings.Contains(prompt, "参考图2用于人物") || !strings.Contains(prompt, "参考图3用于场景") {
		t.Fatal("ordered role labels wrong")
	}
	var allocation []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT b.allocation FROM story_method_budget_allocations b JOIN story_method_operations o ON o.id=b.operation_id WHERE o.run_id=$1`, p2.RunID).Scan(&allocation); e != nil {
		t.Fatal(e)
	}
	var quota storyMethodAllocationV1
	if json.Unmarshal(allocation, &quota) != nil || quota.OutputTokens != 0 || quota.Images != 1 || quota.ProviderOperations != 1 {
		t.Fatal("wrong media reservation", string(allocation))
	}
	accepted2 := domainImageAcceptStory(t, f, in.InvocationID, 2, p2.RunID, result2)
	if accepted2.ResultID == "" {
		t.Fatal("explicit candidate review absent")
	}
	var status string
	var selected bool
	if e = f.s.Pool.QueryRow(ctx, `SELECT status,selected FROM takes WHERE id=$1`, strings.TrimPrefix(result2.Result.ArtifactRefs[0], "take:")).Scan(&status, &selected); e != nil || selected {
		t.Fatal("generated result silently adopted", status, e)
	}
	domainImageWireSave(t, "seedream-three-reference-attempt", a2)
	domainImageWireSave(t, "seedream-provider-wires", bodies)
}

func TestStoryReferenceStrictGenerationAndLegacyWire(t *testing.T) {
	old := StoryMethodMediaGenerationV1{Kind: "image", Prompt: "old", Size: "1024x1024"}
	golden := `{"kind":"image","prompt":"old","size":"1024x1024","imageBinding":null,"video":null}`
	if string(marshal(old)) != golden {
		t.Fatal("legacy bytes changed", string(marshal(old)))
	}
	var v StoryMethodMediaGenerationV1
	if e := json.Unmarshal([]byte(golden), &v); e != nil || !reflect.DeepEqual(v, old) {
		t.Fatal(e)
	}
	for _, in := range []string{strings.Replace(golden, `"kind":"image"`, `"kind":"image","referenceSet":null`, 1), strings.Replace(golden, `"kind":"image"`, `"kind":"image","referenceSet":{"schemaVersion":1,"bindings":null}`, 1), strings.Replace(golden, `"kind":"image"`, `"kind":"image","referenceSet":{"schemaVersion":1,"bindings":[],"other":true}`, 1)} {
		if e := json.Unmarshal([]byte(in), &v); e == nil {
			t.Fatal("invalid reference JSON accepted", in)
		}
	}
	fresh := builtinStoryShortV025()
	if fresh.DomainExecution.Story.ImageContext != domain.StorySeedreamVisualContextV1 || fresh.DomainExecution.Validate() != nil {
		t.Fatal("fixed version invalid")
	}
	domainImageWireSave(t, "seedream-builtin-v025", fresh)
	if builtinStoryShortV024().DomainExecution.Story.ImageContext != domain.StoryStageVisualContextV2 {
		t.Fatal("old definition altered")
	}
}

func TestStoryReferencePGConcurrentAdmissionUnknownAndConfiguration(t *testing.T) {
	ctx := context.Background()
	wire := storyReferenceHTTP(t)
	f, in, r := storyReferenceFixture(t, "character", func(f *promptFixture) { wire.configure(t, f) })
	p, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	req := CreateStoryMethodMediaV1{Request: r, ExpectedPreviewDigest: p.Digest}
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	receipts := make(chan StoryMethodMediaReceiptV1, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, req)
			errs <- e
			receipts <- v
		}()
	}
	wg.Wait()
	close(errs)
	close(receipts)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var original []byte
	for r := range receipts {
		if original == nil {
			original = marshal(r)
		} else if !bytes.Equal(original, marshal(r)) {
			t.Fatal("concurrent identity differs")
		}
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, p.RunID).Scan(&n); e != nil || n != 1 {
		t.Fatal("duplicate Run", n, e)
	}
	if _, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.Transition(ctx, p.RunID, Running, ""); e != nil {
		t.Fatal(e)
	}
	oldEndpoint := f.a.Gateway.ImageEditEndpoint
	f.a.Gateway.ImageEditEndpoint = "http://127.0.0.1:1/different"
	step, e := f.a.ExecuteStep(ctx, StepInput{RunID: p.RunID, Step: 1})
	if e != nil || step.Outcome != "requires_input" {
		t.Fatal("changed config not held", step, e)
	}
	wire.mu.Lock()
	count := len(wire.bodies)
	wire.mu.Unlock()
	if count != 0 {
		t.Fatal("different config dispatched")
	}
	f.a.Gateway.ImageEditEndpoint = oldEndpoint
	wire.mu.Lock()
	wire.status = 502
	wire.mu.Unlock()
	for i := 0; i < 2; i++ {
		step, e = f.a.ExecuteStep(ctx, StepInput{RunID: p.RunID, Step: 1})
		if e != nil || step.Outcome != "unknown_outcome" {
			t.Fatal(step, e)
		}
		f.a.Gateway.ImageEditAPIKey = ""
	}
	wire.mu.Lock()
	count = len(wire.bodies)
	wire.mu.Unlock()
	if count != 1 {
		t.Fatal("unknown result reposted", count)
	}
	get, e := f.a.Repo.StoryMethodMediaReceipt(ctx, f.scope, in.InvocationID, r.Action.MessageID)
	if e != nil || !bytes.Equal(marshal(get), original) {
		t.Fatal("old receipt changed with missing config", e)
	}
	domainImageWireSave(t, "seedream-unknown-original-receipt", get)
}

func TestStoryReferencePGFinalAttemptFenceAndStalePreview(t *testing.T) {
	ctx := context.Background()
	wire := storyReferenceHTTP(t)
	f, in, r := storyReferenceFixture(t, "character", func(f *promptFixture) { wire.configure(t, f) })
	refs := []domain.FilmRevisionRefV1{}
	for _, kind := range []string{"character", "location", "prop"} {
		refs = append(refs, storyReferenceBind(t, f, r.Target.EntityID, kind, wire.raw))
	}
	r.Generation.ReferenceSet = &domain.StoryReferenceSelectionV1{SchemaVersion: 1, Bindings: refs}
	p, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, r)
	if e != nil {
		t.Fatal(e)
	}
	run, e := f.svc.prepareStoryMethodMedia(ctx, f.scope, r, p.Selection.Source)
	if e != nil {
		t.Fatal(e)
	}
	var render PromptRender
	if e = renderStoryReference(run, &render); e != nil {
		t.Fatal(e)
	}
	raw, e := prepareStoryReferenceBytes(ctx, run, f.a.LoadAsset)
	if e != nil {
		t.Fatal(e)
	}
	a := Attempt{RunID: run.ID, Step: 1, OperationID: run.ID + "-step-0001", MethodConfigurationID: run.StoryMethodMedia.ConfigurationID, Render: render, Request: gateway.Request{OperationID: run.ID + "-step-0001", Modality: "image", Count: 1, Size: run.Size, MaxOutputTokens: run.Budget.MaxOutputTokens, Messages: render.Messages, ImageReferencePlan: run.StoryMethodMedia.ReferenceProviderPlan, ImageReferences: raw}}
	if e = validateStoryReferenceAttempt(run, a); e != nil {
		t.Fatal(e)
	}
	for _, change := range []func(*Attempt){func(a *Attempt) {
		copy := *a.Request.ImageReferences
		copy.Images = append([]gateway.ImageReferenceBytesV1{}, copy.Images...)
		copy.Images[0], copy.Images[1] = copy.Images[1], copy.Images[0]
		a.Request.ImageReferences = &copy
	}, func(a *Attempt) { a.MethodConfigurationID = "wrong" }, func(a *Attempt) {
		a.Request.Messages = append([]gateway.Message{}, a.Request.Messages...)
		a.Request.Messages[0].Content = "injected dialogue"
	}} {
		copy := a
		change(&copy)
		if validateStoryReferenceAttempt(run, copy) == nil {
			t.Fatal("altered attempt accepted")
		}
	}
	if validateStoryReferenceAttempt(Run{}, a) == nil {
		t.Fatal("generic Run forged provider plan")
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE reference_bindings SET revision=revision+1 WHERE id=$1`, refs[1].ID); e != nil {
		t.Fatal(e)
	}
	receipt, e := f.svc.CreateStoryMethodMedia(ctx, f.scope, CreateStoryMethodMediaV1{Request: r, ExpectedPreviewDigest: p.Digest})
	if e != nil || receipt.State != "rejected" {
		t.Fatal("stale reference admitted", receipt, e)
	}
	get, e := f.a.Repo.StoryMethodMediaReceipt(ctx, f.scope, in.InvocationID, r.Action.MessageID)
	if e != nil || !bytes.Equal(marshal(get), marshal(receipt)) {
		t.Fatal("durable rejection not recoverable", e)
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1`, p.RunID).Scan(&n); e != nil || n != 0 {
		t.Fatal("stale preview created Run", n, e)
	}
	domainImageWireSave(t, "seedream-stale-reference-rejection", get)
}

func TestStoryReferencePGActualAttemptFenceAndRevokedSource(t *testing.T) {
	ctx := context.Background()
	wire := storyReferenceHTTP(t)
	f, in, r := storyReferenceFixture(t, "character", func(f *promptFixture) { wire.configure(t, f) })
	ref := storyReferenceBind(t, f, r.Target.EntityID, "character", wire.raw)
	r.Generation.ReferenceSet = &domain.StoryReferenceSelectionV1{SchemaVersion: 1, Bindings: []domain.FilmRevisionRefV1{ref}}
	p := storyReferenceAdmit(t, f, r)
	if _, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID}); e != nil {
		t.Fatal(e)
	}
	run, e := f.a.Repo.Transition(ctx, p.RunID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	var render PromptRender
	if e = renderStoryReference(run, &render); e != nil {
		t.Fatal(e)
	}
	raw, e := prepareStoryReferenceBytes(ctx, run, f.a.LoadAsset)
	if e != nil {
		t.Fatal(e)
	}
	a := Attempt{RunID: run.ID, Step: 1, OperationID: run.ID + "-step-0001", MethodConfigurationID: run.StoryMethodMedia.ConfigurationID, Render: render, Request: gateway.Request{OperationID: run.ID + "-step-0001", Modality: "image", Count: 1, Size: run.Size, MaxOutputTokens: run.Budget.MaxOutputTokens, Messages: render.Messages, ImageReferencePlan: run.StoryMethodMedia.ReferenceProviderPlan, ImageReferences: raw}}
	for _, change := range []func(*Attempt){func(x *Attempt) {
		x.Request.Messages = append([]gateway.Message{}, x.Request.Messages...)
		x.Request.Messages[0].Content = "unauthorized"
	}, func(x *Attempt) { x.MethodConfigurationID = "wrong" }, func(x *Attempt) {
		x.Request.ImageReferences = &gateway.ImageReferenceInputV1{Images: []gateway.ImageReferenceBytesV1{}}
	}} {
		copy := a
		change(&copy)
		ok, e := f.a.Repo.PrepareAttempt(ctx, run, copy)
		failure, typed := e.(*RuntimeError)
		if e == nil || ok || !typed || (failure.Code != "STORY_METHOD_MEDIA_INVALID" && failure.Code != "STORY_METHOD_CONFIGURATION_CONFLICT") {
			t.Fatal("real final gate did not reject for exact material/config reason", ok, e)
		}
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&n); e != nil || n != 0 {
		t.Fatal("rejected attempts persisted", n, e)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE reference_bindings SET spec=jsonb_set(spec,'{status}','"rejected"'::jsonb),revision=revision+1 WHERE id=$1`, ref.ID); e != nil {
		t.Fatal(e)
	}
	step, e := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || step.Outcome != "requires_input" {
		t.Fatal("revoked reference dispatched", step, e)
	}
	wire.mu.Lock()
	posts := len(wire.bodies)
	wire.mu.Unlock()
	if posts != 0 {
		t.Fatal("source revocation bypass", posts)
	}
	get, e := f.a.Repo.StoryMethodMediaReceipt(ctx, f.scope, in.InvocationID, r.Action.MessageID)
	if e != nil || get.State != "applied" || get.Preview.Digest != p.Digest {
		t.Fatal("original acceptance was rewritten", e)
	}
	domainImageWireSave(t, "seedream-revoked-source-original-acceptance", get)
}

func TestStoryReferencePGPreviewRechecksSourceAndAuthorityAfterBytes(t *testing.T) {
	for _, mode := range []string{"source", "authority"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			wire := storyReferenceHTTP(t)
			f, in, r := storyReferenceFixture(t, "character", func(f *promptFixture) { wire.configure(t, f) })
			ref := storyReferenceBind(t, f, r.Target.EntityID, "character", wire.raw)
			r.Generation.ReferenceSet = &domain.StoryReferenceSelectionV1{SchemaVersion: 1, Bindings: []domain.FilmRevisionRefV1{ref}}
			var before int
			if e := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM story_method_operations WHERE invocation_id=$1`, in.InvocationID).Scan(&before); e != nil {
				t.Fatal(e)
			}
			load := f.svc.loadAsset
			seen := false
			f.svc.loadAsset = func(ctx context.Context, sc Scope, id string) ([]byte, error) {
				b, e := load(ctx, sc, id)
				if e != nil {
					return nil, e
				}
				if !seen {
					seen = true
					if mode == "source" {
						_, e = f.s.Pool.Exec(ctx, `UPDATE reference_bindings SET revision=revision+1 WHERE id=$1`, ref.ID)
					} else {
						_, e = f.s.Pool.Exec(ctx, `DELETE FROM memberships WHERE user_id=$1`, f.p.UserID)
					}
				}
				return b, e
			}
			if _, e := f.svc.PreviewStoryMethodMedia(ctx, f.scope, r); e == nil || !seen {
				t.Fatal("changed source/authority accepted or bytes not read", e)
			}
			var n int
			if e := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM story_method_operations WHERE invocation_id=$1`, in.InvocationID).Scan(&n); e != nil || n != before {
				t.Fatal("readonly preview wrote operation", n, e)
			}
		})
	}
}
