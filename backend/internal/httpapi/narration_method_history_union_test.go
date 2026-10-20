package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
)

// The two history endpoints are exercised through the complete authenticated
// HTTP router and real PostgreSQL. No provider or workflow is started here.
func TestNarrationHistoryHTTPRoutesReadOnlyScopeAndCurrentAuthority(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var providerCalls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		providerCalls.Add(1)
		http.Error(w, "history must never dispatch a provider", 500)
	}))
	defer provider.Close()
	channel := func(model string) gateway.Channel {
		return gateway.Channel{Endpoint: provider.URL, Model: model, APIKey: "synthetic-only", AllowHTTP: true}
	}
	g := &gateway.Gateway{Speech: channel("qwen3-tts-flash"), ASR: channel("asr-1.0"), SpeechProtocol: "dashscope"}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	install, ref := domain.ID(), "orafo.narration-caption@1.0.0"
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, e := svc.Repo.MethodInstallPreview(ctx, scope, kind, install, ref, g)
		if e != nil || !p.Ready {
			t.Fatal(p, e)
		}
		enabled, e = svc.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: scope.ProjectID, InstallID: install, Kind: kind, TargetRef: ref, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	in := harness.NarrationMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: scope.BranchID, SkillRef: ref, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.NarrationMethodInputV1{Source: domain.NarrationMethodSourceV1{Kind: "manuscript", Manuscript: &domain.NarrationManuscriptSourceV1{Text: "街角书店开门。"}}, OutputMode: "dub", OutputTitle: "HTTP原历史", Language: "zh"}, Budget: domain.NarrationMethodBudgetV1{MaxTTSOperations: 6, MaxASROperations: 6, MaxASRMilliseconds: 60000, MaxLocalMixes: 3, MaxCommands: 100, MaxDurationSeconds: 600}, MaxConcurrent: 2}
	preview, e := svc.Repo.PreviewNarrationMethodInvocation(ctx, scope, in, g)
	if e != nil {
		t.Fatal(e)
	}
	admission, e := svc.Repo.CreateNarrationMethodInvocation(ctx, scope, harness.CreateNarrationMethodInvocationV1{Request: in, ExpectedPlanDigest: preview.PlanDigest}, g)
	if e != nil || admission.State != "accepted" {
		t.Fatal(admission, e)
	}
	server := httptest.NewServer(f.api)
	defer server.Close()
	base := "/api/v1/projects/" + scope.ProjectID + "/narration-method/invocations"
	query := "?branchId=" + scope.BranchID
	paths := []string{base + query, base + "/" + in.InvocationID + "/records" + query}
	get := func(path string, authenticated bool) (int, []byte, http.Header) {
		t.Helper()
		r, e := http.NewRequest("GET", server.URL+path, nil)
		if e != nil {
			t.Fatal(e)
		}
		if authenticated {
			r.AddCookie(f.cookie)
		}
		v, e := server.Client().Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer v.Body.Close()
		b, e := io.ReadAll(v.Body)
		if e != nil {
			t.Fatal(e)
		}
		return v.StatusCode, b, v.Header
	}
	decode := func(path string, value any) []byte {
		t.Helper()
		status, b, header := get(path, true)
		if status != 200 || header.Get("Cache-Control") != "private, no-store" {
			t.Fatalf("history route %s: %d %s %v", path, status, b, header)
		}
		if e := json.Unmarshal(b, value); e != nil {
			t.Fatal(e)
		}
		return b
	}
	hashes := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, table := range []string{"narration_method_admissions", "narration_method_invocations", "narration_method_revisions", "narration_method_actions", "narration_method_generations", "narration_method_packages", "narration_method_steps", "narration_method_audio_publications", "production_plans", "production_tasks", "production_outbox", "runtime_runs", "runtime_outbox", "runtime_attempts", "runtime_budget", "commands", "domain_events", "assets", "takes", "transcription_jobs"} {
			var hash string
			if e := f.store.Pool.QueryRow(ctx, `SELECT md5(COALESCE(string_agg(to_jsonb(t)::text,'|' ORDER BY to_jsonb(t)::text),'')) FROM `+table+` t`).Scan(&hash); e != nil {
				t.Fatal(e)
			}
			out[table] = hash
		}
		return out
	}
	before := hashes()
	defer func() {
		if !reflect.DeepEqual(before, hashes()) || providerCalls.Load() != 0 {
			t.Error("history changed original business rows or dispatched a provider")
		}
	}()
	t.Run("both-registered-get-routes", func(t *testing.T) {
		var page harness.NarrationHistoryPageV1
		var records harness.NarrationHistoryRecordsV1
		first := decode(paths[0], &page)
		if len(page.Items) != 1 || page.Items[0].InvocationID != in.InvocationID || !page.Items[0].CanContinue || page.Scope.ActorID != scope.ActorID || page.Scope.BranchID != scope.BranchID {
			t.Fatal(page)
		}
		index := decode(paths[1], &records)
		if len(records.Records) != 1 || records.Records[0].RequestHash != admission.RequestHash || !records.CanContinue {
			t.Fatal(records)
		}
		if string(first) != string(decode(paths[0], &page)) || string(index) != string(decode(paths[1], &records)) {
			t.Fatal("repeated GET altered original history")
		}
	})
	t.Run("strict-parameters", func(t *testing.T) {
		bad := []string{base, base + "?branchId=bad", paths[0] + "&branchId=" + scope.BranchID, paths[0] + "&limit=0", paths[0] + "&limit=51", paths[0] + "&limit=x", paths[0] + "&expectedRevision=1", paths[0] + "&actorId=" + domain.ID(), paths[1] + "&cursor=anything", paths[1] + "&limit=1", paths[1] + "&expectedRevision=1"}
		for _, path := range bad {
			status, b, _ := get(path, true)
			if status != 400 {
				t.Fatalf("unsupported query %s accepted: %d %s", path, status, b)
			}
		}
	})
	t.Run("current-scope-and-session", func(t *testing.T) {
		for _, path := range paths {
			status, b, _ := get(path, false)
			if status != 401 {
				t.Fatalf("unauthenticated history: %d %s", status, b)
			}
			status, b, _ = get(strings.Replace(path, scope.BranchID, domain.ID(), 1), true)
			if status < 400 {
				t.Fatalf("foreign branch: %d %s", status, b)
			}
			status, b, _ = get(strings.Replace(path, scope.ProjectID, domain.ID(), 1), true)
			if status < 400 {
				t.Fatalf("foreign project: %d %s", status, b)
			}
		}
		status, b, _ := get(base+"/"+domain.ID()+"/records"+query, true)
		if status != 404 {
			t.Fatalf("unknown original: %d %s", status, b)
		}
	})
	t.Run("same-cookie-current-viewer", func(t *testing.T) {
		if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, scope.ActorID); e != nil {
			t.Fatal(e)
		}
		var page harness.NarrationHistoryPageV1
		var records harness.NarrationHistoryRecordsV1
		decode(paths[0], &page)
		decode(paths[1], &records)
		if len(page.Items) != 1 || page.Items[0].CanContinue || page.Items[0].Availability != "read-only" || records.CanContinue || records.Records[0].RequestHash != admission.RequestHash {
			t.Fatal("cached owner role authorized continuation", page, records)
		}
	})
	t.Run("same-cookie-revoked", func(t *testing.T) {
		if _, e := f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, scope.ActorID); e != nil {
			t.Fatal(e)
		}
		for _, path := range paths {
			status, b, _ := get(path, true)
			if status != 401 && status != 403 {
				t.Fatalf("revoked session read history: %d %s", status, b)
			}
		}
	})
}
