package harness

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func invocationPGFixture(t *testing.T) (*promptFixture, Skill, SkillInvocationRequestV1) {
	t.Helper()
	f := newPromptFixture(t)
	ctx := context.Background()
	f.svc.SetStoryOutlineReauthenticate(func(req *http.Request, edit bool) (string, string, error) {
		if e := productionAuthority(req.Context(), f.s.Pool, f.scope, f.p.UserID, edit); e != nil {
			return "", "", e
		}
		return f.p.WorkspaceID, f.p.UserID, nil
	})
	f.a.Gateway.Image = gateway.Channel{Endpoint: f.a.Gateway.Text.Endpoint, Model: "mock-image", APIKey: "mock-only", AllowHTTP: true}
	s := invocationMethodFixture()
	s.Status = "published"
	saved, e := f.a.Repo.SaveSkill(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, s, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	install := uuid.NewString()
	methodApply(t, f, methodPreviewCommand(t, f, "install.add", install, methodRef(saved)))
	enabled := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", install, methodRef(saved)))
	picture := uuid.NewString()
	_, e = f.s.Execute(ctx, f.p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.create", WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Payload: marshal(domain.Row{"id": picture, "type": "image", "title": "画面目标", "content": ""})})
	if e != nil {
		t.Fatal(e)
	}
	in := invocationRequestFixture(saved)
	in.BranchID = f.project.BranchID
	in.MethodSelection = MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}
	in.Targets = map[string]SkillInvocationTargetV1{"writing": {ObjectID: f.scope.ObjectIDs[0], ExpectedRevision: 1}, "picture": {ObjectID: picture, ExpectedRevision: 1}}
	return f, saved, in
}
func TestSkillInvocationPGAtomicAdmissionAndHTTPRecovery(t *testing.T) {
	f, _, in := invocationPGFixture(t)
	ctx := context.Background()
	prefix := "/projects/" + f.project.ID
	preview := f.http(http.MethodPost, prefix+"/skill-invocation-preview", in)
	if preview.Code != 200 {
		t.Fatal(preview.Code, preview.Body.String())
	}
	var p SkillInvocationPreviewV1
	if e := json.Unmarshal(preview.Body.Bytes(), &p); e != nil {
		t.Fatal(e)
	}
	var count int
	if e := f.s.Pool.QueryRow(ctx, "SELECT count(*) FROM production_plans").Scan(&count); e != nil || count != 0 {
		t.Fatal(count, e)
	}
	request := CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: p.PlanDigest}
	// The client deliberately discards the create body, then recovers the exact
	// original identity via GET. The private HTTP provider is never called here.
	post := f.http(http.MethodPost, prefix+"/skill-invocations", request)
	if post.Code != 202 {
		t.Fatal(post.Code, post.Body.String())
	}
	path := prefix + "/branches/" + in.BranchID + "/skill-invocation-admissions/" + in.InvocationID
	get := f.http(http.MethodGet, path, nil)
	if get.Code != 200 {
		t.Fatal(get.Code, get.Body.String())
	}
	var receipt SkillInvocationAdmissionV1
	json.Unmarshal(get.Body.Bytes(), &receipt)
	if receipt.State != "accepted" || receipt.Request == nil || string(marshal(receipt.Request)) != string(marshal(request)) || imageHash([]byte(receipt.CanonicalRequest)) != receipt.RequestHash {
		t.Fatalf("%+v", receipt)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 6)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, request, f.a.Gateway)
			errs <- e
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	for query, want := range map[string]int{"SELECT count(*) FROM skill_invocation_admissions": 1, "SELECT count(*) FROM production_plans": 1, "SELECT count(*) FROM production_tasks": 2, "SELECT count(*) FROM production_task_runs": 2, "SELECT count(*) FROM production_outbox": 1, "SELECT count(*) FROM runtime_runs": 3} {
		if e := f.s.Pool.QueryRow(ctx, query).Scan(&count); e != nil || count != want {
			t.Fatal(query, count, e)
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("preview/create/recover called provider")
	}
	changed := request
	changed.Request.Goal = "same ID other intent"
	if _, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, changed, f.a.Gateway); e == nil {
		t.Fatal("changed request admitted")
	}
	if _, e := f.s.Pool.Exec(ctx, "UPDATE memberships SET role='viewer' WHERE user_id=$1", f.p.UserID); e != nil {
		t.Fatal(e)
	}
	get = f.http(http.MethodGet, path, nil)
	if get.Code != 200 {
		t.Fatal(get.Code, get.Body.String())
	}
	post = f.http(http.MethodPost, prefix+"/skill-invocations", request)
	if post.Code != 403 {
		t.Fatal(post.Code, post.Body.String())
	}
}
func TestSkillInvocationPGStalePreviewDurableRejection(t *testing.T) {
	f, _, in := invocationPGFixture(t)
	ctx := context.Background()
	preview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, "UPDATE creative_entities SET revision=revision+1 WHERE id=$1", in.Targets["picture"].ObjectID); e != nil {
		t.Fatal(e)
	}
	request := CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	receipt, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, request, f.a.Gateway)
	if e != nil || receipt.State != "rejected" || receipt.Code != "METHOD_SOURCE_CONFLICT" {
		t.Fatal(receipt, e)
	}
	got, e := f.a.Repo.SkillInvocationAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || got.RequestHash != receipt.RequestHash {
		t.Fatal(got, e)
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, "SELECT count(*) FROM production_plans").Scan(&n); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("rejection called provider")
	}
}
func invocationAccept(t *testing.T, f *promptFixture, id, stage string) SkillInvocationInputV1 {
	t.Helper()
	ctx := context.Background()
	p, e := f.a.Repo.Production(ctx, id)
	if e != nil {
		t.Fatal(e)
	}
	var task ProductionTask
	for _, v := range p.Tasks {
		if v.Spec.LocalID == stage {
			task = v
		}
	}
	var artifact ProductionArtifact
	for _, v := range p.Artifacts {
		if v.TaskID == task.ID && v.Generation == task.Generation {
			artifact = v
		}
	}
	if len(artifact.Refs) != 1 {
		t.Fatalf("no single artifact %+v", p)
	}
	in := SkillInvocationInputV1{SchemaVersion: 1, MessageID: uuid.NewString(), InvocationID: id, Kind: "accept", StageID: stage, TaskID: task.ID, RunID: task.RunID, Generation: task.Generation, ExpectedPlanRevision: p.Revision, ExpectedTaskRevision: task.Revision, ArtifactID: artifact.ID, Ref: artifact.Refs[0]}
	if _, e = f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, in); e != nil {
		t.Fatal(e)
	}
	return in
}
func invocationExecute(t *testing.T, f *promptFixture, dispatch ProductionDispatch) StepResult {
	t.Helper()
	ctx := context.Background()
	if _, e := f.a.Repo.Transition(ctx, dispatch.RunID, Running, "test workflow phase"); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.ExecuteStep(ctx, StepInput{RunID: dispatch.RunID, Step: 1})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, dispatch); e != nil {
		t.Fatal(e)
	}
	return result
}
func TestSkillInvocationPGActualAssetHandoffHumanGateAndTargetedRedo(t *testing.T) {
	f, _, in := invocationPGFixture(t)
	ctx := context.Background()
	// A local synthetic image transport exercises the production gateway/asset
	// registration. It is not a provider quality or live-model acceptance claim.
	var imageCalls atomic.Int32
	var seenPrompt string
	var pngData bytes.Buffer
	png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		imageCalls.Add(1)
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		seenPrompt, _ = body["prompt"].(string)
		w.Header().Set("Content-Type", "application/json")
		if imageCalls.Load() == 1 {
			w.WriteHeader(400)
			w.Write([]byte(`{"error":{"message":"synthetic known rejection"}}`))
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(pngData.Bytes())}}})
	}))
	defer server.Close()
	// Reinstall the same published source against the actual synthetic endpoint.
	methodApply(t, f, methodPreviewCommand(t, f, "install.disable", in.MethodSelection.InstallID, ""))
	f.a.Gateway.Image.Endpoint = server.URL
	enable := methodPreviewCommand(t, f, "install.enable", in.MethodSelection.InstallID, in.SkillRef)
	lock := methodApply(t, f, enable)
	in.MethodSelection.ExpectedRevision = lock.Revision
	in.MethodSelection.DependencyLockID = lock.DependencyLockID
	preview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	admission, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, f.a.Gateway)
	if e != nil || admission.State != "accepted" {
		t.Fatal(admission, e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	first := tick.Dispatch[0]
	result := invocationExecute(t, f, first)
	if result.Outcome != "completed" {
		t.Fatal(result)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal(tick, e)
	}
	if imageCalls.Load() != 0 {
		t.Fatal("image called before human review")
	}
	confirm := invocationAccept(t, f, in.InvocationID, "outline")
	read, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, in.InvocationID, confirm.MessageID)
	if e != nil || read.State != "received" || string(marshal(read.Request)) != string(marshal(confirm)) {
		t.Fatal(read, e)
	}
	writeInvocationWire(t, "input-accept", confirm)
	writeInvocationWire(t, "input-received", read)
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	second := tick.Dispatch[0]
	result = invocationExecute(t, f, second)
	if result.Outcome != "failed" {
		t.Fatal(result)
	}
	if !strings.Contains(seenPrompt, "LOCAL HTTP MOCK candidate") {
		t.Fatal("actual accepted text bytes absent", seenPrompt)
	}
	original, e := f.a.Repo.SkillInvocation(ctx, f.scope, in.InvocationID)
	if e != nil {
		t.Fatal(e)
	}
	if original.PackageState == "complete" || len(original.Results) != 1 {
		t.Fatalf("%+v", original)
	}
	firstProof := string(marshal(original.Results[0]))
	var task ProductionTask
	for _, v := range original.Plan.Tasks {
		if v.Spec.LocalID == "picture" {
			task = v
		}
	}
	redo := SkillInvocationInputV1{SchemaVersion: 1, MessageID: uuid.NewString(), InvocationID: in.InvocationID, Kind: "redo", StageID: "picture", TaskID: task.ID, Generation: task.Generation, RunID: task.RunID, ExpectedPlanRevision: original.Plan.Revision, ExpectedTaskRevision: task.Revision, Text: "只重做这一张，保持已确认设定", ExpectedObjectRevision: 1}
	if _, e = f.a.Repo.AcceptSkillInvocationInput(ctx, f.scope, redo); e != nil {
		t.Fatal(e)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(tick, e)
	}
	if tick.Dispatch[0].TaskID != second.TaskID || tick.Dispatch[0].Generation != 2 || tick.Dispatch[0].RunID == second.RunID {
		t.Fatal("not a target-only new generation", tick)
	}
	result = invocationExecute(t, f, tick.Dispatch[0])
	if result.Outcome != "completed" {
		t.Fatal(result)
	}
	after, e := f.a.Repo.SkillInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || string(marshal(after.Results[0])) != firstProof || after.PackageState == "complete" {
		t.Fatal(after, e)
	}
	invocationAccept(t, f, in.InvocationID, "picture")
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil {
		t.Fatal(e)
	}
	done, e := f.a.Repo.SkillInvocation(ctx, f.scope, in.InvocationID)
	if e != nil || done.PackageState != "complete" || len(done.Results) != 2 || string(marshal(done.Results[0])) != firstProof {
		t.Fatal(done, e)
	}
	writeInvocationWire(t, "complete-package", done)
	settled, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, in.InvocationID, confirm.MessageID)
	if e != nil {
		t.Fatal(e)
	}
	writeInvocationWire(t, "input-applied", settled)
	missing, e := f.a.Repo.SkillInvocationInput(ctx, f.scope, in.InvocationID, uuid.NewString())
	if e != nil {
		t.Fatal(e)
	}
	writeInvocationWire(t, "input-not-found", missing)
	writeInvocationWire(t, "input-redo", redo)
	if f.calls.Load() != 1 || imageCalls.Load() != 2 {
		t.Fatal("unexpected provider retries", f.calls.Load(), imageCalls.Load())
	}
}
