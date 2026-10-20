package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func narrationReferenceRequest(t *testing.T, f *referenceHTTPFixture) (harness.CreateNarrationMethodInvocationV1, *atomic.Int32) {
	t.Helper()
	ctx := context.Background()
	calls := new(atomic.Int32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); http.Error(w, "no provider allowed", 500) }))
	t.Cleanup(server.Close)
	channel := func(model string) gateway.Channel {
		return gateway.Channel{Endpoint: server.URL, Model: model, APIKey: "synthetic-only", AllowHTTP: true}
	}
	f.a.Gateway.Speech, f.a.Gateway.ASR, f.a.Gateway.SpeechProtocol = channel("qwen3-tts-flash"), channel("asr-1.0"), "dashscope"
	f.s.DomainMethods = harness.NewService(f.store.Pool, nil, f.a.Gateway)
	install, ref := domain.ID(), "orafo.narration-caption@1.0.0"
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, e := f.a.Repo.MethodInstallPreview(ctx, f.scope, kind, install, ref, f.a.Gateway)
		if e != nil {
			t.Fatal(e)
		}
		enabled, e = f.a.Repo.ExecuteMethodInstall(ctx, f.scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, f.a.Gateway)
		if e != nil {
			t.Fatal(e)
		}
	}
	in := harness.NarrationMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: f.in.OperationID, BranchID: f.scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.NarrationMethodInputV1{Source: domain.NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &domain.NarrationManuscriptSourceV1{Text: "原文 <>&\n在窗前停留。"}}, OutputMode: "dub", OutputTitle: "旁白", Language: "zh"}, Budget: domain.NarrationMethodBudgetV1{MaxTTSOperations: 6, MaxASROperations: 6, MaxASRMilliseconds: 60000, MaxLocalMixes: 3, MaxCommands: 100, MaxDurationSeconds: 600}, MaxConcurrent: 2}
	preview, e := f.a.Repo.PreviewNarrationMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	return harness.CreateNarrationMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, calls
}

func TestNarrationReferenceUnionHTTPDurableIdentityBothDirections(t *testing.T) {
	for _, first := range []string{"narration", "reference"} {
		for _, state := range []string{"accepted", "rejected"} {
			t.Run(first+"-"+state, func(t *testing.T) {
				f := referenceHTTPFixtureNew(t)
				n, calls := narrationReferenceRequest(t, f)
				if state == "rejected" {
					if first == "narration" {
						n.ExpectedPlanDigest = strings.Repeat("f", 64)
					} else {
						f.in.ExpectedProfileDigest = strings.Repeat("f", 64)
					}
				}
				nbase := "/api/v1/projects/" + f.project.ID + "/narration-method/invocations"
				paths := map[string]string{"narration": nbase, "reference": f.base + "/analyses"}
				bodies := map[string]any{"narration": n, "reference": f.in}
				other := "narration"
				if first == "narration" {
					other = "reference"
				}
				before := request(f.s, "POST", paths[first], bodies[first], f.cookie, f.csrf)
				var original struct {
					State string `json:"state"`
				}
				wantStatus := 200
				if first == "narration" && state == "rejected" {
					wantStatus = 409 // This method returns its durable rejection envelope with Conflict.
				}
				if before.Code != wantStatus || json.Unmarshal(before.Body.Bytes(), &original) != nil || original.State != state {
					t.Fatal(before.Code, before.Body.String())
				}
				blocked := request(f.s, "POST", paths[other], bodies[other], f.cookie, f.csrf)
				if blocked.Code != 409 {
					t.Fatal("borrowed occupied identity", blocked.Code, blocked.Body.String())
				}
				get := paths[first] + "/" + f.in.OperationID + "/admission" + f.query()
				after := request(f.s, "GET", get, nil, f.cookie, f.csrf)
				if after.Code != 200 || after.Body.String() != before.Body.String() {
					t.Fatal("original receipt changed", after.Code, after.Body.String())
				}
				var count int
				for q, want := range map[string]int{`SELECT (SELECT count(*) FROM narration_method_admissions)+(SELECT count(*) FROM reference_video_admissions)`: 1, `SELECT count(*) FROM production_plans`: map[string]int{"accepted": 1, "rejected": 0}[state], `SELECT count(*) FROM runtime_attempts`: 0} {
					if e := f.store.Pool.QueryRow(context.Background(), q).Scan(&count); e != nil || count != want {
						t.Fatal(q, count, want, e)
					}
				}
				if calls.Load() != 0 {
					t.Fatal("admission called provider")
				}
			})
		}
	}
}

func TestNarrationReferenceUnionPGConcurrentOneIdentityOneParent(t *testing.T) {
	f := referenceHTTPFixtureNew(t)
	n, calls := narrationReferenceRequest(t, f)
	var wg sync.WaitGroup
	var states [2]string
	var errs [2]error
	start := make(chan struct{})
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		r, e := f.a.Repo.CreateNarrationMethodInvocation(context.Background(), f.scope, n, f.a.Gateway)
		states[0], errs[0] = r.State, e
	}()
	go func() {
		defer wg.Done()
		<-start
		r, e := f.a.ReferenceVideoLocal.Admit(context.Background(), f.scope, f.in)
		states[1], errs[1] = r.State, e
	}()
	close(start)
	wg.Wait()
	accepted, rejected := 0, 0
	for i := range states {
		if states[i] == "accepted" && errs[i] == nil {
			accepted++
		}
		if errs[i] != nil && strings.Contains(errs[i].Error(), "身份") {
			rejected++
		}
	}
	if accepted != 1 || rejected != 1 {
		t.Fatal(states, errs)
	}
	var count int
	for _, q := range []string{`SELECT count(*) FROM production_plans`, `SELECT count(*) FROM production_outbox`, `SELECT (SELECT count(*) FROM narration_method_admissions)+(SELECT count(*) FROM reference_video_admissions)`} {
		if e := f.store.Pool.QueryRow(context.Background(), q).Scan(&count); e != nil || count != 1 {
			t.Fatal(q, count, e)
		}
	}
	if calls.Load() != 0 {
		t.Fatal("concurrent admission called provider")
	}
}

func TestNarrationReferenceUnionStrictClosedProfiles(t *testing.T) {
	var narration *domain.NarrationMethodExecutionV1
	for _, s := range harness.BuiltinSkills() {
		if s.ID == "orafo.narration-caption" {
			narration = s.DomainExecution.Narration
		}
	}
	ref := harness.ReferenceVideoMethodDefinitionV1().DomainExecution.ReferenceVideo
	for _, kind := range []string{"narration-caption", "reference-video"} {
		both := domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: kind, Narration: narration, ReferenceVideo: ref}
		if both.Validate() == nil {
			t.Fatal("two profiles accepted")
		}
		n, _ := json.Marshal(narration)
		r, _ := json.Marshal(ref)
		raw := `{"schemaVersion":1,"kind":"` + kind + `","narration":` + string(n) + `,"referenceVideo":` + string(r) + `}`
		var got domain.MethodDomainExecutionV1
		if json.Unmarshal([]byte(raw), &got) == nil {
			t.Fatal("foreign wire field accepted")
		}
	}
}
