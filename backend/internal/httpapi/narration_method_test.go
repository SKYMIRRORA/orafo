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

// Real loopback HTTP and PostgreSQL, with replies lost after the server commit.
func TestNarrationMethodHTTPOriginalBuiltinAdmissionAndStepDropRecover(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var providerCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		http.Error(w, "no provider allowed", 500)
	}))
	defer provider.Close()
	channel := func(model string) gateway.Channel {
		return gateway.Channel{Endpoint: provider.URL, Model: model, APIKey: "synthetic-only", AllowHTTP: true}
	}
	g := &gateway.Gateway{Speech: channel("qwen3-tts-flash"), ASR: channel("asr-1.0"), SpeechProtocol: "dashscope"}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	var skill harness.Skill
	for _, s := range harness.BuiltinSkills() {
		if s.ID == "orafo.narration-caption" {
			skill = s
		}
	}
	if skill.DomainExecution == nil || skill.DomainExecution.Narration == nil {
		t.Fatal("real narration builtin missing")
	}
	install := domain.ID()
	ref := skill.ID + "@" + skill.Version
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
	base := "/api/v1/projects/" + f.project.ID + "/narration-method/"
	createPath, stepPath := base+"invocations", base+"steps"
	var admissionDropped, stepDropped atomic.Bool
	var admissionPOSTs, stepPOSTs atomic.Int32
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
		if lose {
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			if rr.Code != 200 {
				t.Errorf("before drop %d %s", rr.Code, rr.Body.String())
			}
			replies <- append([]byte{}, rr.Body.Bytes()...)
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
		root := os.Getenv("ORAFO_NARRATION_HTTP_WIRE")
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

	in := harness.NarrationMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.NarrationMethodInputV1{Source: domain.NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &domain.NarrationManuscriptSourceV1{Text: "清晨 <>&\n店门打开。🙂"}}, OutputMode: "dub", OutputTitle: "街角旁白", Language: "zh"}, Budget: domain.NarrationMethodBudgetV1{MaxTTSOperations: 6, MaxASROperations: 6, MaxASRMilliseconds: 60000, MaxLocalMixes: 3, MaxCommands: 100, MaxDurationSeconds: 600}, MaxConcurrent: 2}
	before := f.state(t)
	var preview harness.NarrationMethodPreviewV1
	decode(call("POST", base+"preview", in, 200), &preview)
	if !bytes.Equal(before, f.state(t)) {
		t.Fatal("preview wrote business state")
	}
	create := harness.CreateNarrationMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}
	call("POST", createPath, create, 0)
	original := <-replies
	receiptPath := base + "invocations/" + in.InvocationID + "/admission?branchId=" + scope.BranchID
	recovered := call("GET", receiptPath, nil, 200)
	if !bytes.Equal(original, recovered) || admissionPOSTs.Load() != 1 {
		t.Fatal("GET did not recover exact original admission")
	}
	var admission harness.NarrationMethodAdmissionV1
	decode(recovered, &admission)
	if admission.State != "accepted" || !reflect.DeepEqual(admission.Request, &create) {
		t.Fatal("wrong original proof")
	}
	projectionPath := base + "invocations/" + in.InvocationID + "?branchId=" + scope.BranchID
	var v harness.NarrationMethodInvocationV1
	decode(call("GET", projectionPath, nil, 200), &v)
	if v.Workspace.Text == nil {
		t.Fatal("manuscript not available")
	}
	draft := *v.Workspace.Text
	for i := range draft.Speakers {
		draft.Speakers[i].Confirmed = true
	}
	for i := range draft.Sentences {
		draft.Sentences[i].TextConfirmed = true
	}
	save := harness.NarrationTextActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Kind: "source-save", Draft: &draft}
	var saved harness.NarrationTextReceiptV1
	decode(call("POST", base+"text", save, 200), &saved)
	if saved.State != "applied" {
		t.Fatal(saved)
	}
	decode(call("GET", projectionPath, nil, 200), &v)
	digest, e := domain.NarrationTextDraftDigestV1(*v.Workspace.Text)
	if e != nil {
		t.Fatal(e)
	}
	confirm := harness.NarrationTextActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Kind: "source-confirm", ExpectedDraftDigest: digest}
	call("POST", base+"text", confirm, 200)
	decode(call("GET", projectionPath, nil, 200), &v)
	step := domain.NarrationStepRequestV1{SchemaVersion: 1, InvocationID: v.InvocationID, MessageID: domain.ID(), BranchID: scope.BranchID, ExpectedRevision: v.Revision, SourceDigest: v.Plan.SourceDigest, Operation: domain.NarrationStepOperationV1{Kind: "output-create"}}
	var plan domain.NarrationStepPlanV1
	decode(call("POST", base+"step-preview", step, 200), &plan)
	execute := domain.NarrationExecuteStepV1{Plan: plan}
	call("POST", stepPath, execute, 0)
	stepOriginal := <-replies
	after := f.state(t)
	stepReceiptPath := base + "invocations/" + in.InvocationID + "/steps/" + step.MessageID + "?branchId=" + scope.BranchID
	stepGET := call("GET", stepReceiptPath, nil, 200)
	if !bytes.Equal(stepOriginal, stepGET) || !bytes.Equal(after, f.state(t)) || stepPOSTs.Load() != 1 {
		t.Fatal("GET changed original step or business")
	}
	var applied domain.NarrationStepReceiptV1
	decode(stepGET, &applied)
	if applied.State != "applied" || applied.Result == nil {
		t.Fatal("original command not applied")
	}
	bad := create
	bad.Request.InvocationID = domain.ID()
	bad.ExpectedPlanDigest = strings.Repeat("e", 64)
	rejected := call("POST", createPath, bad, 409)
	rejectedGET := call("GET", base+"invocations/"+bad.Request.InvocationID+"/admission?branchId="+scope.BranchID, nil, 200)
	if !bytes.Equal(rejected, rejectedGET) {
		t.Fatal("durable rejection differs")
	}
	missing := call("GET", base+"invocations/"+domain.ID()+"/admission?branchId="+scope.BranchID, nil, 200)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if !bytes.Equal(recovered, call("GET", receiptPath, nil, 200)) || !bytes.Equal(stepGET, call("GET", stepReceiptPath, nil, 200)) {
		t.Fatal("viewer lost original proof")
	}
	call("POST", stepPath, execute, 403)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	revoked := request(f.api, "GET", projectionPath, nil, f.cookie, "")
	if revoked.Code != 401 && revoked.Code != 403 && revoked.Code != 404 {
		t.Fatal("revoked actor read projection")
	}
	if providerCalls.Load() != 0 {
		t.Fatal("metadata called provider")
	}
	for name, value := range map[string]any{"preview-request": in, "preview": preview, "create-request": create, "admission": admission, "source-save": save, "text-receipt": saved, "projection": v, "step-request": step, "step-plan": plan, "step-execute": execute, "step-receipt": applied, "rejected": json.RawMessage(rejectedGET), "not-found": json.RawMessage(missing), "recovery-oracle": domain.Row{"admissionOriginalPOSTs": 1, "stepOriginalPOSTs": 1, "recoveryExtraPOSTs": 0, "providerCalls": providerCalls.Load(), "revokedReadBlocked": true}} {
		wire(name, value)
	}
}
