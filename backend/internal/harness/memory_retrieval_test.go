package harness

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"net/http/httptest"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func memoryTestContext(branch string, ids ...string) *MemoryContextV1 {
	return &MemoryContextV1{SchemaVersion: 1, BranchID: &branch, EntityIDs: ids, Role: "preference", SourcePins: []MemorySourcePinV1{}, Overrides: []string{}}
}
func memoryTestCreate(t *testing.T, r *Repository, scope Scope, predicate, value string, c *MemoryContextV1) MemoryEntry {
	t.Helper()
	kind := "preference"
	if c != nil && memoryMandatory(c.Role) {
		kind = "reference"
	}
	m, e := r.CreateMemory(context.Background(), MemoryEntry{ID: uuid.NewString(), WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, ActorID: scope.ActorID, Kind: kind, Predicate: predicate, Value: value, Source: "explicit author preference", Status: "confirmed", Context: c})
	if e != nil {
		t.Fatal(e)
	}
	return m
}
func memoryTestRetrieve(t *testing.T, r *Repository, scope Scope, q MemoryRetrievalRequestV1) MemoryRetrievalV1 {
	t.Helper()
	v, e := r.RetrieveMemories(context.Background(), scope, q)
	if e != nil {
		t.Fatal(e)
	}
	if v.Digest != retrievalDigest(v) {
		t.Fatal("digest not exact")
	}
	return v
}
func TestMemoryRetrievalScopedOverridesAndOldPreference(t *testing.T) {
	a, s, p, pr, create := productionFixture(t)
	ctx := context.Background()
	u1, u2 := create("same name A"), create("same name B")
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, ActorID: p.UserID, ObjectIDs: []string{u1}}
	base := memoryTestCreate(t, a.Repo, scope, "tone", "quiet", nil)
	localCtx := memoryTestContext(pr.BranchID, u1)
	localCtx.Overrides = []string{base.ID}
	local := memoryTestCreate(t, a.Repo, scope, "tone", "warm", localCtx)
	other := memoryTestCreate(t, a.Repo, scope, "tone", "LOUD PRIVATE OTHER", memoryTestContext(pr.BranchID, u2))
	for i := 0; i < 105; i++ {
		memoryTestCreate(t, a.Repo, scope, "unrelated", uuid.NewString(), nil)
	}
	q := defaultMemoryQuery(scope, "scoped", "write candidate")
	out := memoryTestRetrieve(t, a.Repo, scope, q)
	if out.State != "ready" || len(out.Selected) != 1 || out.Selected[0].ID != local.ID {
		t.Fatalf("bad selection %+v", out)
	}
	if strings.Contains(string(marshal(out)), other.ID) || strings.Contains(string(marshal(out)), other.Value) {
		t.Fatal("other entity leaked")
	}
	if out.FilteredCounts["OUTSIDE_BRANCH_OR_ENTITY"] != 1 {
		t.Fatal(out.FilteredCounts)
	}
	found := false
	for _, d := range out.Decisions {
		if d.MemoryID == base.ID {
			found = d.Code == "EXPLICIT_LOCAL_OVERRIDE"
		}
	}
	if !found {
		t.Fatal("override not explained")
	}
	var value, status string
	if e := s.Pool.QueryRow(ctx, `SELECT value,status FROM runtime_memories WHERE id=$1`, base.ID).Scan(&value, &status); e != nil || value != "quiet" || status != "confirmed" {
		t.Fatal("override mutated broad preference", e)
	}
	scope.ObjectIDs = []string{u2}
	q = defaultMemoryQuery(scope, "other", "tone")
	out = memoryTestRetrieve(t, a.Repo, scope, q)
	if out.State != "blocked" || !memoryContains(out.BlockingCodes, "FACT_CONFLICT") {
		t.Fatal("same-subject conflict absent")
	}
	scope.ObjectIDs = []string{}
	out = memoryTestRetrieve(t, a.Repo, scope, defaultMemoryQuery(scope, "old", "write"))
	if len(out.Selected) != 1 || out.Selected[0].ID != base.ID {
		t.Fatal("older than latest100 lost")
	}
}
func TestMemoryRetrievalFixedFactCannotFabricateAndSourceFence(t *testing.T) {
	a, s, p, pr, create := productionFixture(t)
	ctx := context.Background()
	entity := create("character")
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, ActorID: p.UserID, ObjectIDs: []string{entity}}
	var bid string
	var raw []byte
	var rev int64
	if e := s.Pool.QueryRow(ctx, `SELECT id::text,revision,document FROM briefs WHERE project_id=$1`, pr.ID).Scan(&bid, &rev, &raw); e != nil {
		t.Fatal(e)
	}
	var doc domain.BriefDocument
	_ = json.Unmarshal(raw, &doc)
	doc.SchemaVersion = 1
	fid := uuid.NewString()
	doc.Facts = append(doc.Facts, domain.BriefFact{ID: fid, SubjectEntityID: entity, Field: "eye-color", Value: "brown", Kind: "setting", Status: "confirmed", ConfirmedBy: p.UserID, Source: domain.BriefSource{Kind: "user", Label: "explicit author"}})
	if _, e := s.Pool.Exec(ctx, `UPDATE briefs SET document=$2 WHERE id=$1`, bid, marshal(doc)); e != nil {
		t.Fatal(e)
	}
	resolved, e := a.Repo.ResolveMemorySource(ctx, scope, MemorySourceRequestV1{ProjectID: pr.ID, BranchID: pr.BranchID, EntityIDs: scope.ObjectIDs, Pin: MemorySourcePinV1{Kind: "brief-fact", ID: bid, Revision: rev, PartID: fid}})
	if e != nil {
		t.Fatal(e)
	}
	c := memoryTestContext(pr.BranchID, entity)
	c.Role = "fact-index"
	c.SourcePins = []MemorySourcePinV1{resolved.Pin}
	fake := MemoryEntry{ID: uuid.NewString(), WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, ActorID: p.UserID, Kind: "reference", Predicate: "eyes", Value: "blue", Status: "confirmed", Context: c}
	if _, e = a.Repo.CreateMemory(ctx, fake); e == nil {
		t.Fatal("forged value accepted")
	}
	m := memoryTestCreate(t, a.Repo, scope, "eyes", "", c)
	if m.Value != "brown" {
		t.Fatal(m)
	}
	q := defaultMemoryQuery(scope, "fact", "unrelated search")
	out := memoryTestRetrieve(t, a.Repo, scope, q)
	if len(out.Selected) != 1 || out.Selected[0].ID != m.ID {
		t.Fatal("required fact omitted")
	}
	pin := MemoryRetrievalPinV1{out.ID, out.Digest}
	if _, e = a.Repo.ValidateMemoryRetrieval(ctx, scope, pin); e != nil {
		t.Fatal(e)
	}
	if e = a.Repo.UpdateMemory(ctx, p.WorkspaceID, pr.ID, p.UserID, m.ID, 1, "confirmed", "blue"); e == nil {
		t.Fatal("fact update bypass")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE briefs SET revision=revision+1 WHERE id=$1`, bid); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.ValidateMemoryRetrieval(ctx, scope, pin); e == nil {
		t.Fatal("stale fixed source accepted")
	}
	q.ID = uuid.NewString()
	out = memoryTestRetrieve(t, a.Repo, scope, q)
	if out.State != "blocked" {
		t.Fatal("unavailable source silently omitted")
	}
}
func TestMemoryRetrievalConcurrentIdentityForgetAndRevokedAccess(t *testing.T) {
	a, s, p, pr, create := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, ActorID: p.UserID, ObjectIDs: []string{create("target")}}
	m := memoryTestCreate(t, a.Repo, scope, "tone", "erase-me-secret", nil)
	q := defaultMemoryQuery(scope, "same", "tone")
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := a.Repo.RetrieveMemories(ctx, scope, q); errs <- e }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var n int
	if e := s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_memory_retrievals WHERE id=$1`, q.ID).Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	changed := q
	changed.Query = "different"
	if _, e := a.Repo.RetrieveMemories(ctx, scope, changed); e == nil {
		t.Fatal("sameID different request accepted")
	}
	out := memoryTestRetrieve(t, a.Repo, scope, q)
	if e := a.Repo.UpdateMemory(ctx, p.WorkspaceID, pr.ID, p.UserID, m.ID, 1, "deleted", ""); e != nil {
		t.Fatal(e)
	}
	gone, e := a.Repo.MemoryRetrieval(ctx, scope, q.ID)
	if e != nil || !gone.PayloadDeleted || strings.Contains(string(marshal(gone)), "erase-me-secret") {
		t.Fatal("forget leakage", gone, e)
	}
	if _, e = a.Repo.ValidateMemoryRetrieval(ctx, scope, MemoryRetrievalPinV1{out.ID, out.Digest}); e == nil {
		t.Fatal("forgotten pin valid")
	}
	if _, e = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = a.Repo.MemoryRetrieval(ctx, scope, q.ID); e == nil {
		t.Fatal("revoked identity read")
	}
}
func TestMemoryRetrievalSetFenceCandidateAndExpired(t *testing.T) {
	a, _, p, pr, create := productionFixture(t)
	ctx := context.Background()
	u1, u2 := create("one"), create("two")
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, ActorID: p.UserID, ObjectIDs: []string{u1}}
	memoryTestCreate(t, a.Repo, scope, "tone", "quiet", nil)
	out := memoryTestRetrieve(t, a.Repo, scope, defaultMemoryQuery(scope, "set", "tone"))
	pin := MemoryRetrievalPinV1{out.ID, out.Digest}
	other := memoryTestCreate(t, a.Repo, scope, "style", "other", memoryTestContext(pr.BranchID, u2))
	if _, e := a.Repo.ValidateMemoryRetrieval(ctx, scope, pin); e != nil {
		t.Fatal("unrelated object invalidated", e)
	}
	if e := a.Repo.UpdateMemory(ctx, p.WorkspaceID, pr.ID, p.UserID, other.ID, 1, "disabled", ""); e != nil {
		t.Fatal(e)
	}
	memoryTestCreate(t, a.Repo, scope, "style", "local", memoryTestContext(pr.BranchID, u1))
	if _, e := a.Repo.ValidateMemoryRetrieval(ctx, scope, pin); e == nil {
		t.Fatal("new current constraint not fenced")
	}
	c := memoryTestContext(pr.BranchID, u1)
	expiry := time.Now().Add(100 * time.Millisecond)
	c.ValidUntil = &expiry
	memoryTestCreate(t, a.Repo, scope, "audience", "expiring", c)
	time.Sleep(120 * time.Millisecond)
	out = memoryTestRetrieve(t, a.Repo, scope, defaultMemoryQuery(scope, "expired", "audience"))
	if out.FilteredCounts["EXPIRED"] != 1 {
		t.Fatal(out.FilteredCounts)
	}
}

func memoryTestWire(t *testing.T, name string, v any) {
	t.Helper()
	if dir := os.Getenv("ORAFO_MEMORY_WIRE_DIR"); dir != "" {
		if e := os.MkdirAll(dir, 0700); e != nil {
			t.Fatal(e)
		}
		raw, e := json.MarshalIndent(v, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name+".json"), append(raw, '\n'), 0600); e != nil {
			t.Fatal(e)
		}
	}
}
func TestMemoryRetrievalStoryContextAndBranchDoNotInferChronology(t *testing.T) {
	a, s, p, pr, create := productionFixture(t)
	ctx := context.Background()
	id := create("story")
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, ActorID: p.UserID, ObjectIDs: []string{id}}
	docID, sceneA, sceneB := uuid.NewString(), uuid.NewString(), uuid.NewString()
	doc := domain.ScriptDocument{SchemaVersion: 1, Scenes: []domain.ScriptScene{{ID: sceneA, Number: "99"}, {ID: sceneB, Number: "1"}}}
	if _, e := s.Pool.Exec(ctx, `INSERT INTO script_documents(id,workspace_id,project_id,branch_id,entity_id,document,original_document) VALUES($1,$2,$3,$4,$5,$6,$6)`, docID, p.WorkspaceID, pr.ID, pr.BranchID, id, marshal(doc)); e != nil {
		t.Fatal(e)
	}
	cA := memoryTestContext(pr.BranchID, id)
	cA.StoryScope = &MemoryStoryScopeV1{docID, 1, []string{sceneA}}
	before := memoryTestCreate(t, a.Repo, scope, "tone", "before relationship changed", cA)
	cB := memoryTestContext(pr.BranchID, id)
	cB.StoryScope = &MemoryStoryScopeV1{docID, 1, []string{sceneB}}
	after := memoryTestCreate(t, a.Repo, scope, "tone", "after relationship changed", cB)
	q := defaultMemoryQuery(scope, "scene-none", "tone")
	out := memoryTestRetrieve(t, a.Repo, scope, q)
	if len(out.Selected) != 0 || out.FilteredCounts["STORY_POINT_REQUIRED"] != 2 {
		t.Fatal("inferred a story time", out)
	}
	q.ID = uuid.NewString()
	q.StoryPoint = &MemoryStoryPointV1{docID, 1, sceneB}
	out = memoryTestRetrieve(t, a.Repo, scope, q)
	if len(out.Selected) != 1 || out.Selected[0].ID != after.ID || strings.Contains(string(marshal(out)), before.ID) {
		t.Fatal("scene ordering guessed", out)
	}
	memoryTestWire(t, "scene-selected", out)
	otherBranch := uuid.NewString()
	if _, e := s.Pool.Exec(ctx, `INSERT INTO branches(id,workspace_id,project_id,name,board_id,timeline_id) VALUES($1,$2,$3,'other',$4,$5)`, otherBranch, p.WorkspaceID, pr.ID, uuid.NewString(), uuid.NewString()); e != nil {
		t.Fatal(e)
	}
	cOther := memoryTestContext(otherBranch)
	cOther.EntityIDs = []string{}
	other := memoryTestCreate(t, a.Repo, scope, "tone", "PRIVATE other branch", cOther)
	q.ID = uuid.NewString()
	out = memoryTestRetrieve(t, a.Repo, scope, q)
	if strings.Contains(string(marshal(out)), other.ID) || strings.Contains(string(marshal(out)), other.Value) {
		t.Fatal("other branch content copied")
	}
	if _, e := s.Pool.Exec(ctx, `UPDATE script_documents SET revision=2 WHERE id=$1`, docID); e != nil {
		t.Fatal(e)
	}
	if _, e := a.Repo.ValidateMemoryRetrieval(ctx, scope, MemoryRetrievalPinV1{out.ID, out.Digest}); e == nil {
		t.Fatal("stale scene source accepted")
	}
}
func TestMemoryRetrievalAttemptAndToolHistoryFence(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	m := memoryTestCreate(t, f.a.Repo, f.scope, "tone", "history-private", nil)
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: f.scope, Goal: "tone", Modality: "text", Budget: Budget{MaxSteps: 4, MaxOutputTokens: 100, MaxDurationSeconds: 600}}
	run.Scope.AllowedTools = []string{"memory.search"}
	if e := f.a.Repo.Create(ctx, run); e != nil {
		t.Fatal(e)
	}
	run, e := f.a.Repo.Transition(ctx, run.ID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	mem, pin, e := f.a.Repo.RetrieveStepMemories(ctx, run, 1)
	if e != nil {
		t.Fatal(e)
	}
	render, e := Compile(PromptDefinition{}, run.Goal, mem, 24000)
	if e != nil {
		t.Fatal(e)
	}
	BindMemoryRetrieval(&render, pin)
	at := Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Render: render, Request: gateway.Request{OperationID: run.ID + "-step-0001", Modality: "text", Messages: render.Messages, Count: 1, MaxOutputTokens: 100}}
	tampered := at
	tampered.Render.MemoryRetrieval = nil
	if owned, e := f.a.Repo.PrepareAttempt(ctx, run, tampered); e == nil || owned {
		t.Fatal("unlogged memory attempt accepted")
	}
	if owned, e := f.a.Repo.PrepareAttempt(ctx, run, at); e != nil || !owned {
		t.Fatal(owned, e)
	}
	memoryTestWire(t, "attempt-retrieval-pin", at.Render)
	tool, e := f.a.Repo.RetrieveToolMemories(ctx, run, "actual-tool-id", "history")
	if e != nil {
		t.Fatal(e)
	}
	unused, e := f.a.Repo.RetrieveToolMemories(ctx, run, "never-settled-tool", "private")
	if e != nil {
		t.Fatal(e)
	}
	_ = unused
	at.Status = "succeeded"
	at.Result = gateway.Result{Text: "synthetic intermediate", ToolMessages: []gateway.Message{{Role: "tool", ToolCallID: "actual-tool-id", Content: string(marshal(tool))}}}
	if e = f.a.Repo.Settle(ctx, at); e != nil {
		t.Fatal(e)
	}
	next := PromptRender{MemoryIDs: []string{}, Sources: []SourceMap{}}
	if e = f.a.Repo.BindHistoryMemoryRetrievals(ctx, run, 2, &next); e != nil || len(next.MemoryHistoryRetrievals) != 2 {
		t.Fatal(e, next)
	}
	repeated := render
	if e = f.a.Repo.BindHistoryMemoryRetrievals(ctx, run, 2, &repeated); e != nil || len(repeated.MemoryHistoryRetrievals) != 1 {
		t.Fatal("frozen preview pin duplicated across steps", e, repeated.MemoryHistoryRetrievals)
	}
	if e = f.a.Repo.UpdateMemory(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, m.ID, m.Revision, "deleted", ""); e != nil {
		t.Fatal(e)
	}
	history, e := f.a.Repo.HistoryMessages(ctx, run.ID)
	if e != nil || strings.Contains(string(marshal(history)), "history-private") {
		t.Fatal("deleted tool history copied", history, e)
	}
	at.OperationID = run.ID + "-step-0002"
	at.Step = 2
	at.Render = next
	if owned, e := f.a.Repo.PrepareAttempt(ctx, run, at); e == nil || owned {
		t.Fatal("forgotten history accepted")
	}
	if f.calls.Load() != 0 {
		t.Fatal("provider called during fence test")
	}
}
func TestMemoryRetrievalPromptUseMemoriesAndActualAttempt(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	memoryTestCreate(t, f.a.Repo, f.scope, "tone", "explicit remembered preference", nil)
	p := f.publish(t, authorPromptFixture(), 0)
	compile := func(use bool) PromptPreview {
		v, e := f.svc.CompilePromptPreview(ctx, f.scope, PromptCompileRequest{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.scope.ObjectIDs[0], Prompt: p, Goal: "write candidate", UseMemories: use})
		if e != nil || !v.Ready {
			t.Fatal(e, v.Diagnostics)
		}
		return v
	}
	off := compile(false)
	on := compile(true)
	if off.Render.MemoryRetrieval != nil || len(off.Memories) != 0 || on.Render.MemoryRetrieval == nil || len(on.Memories) != 1 {
		t.Fatal("explicit switch ignored")
	}
	in := CreateRunRequest{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.scope.ObjectIDs[0], Goal: on.Goal, Modality: "text", Mode: "delegate", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 100, MaxDurationSeconds: 300}, PromptSelection: &PromptSelection{DefinitionID: p.ID, Policy: "fixed", Revision: p.Version}, PromptPreviewID: on.ID}
	response := f.http("POST", "/runs", in)
	if response.Code != 202 {
		t.Fatal(response.Code, response.Body.String())
	}
	var run Run
	_ = json.Unmarshal(response.Body.Bytes(), &run)
	if _, e := f.a.Repo.Transition(ctx, run.ID, Running, ""); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.executeStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || result.Outcome != "completed" {
		t.Fatal(result, e)
	}
	if f.calls.Load() != 1 {
		t.Fatal("expected exactly one local mock call")
	}
	var raw []byte
	if e = f.s.Pool.QueryRow(ctx, `SELECT render FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var saved PromptRender
	_ = json.Unmarshal(raw, &saved)
	if saved.MemoryRetrieval == nil || *saved.MemoryRetrieval != *on.Render.MemoryRetrieval {
		t.Fatal("actual attempt lost pin")
	}
	memoryTestWire(t, "prompt-preview-memory-on", on)
	memoryTestWire(t, "actual-attempt-render", saved)
}
func TestMemoryRetrievalHTTPRecoveryStrictAndUnavailable(t *testing.T) {
	f := newPromptFixture(t)
	memoryTestCreate(t, f.a.Repo, f.scope, "tone", "HTTP reviewed preference", nil)
	q := defaultMemoryQuery(f.scope, "http", "tone")
	first := f.http("POST", "/memory-retrievals", q)
	if first.Code != 200 {
		t.Fatal(first.Code, first.Body.String())
	}
	get := f.http("GET", "/memory-retrievals/"+q.ID+"?projectId="+q.ProjectID+"&branchId="+q.BranchID, nil)
	if get.Code != 200 || first.Body.String() != get.Body.String() || get.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("lost POST readback not exact", get.Code, get.Body.String())
	}
	var value any
	_ = json.Unmarshal(get.Body.Bytes(), &value)
	memoryTestWire(t, "http-get-retrieval", value)
	missing := f.http("GET", "/memory-retrievals/"+uuid.NewString()+"?projectId="+q.ProjectID+"&branchId="+q.BranchID, nil)
	if missing.Code != 404 {
		t.Fatal(missing.Code)
	}
	var fields map[string]any
	_ = json.Unmarshal(marshal(q), &fields)
	delete(fields, "storyPoint")
	if bad := f.http("POST", "/memory-retrievals", fields); bad.Code != 400 {
		t.Fatal("omitted nullable scope accepted", bad.Code)
	}
	rec := httptest.NewRecorder()
	memoryHTTPError(rec, context.DeadlineExceeded)
	if rec.Code != 503 || strings.Contains(rec.Body.String(), "deadline") {
		t.Fatal("transient leaked or terminal", rec.Code, rec.Body.String())
	}
	if f.calls.Load() != 0 {
		t.Fatal("unexpected provider call")
	}
}

func TestMemoryRetrievalDomainIdentityWithdrawAndRejectedReference(t *testing.T) {
	a, s, p, pr, _ := productionFixture(t)
	ctx := context.Background()
	entity, target := uuid.NewString(), uuid.NewString()
	exec := func(kind string, payload any, ids []string, revisions map[string]int64) {
		t.Helper()
		_, e := s.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: kind, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: ids}, ExpectedRevisions: revisions, Payload: marshal(payload)})
		if e != nil {
			t.Fatal(kind, e)
		}
	}
	exec("entity.create", domain.Row{"id": entity, "type": "character", "title": "same name", "content": "author character"}, []string{entity}, nil)
	exec("entity.create", domain.Row{"id": target, "type": "shot", "title": "target", "content": ""}, []string{target}, nil)
	body := domain.DetailBody{SchemaVersion: 1, Name: "identity", SourceNature: "creative", SourceNote: "author declaration", Fields: map[string]domain.DetailValue{}}
	for _, field := range domain.DetailFields("character", "identity") {
		body.Fields[field.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	body.Fields["distinctiveTraits"] = domain.DetailValue{Knowledge: "known", Value: "short black hair"}
	docID := uuid.NewString()
	exec("entityDetails.save", domain.Row{"id": docID, "entityId": entity, "kind": "identity", "body": body}, []string{entity}, nil)
	var version string
	var rev int64
	if e := s.Pool.QueryRow(ctx, `SELECT draft_version_id::text,revision FROM entity_detail_documents WHERE id=$1`, docID).Scan(&version, &rev); e != nil {
		t.Fatal(e)
	}
	exec("entityDetails.confirm", domain.Row{"id": docID, "versionId": version}, []string{entity}, map[string]int64{docID: rev})
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, ActorID: p.UserID, ObjectIDs: []string{entity}}
	source, e := a.Repo.ResolveMemorySource(ctx, scope, MemorySourceRequestV1{ProjectID: pr.ID, BranchID: pr.BranchID, EntityIDs: scope.ObjectIDs, Pin: MemorySourcePinV1{Kind: "entity-detail-field", ID: version, Revision: 1, PartID: "distinctiveTraits"}})
	if e != nil {
		t.Fatal(e)
	}
	c := memoryTestContext(pr.BranchID, entity)
	c.Role = "fact-index"
	c.SourcePins = []MemorySourcePinV1{source.Pin}
	memoryTestCreate(t, a.Repo, scope, "hair", "", c)
	v := memoryTestRetrieve(t, a.Repo, scope, defaultMemoryQuery(scope, "identity", "anything"))
	memoryTestWire(t, "domain-identity-retrieval", v)
	if e = s.Pool.QueryRow(ctx, `SELECT revision FROM entity_detail_documents WHERE id=$1`, docID).Scan(&rev); e != nil {
		t.Fatal(e)
	}
	exec("entityDetails.withdraw", domain.Row{"id": docID, "versionId": version, "reason": "author withdraws old statement"}, []string{entity}, map[string]int64{docID: rev})
	if _, e = a.Repo.ValidateMemoryRetrieval(ctx, scope, MemoryRetrievalPinV1{v.ID, v.Digest}); e == nil {
		t.Fatal("withdrawn original used")
	}
	bindingID := uuid.NewString()
	spec := domain.ReferenceSpec{SourceEntityID: entity, TargetEntityID: target, Name: "avoid old direction", Role: "text", VersionPolicy: "fixed", SourceRevision: 1, Polarity: "include", Origin: "manual", Status: "rejected", Explanation: "author explicitly rejected this direction", Range: domain.ReferenceRange{Kind: "whole"}}
	exec("reference.bind", domain.Row{"id": bindingID, "spec": spec}, []string{entity, target}, map[string]int64{entity: 1})
	scope.ObjectIDs = []string{target}
	source, e = a.Repo.ResolveMemorySource(ctx, scope, MemorySourceRequestV1{ProjectID: pr.ID, BranchID: pr.BranchID, EntityIDs: scope.ObjectIDs, Pin: MemorySourcePinV1{Kind: "rejected-reference", ID: bindingID, Revision: 1}})
	if e != nil {
		t.Fatal(e)
	}
	c = memoryTestContext(pr.BranchID, target)
	c.Role = "rejected-direction"
	c.SourcePins = []MemorySourcePinV1{source.Pin}
	rejected := memoryTestCreate(t, a.Repo, scope, "direction", "", c)
	q := defaultMemoryQuery(scope, "rejected", "unrelated query")
	q.MaxCharacters = 1
	blocked := memoryTestRetrieve(t, a.Repo, scope, q)
	if blocked.State != "blocked" || !memoryContains(blocked.BlockingCodes, "REQUIRED_CONTEXT_TOO_LARGE") {
		t.Fatal("hard rejection silently trimmed", blocked)
	}
	q.ID = uuid.NewString()
	q.MaxCharacters = 12000
	v = memoryTestRetrieve(t, a.Repo, scope, q)
	if len(v.Selected) != 1 || v.Selected[0].ID != rejected.ID {
		t.Fatal("rejected direction absent")
	}
	cSoft := memoryTestContext(pr.BranchID, target)
	cSoft.Overrides = []string{rejected.ID}
	if _, e = a.Repo.CreateMemory(ctx, MemoryEntry{ID: uuid.NewString(), WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, ActorID: p.UserID, Kind: "preference", Predicate: "direction", Value: "ignore", Source: "author", Status: "confirmed", Context: cSoft}); e == nil {
		t.Fatal("soft override hard rejected source")
	}
	memoryTestWire(t, "rejected-direction-retrieval", v)
}
func TestMemoryRetrievalHardConstraintAndExplicitContextConfirmation(t *testing.T) {
	a, s, p, pr, create := productionFixture(t)
	ctx := context.Background()
	scope := Scope{WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, ActorID: p.UserID, ObjectIDs: []string{create("target")}}
	var bid string
	var rev int64
	var raw []byte
	if e := s.Pool.QueryRow(ctx, `SELECT id::text,revision,document FROM briefs WHERE project_id=$1`, pr.ID).Scan(&bid, &rev, &raw); e != nil {
		t.Fatal(e)
	}
	var doc domain.BriefDocument
	_ = json.Unmarshal(raw, &doc)
	doc.SchemaVersion = 1
	constraintID := uuid.NewString()
	doc.Constraints = append(doc.Constraints, domain.GoalConstraint{ID: constraintID, Field: "style", Value: "no red", Level: "hard", EntityIDs: scope.ObjectIDs, Reason: "confirmed brief", Status: "active", Source: domain.BriefSource{Kind: "user", Label: "author"}})
	_, e := s.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), Type: "brief.updateDocument", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: pr.ID, BranchID: pr.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: scope.ObjectIDs}, ExpectedRevisions: map[string]int64{bid: rev}, Payload: marshal(domain.Row{"id": bid, "document": doc, "source": "explicit author"})})
	if e != nil {
		t.Fatal(e)
	}
	source, e := a.Repo.ResolveMemorySource(ctx, scope, MemorySourceRequestV1{ProjectID: pr.ID, BranchID: pr.BranchID, EntityIDs: scope.ObjectIDs, Pin: MemorySourcePinV1{Kind: "brief-constraint", ID: bid, Revision: rev + 1, PartID: constraintID}})
	if e != nil {
		t.Fatal(e)
	}
	c := memoryTestContext(pr.BranchID, scope.ObjectIDs...)
	c.Role = "hard-constraint"
	c.SourcePins = []MemorySourcePinV1{source.Pin}
	hard := memoryTestCreate(t, a.Repo, scope, "palette", "", c)
	v := memoryTestRetrieve(t, a.Repo, scope, defaultMemoryQuery(scope, "hard", "unrelated"))
	if len(v.Selected) != 1 || v.Selected[0].ID != hard.ID {
		t.Fatal(v)
	}
	memoryTestWire(t, "hard-constraint-retrieval", v)
	base := memoryTestCreate(t, a.Repo, scope, "tone", "quiet", nil)
	updated, e := a.Repo.UpdateMemoryContext(ctx, scope, base.ID, MemoryContextUpdateV1{ProjectID: pr.ID, ExpectedRevision: base.Revision, Context: memoryTestContext(pr.BranchID, scope.ObjectIDs...), Confirm: false})
	if e != nil || updated.Status != "candidate" || updated.ConfirmedBy != nil {
		t.Fatal("scope change implied confirmation", e, updated)
	}
	if _, e = a.Repo.UpdateMemoryContext(ctx, scope, base.ID, MemoryContextUpdateV1{ProjectID: pr.ID, ExpectedRevision: 1, Context: updated.Context, Confirm: true}); e == nil {
		t.Fatal("stale scope CAS succeeded")
	}
	updated, e = a.Repo.UpdateMemoryContext(ctx, scope, base.ID, MemoryContextUpdateV1{ProjectID: pr.ID, ExpectedRevision: updated.Revision, Context: updated.Context, Confirm: true})
	if e != nil || updated.Status != "confirmed" || updated.ConfirmedBy == nil || *updated.ConfirmedBy != p.UserID {
		t.Fatal("explicit confirmation lost", e)
	}
}
func TestMemoryRetrievalStrictInputFields(t *testing.T) {
	q := MemoryRetrievalRequestV1{SchemaVersion: 1, ID: uuid.NewString(), ProjectID: uuid.NewString(), BranchID: uuid.NewString(), EntityIDs: []string{}, Predicates: []string{}, Kinds: []string{}, Query: "tone", MaxEntries: 4, MaxCharacters: 400}
	raw := string(marshal(q))
	for name, bad := range map[string]string{"duplicate": strings.Replace(raw, `"schemaVersion":1`, `"schemaVersion":1,"schemaVersion":1`, 1), "unknown": strings.Replace(raw, `"query":"tone"`, `"query":"tone","secret":"x"`, 1), "null-array": strings.Replace(raw, `"entityIds":[]`, `"entityIds":null`, 1), "missing-story": strings.Replace(raw, `"storyPoint":null,`, "", 1), "null-query": strings.Replace(raw, `"query":"tone"`, `"query":null`, 1)} {
		t.Run(name, func(t *testing.T) {
			var got MemoryRetrievalRequestV1
			if e := json.Unmarshal([]byte(bad), &got); e == nil {
				t.Fatal("invalid strict input accepted")
			}
		})
	}
	var good MemoryRetrievalRequestV1
	if e := json.Unmarshal([]byte(raw), &good); e != nil {
		t.Fatal(e)
	}
}

func TestMemoryRetrievalChineseLexicalReasonAndPrivacyHTTPFailure(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	m := memoryTestCreate(t, f.a.Repo, f.scope, "lighting", "避免强光造成眩光", nil)
	q := defaultMemoryQuery(f.scope, "chinese", "请避免强光并完成画面")
	q.Predicates = []string{}
	out := memoryTestRetrieve(t, f.a.Repo, f.scope, q)
	if len(out.Selected) != 1 || out.Selected[0].ID != m.ID || out.Decisions[0].Code != "QUERY_MATCH" {
		t.Fatal("Chinese lexical evidence missing", out)
	}
	foreign := f.scope
	foreign.ActorID = uuid.NewString()
	if _, e := f.a.Repo.MemoryRetrieval(ctx, foreign, out.ID); e == nil {
		t.Fatal("foreign actor read original record")
	}
	if _, e := f.s.Pool.Exec(ctx, `ALTER TABLE runtime_memory_retrievals RENAME TO memory_retrievals_unavailable_fixture`); e != nil {
		t.Fatal(e)
	}
	response := f.http("GET", "/memory-retrievals/"+out.ID+"?projectId="+q.ProjectID+"&branchId="+q.BranchID, nil)
	if response.Code != 503 || strings.Contains(response.Body.String(), "relation") || strings.Contains(response.Body.String(), m.Value) {
		t.Fatal("SQL failure not unknown/redacted", response.Code, response.Body.String())
	}
	memoryTestWire(t, "http-unavailable", json.RawMessage(response.Body.Bytes()))
}
func TestMemoryRetrievalChangedSourceBeforeAttemptHasZeroProviderCalls(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	m := memoryTestCreate(t, f.a.Repo, f.scope, "tone", "confirmed first", nil)
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: f.scope, Goal: "tone", Modality: "text", Budget: Budget{MaxSteps: 2, MaxOutputTokens: 100, MaxDurationSeconds: 600}}
	if e := f.a.Repo.Create(ctx, run); e != nil {
		t.Fatal(e)
	}
	run, e := f.a.Repo.Transition(ctx, run.ID, Running, "")
	if e != nil {
		t.Fatal(e)
	}
	mem, pin, e := f.a.Repo.RetrieveStepMemories(ctx, run, 1)
	if e != nil {
		t.Fatal(e)
	}
	render, e := Compile(PromptDefinition{}, run.Goal, mem, 24000)
	if e != nil {
		t.Fatal(e)
	}
	BindMemoryRetrieval(&render, pin)
	if e = f.a.Repo.UpdateMemory(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, m.ID, 1, "confirmed", "changed after compile"); e != nil {
		t.Fatal(e)
	}
	attempt := Attempt{OperationID: run.ID + "-step-0001", RunID: run.ID, Step: 1, Render: render, Request: gateway.Request{Modality: "text", Count: 1, MaxOutputTokens: 100, Messages: render.Messages}}
	if owned, e := f.a.Repo.PrepareAttempt(ctx, run, attempt); e == nil || owned {
		t.Fatal("changed after compile reserved provider attempt")
	}
	var n int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&n); e != nil || n != 0 || f.calls.Load() != 0 {
		t.Fatal("source guard after provider", e, n, f.calls.Load())
	}
}

func TestMemoryRetrievalChangedContextRequiresExplicitNewRun(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	m := memoryTestCreate(t, f.a.Repo, f.scope, "tone", "first context", nil)
	makeRun := func() Run {
		run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), Scope: f.scope, Goal: "tone", Modality: "text", Budget: Budget{MaxSteps: 1, MaxOutputTokens: 100, MaxDurationSeconds: 600}}
		if e := f.a.Repo.Create(ctx, run); e != nil {
			t.Fatal(e)
		}
		run, e := f.a.Repo.Transition(ctx, run.ID, Running, "")
		if e != nil {
			t.Fatal(e)
		}
		return run
	}
	run := makeRun()
	_, pin, e := f.a.Repo.RetrieveStepMemories(ctx, run, 1)
	if e != nil {
		t.Fatal(e)
	}
	var before string
	if e = f.s.Pool.QueryRow(ctx, `SELECT payload::text FROM runtime_memory_retrievals WHERE id=$1`, pin.ID).Scan(&before); e != nil {
		t.Fatal(e)
	}
	if e = f.a.Repo.UpdateMemory(ctx, f.p.WorkspaceID, f.project.ID, f.p.UserID, m.ID, 1, "confirmed", "changed context"); e != nil {
		t.Fatal(e)
	}
	result, e := f.a.executeStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if e != nil || result.Outcome != "failed" || !strings.Contains(result.Reason, "MEMORY_NEW_RUN_REQUIRED") {
		t.Fatal("misleading recoverable run", result, e)
	}
	if f.calls.Load() != 0 {
		t.Fatal("old context reached provider")
	}
	failed, e := f.a.Repo.Transition(ctx, run.ID, Failed, result.Reason)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.a.Repo.AcceptInput(ctx, Input{MessageID: uuid.NewString(), RunID: run.ID, Kind: "resume", ExpectedPlanRevision: failed.PlanRevision}); e == nil {
		t.Fatal("immutable failed context can resume endlessly")
	}
	var count int
	if e = f.s.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_attempts WHERE run_id=$1`, run.ID).Scan(&count); e != nil || count != 0 {
		t.Fatal("reserved attempt despite changed memory", e, count)
	}
	newer := makeRun()
	next, e := f.a.executeStep(ctx, StepInput{RunID: newer.ID, Step: 1})
	if e != nil || next.Outcome != "completed" || f.calls.Load() != 1 {
		t.Fatal("new explicit Run cannot compile new memory", next, e)
	}
	var after string
	if e = f.s.Pool.QueryRow(ctx, `SELECT payload::text FROM runtime_memory_retrievals WHERE id=$1`, pin.ID).Scan(&after); e != nil || before != after {
		t.Fatal("old retrieval payload replaced", e)
	}
	if _, ok := memoryStepFailure(1, context.DeadlineExceeded); ok {
		t.Fatal("transient error made terminal")
	}
	memoryTestWire(t, "old-context-new-run-required", result)
}
