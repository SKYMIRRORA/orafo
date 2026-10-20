package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func writeInvocationWire(t *testing.T, name string, v any) {
	t.Helper()
	root := os.Getenv("ORAFO_SKILL_WIRE_DIR")
	if root == "" {
		return
	}
	dir := filepath.Join(root, t.Name())
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, name+".json"), append(b, '\n'), 0600); e != nil {
		t.Fatal(e)
	}
}

func TestSkillInvocationActualHTTPLostReplyAndGETWire(t *testing.T) {
	f, _, in := invocationPGFixture(t)
	ctx := context.Background()
	prefix := "/projects/" + f.project.ID
	var posts atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder := httptest.NewRecorder()
		f.svc.Handler().ServeHTTP(recorder, r)
		if r.Method == http.MethodPost && r.URL.Path == prefix+"/skill-invocations" {
			posts.Add(1)
			if recorder.Code != 202 {
				t.Error("admission did not commit", recorder.Code, recorder.Body.String())
			}
			var value any
			json.Unmarshal(recorder.Body.Bytes(), &value)
			writeInvocationWire(t, "post-before-transport-loss", value)
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			conn.Close()
			return
		}
		for k, values := range recorder.Header() {
			for _, v := range values {
				w.Header().Add(k, v)
			}
		}
		w.WriteHeader(recorder.Code)
		w.Write(recorder.Body.Bytes())
	}))
	defer api.Close()
	call := func(method, path string, body any) ([]byte, int, error) {
		raw, _ := json.Marshal(body)
		req, e := http.NewRequestWithContext(ctx, method, api.URL+path, bytes.NewReader(raw))
		if e != nil {
			return nil, 0, e
		}
		req.Header.Set("Content-Type", "application/json")
		response, e := api.Client().Do(req)
		if e != nil {
			return nil, 0, e
		}
		defer response.Body.Close()
		out, e := io.ReadAll(response.Body)
		return out, response.StatusCode, e
	}
	raw, status, e := call("POST", prefix+"/skill-invocation-preview", in)
	if e != nil || status != 200 {
		t.Fatal(status, string(raw), e)
	}
	var preview SkillInvocationPreviewV1
	json.Unmarshal(raw, &preview)
	writeInvocationWire(t, "preview", preview)
	request := CreateSkillInvocationV1{in, preview.PlanDigest}
	writeInvocationWire(t, "request", request)
	if _, _, e = call("POST", prefix+"/skill-invocations", request); e == nil {
		t.Fatal("transport loss not real")
	}
	path := prefix + "/branches/" + in.BranchID + "/skill-invocation-admissions/" + in.InvocationID
	raw, status, e = call("GET", path, nil)
	if e != nil || status != 200 {
		t.Fatal(status, string(raw), e)
	}
	var admission SkillInvocationAdmissionV1
	json.Unmarshal(raw, &admission)
	if admission.State != "accepted" || admission.Request == nil || string(marshal(admission.Request)) != string(marshal(request)) {
		t.Fatal(admission)
	}
	writeInvocationWire(t, "get-accepted", admission)
	raw, status, e = call("GET", prefix+"/branches/"+in.BranchID+"/skill-invocations/"+in.InvocationID, nil)
	if e != nil || status != 200 {
		t.Fatal(status, e)
	}
	var projection SkillInvocationV1
	json.Unmarshal(raw, &projection)
	writeInvocationWire(t, "projection-owner", projection)
	raw, status, e = call("GET", prefix+"/branches/"+in.BranchID+"/skill-invocation-admissions/"+uuid.NewString(), nil)
	if e != nil || status != 200 {
		t.Fatal(status, e)
	}
	var missing SkillInvocationAdmissionV1
	json.Unmarshal(raw, &missing)
	writeInvocationWire(t, "get-not-found", missing)
	if posts.Load() != 1 || f.calls.Load() != 0 {
		t.Fatal("GET retried provider or admission", posts.Load(), f.calls.Load())
	}
	var plans, outboxes int
	if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_plans),(SELECT count(*) FROM production_outbox)`).Scan(&plans, &outboxes); e != nil || plans != 1 || outboxes != 1 {
		t.Fatal(plans, outboxes, e)
	}
	writeInvocationWire(t, "recovery-counts", map[string]any{"actualAdmissionPOST": posts.Load(), "providerPOST": f.calls.Load(), "plans": plans, "outboxes": outboxes, "transport": "actual TCP connection closed after real transaction committed"})
}

func TestSkillInvocationIDCannotCrossLegacyProductionEntry(t *testing.T) {
	t.Run("rejected reserves original identity", func(t *testing.T) {
		f, _, in := invocationPGFixture(t)
		ctx := context.Background()
		preview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.s.Pool.Exec(ctx, `UPDATE creative_entities SET revision=revision+1 WHERE id=$1`, in.Targets["picture"].ObjectID); e != nil {
			t.Fatal(e)
		}
		receipt, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{in, preview.PlanDigest}, f.a.Gateway)
		if e != nil || receipt.State != "rejected" {
			t.Fatal(receipt, e)
		}
		writeInvocationWire(t, "rejected", receipt)
		scope := f.scope
		scope.ObjectIDs = []string{in.Targets["writing"].ObjectID, in.Targets["picture"].ObjectID}
		if _, e = f.a.Repo.CreateProduction(ctx, in.InvocationID, scope, preview.Compilation.Spec); e == nil {
			t.Fatal("legacy bypassed original rejection")
		}
		var n int
		if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM production_plans`).Scan(&n); e != nil || n != 0 {
			t.Fatal(n, e)
		}
	})
	t.Run("competing entries only one plan", func(t *testing.T) {
		f, _, in := invocationPGFixture(t)
		ctx := context.Background()
		preview, e := f.a.Repo.PreviewSkillInvocation(ctx, f.scope, in, f.a.Gateway)
		if e != nil {
			t.Fatal(e)
		}
		scope := f.scope
		scope.ObjectIDs = []string{in.Targets["writing"].ObjectID, in.Targets["picture"].ObjectID}
		var wg sync.WaitGroup
		var success atomic.Int32
		gate := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-gate
			if _, e := f.a.Repo.CreateProduction(ctx, in.InvocationID, scope, preview.Compilation.Spec); e == nil {
				success.Add(1)
			}
		}()
		go func() {
			defer wg.Done()
			<-gate
			if v, e := f.a.Repo.CreateSkillInvocation(ctx, f.scope, CreateSkillInvocationV1{in, preview.PlanDigest}, f.a.Gateway); e == nil && v.State == "accepted" {
				success.Add(1)
			}
		}()
		close(gate)
		wg.Wait()
		if success.Load() != 1 {
			t.Fatal("both semantic entries accepted", success.Load())
		}
		var plans, outboxes int
		if e = f.s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM production_plans),(SELECT count(*) FROM production_outbox)`).Scan(&plans, &outboxes); e != nil || plans != 1 || outboxes != 1 {
			t.Fatal(plans, outboxes, e)
		}
	})
}

func TestSkillInvocationHTTPPreservesOriginalSlotNames(t *testing.T) {
	f, s, in := invocationPGFixture(t)
	ctx := context.Background()
	s.ID = "project.semantic-slot-fixture"
	s.Inputs = append(s.Inputs, Variable{Name: "referenceConfigurationId", Type: "text", Required: true})
	s.Instructions += "原输入 {{referenceConfigurationId}}"
	for i := range s.Examples {
		if s.Examples[i].ExpectValid {
			s.Examples[i].Bindings["referenceConfigurationId"] = Binding{Value: "<>& 😀 原文", Source: "user"}
		}
	}
	saved, e := f.a.Repo.SaveSkill(ctx, f.scope.WorkspaceID, f.scope.ProjectID, f.scope.ActorID, s, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	install := uuid.NewString()
	methodApply(t, f, methodPreviewCommand(t, f, "install.add", install, methodRef(saved)))
	enabled := methodApply(t, f, methodPreviewCommand(t, f, "install.enable", install, methodRef(saved)))
	in.SkillRef = methodRef(saved)
	in.MethodSelection = MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}
	in.Bindings["referenceConfigurationId"] = Binding{Value: "<>& 😀 原文", Source: "user"}
	prefix := "/projects/" + f.project.ID
	pr := f.http("POST", prefix+"/skill-invocation-preview", in)
	if pr.Code != 200 {
		t.Fatal(pr.Code, pr.Body.String())
	}
	var preview SkillInvocationPreviewV1
	json.Unmarshal(pr.Body.Bytes(), &preview)
	request := CreateSkillInvocationV1{in, preview.PlanDigest}
	post := f.http("POST", prefix+"/skill-invocations", request)
	if post.Code != 202 {
		t.Fatal(post.Code, post.Body.String())
	}
	get := f.http("GET", prefix+"/branches/"+in.BranchID+"/skill-invocation-admissions/"+in.InvocationID, nil)
	if get.Code != 200 {
		t.Fatal(get.Code, get.Body.String())
	}
	var receipt SkillInvocationAdmissionV1
	if e = json.Unmarshal(get.Body.Bytes(), &receipt); e != nil {
		t.Fatal(e)
	}
	canonical, hash := invocationCanonical(f.scope, receipt.Request)
	if canonical != receipt.CanonicalRequest || hash != receipt.RequestHash || string(marshal(receipt.Request)) != string(marshal(request)) {
		t.Fatal("HTTP mutated original semantic request", get.Body.String())
	}
	writeInvocationWire(t, "semantic-slot-admission", receipt)
}
