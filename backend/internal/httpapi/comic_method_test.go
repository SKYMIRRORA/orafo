package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/harness"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestComicMethodHTTPOriginalAdmissionReviewAdoptionRecoveryAndRevocation(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	proposal := domain.ComicMethodProposalV1{SchemaVersion: 1, Title: "合成接口六格", Panels: []domain.ComicMethodPanelV1{}}
	for _, key := range []string{"p1", "p2", "p3", "p4", "p5", "p6"} {
		proposal.Panels = append(proposal.Panels, domain.ComicMethodPanelV1{Key: key, Title: key, Narrative: "雨后纸船故事。", VisualAction: "小猫在庭院看纸船。", Texts: []domain.ComicMethodTextV1{{Role: "narration", Text: "原句😀。"}}})
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, _ := json.Marshal(proposal)
		call := gateway.ToolCall{ID: "synthetic-comic-http", Type: "function"}
		call.Function.Name = "comic_structure_candidate"
		call.Function.Arguments = string(raw)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}}}, "usage": domain.Row{"prompt_tokens": 12, "completion_tokens": 33}})
	}))
	t.Cleanup(provider.Close)
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}, Client: provider.Client()}
	svc := harness.NewService(f.store.Pool, nil, g)
	f.api.DomainMethods = svc
	scope := harness.Scope{WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, ActorID: f.actor.UserID}
	install := domain.ID()
	var enabled harness.MethodInstallReceipt
	for _, kind := range []string{"install.add", "install.enable"} {
		p, e := svc.Repo.MethodInstallPreview(ctx, scope, kind, install, domain.ComicMethodRefV1, g)
		if e != nil {
			t.Fatal(e)
		}
		enabled, e = svc.Repo.ExecuteMethodInstall(ctx, scope, harness.MethodInstallCommand{ID: domain.ID(), ProjectID: f.project.ID, InstallID: install, Kind: kind, TargetRef: domain.ComicMethodRefV1, ExpectedRevision: p.ExpectedRevision, PreviewDigest: p.Digest}, g)
		if e != nil {
			t.Fatal(e)
		}
	}
	source := domain.ID()
	text := "合成原文雨后纸船"
	cmd := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), Type: "entity.create", WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Payload: mustComicJSON(domain.Row{"id": source, "type": "note", "title": "合成故事原件", "content": text}), CorrelationID: domain.ID()}
	if _, e := f.store.Execute(ctx, f.actor, cmd); e != nil {
		t.Fatal(e)
	}
	in := harness.ComicMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.project.BranchID, SkillRef: domain.ComicMethodRefV1, MethodSelection: harness.MethodSelection{InstallID: install, ExpectedRevision: enabled.Revision, DependencyLockID: enabled.DependencyLockID}, Input: domain.ComicMethodInputV1{Source: domain.ComicMethodSourceSelectionV1{Kind: "entity-content", EntityID: source, ResourceID: source, Revision: 1, ContentSHA256: domain.ScriptHash(text)}, Goal: "保留原故事的一页六格结构", PageWidth: 1200, PageHeight: 1800, ReadingDirection: "ltr", FontSize: 28, MaxOutputTokens: 2048, MaxDurationSeconds: 3600}}
	base := "/api/v1/projects/" + f.project.ID + "/comic-methods"
	run := base + "/invocations/" + in.InvocationID
	q := "?branchId=" + in.BranchID
	decode := func(method, path string, input, out any) {
		t.Helper()
		w := request(f.api, method, path, input, f.cookie, f.csrf)
		asRow(t, w, 200)
		if w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal("private comic content cacheable")
		}
		if out != nil {
			v := reflect.ValueOf(out).Elem()
			v.Set(reflect.Zero(v.Type()))
			if e := json.Unmarshal(w.Body.Bytes(), out); e != nil {
				t.Fatal(e)
			}
		}
		comicMethodHTTPWire(t, method, path, input, json.RawMessage(w.Body.Bytes()))
	}
	var selectedSource domain.ComicMethodSourceV1
	decode("POST", base+"/source-preview", domain.ComicMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: in.BranchID, Kind: "entity-content", EntityID: source, ResourceID: source}, &selectedSource)
	if selectedSource.Selection != in.Input.Source || selectedSource.Text != text || calls.Load() != 0 {
		t.Fatal("actual note selector differs")
	}
	in.Input.Source = selectedSource.Selection
	var preview harness.ComicMethodPreviewV1
	decode("POST", base+"/preview", in, &preview)
	var admission, get harness.ComicMethodAdmissionV1
	decode("POST", base+"/invocations", harness.CreateComicMethodInvocationV1{Request: in, ExpectedPreviewDigest: preview.Digest}, &admission)
	decode("GET", run+"/admission"+q, nil, &get)
	if admission.State != "accepted" || !reflect.DeepEqual(admission, get) || calls.Load() != 0 {
		t.Fatal("original admission recovery differs", admission.State)
	}
	a := &harness.Activities{Repo: svc.Repo, Gateway: g, SpoolRoot: t.TempDir(), Authorize: func(ctx context.Context, ws, actor, project string) error {
		return f.store.CheckProject(ctx, data.Principal{WorkspaceID: ws, UserID: actor}, project)
	}}
	tick, e := a.ProductionReconcile(ctx, harness.ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	d := tick.Dispatch[0]
	if _, e = a.SetState(ctx, harness.StateChange{RunID: d.RunID, State: harness.Running}); e != nil {
		t.Fatal(e)
	}
	out, e := a.ExecuteStep(ctx, harness.StepInput{RunID: d.RunID, Step: 1})
	if e != nil || out.Outcome != "completed" {
		t.Fatal(e, out)
	}
	if _, e = a.SetState(ctx, harness.StateChange{RunID: d.RunID, State: harness.Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	var state data.ComicMethodRecordV1
	decode("GET", run+q, nil, &state)
	action := func(kind string) domain.ComicMethodActionV1 {
		return domain.ComicMethodActionV1{SchemaVersion: 1, InvocationID: in.InvocationID, BranchID: in.BranchID, MessageID: domain.ID(), Kind: kind, ExpectedRevision: state.Revision, DraftRevision: state.DraftRevision, DraftDigest: state.DraftDigest}
	}
	save := action("save")
	save.Origin = "model-candidate"
	save.Draft = &proposal
	var receipt data.ComicMethodReceiptV1
	decode("POST", run+"/actions", save, &receipt)
	if receipt.State != "applied" {
		t.Fatal(receipt)
	}
	decode("GET", run+q, nil, &state)
	review := action("review")
	decode("POST", run+"/actions", review, &receipt)
	if receipt.State != "applied" {
		t.Fatal(receipt)
	}
	decode("GET", run+q, nil, &state)
	adopt := action("adopt")
	var plan data.ComicMethodAdoptionPlanV1
	decode("POST", run+"/adoption-preview", adopt, &plan)
	decode("POST", run+"/adopt", ComicMethodAdoptHTTPV1{Plan: plan}, &receipt)
	if receipt.State != "applied" || receipt.Result == nil {
		t.Fatal(receipt)
	}
	var recovered data.ComicMethodReceiptV1
	decode("GET", run+"/receipts/"+adopt.MessageID+q, nil, &recovered)
	if !reflect.DeepEqual(receipt, recovered) {
		t.Fatal("HTTP original receipt differs")
	}
	decode("POST", run+"/adopt", ComicMethodAdoptHTTPV1{Plan: plan}, &recovered)
	if !reflect.DeepEqual(receipt, recovered) || calls.Load() != 1 {
		t.Fatal("explicit same operation recovery resubmitted", calls.Load())
	}
	decode("GET", run+"/receipts/"+domain.ID()+q, nil, &recovered)
	if recovered.State != "not_found" {
		t.Fatal("missing original receipt relabelled terminal")
	}
	if w := request(f.api, "POST", run+"/adoption-preview", adopt, f.cookie, f.csrf); w.Code != 409 {
		t.Fatal("adopted source conflict not explicit", w.Code, w.Body.String())
	}
	bad := domain.DecodeRow(save)
	bad["humanReviewed"] = true
	if w := request(f.api, "POST", run+"/actions", bad, f.cookie, f.csrf); w.Code != 400 {
		t.Fatal("unknown authority field accepted", w.Code)
	}
	if w := request(f.api, "POST", run+"/actions", save, f.cookie, ""); w.Code == 200 {
		t.Fatal("write accepted without CSRF")
	}
	if w := request(f.api, "GET", run+q, nil, nil, ""); w.Code == 200 {
		t.Fatal("anonymous source read")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if w := request(f.api, "GET", run+"/receipts/"+adopt.MessageID+q, nil, f.cookie, f.csrf); w.Code == 200 {
		t.Fatal("revoked original receipt exposed")
	}
}

// Retain actual HTTP JSON from the original route, without headers/cookies or
// credentials, for independent frontend JSON Schema validation and fixtures.
func comicMethodHTTPWire(t *testing.T, method, path string, input any, response json.RawMessage) {
	t.Helper()
	base := os.Getenv("ORAFO_COMIC_WIRE")
	if base == "" {
		return
	}
	dir := filepath.Join(base, t.Name())
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	indexPath := filepath.Join(dir, "http-wire-index.json")
	index := []domain.Row{}
	if prior, e := os.ReadFile(indexPath); e == nil {
		if e = json.Unmarshal(prior, &index); e != nil {
			t.Fatal(e)
		}
	} else if !os.IsNotExist(e) {
		t.Fatal(e)
	}
	requestRoot, responseRoot := "", "ComicMethodRecordV1"
	plain := strings.Split(path, "?")[0]
	switch {
	case strings.HasSuffix(plain, "/source-preview"):
		requestRoot, responseRoot = "ComicMethodSourcePreviewRequestV1", "ComicMethodSourceV1"
	case strings.HasSuffix(plain, "/adoption-preview"):
		requestRoot, responseRoot = "ComicMethodActionV1", "ComicMethodAdoptionPlanV1"
	case strings.HasSuffix(plain, "/adopt"):
		requestRoot, responseRoot = "ComicMethodAdoptHTTPV1", "ComicMethodReceiptV1"
	case strings.HasSuffix(plain, "/actions"):
		requestRoot, responseRoot = "ComicMethodActionV1", "ComicMethodReceiptV1"
	case strings.Contains(plain, "/receipts/"):
		responseRoot = "ComicMethodReceiptV1"
	case strings.HasSuffix(plain, "/admission"):
		responseRoot = "ComicMethodAdmissionV1"
	case strings.HasSuffix(plain, "/invocations"):
		requestRoot, responseRoot = "CreateComicMethodInvocationV1", "ComicMethodAdmissionV1"
	case strings.HasSuffix(plain, "/preview"):
		requestRoot, responseRoot = "ComicMethodInvocationRequestV1", "ComicMethodPreviewV1"
	}
	ordinal := len(index) + 1
	if input != nil {
		name := fmt.Sprintf("%03d-%s-request.json", ordinal, strings.ToLower(method))
		if e := os.WriteFile(filepath.Join(dir, name), mustComicJSON(input), 0600); e != nil {
			t.Fatal(e)
		}
		index = append(index, domain.Row{"path": name, "root": requestRoot, "direction": "request", "method": method, "route": plain})
	}
	name := fmt.Sprintf("%03d-%s-response.json", ordinal, strings.ToLower(method))
	if e := os.WriteFile(filepath.Join(dir, name), response, 0600); e != nil {
		t.Fatal(e)
	}
	index = append(index, domain.Row{"path": name, "root": responseRoot, "direction": "response", "method": method, "route": plain})
	if e := os.WriteFile(indexPath, mustComicJSON(index), 0600); e != nil {
		t.Fatal(e)
	}
}

func mustComicJSON(v any) json.RawMessage {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return b
}

func TestComicMethodOpenAPITypedBoundsSeparateLockAndStrictHTTP(t *testing.T) {
	api := OpenAPI()
	schemas := api["components"].(domain.Row)["schemas"].(domain.Row)
	paths := api["paths"].(domain.Row)
	count := 0
	for path := range paths {
		if strings.Contains(path, "/comic-methods") {
			count++
		}
	}
	if count != 9 {
		t.Fatal("route contract missing", count)
	}
	props := func(name string) domain.Row { return schemas[name].(domain.Row)["properties"].(domain.Row) }
	if props("ComicMethodSelectionV1")["dependencyLock"].(domain.Row)["$ref"] != "#/components/schemas/ComicMethodDependencyLockV1" {
		t.Fatal("comic borrows research lock")
	}
	lockSkill := props("ComicMethodDependencyLockV1")["skill"].(domain.Row)["properties"].(domain.Row)
	if lockSkill["domainExecution"].(domain.Row)["properties"].(domain.Row)["kind"].(domain.Row)["const"] != "comic-structure" {
		t.Fatal("wrong execution union")
	}
	panels := props("ComicMethodProposalV1")["panels"].(domain.Row)
	if panels["minItems"] != 6 || panels["maxItems"] != 6 {
		t.Fatal("six panels unbounded")
	}
	variants := schemas["ComicMethodActionV1"].(domain.Row)["oneOf"].([]domain.Row)
	if len(variants) != 6 {
		t.Fatal("author action contract incomplete")
	}
	for _, variant := range variants {
		p := variant["properties"].(domain.Row)
		kind := p["kind"].(domain.Row)["const"]
		if kind != "save" {
			if _, ok := p["draft"]; ok {
				t.Fatal("non-save action can smuggle draft")
			}
		}
	}
	for _, raw := range []string{`{"plan":null}`, `{"plan":{},"plan":{}}`, `{"plan":{},"humanReviewed":true}`} {
		var in ComicMethodAdoptHTTPV1
		if e := json.Unmarshal([]byte(raw), &in); e == nil {
			t.Fatal("strict HTTP accepted malformed authority", raw)
		}
	}
}

func TestComicMethodHTTPSourcePreviewActualTypedScriptSHAReadOnlyScopeAndRevocation(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	var calls atomic.Int32
	trap := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Error(w, "synthetic source preview cannot request provider", 500)
	}))
	t.Cleanup(trap.Close)
	g := &gateway.Gateway{Text: gateway.Channel{Endpoint: trap.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}, Client: trap.Client()}
	f.api.DomainMethods = harness.NewService(f.store.Pool, nil, g)
	entity, document := domain.ID(), domain.ID()
	text := "原结构化剧本😀。\n小猫在雨后看见纸船。"
	command := func(kind string, payload domain.Row, expected map[string]int64) domain.Command {
		return domain.Command{SchemaVersion: 1, CommandID: domain.ID(), Type: kind, WorkspaceID: f.actor.WorkspaceID, ProjectID: f.project.ID, BranchID: f.project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.actor.UserID}, Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: expected, Payload: mustComicJSON(payload), CorrelationID: domain.ID()}
	}
	if _, e := f.store.Execute(ctx, f.actor, command("entity.create", domain.Row{"id": entity, "type": "script", "title": "实际脚本原件", "content": text}, nil)); e != nil {
		t.Fatal(e)
	}
	blocks := []domain.ScriptBlock{{ID: domain.ID(), Kind: "raw", Text: text}}
	if _, e := f.store.Execute(ctx, f.actor, command("script.initialize", domain.Row{"id": document, "entityId": entity, "blocks": blocks, "scenes": []domain.ScriptScene{}}, map[string]int64{entity: 1})); e != nil {
		t.Fatal(e)
	}
	in := domain.ComicMethodSourcePreviewRequestV1{SchemaVersion: 1, BranchID: f.project.BranchID, Kind: "script-document", EntityID: entity, ResourceID: document}
	base := "/api/v1/projects/" + f.project.ID + "/comic-methods/source-preview"
	hashes := func() map[string]string {
		t.Helper()
		out := map[string]string{}
		for _, table := range []string{"creative_entities", "board_items", "script_documents", "commands", "comic_method_admissions", "comic_method_invocations", "comic_method_actions", "production_plans", "production_outbox", "runtime_runs", "runtime_attempts", "runtime_budget"} {
			var h string
			if e := f.store.Pool.QueryRow(ctx, `SELECT md5(COALESCE(string_agg(to_jsonb(t)::text,'|' ORDER BY to_jsonb(t)::text),'')) FROM `+table+` t`).Scan(&h); e != nil {
				t.Fatal(e)
			}
			out[table] = h
		}
		return out
	}
	before := hashes()
	w := request(f.api, "POST", base, in, f.cookie, f.csrf)
	asRow(t, w, 200)
	if w.Header().Get("Cache-Control") != "private, no-store" || !reflect.DeepEqual(before, hashes()) || calls.Load() != 0 {
		t.Fatal("source preview wrote or called provider")
	}
	var actual domain.ComicMethodSourceV1
	if e := json.Unmarshal(w.Body.Bytes(), &actual); e != nil {
		t.Fatal(e)
	}
	snapshot, e := f.store.SnapshotBranch(ctx, f.actor, f.project.ID, f.project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	var typed domain.ScriptDocument
	var actualEntityRevision int64
	foundDocument := false
	for _, row := range snapshot.Scripts {
		if domain.String(row, "id") == document {
			if e = json.Unmarshal(mustComicJSON(row["document"]), &typed); e != nil {
				t.Fatal(e)
			}
			foundDocument = true
		}
	}
	for _, row := range snapshot.Entities {
		if domain.String(row, "id") == entity {
			actualEntityRevision = int64(domain.Number(row, "revision"))
		}
	}
	want := domain.ScriptHash(string(mustComicJSON(typed)))
	if !foundDocument || actualEntityRevision < 1 || actual.Selection.ContentSHA256 != want || actual.Selection.ContentSHA256 == domain.ScriptHash(text) || actual.Selection.Revision != 1 || actual.EntityRevision != actualEntityRevision || actual.Text != text || len(actual.Blocks) != 1 {
		t.Fatal("script preview did not bind actual typed whole document", actual)
	}
	comicMethodHTTPWire(t, "POST", base, in, json.RawMessage(w.Body.Bytes()))
	bad := in
	bad.Kind = "entity-content"
	bad.ResourceID = entity
	if w = request(f.api, "POST", base, bad, f.cookie, f.csrf); w.Code == 200 {
		t.Fatal("structured script accepted as plain content")
	}
	bad = in
	bad.BranchID = domain.ID()
	if w = request(f.api, "POST", base, bad, f.cookie, f.csrf); w.Code == 200 {
		t.Fatal("foreign branch source exposed")
	}
	if w = request(f.api, "POST", base, in, nil, ""); w.Code == 200 {
		t.Fatal("anonymous script source exposed")
	}
	unknown := domain.DecodeRow(in)
	unknown["text"] = "caller supplied replacement"
	if w = request(f.api, "POST", base, unknown, f.cookie, f.csrf); w.Code != 400 {
		t.Fatal("caller text replacement accepted")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if w = request(f.api, "POST", base, in, f.cookie, f.csrf); w.Code == 200 {
		t.Fatal("revoked original source exposed")
	}
	if calls.Load() != 0 {
		t.Fatal("source selector called provider", calls.Load())
	}
}
