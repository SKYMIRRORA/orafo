package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func comicProposalFixture() domain.ComicMethodProposalV1 {
	out := domain.ComicMethodProposalV1{SchemaVersion: 1, Title: "合成雨后纸船结构", Panels: []domain.ComicMethodPanelV1{}}
	for i := 0; i < 6; i++ {
		out.Panels = append(out.Panels, domain.ComicMethodPanelV1{Key: fmt.Sprintf("p%d", i+1), Title: fmt.Sprintf("合成画格%d", i+1), Narrative: "原稿的一次推进。", VisualAction: "小猫在雨后庭院为纸船让路。", Texts: []domain.ComicMethodTextV1{{Role: "narration", Text: fmt.Sprintf("第%d句😀保持原文。", i+1)}}})
	}
	return out
}
func comicFixture(t *testing.T, reply func(*testing.T, http.ResponseWriter, *http.Request), calls *atomic.Int32) (*promptFixture, ComicMethodInvocationRequestV1) {
	t.Helper()
	f := newPromptFixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); reply(t, w, r) }))
	t.Cleanup(server.Close)
	f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "mock-text", APIKey: "synthetic-only", AllowHTTP: true}
	f.a.Gateway.Client = server.Client()
	f.svc.Gateway = f.a.Gateway
	skill := builtinComicStructureV1()
	installed := methodEnabled(t, f, skill)
	text := "原稿"
	id := f.scope.ObjectIDs[0]
	return f, ComicMethodInvocationRequestV1{SchemaVersion: 1, InvocationID: domain.ID(), BranchID: f.scope.BranchID, SkillRef: methodRef(skill), MethodSelection: MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}, Input: domain.ComicMethodInputV1{Source: domain.ComicMethodSourceSelectionV1{Kind: "entity-content", EntityID: id, ResourceID: id, Revision: 1, ContentSHA256: domain.ScriptHash(text)}, Goal: "合成合同验收：保持小猫、纸船与雨后庭院，完整六格。", PageWidth: 1200, PageHeight: 1800, ReadingDirection: "ltr", FontSize: 28, MaxOutputTokens: 2048, MaxDurationSeconds: 3600}}
}
func comicReply(p domain.ComicMethodProposalV1) func(*testing.T, http.ResponseWriter, *http.Request) {
	return func(t *testing.T, w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages  []gateway.Message `json:"messages"`
			Tools     []any             `json:"tools"`
			MaxTokens int               `json:"max_completion_tokens"`
		}
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
		}
		if len(body.Tools) != 1 || body.MaxTokens != 2048 || len(body.Messages) != 3 {
			t.Error("actual fixed request differs", len(body.Tools), body.MaxTokens, len(body.Messages))
		}
		if strings.Contains(string(marshal(body.Messages)), "SESSION_HISTORY_POISON") {
			t.Error("session material leaked")
		}
		comicWire(t, "loopback-provider-request", body)
		call := gateway.ToolCall{ID: "synthetic-comic-call", Type: "function"}
		call.Function.Name = comicMethodTool
		call.Function.Arguments = string(marshal(p))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}, "finish_reason": "tool_calls"}}, "usage": domain.Row{"prompt_tokens": 14, "completion_tokens": 33}})
	}
}
func comicWire(t *testing.T, label string, v any) {
	t.Helper()
	if out := os.Getenv("ORAFO_COMIC_WIRE"); out != "" {
		dir := filepath.Join(out, strings.ReplaceAll(t.Name(), "/", "_"))
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(filepath.Join(dir, label+".json"), marshal(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func comicAdmit(t *testing.T, f *promptFixture, in ComicMethodInvocationRequestV1) ComicMethodPreviewV1 {
	t.Helper()
	ctx := context.Background()
	p, e := f.a.Repo.PreviewComicMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	v, e := f.a.Repo.CreateComicMethodInvocation(ctx, f.scope, CreateComicMethodInvocationV1{Request: in, ExpectedPreviewDigest: p.Digest}, f.a.Gateway)
	if e != nil || v.State != "accepted" {
		t.Fatal(e, v)
	}
	comicWire(t, "admission", v)
	return p
}
func comicCompleteCandidate(t *testing.T, f *promptFixture, in ComicMethodInvocationRequestV1) ProductionDispatch {
	t.Helper()
	ctx := context.Background()
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	d := tick.Dispatch[0]
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Running}); e != nil {
		t.Fatal(e)
	}
	out, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || out.Outcome != "completed" || out.Result.Outcome != "comic_structure_candidate" {
		t.Fatal(e, out)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	return d
}
func comicCurrent(t *testing.T, f *promptFixture, id string) data.ComicMethodRecordV1 {
	t.Helper()
	out, e := f.s.ComicMethodState(context.Background(), f.p, f.project.ID, f.scope.BranchID, id)
	if e != nil {
		t.Fatal(e)
	}
	return out
}
func comicAction(r data.ComicMethodRecordV1, kind string) domain.ComicMethodActionV1 {
	return domain.ComicMethodActionV1{SchemaVersion: 1, InvocationID: r.InvocationID, BranchID: r.Scope.BranchID, MessageID: domain.ID(), Kind: kind, ExpectedRevision: r.Revision, DraftRevision: r.DraftRevision, DraftDigest: r.DraftDigest}
}
func comicBusinessHashes(t *testing.T, f *promptFixture) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range []string{"comic_method_admissions", "comic_method_invocations", "comic_method_actions", "production_plans", "production_outbox", "runtime_runs", "runtime_attempts", "runtime_outbox", "runtime_budget", "creative_entities", "board_items", "assets", "takes", "commands", "relations"} {
		var hash string
		if e := f.s.Pool.QueryRow(context.Background(), `SELECT md5(COALESCE(string_agg(to_jsonb(t)::text,'|' ORDER BY to_jsonb(t)::text),'')) FROM `+table+` t`).Scan(&hash); e != nil {
			t.Fatal(e)
		}
		out[table] = hash
	}
	return out
}
func comicDraftReview(t *testing.T, f *promptFixture, id string, p domain.ComicMethodProposalV1) data.ComicMethodRecordV1 {
	t.Helper()
	ctx := context.Background()
	r := comicCurrent(t, f, id)
	a := comicAction(r, "save")
	a.Origin = "model-candidate"
	a.Draft = &p
	receipt, e := f.s.ComicMethodAction(ctx, f.p, f.project.ID, a)
	if e != nil || receipt.State != "applied" {
		t.Fatal(e, receipt)
	}
	r = comicCurrent(t, f, id)
	a = comicAction(r, "review")
	receipt, e = f.s.ComicMethodAction(ctx, f.p, f.project.ID, a)
	if e != nil || receipt.State != "applied" {
		t.Fatal(e, receipt)
	}
	return comicCurrent(t, f, id)
}
func TestComicMethodPGOriginalRunSingleAdmissionAuthorReviewAdoptionAndReopen(t *testing.T) {
	var calls atomic.Int32
	p := comicProposalFixture()
	f, in := comicFixture(t, comicReply(p), &calls)
	ctx := context.Background()
	before := comicBusinessHashes(t, f)
	preview, e := f.a.Repo.PreviewComicMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	if !reflect.DeepEqual(before, comicBusinessHashes(t, f)) {
		t.Fatal("preview wrote business")
	}
	request := CreateComicMethodInvocationV1{Request: in, ExpectedPreviewDigest: preview.Digest}
	var wg sync.WaitGroup
	replies := make([]ComicMethodAdmissionV1, 2)
	errs := make([]error, 2)
	for i := range replies {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			replies[i], errs[i] = f.a.Repo.CreateComicMethodInvocation(ctx, f.scope, request, f.a.Gateway)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil || replies[i].State != "accepted" {
			t.Fatal(e, replies[i])
		}
	}
	get, e := f.a.Repo.ComicMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(get, replies[0]) || !reflect.DeepEqual(get, replies[1]) {
		t.Fatal("original full receipt mismatch", e)
	}
	if calls.Load() != 0 {
		t.Fatal("admission called provider")
	}
	d := comicCompleteCandidate(t, f, in)
	if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1}); e != nil || calls.Load() != 1 {
		t.Fatal("replay repeated request", e, calls.Load())
	}
	r := comicCurrent(t, f, in.InvocationID)
	if r.Draft != nil || r.ReviewedDigest != "" || r.ReviewedActor != nil {
		t.Fatal("model set author state")
	}
	review := comicAction(r, "review")
	v, e := f.s.ComicMethodAction(ctx, f.p, f.project.ID, review)
	if e == nil && v.State != "rejected" {
		t.Fatal("review without saved draft accepted")
	}
	p.Panels[5].Texts[0].Text = "作者已修改的第六句😀。"
	r = comicDraftReview(t, f, in.InvocationID, p)
	a := comicAction(r, "adopt")
	snapBefore, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := f.s.PreviewComicMethodAdoption(ctx, f.p, f.project.ID, a)
	if e != nil {
		t.Fatal(e)
	}
	snapAfter, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil || !reflect.DeepEqual(snapBefore, snapAfter) {
		t.Fatal("adoption preview wrote", e)
	}
	if len(plan.Comic.Changes) != 16 {
		t.Fatal("wrong complete changes", len(plan.Comic.Changes))
	}
	if _, e = f.s.Execute(ctx, f.p, plan.Comic.Command); e == nil {
		t.Fatal("generic command bypassed method authority")
	}
	receipt, e := f.s.AdoptComicMethod(ctx, f.p, f.project.ID, plan, nil)
	if e != nil || receipt.State != "applied" || receipt.Result == nil {
		t.Fatal(e, receipt)
	}
	replayed, e := f.s.AdoptComicMethod(ctx, f.p, f.project.ID, plan, nil)
	if e != nil || !reflect.DeepEqual(receipt, replayed) {
		t.Fatal("adoption original recovery differs", e)
	}
	comicWire(t, "adoption-preview", plan)
	comicWire(t, "adoption-receipt", receipt)
	snap, e := f.s.SnapshotBranch(ctx, f.p, f.project.ID, f.scope.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	panels := 0
	for _, row := range snap.Entities {
		props, ok, e := domain.ComicPropertiesFrom(row["properties"])
		if e != nil {
			t.Fatal(e)
		}
		if ok && props.Comic.Role == "panel" {
			panels++
			if len(props.Elements) != 1 || props.Elements[0].Type != "text" {
				t.Fatal("synthetic image or lost editable text")
			}
		}
	}
	if panels != 6 || len(snap.Assets) != 0 || len(snap.Takes) != 0 {
		t.Fatal("structure created fake art", panels)
	}
	if _, e = data.ValidateArchiveGraph(snap); e != nil {
		t.Fatal(e)
	}
	imp, e := f.s.ImportProject(ctx, f.p, domain.ID(), strings.Repeat("a", 64), "合成结构源工程重开", snap, map[string]domain.Row{}, json.RawMessage(`{}`))
	if e != nil {
		t.Fatal(e)
	}
	reopened, e := f.s.SnapshotBranch(ctx, f.p, imp.Project.ID, imp.Project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	if e = domain.ValidateComicGraph(reopened.Entities, reopened.Assets, reopened.Takes); e != nil {
		t.Fatal(e)
	}
	comicWire(t, "reopened-snapshot", reopened)
	// Edit the imported document through the existing leased command entry.
	// Compare whole rows of every other entity, including all five other panels.
	target := imp.IDMap[domain.ComicMethodID(in.InvocationID, "panel:p1")]
	var selected domain.Row
	for _, row := range reopened.Entities {
		if domain.String(row, "id") == target {
			selected = row
		}
	}
	if selected == nil {
		t.Fatal("imported first panel missing")
	}
	props, _, e := domain.ComicPropertiesFrom(selected["properties"])
	if e != nil {
		t.Fatal(e)
	}
	props.Elements[0].Text = "重开后只修改第一格的一句😀。"
	edit := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), Type: "entity.update", WorkspaceID: f.p.WorkspaceID, ProjectID: imp.Project.ID, BranchID: imp.Project.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Scope: domain.Scope{EntityIDs: []string{target}}, ExpectedRevisions: map[string]int64{target: int64(domain.Number(selected, "revision"))}, Payload: marshal(domain.Row{"id": target, "properties": props.Row()}), CorrelationID: domain.ID()}
	needs, e := f.s.RequiredEditLeases(ctx, f.p, edit)
	if e != nil {
		t.Fatal(e)
	}
	client, secret, token := domain.ID(), data.Hash(domain.ID()), data.Hash(domain.ID())
	if _, e = f.s.HeartbeatPresence(ctx, f.p, imp.Project.ID, client, domain.PresenceHeartbeat{ClientToken: secret, BranchID: imp.Project.BranchID, Sequence: 1, State: domain.PresenceState{Surface: "canvas", Activity: "viewing", Selection: []string{}}}); e != nil {
		t.Fatal(e)
	}
	for _, need := range needs.Required {
		lease, e := f.s.EditLease(ctx, f.p, imp.Project.ID, need.ResourceKind, need.ResourceID)
		if e != nil {
			t.Fatal(e)
		}
		got, e := f.s.ApplyLeaseAction(ctx, f.p, imp.Project.ID, need.ResourceKind, need.ResourceID, domain.LeaseAction{OperationID: domain.ID(), Action: "acquire", ClientID: client, ClientToken: secret, Token: token, ExpectedGeneration: lease.Generation})
		if e != nil || got.Proof == nil {
			t.Fatal(e, got)
		}
		edit.EditLeases = append(edit.EditLeases, *got.Proof)
	}
	if _, e = f.s.Execute(ctx, f.p, edit); e != nil {
		t.Fatal(e)
	}
	changed, e := f.s.SnapshotBranch(ctx, f.p, imp.Project.ID, imp.Project.BranchID)
	if e != nil {
		t.Fatal(e)
	}
	for _, original := range reopened.Entities {
		if domain.String(original, "id") == target {
			continue
		}
		found := false
		for _, row := range changed.Entities {
			if row["id"] == original["id"] {
				found = true
				if !reflect.DeepEqual(row, original) {
					t.Fatal("reopened edit changed another entity", row["id"])
				}
			}
		}
		if !found {
			t.Fatal("reopened edit removed another entity")
		}
	}
	if _, e = data.ValidateArchiveGraph(changed); e != nil {
		t.Fatal("edited source re-export invalid", e)
	}
	comicWire(t, "reopened-one-panel-edit", changed)
	n, e := f.a.Repo.methodHistoricalRuns(ctx, f.scope, "orafo.comic-structure")
	if e != nil || n != 1 {
		t.Fatal("child doubled history", e, n)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || !tick.Done {
		t.Fatal("adopted parent not closed", e, tick)
	}
}
func TestComicMethodPGDraftCASReviewInvalidationAndGraphPreviewRejection(t *testing.T) {
	var calls atomic.Int32
	p := comicProposalFixture()
	f, in := comicFixture(t, comicReply(p), &calls)
	ctx := context.Background()
	comicAdmit(t, f, in)
	comicCompleteCandidate(t, f, in)
	r := comicDraftReview(t, f, in.InvocationID, p)
	adopt := comicAction(r, "adopt")
	oldPlan, e := f.s.PreviewComicMethodAdoption(ctx, f.p, f.project.ID, adopt)
	if e != nil {
		t.Fatal(e)
	}
	a := comicAction(r, "save")
	a.Origin = "model-candidate"
	p.Panels[0].Texts[0].Text = "改稿使旧核对过期。"
	a.Draft = &p
	v, e := f.s.ComicMethodAction(ctx, f.p, f.project.ID, a)
	if e != nil || v.State != "applied" {
		t.Fatal(e, v)
	}
	r = comicCurrent(t, f, in.InvocationID)
	if r.ReviewedDigest != "" || r.ReviewedActor != nil {
		t.Fatal("edit inherited author review")
	}
	stale, e := f.s.AdoptComicMethod(ctx, f.p, f.project.ID, oldPlan, nil)
	if e != nil || stale.State != "rejected" || stale.Code != "comic_draft_changed" {
		t.Fatal("stale draft not durable rejected", e, stale)
	}
	get, e := f.s.ComicMethodReceipt(ctx, f.p, f.project.ID, in.BranchID, in.InvocationID, adopt.MessageID)
	if e != nil || !reflect.DeepEqual(stale, get) {
		t.Fatal("stale receipt not recoverable", e)
	}
	a = comicAction(r, "adopt")
	if _, e = f.s.PreviewComicMethodAdoption(ctx, f.p, f.project.ID, a); e == nil {
		t.Fatal("unreviewed changed draft adopted")
	}
	a = comicAction(r, "review")
	if _, e = f.s.ComicMethodAction(ctx, f.p, f.project.ID, a); e != nil {
		t.Fatal(e)
	}
	r = comicCurrent(t, f, in.InvocationID)
	a = comicAction(r, "adopt")
	plan, e := f.s.PreviewComicMethodAdoption(ctx, f.p, f.project.ID, a)
	if e != nil {
		t.Fatal(e)
	}
	_, e = f.s.Execute(ctx, f.p, domain.Command{CommandID: domain.ID(), Type: "entity.create", SchemaVersion: 1, WorkspaceID: f.p.WorkspaceID, ProjectID: f.project.ID, BranchID: f.scope.BranchID, Actor: domain.Actor{Kind: "user", ID: f.p.UserID}, Payload: marshal(domain.Row{"id": domain.ID(), "type": "note", "title": "另一个并发对象", "content": "不改变故事的画布变动"}), CorrelationID: domain.ID()})
	if e != nil {
		t.Fatal(e)
	}
	v, e = f.s.AdoptComicMethod(ctx, f.p, f.project.ID, plan, nil)
	if e != nil || v.State != "rejected" {
		t.Fatal("graph change failed to reject", e, v)
	}
	comicWire(t, "graph-stale-rejection", v)
	if calls.Load() != 1 {
		t.Fatal("author operations called provider")
	}
}
func TestComicMethodPGUnknownRunNoRedoAndBudgetRetained(t *testing.T) {
	var calls atomic.Int32
	f, in := comicFixture(t, comicReply(comicProposalFixture()), &calls)
	ctx := context.Background()
	preview := comicAdmit(t, f, in)
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	run, e := f.a.Repo.Transition(ctx, preview.RunID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	attempt := Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Status: "dispatching", Render: preview.Render, MethodConfigurationID: preview.Selection.ConfigurationID, Request: gateway.Request{OperationID: run.ID + "-step-0001", Modality: "text", Messages: preview.Render.Messages, Tools: comicMethodTools(), Count: 1, MaxOutputTokens: 2048}}
	owned, e := f.a.Repo.PrepareAttempt(ctx, run, attempt)
	if e != nil || !owned {
		t.Fatal(e, owned)
	}
	attempt.Status = "unknown_outcome"
	attempt.Error = &gateway.Error{Code: "SYNTHETIC_LOST_RESPONSE", Message: "合成失答", Certainty: "unknown_outcome"}
	if e = f.a.Repo.Settle(ctx, attempt); e != nil {
		t.Fatal(e)
	}
	out, e := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || out.Outcome != "unknown_outcome" || calls.Load() != 0 {
		t.Fatal("unknown auto resent", e, out, calls.Load())
	}
	r := comicCurrent(t, f, in.InvocationID)
	a := comicAction(r, "save")
	p := comicProposalFixture()
	a.Draft = &p
	a.Origin = "manual-after-failed"
	v, e := f.s.ComicMethodAction(ctx, f.p, f.project.ID, a)
	if e != nil || v.State != "rejected" {
		t.Fatal("unknown relabelled failure", e, v)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal("unknown parent redispatched", e, tick)
	}
	var count int
	var status string
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*),max(status) FROM runtime_budget WHERE run_id=$1`, run.ID).Scan(&count, &status); e != nil || count != 1 || status == "released" {
		t.Fatal("unknown reservation refunded", e, count, status)
	}
	if e = f.a.Repo.Create(ctx, run); e == nil {
		t.Fatal("generic runtime recreated comic Run")
	}
}
func TestComicMethodPGBadToolRejectedAndSourceOrPermissionStopsDispatch(t *testing.T) {
	for _, name := range []string{"plain-text", "fake-approval", "five-panels"} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			reply := func(t *testing.T, w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if name == "plain-text" {
					w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"no actual tool"}}],"usage":{"prompt_tokens":1,"completion_tokens":1}}`))
					return
				}
				p := comicProposalFixture()
				if name == "five-panels" {
					p.Panels = p.Panels[:5]
				}
				args := string(marshal(p))
				if name == "fake-approval" {
					args = strings.Replace(args, `"schemaVersion":1`, `"schemaVersion":1,"humanReviewed":true`, 1)
				}
				call := gateway.ToolCall{ID: "bad-comic-call", Type: "function"}
				call.Function.Name = comicMethodTool
				call.Function.Arguments = args
				_ = json.NewEncoder(w).Encode(domain.Row{"choices": []any{domain.Row{"message": domain.Row{"role": "assistant", "tool_calls": []gateway.ToolCall{call}}}}, "usage": domain.Row{"prompt_tokens": 1, "completion_tokens": 1}})
			}
			f, in := comicFixture(t, reply, &calls)
			ctx := context.Background()
			p := comicAdmit(t, f, in)
			if _, e := f.a.Repo.Transition(ctx, p.RunID, Running, ""); e != nil {
				t.Fatal(e)
			}
			out, e := f.a.ExecuteStep(ctx, StepInput{RunID: p.RunID, Step: 1})
			if e != nil || out.Outcome != "failed" || calls.Load() != 1 {
				t.Fatal("bad output not failed", e, out)
			}
			var candidate []byte
			if e = f.s.Pool.QueryRow(ctx, `SELECT candidate FROM comic_method_invocations WHERE invocation_id=$1`, in.InvocationID).Scan(&candidate); e != nil || len(candidate) != 0 {
				t.Fatal("invalid candidate persisted", e)
			}
			old, e := f.a.Repo.Attempt(ctx, p.RunID+"-step-0001")
			if e != nil || old.Status != "failed" {
				t.Fatal(e)
			}
			comicWire(t, "invalid-original-attempt", old)
		})
	}
	for _, name := range []string{"source", "viewer", "wrong-branch", "method-disabled"} {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			f, in := comicFixture(t, comicReply(comicProposalFixture()), &calls)
			ctx := context.Background()
			p := comicAdmit(t, f, in)
			switch name {
			case "source":
				_, _ = f.s.Pool.Exec(ctx, `UPDATE creative_entities SET content='已改原件',revision=revision+1 WHERE id=$1`, in.Input.Source.EntityID)
			case "viewer":
				_, _ = f.s.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.p.UserID)
			case "wrong-branch":
				scope := f.scope
				scope.BranchID = domain.ID()
				if _, e := f.a.Repo.ComicMethodAdmission(ctx, scope, in.InvocationID); e == nil {
					t.Fatal("foreign branch original receipt exposed")
				}
				return
			case "method-disabled":
				_, _ = f.s.Pool.Exec(ctx, `UPDATE runtime_skill_installs SET status='disabled',revision=revision+1 WHERE id=$1`, in.MethodSelection.InstallID)
			}
			run, e := f.a.Repo.Get(ctx, p.RunID)
			if e != nil {
				t.Fatal(e)
			}
			tx, e := f.s.Pool.Begin(ctx)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback(ctx)
			if e = lockComicMethodAttempt(ctx, tx, run); e == nil {
				t.Fatal("stale authority allowed dispatch")
			}
			tx.Rollback(ctx)
			if name == "source" {
				original, e := f.a.Repo.ComicMethodAdmission(ctx, f.scope, in.InvocationID)
				if e != nil || original.State != "accepted" {
					t.Fatal("changed source erased original admission", e)
				}
				r := comicCurrent(t, f, in.InvocationID)
				changedSave := comicAction(r, "save")
				proposal := comicProposalFixture()
				changedSave.Origin = "model-candidate"
				changedSave.Draft = &proposal
				rejected, e := f.s.ComicMethodAction(ctx, f.p, f.project.ID, changedSave)
				if e != nil || rejected.State != "rejected" || rejected.Code != "comic_source_changed" {
					t.Fatal("source changed action not durably rejected", e, rejected)
				}
				originalReject, e := f.s.ComicMethodReceipt(ctx, f.p, f.project.ID, in.BranchID, in.InvocationID, changedSave.MessageID)
				if e != nil || !reflect.DeepEqual(rejected, originalReject) {
					t.Fatal("source changed original reject erased", e)
				}
				stop := comicAction(r, "cancel")
				v, e := f.s.ComicMethodAction(ctx, f.p, f.project.ID, stop)
				if e != nil || v.State != "applied" {
					t.Fatal("changed source blocked stopping original work", e, v)
				}
				get, e := f.s.ComicMethodReceipt(ctx, f.p, f.project.ID, in.BranchID, in.InvocationID, stop.MessageID)
				if e != nil || !reflect.DeepEqual(v, get) {
					t.Fatal("changed source erased original stop receipt", e)
				}
			}
			if calls.Load() != 0 {
				t.Fatal("blocked admission called provider")
			}
		})
	}
}

func TestComicMethodPGSpoolOriginalCandidateNoSecondPOST(t *testing.T) {
	var calls atomic.Int32
	f, in := comicFixture(t, comicReply(comicProposalFixture()), &calls)
	ctx := context.Background()
	comicAdmit(t, f, in)
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal(e, tick)
	}
	d := tick.Dispatch[0]
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Running}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.Pool.Exec(ctx, `CREATE FUNCTION comic_test_candidate_failure() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.candidate IS NOT NULL AND OLD.candidate IS NULL THEN RAISE EXCEPTION 'synthetic comic candidate database interruption'; END IF; RETURN NEW; END $$; CREATE TRIGGER comic_test_candidate_failure BEFORE UPDATE ON comic_method_invocations FOR EACH ROW EXECUTE FUNCTION comic_test_candidate_failure()`); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1}); e == nil {
		t.Fatal("injected database fault failed to interrupt")
	}
	old, e := f.a.Repo.Attempt(ctx, d.RunID+"-step-0001")
	if e != nil || old.Status != "dispatching" {
		t.Fatal(e, old.Status)
	}
	raw, e := os.ReadFile(f.a.spoolPath(old.OperationID))
	if e != nil {
		t.Fatal("original actual loopback response lost", e)
	}
	if _, e = f.s.Pool.Exec(ctx, `DROP TRIGGER comic_test_candidate_failure ON comic_method_invocations`); e != nil {
		t.Fatal(e)
	}
	out, e := f.a.ExecuteStep(ctx, StepInput{RunID: d.RunID, Step: 1})
	if e != nil || out.Outcome != "completed" || out.Result.Outcome != "comic_structure_candidate" {
		t.Fatal("original spool recovery failed", e, out)
	}
	if _, e = f.a.SetState(ctx, StateChange{RunID: d.RunID, State: Succeeded}); e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.ProductionFinish(ctx, d); e != nil {
		t.Fatal(e)
	}
	r := comicCurrent(t, f, in.InvocationID)
	if len(r.Candidate) == 0 || r.Draft != nil || r.ReviewedDigest != "" || calls.Load() != 1 {
		t.Fatal("spool recovered as approval or sent again", r, calls.Load())
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_budget WHERE run_id=$1`, d.RunID).Scan(&n); e != nil || n != 1 {
		t.Fatal("spool charged twice", e, n)
	}
	comicWire(t, "original-response-spool", json.RawMessage(raw))
	comicWire(t, "recovered-candidate-state", r)
}

func TestComicMethodPGOriginalControlsDeadlineAndNoRedispatch(t *testing.T) {
	var calls atomic.Int32
	f, in := comicFixture(t, comicReply(comicProposalFixture()), &calls)
	ctx := context.Background()
	comicAdmit(t, f, in)
	r := comicCurrent(t, f, in.InvocationID)
	pause := comicAction(r, "pause")
	v, e := f.s.ComicMethodAction(ctx, f.p, f.project.ID, pause)
	if e != nil || v.State != "applied" {
		t.Fatal(e, v)
	}
	get, e := f.s.ComicMethodReceipt(ctx, f.p, f.project.ID, in.BranchID, in.InvocationID, pause.MessageID)
	if e != nil || !reflect.DeepEqual(v, get) {
		t.Fatal("original pause recovery", e)
	}
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 {
		t.Fatal("paused dispatched", e, tick)
	}
	r = comicCurrent(t, f, in.InvocationID)
	resume := comicAction(r, "resume")
	v, e = f.s.ComicMethodAction(ctx, f.p, f.project.ID, resume)
	if e != nil || v.State != "applied" {
		t.Fatal(e, v)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 1 {
		t.Fatal("resume changed original Run", e, tick)
	}
	if _, e = f.s.Pool.Exec(ctx, `UPDATE comic_method_invocations SET created_at=now()-interval '2 days' WHERE invocation_id=$1`, in.InvocationID); e != nil {
		t.Fatal(e)
	}
	r = comicCurrent(t, f, in.InvocationID)
	if !r.DeadlineReached {
		t.Fatal("pause extended deadline")
	}
	pause = comicAction(r, "pause")
	v, e = f.s.ComicMethodAction(ctx, f.p, f.project.ID, pause)
	if e != nil || v.State != "applied" {
		t.Fatal("expired stop forbidden", e, v)
	}
	r = comicCurrent(t, f, in.InvocationID)
	resume = comicAction(r, "resume")
	v, e = f.s.ComicMethodAction(ctx, f.p, f.project.ID, resume)
	if e != nil || v.State != "rejected" || v.Code != "comic_method_expired" {
		t.Fatal("expired resumed", e, v)
	}
	r = comicCurrent(t, f, in.InvocationID)
	cancel := comicAction(r, "cancel")
	v, e = f.s.ComicMethodAction(ctx, f.p, f.project.ID, cancel)
	if e != nil || v.State != "applied" {
		t.Fatal("expired cancel forbidden", e, v)
	}
	tick, e = f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || !tick.Done || len(tick.Dispatch) != 0 || calls.Load() != 0 {
		t.Fatal("cancel dispatched or lost original", e, tick, calls.Load())
	}
	comicWire(t, "deadline-preserving-control", v)
}

func TestComicMethodPGConcurrentAdoptionDifferentMessagesCannotBorrowSuccess(t *testing.T) {
	var calls atomic.Int32
	p := comicProposalFixture()
	f, in := comicFixture(t, comicReply(p), &calls)
	ctx := context.Background()
	comicAdmit(t, f, in)
	comicCompleteCandidate(t, f, in)
	r := comicDraftReview(t, f, in.InvocationID, p)
	plans := make([]data.ComicMethodAdoptionPlanV1, 2)
	for i := range plans {
		a := comicAction(r, "adopt")
		v, e := f.s.PreviewComicMethodAdoption(ctx, f.p, f.project.ID, a)
		if e != nil {
			t.Fatal(e)
		}
		plans[i] = v
	}
	var wg sync.WaitGroup
	results := make([]data.ComicMethodReceiptV1, 2)
	errs := make([]error, 2)
	for i := range plans {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = f.s.AdoptComicMethod(ctx, f.p, f.project.ID, plans[i], nil)
		}(i)
	}
	wg.Wait()
	applied, blocked := 0, 0
	for i := range plans {
		if errs[i] == nil && results[i].State == "applied" {
			applied++
			get, e := f.s.ComicMethodReceipt(ctx, f.p, f.project.ID, in.BranchID, in.InvocationID, plans[i].Action.MessageID)
			if e != nil || !reflect.DeepEqual(results[i], get) {
				t.Fatal("winner receipt unrecoverable", e)
			}
		} else if errs[i] != nil && strings.Contains(errs[i].Error(), "本次结构已") {
			blocked++
		} else {
			t.Fatal("competing message borrowed result or ambiguity", errs[i], results[i])
		}
	}
	var n int
	if e := f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, r.CommandID).Scan(&n); e != nil || n != 1 || applied != 1 || blocked != 1 || calls.Load() != 1 {
		t.Fatal("adoption duplicated", e, n, applied, blocked, calls.Load())
	}
	comicWire(t, "concurrent-adoption-results", results)
}

func TestComicMethodPGCustomVersionRevocationStopsAdoptionPreservesOriginalDraft(t *testing.T) {
	var calls atomic.Int32
	p := comicProposalFixture()
	f, in := comicFixture(t, comicReply(p), &calls)
	ctx := context.Background()
	skill := builtinComicStructureV1()
	skill.ID = "project.synthetic-comic-structure"
	saved, e := f.a.Repo.SaveSkill(ctx, f.scope.WorkspaceID, f.scope.ProjectID, f.scope.ActorID, skill, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	installed := methodEnabled(t, f, saved)
	in.SkillRef = methodRef(saved)
	in.MethodSelection = MethodSelection{InstallID: installed.InstallID, ExpectedRevision: installed.Revision, DependencyLockID: installed.DependencyLockID}
	comicAdmit(t, f, in)
	comicCompleteCandidate(t, f, in)
	r := comicDraftReview(t, f, in.InvocationID, p)
	if e = f.a.Repo.UpdateSkillStatus(ctx, f.scope, saved.ID, saved.Version, "revoked"); e != nil {
		t.Fatal(e)
	}
	if _, e = f.s.PreviewComicMethodAdoption(ctx, f.p, f.project.ID, comicAction(r, "adopt")); e == nil {
		t.Fatal("revoked custom version adopted")
	}
	current := comicCurrent(t, f, in.InvocationID)
	if current.DraftDigest != r.DraftDigest || current.ReviewedDigest != r.ReviewedDigest || current.AdoptedResult != nil || calls.Load() != 1 {
		t.Fatal("version revocation destroyed original work", current)
	}
	comicWire(t, "revoked-version-retained-author-draft", current)
}

func TestComicMethodPGChangedProviderConfigurationNeverSwitchesOrDispatches(t *testing.T) {
	var calls atomic.Int32
	f, in := comicFixture(t, comicReply(comicProposalFixture()), &calls)
	ctx := context.Background()
	p := comicAdmit(t, f, in)
	f.a.Gateway.Text.Model = "changed-synthetic-model"
	tick, e := f.a.ProductionReconcile(ctx, ProductionTickInput{PlanID: in.InvocationID})
	if e != nil || len(tick.Dispatch) != 0 || calls.Load() != 0 {
		t.Fatal("configuration change switched or dispatched", e, tick, calls.Load())
	}
	run, e := f.a.Repo.Get(ctx, p.RunID)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.a.checkComicMethodConfiguration(run); e == nil {
		t.Fatal("changed actual configuration accepted")
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, p.RunID).Scan(&n); e != nil || n != 0 {
		t.Fatal("configuration change reserved request", e, n)
	}
	original, e := f.a.Repo.ComicMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || original.State != "accepted" || original.Preview.Selection.ConfigurationID != p.Selection.ConfigurationID {
		t.Fatal("configuration change replaced original receipt", e)
	}
}

func TestComicMethodPGDurableAdmissionRejectReservesOriginalIdentity(t *testing.T) {
	var calls atomic.Int32
	f, in := comicFixture(t, comicReply(comicProposalFixture()), &calls)
	ctx := context.Background()
	p, e := f.a.Repo.PreviewComicMethodInvocation(ctx, f.scope, in, f.a.Gateway)
	if e != nil {
		t.Fatal(e)
	}
	in.Input.Goal += " 改变预览之后的目标。"
	request := CreateComicMethodInvocationV1{Request: in, ExpectedPreviewDigest: p.Digest}
	v, e := f.a.Repo.CreateComicMethodInvocation(ctx, f.scope, request, f.a.Gateway)
	if e != nil || v.State != "rejected" {
		t.Fatal("changed preview not durably rejected", e, v)
	}
	get, e := f.a.Repo.ComicMethodAdmission(ctx, f.scope, in.InvocationID)
	if e != nil || !reflect.DeepEqual(v, get) {
		t.Fatal("original reject GET changed", e)
	}
	replay, e := f.a.Repo.CreateComicMethodInvocation(ctx, f.scope, request, f.a.Gateway)
	if e != nil || !reflect.DeepEqual(v, replay) {
		t.Fatal("original explicit reject recovery changed", e)
	}
	budget := Budget{MaxSteps: 1, MaxImages: 1, MaxOutputTokens: 1024, MaxDurationSeconds: 60}
	spec := ProductionSpec{Goal: "cannot reuse rejected comic identity", MaxConcurrent: 1, Budget: budget, Tasks: []ProductionTaskSpec{{LocalID: "one", Goal: "text", TargetObjectID: domain.ID(), RoleID: "media_producer", RoleRevision: 1, Recipe: "provider.image", Budget: budget}}}
	if _, e = f.a.Repo.CreateProduction(ctx, in.InvocationID, f.scope, spec); e == nil {
		t.Fatal("generic Production reused rejected comic identity")
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE id=$1 OR id=$2`, p.RunID, p.ParentRunID).Scan(&n); e != nil || n != 0 || calls.Load() != 0 {
		t.Fatal("rejected admission dispatched", e, n, calls.Load())
	}
	comicWire(t, "admission", v)
}
