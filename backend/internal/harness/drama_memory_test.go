package harness

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/gateway"
)

func dramaMemoryPureFixture() (Scope, string, string, MemoryRetrievalV1) {
	scope := dramaPolicyTestScope()
	target := uuid.NewString()
	scope.ObjectIDs = []string{target}
	goal := "tone"
	q := MemoryRetrievalRequestV1{SchemaVersion: 1, ID: uuid.NewString(), ProjectID: scope.ProjectID, BranchID: scope.BranchID, EntityIDs: []string{target}, Query: goal, Predicates: []string{}, Kinds: []string{"preference", "lesson"}, MaxEntries: 20, MaxCharacters: 8000}
	v := MemoryRetrievalV1{SchemaVersion: 1, Kind: "memory-retrieval", ID: q.ID, Scope: MemoryRetrievalScopeV1{WorkspaceID: scope.WorkspaceID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, ActorID: scope.ActorID, EntityIDs: []string{target}}, Request: &q, State: "ready", ScopeDigest: strings.Repeat("a", 64), Selected: []MemoryEntry{{ID: uuid.NewString(), Kind: "lesson", Predicate: "tone", Value: "MEMORY-CANARY-ONLY-IN-RENDER", Status: "confirmed", Revision: 1}}}
	v.RequestHash = memoryRetrievalHash(v.Scope, q)
	v.Digest = retrievalDigest(v)
	return scope, target, goal, v
}

func TestDramaMemorySelectionIsBodyFreeAndExact(t *testing.T) {
	scope, target, goal, v := dramaMemoryPureFixture()
	selection := dramaMemorySelection(v, false)
	if err := validateDramaMemoryBatch(scope, target, goal, &selection, v, 20, 8000, true); err != nil {
		t.Fatal(err)
	}
	raw := string(marshal(selection))
	if strings.Contains(raw, v.Selected[0].Value) || strings.Contains(raw, v.Selected[0].Predicate) || strings.Contains(raw, `"value"`) {
		t.Fatal("selection copied memory prose", raw)
	}
	for name, change := range map[string]func(*MemoryRetrievalV1){
		"other actor":          func(v *MemoryRetrievalV1) { v.Scope.ActorID = uuid.NewString() },
		"other target":         func(v *MemoryRetrievalV1) { v.Scope.EntityIDs = []string{uuid.NewString()} },
		"other query":          func(v *MemoryRetrievalV1) { v.Request.Query = "different goal" },
		"borrowed smaller cap": func(v *MemoryRetrievalV1) { v.Request.MaxEntries = 1 },
		"unconfirmed":          func(v *MemoryRetrievalV1) { v.Selected[0].Status = "candidate" },
		"story context": func(v *MemoryRetrievalV1) {
			v.Selected[0].Context = &MemoryContextV1{SchemaVersion: 1, Role: "lesson", EntityIDs: []string{}, SourcePins: []MemorySourcePinV1{}, Overrides: []string{}, StoryScope: &MemoryStoryScopeV1{}}
		},
		"source pin": func(v *MemoryRetrievalV1) {
			v.Selected[0].Context = &MemoryContextV1{SchemaVersion: 1, Role: "lesson", SourcePins: []MemorySourcePinV1{{Kind: "brief-fact"}}}
		},
		"deleted": func(v *MemoryRetrievalV1) { v.PayloadDeleted = true },
	} {
		t.Run(name, func(t *testing.T) {
			var copy MemoryRetrievalV1
			if json.Unmarshal(marshal(v), &copy) != nil {
				t.Fatal("fixture")
			}
			change(&copy)
			copy.Digest = retrievalDigest(copy)
			s := dramaMemorySelection(copy, false)
			if validateDramaMemoryBatch(scope, target, goal, &s, copy, 20, 8000, true) == nil {
				t.Fatal("changed batch accepted")
			}
		})
	}
	selection.Entries[0].ValueSHA256 = strings.Repeat("b", 64)
	if validateDramaMemoryBatch(scope, target, goal, &selection, v, 20, 8000, true) == nil {
		t.Fatal("forged entry metadata accepted")
	}
}

func TestDramaMemoryMandatoryBatchBlocksWithoutChangingOriginalRanking(t *testing.T) {
	scope, target, goal, v := dramaMemoryPureFixture()
	hard := MemoryEntry{ID: uuid.NewString(), Kind: "reference", Predicate: "unrelated", Value: "canonical source only", Revision: 1, Status: "confirmed", Context: &MemoryContextV1{SchemaVersion: 1, Role: "hard-constraint", SourcePins: []MemorySourcePinV1{{Kind: "brief-constraint"}}}}
	if score, _ := memoryRelevance(hard, *v.Request); score != 1000 {
		t.Fatal("ordinary mandatory ranking was changed", score)
	}
	v.Selected = append(v.Selected, hard)
	v.Digest = retrievalDigest(v)
	if validateDramaMemoryBatch(scope, target, goal, nil, v, 20, 8000, true) == nil {
		t.Fatal("unsupported mandatory source was silently accepted/filtered")
	}
	if len(v.Selected) != 2 {
		t.Fatal("rejected batch was altered")
	}
}

func TestDramaMemoryCurrentEntryMatchesFixedSoftSource(t *testing.T) {
	scope, target, _, v := dramaMemoryPureFixture()
	selected := v.Selected[0]
	if err := validateDramaMemoryCurrentEntry(selected, selected, scope.BranchID, target); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*MemoryEntry){
		"value without revision":          func(m *MemoryEntry) { m.Value = "a different value" },
		"predicate without revision":      func(m *MemoryEntry) { m.Predicate = "a different predicate" },
		"reference kind without revision": func(m *MemoryEntry) { m.Kind = "reference" },
		"source without revision":         func(m *MemoryEntry) { m.Source = "different provenance" },
		"hard context without revision":   func(m *MemoryEntry) { m.Context = &MemoryContextV1{SchemaVersion: 1, Role: "hard-constraint"} },
		"soft context without revision": func(m *MemoryEntry) {
			m.Context = &MemoryContextV1{SchemaVersion: 1, Role: "lesson", EntityIDs: []string{target}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			current := selected
			change(&current)
			if validateDramaMemoryCurrentEntry(selected, current, scope.BranchID, target) == nil {
				t.Fatal("current source drift borrowed the old soft snapshot")
			}
		})
	}
}

func TestDramaMemoryRenderDistinguishesDirectAndInheritedProvenance(t *testing.T) {
	_, _, _, v := dramaMemoryPureFixture()
	s := dramaMemorySelection(v, false)
	direct := PromptRender{Messages: []gateway.Message{}, Sources: []SourceMap{}, MemoryIDs: []string{}}
	if err := AppendDramaMemories(&direct, []DramaMemorySelection{s}, v.Selected); err != nil {
		t.Fatal(err)
	}
	if len(direct.Messages) != 1 || !strings.Contains(direct.Messages[0].Content, v.Selected[0].Value) || len(direct.MemoryIDs) != 1 || direct.MemoryRetrieval == nil || direct.Sources[0].Source != "memory:"+v.Selected[0].ID {
		t.Fatal("direct actual render unbound", direct)
	}
	if err := validateDramaMemoryRenderPins(DramaTaskBinding{MemorySelections: []DramaMemorySelection{s}}, direct); err != nil {
		t.Fatal(err)
	}
	if validateDramaMemoryRenderPins(DramaTaskBinding{MemorySelections: []DramaMemorySelection{s}}, PromptRender{}) == nil {
		t.Fatal("fixed memory silently omitted from actual render")
	}
	s.Inherited = true
	inherited := PromptRender{Messages: []gateway.Message{{Role: "user", Content: "original candidate already carries its own derived material"}}, Sources: []SourceMap{{MessageIndex: 0, Source: "drama.candidate_for_review:candidate-source", Revision: 1}}, MemoryIDs: []string{}}
	if err := AppendDramaMemories(&inherited, []DramaMemorySelection{s}, nil); err != nil {
		t.Fatal(err)
	}
	if len(inherited.Messages) != 1 || strings.Contains(string(marshal(inherited.Messages)), v.Selected[0].Value) || len(inherited.MemoryIDs) != 1 || inherited.Sources[1].MessageIndex != 0 {
		t.Fatal("inherited value injected again or provenance lost", inherited)
	}
	if AppendDramaMemories(&PromptRender{}, []DramaMemorySelection{s}, nil) == nil {
		t.Fatal("inherited pin had no actual candidate/diagnostic context source")
	}
	if AppendDramaMemories(&PromptRender{}, []DramaMemorySelection{s}, v.Selected) == nil {
		t.Fatal("inherited values accepted as new direct material")
	}
	team := creativeteam.RuntimeBinding{Definition: &creativeteam.Definition{MemoryPolicy: creativeteam.RetrievalPolicy{Mode: "disabled"}}}
	if _, _, err := dramaMemoryCaps(&team); err == nil {
		t.Fatal("disabled role received direct access")
	}
}

func TestDramaMemoryHTTPMalformedRequestNeverTouchesStorage(t *testing.T) {
	s := &Service{}
	for _, body := range []string{`{"id":"a","unknown":"not allowed"}`, `{"id":`, strings.Repeat("x", (256<<10)+1)} {
		w := httptest.NewRecorder()
		s.dramaMemoryPreviewHTTP(w, httptest.NewRequest("POST", "/memory-preview", strings.NewReader(body)))
		if w.Code != 400 && w.Code != 413 {
			t.Fatal(w.Code, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("preview cached")
		}
	}
	for _, query := range []string{"", "projectId=a&branchId=b&targetObjectId=c&taskType=episode.draft&queryDigest=a&queryDigest=b", "projectId=a&branchId=b&targetObjectId=c&taskType=episode.draft&unknown=a"} {
		w := httptest.NewRecorder()
		s.dramaMemoryPreviewGetHTTP(w, httptest.NewRequest("GET", "/memory-previews/original?"+query, nil))
		if w.Code != 400 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestDramaMemoryPGOriginalBatchPrepareAndManualPinAuthority(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("她拿起信封又放回桌上。")
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	d := creativeTeamTestDefinition("episode_writer", "仅原任务的固定资料。")
	d.MemoryPolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_project", MaxEntries: 20, MaxCharacters: 8000}
	creativeTeamTestPublish(t, s, p, d, 0, 0)
	m := memoryTestCreate(t, a.Repo, scope, "tone", "a quiet tone for the current project", nil)
	request := DramaMemoryPreviewRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: "episode.draft", Goal: "tone"}
	preview, err := a.Repo.DramaMemoryPreview(ctx, scope, request)
	if err != nil || !preview.Usable || preview.Selection == nil || len(preview.Selection.Entries) != 1 || preview.Selection.Entries[0].MemoryID != m.ID {
		t.Fatal(preview, err)
	}
	recovered, err := a.Repo.DramaMemoryPreviewRecord(ctx, scope, target, request.TaskType, request.ID, preview.QueryDigest)
	if err != nil || recovered.Selection.Pin != preview.Selection.Pin {
		t.Fatal("original batch recovery changed", recovered, err)
	}
	request.Goal = "changed requirement"
	if _, err = a.Repo.DramaMemoryPreview(ctx, scope, request); err == nil {
		t.Fatal("original preview id changed query")
	}
	in := dramaE2EPrepare(target, "episode.draft")
	in.Goal = "tone"
	in.MemoryRetrieval = &preview.Selection.Pin
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, dramaGuardConfiguration)
	if err != nil || len(prepared.MemorySelections) != 1 || strings.Contains(string(marshal(prepared)), m.Value) {
		t.Fatal("prepare did not keep only refs", prepared, err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, dramaGuardConfiguration)
	run, err := a.Repo.Transition(ctx, admitted.RunID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	binding, err := a.Repo.DramaContext(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	memories, err := a.Repo.LoadDramaMemories(ctx, run, binding)
	if err != nil || len(memories) != 1 {
		t.Fatal(memories, err)
	}
	render := PromptRender{Messages: []gateway.Message{}, Sources: []SourceMap{}, MemoryIDs: []string{}}
	if err = AppendDramaMemories(&render, binding.MemorySelections, memories); err != nil {
		t.Fatal(err)
	}
	usage, err := a.Repo.DramaMemoryUsage(ctx, scope, admitted.PlanID, admitted.TaskID, admitted.Generation)
	if err != nil || len(usage.MemorySelections) != 1 || len(usage.Usages) != 0 {
		t.Fatal("selection was reported as actual attempt usage", usage, err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if allowed, err := dramaAllowsManualMemoryPinTx(ctx, tx, run, preview.Selection.Pin); err != nil || !allowed {
		t.Fatal("real binding pin denied", allowed, err)
	}
	ordinary := run
	ordinary.ProductionDomain = nil
	ordinary.ProductionTaskID = ""
	ordinary.ProductionGeneration = 0
	if allowed, err := dramaAllowsManualMemoryPinTx(ctx, tx, ordinary, preview.Selection.Pin); err != nil || allowed {
		t.Fatal("ordinary run borrowed a drama selection", allowed, err)
	}
	forged := preview.Selection.Pin
	forged.ID = uuid.NewString()
	if allowed, err := dramaAllowsManualMemoryPinTx(ctx, tx, run, forged); err != nil || allowed {
		t.Fatal("unbound pin recognized", allowed, err)
	}
	inherited := []DramaMemorySelection{*preview.Selection}
	inherited[0].Inherited = true
	if material, err := loadDramaMemoryTextsTx(ctx, tx, scope, target, "a different downstream goal", inherited, &creativeteam.RuntimeBinding{Legacy: true}); err != nil || len(material) != 0 {
		t.Fatal("inherited provenance required enabled direct policy or resent values", material, err)
	}
	if _, err = tx.Exec(ctx, `UPDATE runtime_memories SET value='changed without its revision' WHERE id=$1`, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = loadDramaMemoryTextsTx(ctx, tx, scope, target, in.Goal, binding.MemorySelections, binding.CreativeTeam); err == nil {
		t.Fatal("current value drift passed the fixed value digest")
	}
}
