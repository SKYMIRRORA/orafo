package harness

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/gateway"
)

func dramaKnowledgeTestDoc() data.KnowledgeMeme {
	now, until := time.Now().UTC(), time.Now().UTC().Add(23*time.Hour)
	m := data.KnowledgeMeme{KnowledgeMemeInput: data.KnowledgeMemeInput{ID: uuid.NewString(), Title: "原创资料", Summary: "KNOWLEDGE-CANARY-ONLY-ORIGINAL-STORE-AND-RENDER", ObservedAt: now.Add(-time.Hour).Format(time.RFC3339Nano), ExpiresAt: until.Format(time.RFC3339Nano), Tags: []string{"tone"}, Mechanism: "误会须有角色真实动机", Characters: []string{}, Uses: []string{"角色表演"}, Pitfalls: []string{"不把创作建议当作故事既定事实"}, Sources: []data.MemeSource{{Title: "原作者资料", URL: "https://example.test/metadata-not-fetched"}}}, Status: "verified", Revision: 3, VerifiedAt: now.Format(time.RFC3339Nano)}
	m.ModelInputPermission = &data.KnowledgeModelInputPermission{Status: "allowed", Revision: 1, Basis: "原创资料，原作者允许本次模型输入", GrantedBy: uuid.NewString(), GrantedAt: &now, ValidUntil: &until, SourceDigest: data.KnowledgeMemeSourceDigest(m)}
	return m
}

func dramaKnowledgePureFixture(t *testing.T) (Scope, string, string, dramaKnowledgeRecord, data.KnowledgeMeme) {
	t.Helper()
	scope := dramaPolicyTestScope()
	target, goal := uuid.NewString(), "  tone，保留完整要求  "
	m := dramaKnowledgeTestDoc()
	ref, err := data.KnowledgeReferenceForMeme(m, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v := dramaKnowledgeRecord{ID: uuid.NewString(), WorkspaceID: scope.WorkspaceID, ActorID: scope.ActorID, ProjectID: scope.ProjectID, BranchID: scope.BranchID, TargetObjectID: target, TaskType: "episode.draft", GoalDigest: imageHash([]byte(strings.TrimSpace(goal))), ScopeDigest: dramaKnowledgeScopeDigest(scope, target), Entries: []data.KnowledgeReference{ref}, MaxEntries: 3, MaxCharacters: 12000}
	v.Digest = dramaKnowledgeRecordDigest(v)
	return scope, target, goal, v, m
}

func TestDramaKnowledgeBodyFreeExactScopeAndWholeQuery(t *testing.T) {
	scope, target, goal, v, m := dramaKnowledgePureFixture(t)
	s := knowledgeRecordSelection(v, false)
	if err := validateDramaKnowledgeRecord(scope, target, "episode.draft", goal, &s, v, 3, 12000, true); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(marshal(s)), m.Summary) || strings.Contains(string(marshal(s)), "sources") {
		t.Fatal("selection copied original prose or URL")
	}
	for name, mutate := range map[string]func(*dramaKnowledgeRecord){"other actor": func(v *dramaKnowledgeRecord) { v.ActorID = uuid.NewString() }, "other target": func(v *dramaKnowledgeRecord) { v.TargetObjectID = uuid.NewString() }, "task": func(v *dramaKnowledgeRecord) { v.TaskType = "script.audit" }, "goal": func(v *dramaKnowledgeRecord) { v.GoalDigest = imageHash([]byte("other goal")) }, "smaller cap": func(v *dramaKnowledgeRecord) { v.MaxEntries = 1 }, "invalidated": func(v *dramaKnowledgeRecord) { v.Invalidated = true }, "deleted": func(v *dramaKnowledgeRecord) { v.PayloadDeleted = true }} {
		t.Run(name, func(t *testing.T) {
			copy := v
			mutate(&copy)
			copy.Digest = dramaKnowledgeRecordDigest(copy)
			selection := knowledgeRecordSelection(copy, false)
			if validateDramaKnowledgeRecord(scope, target, "episode.draft", goal, &selection, copy, 3, 12000, true) == nil {
				t.Fatal("changed fixed preview accepted")
			}
		})
	}
	if v.GoalDigest == imageHash([]byte(automaticMemoryGoalQuery(goal))) {
		t.Fatal("knowledge query silently used the memory term projection")
	}
}

func TestDramaKnowledgeRenderDirectAndInheritedExactProvenance(t *testing.T) {
	_, _, _, v, m := dramaKnowledgePureFixture(t)
	s := knowledgeRecordSelection(v, false)
	render := PromptRender{Messages: []gateway.Message{}, Sources: []SourceMap{}}
	if err := AppendDramaKnowledge(&render, []DramaKnowledgeSelection{s}, []data.KnowledgeMeme{m}); err != nil {
		t.Fatal(err)
	}
	if len(render.Messages) != 1 || !strings.Contains(render.Messages[0].Content, m.Summary) || len(render.KnowledgeIDs) != 1 || render.Sources[0].Source != "knowledge:"+m.ID {
		t.Fatal("actual original knowledge not bound", render)
	}
	b := DramaTaskBinding{KnowledgeSelections: []DramaKnowledgeSelection{s}}
	if err := validateDramaKnowledgeRenderPins(b, render); err != nil {
		t.Fatal(err)
	}
	if validateDramaKnowledgeRenderPins(b, PromptRender{}) == nil {
		t.Fatal("actual render omitted fixed knowledge")
	}
	changed := m
	changed.Summary = "same revision different body"
	if AppendDramaKnowledge(&PromptRender{}, []DramaKnowledgeSelection{s}, []data.KnowledgeMeme{changed}) == nil {
		t.Fatal("same revision body drift accepted")
	}
	s.Inherited = true
	inherited := PromptRender{Messages: []gateway.Message{{Role: "user", Content: "real original candidate prose"}}, Sources: []SourceMap{{MessageIndex: 0, Source: "drama.candidate_for_review:original", Revision: 1}}}
	if err := AppendDramaKnowledge(&inherited, []DramaKnowledgeSelection{s}, nil); err != nil {
		t.Fatal(err)
	}
	if len(inherited.Messages) != 1 || strings.Contains(string(marshal(inherited)), m.Summary) || len(inherited.KnowledgeIDs) != 1 {
		t.Fatal("inherited body reinjected")
	}
	if AppendDramaKnowledge(&PromptRender{}, []DramaKnowledgeSelection{s}, nil) == nil {
		t.Fatal("forged provenance without producer message")
	}
	if AppendDramaKnowledge(&inherited, []DramaKnowledgeSelection{s}, []data.KnowledgeMeme{m}) == nil {
		t.Fatal("inherited source became direct input")
	}
}

func TestDramaKnowledgeHTTPStrictMalformedInputsNoStorage(t *testing.T) {
	s := &Service{}
	for _, body := range []string{`{"id":"x","unknown":"not accepted"}`, `{"id":`, strings.Repeat("x", (256<<10)+1)} {
		w := httptest.NewRecorder()
		s.dramaKnowledgePreviewHTTP(w, httptest.NewRequest("POST", "/knowledge-preview", strings.NewReader(body)))
		if w.Code != 400 && w.Code != 413 {
			t.Fatal(w.Code, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("private preview cached")
		}
	}
	for _, query := range []string{"", "projectId=a&branchId=b&targetObjectId=c&taskType=d&queryDigest=x&queryDigest=y", "projectId=a&branchId=b&targetObjectId=c&taskType=d&queryDigest=x&unknown=y"} {
		w := httptest.NewRecorder()
		s.dramaKnowledgePreviewGetHTTP(w, httptest.NewRequest("GET", "/knowledge-previews/original?"+query, nil))
		if w.Code != 400 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}

func TestDramaKnowledgeGenericRunCannotBorrowPins(t *testing.T) {
	_, _, _, v, _ := dramaKnowledgePureFixture(t)
	if err := validateDramaKnowledgeAttemptPinsTx(context.Background(), nil, Run{}, PromptRender{}); err != nil {
		t.Fatal(err)
	}
	for _, render := range []PromptRender{{KnowledgeIDs: []string{v.Entries[0].KnowledgeID}}, {KnowledgeSelections: []DramaKnowledgeSelection{knowledgeRecordSelection(v, false)}}} {
		if err := validateDramaKnowledgeAttemptPinsTx(context.Background(), nil, Run{}, render); err == nil {
			t.Fatal("ordinary run borrowed drama knowledge")
		}
	}
}

func dramaKnowledgeGrant(t *testing.T, s *data.Store, p data.Principal) data.KnowledgeMeme {
	t.Helper()
	ctx := context.Background()
	input := dramaKnowledgeTestDoc().KnowledgeMemeInput
	m, err := s.ImportKnowledgeMeme(ctx, p, input)
	if err != nil {
		t.Fatal(err)
	}
	m, err = s.PatchKnowledgeMeme(ctx, p, m.ID, m.Revision, "verified", nil)
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().UTC().Add(time.Hour)
	_, err = s.KnowledgeModelInputCommand(ctx, p, m.ID, data.KnowledgeModelInputCommand{CommandID: uuid.NewString(), Action: "grant", ExpectedRevision: m.Revision, Basis: "原创测试资料，允许当前模型输入", ValidUntil: &until})
	if err != nil {
		t.Fatal(err)
	}
	m, err = s.KnowledgeMeme(ctx, p, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestDramaKnowledgePGOriginalPreviewPrepareAdmitExactAndWithdraw(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("她拿起信封又放回桌上。")
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	d := creativeTeamTestDefinition("episode_writer", "原资料仅作创作建议，提案不采用。 ")
	d.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 3, MaxCharacters: 12000}
	creativeTeamTestPublish(t, s, p, d, 0, 0)
	m := dramaKnowledgeGrant(t, s, p)
	ref, err := data.KnowledgeReferenceForMeme(m, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	page, err := a.Repo.DramaKnowledgeSources(ctx, scope, target, "episode.draft", "tone", "")
	if err != nil || len(page.Sources) != 1 || page.Sources[0].Reference != ref {
		t.Fatal(page, err)
	}
	request := DramaKnowledgePreviewRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: "episode.draft", Goal: " tone ", Entries: []data.KnowledgeReference{ref}}
	preview, err := a.Repo.DramaKnowledgePreview(ctx, scope, request)
	if err != nil || !preview.Usable || len(preview.Sources) != 1 {
		t.Fatal(preview, err)
	}
	recovered, err := a.Repo.DramaKnowledgePreviewRecord(ctx, scope, target, request.TaskType, request.ID, preview.QueryDigest)
	if err != nil || recovered.Selection.Pin != preview.Selection.Pin {
		t.Fatal(recovered, err)
	}
	conflict := request
	conflict.Goal = "new full requirement"
	if _, err = a.Repo.DramaKnowledgePreview(ctx, scope, conflict); err == nil {
		t.Fatal("same preview id replaced original goal")
	}
	var stored []byte
	if err = s.Pool.QueryRow(ctx, `SELECT to_jsonb(p) FROM drama_knowledge_previews p WHERE command_id=$1`, request.ID).Scan(&stored); err != nil || strings.Contains(string(stored), m.Summary) || strings.Contains(string(stored), "metadata-not-fetched") || strings.Contains(string(stored), `"goal"`) {
		t.Fatal("preview copied original body/goal", string(stored), err)
	}
	in := dramaE2EPrepare(target, "episode.draft")
	in.Goal = "tone"
	in.KnowledgePreview = &preview.Selection.Pin
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, dramaGuardConfiguration)
	if err != nil || len(prepared.KnowledgeSelections) != 1 || strings.Contains(string(marshal(prepared)), m.Summary) {
		t.Fatal("prepare did not freeze refs only", prepared, err)
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, dramaGuardConfiguration)
	run, err := a.Repo.Transition(ctx, admitted.RunID, Running, "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := a.Repo.DramaContext(ctx, run)
	if err != nil {
		t.Fatal(err)
	}
	docs, err := a.Repo.LoadDramaKnowledge(ctx, run, b)
	if err != nil || len(docs) != 1 {
		t.Fatal(docs, err)
	}
	usage, err := a.Repo.DramaKnowledgeUsage(ctx, scope, admitted.PlanID, admitted.TaskID, admitted.Generation)
	if err != nil || len(usage.Usages) != 0 || len(usage.Previews) != 1 || usage.Previews[0].QueryDigest != preview.QueryDigest {
		t.Fatal("selection falsely claimed actual attempt usage or lost original recovery metadata", usage, err)
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	inherited := preview.Selection
	inherited.Inherited = true
	if docs, err = loadDramaKnowledgeTextsTx(ctx, tx, scope, target, "script.audit", "different downstream goal", []DramaKnowledgeSelection{inherited}, &creativeteam.RuntimeBinding{Legacy: true}); err != nil || len(docs) != 0 {
		t.Fatal("disabled downstream reinjected body or required direct policy", docs, err)
	}
	if _, err = tx.Exec(ctx, `UPDATE knowledge_memes SET document=jsonb_set(document,'{summary}',to_jsonb($3::text)) WHERE workspace_id=$1 AND id=$2`, p.WorkspaceID, m.ID, "changed without revision"); err != nil {
		t.Fatal(err)
	}
	if err = ValidateDramaKnowledgeSelectionsTx(ctx, tx, scope, target, "episode.draft", "tone", b.KnowledgeSelections, b.CreativeTeam); err == nil {
		t.Fatal("current full body drift accepted")
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	_, err = s.KnowledgeModelInputCommand(ctx, p, m.ID, data.KnowledgeModelInputCommand{CommandID: uuid.NewString(), Action: "withdraw", ExpectedRevision: m.Revision, ExpectedPermissionRevision: m.ModelInputPermission.Revision})
	if err != nil {
		t.Fatal(err)
	}
	old, err := a.Repo.DramaKnowledgePreviewRecord(ctx, scope, target, request.TaskType, request.ID, preview.QueryDigest)
	if err != nil || old.Usable || len(old.Sources) != 0 || old.Selection.Pin != preview.Selection.Pin {
		t.Fatal("withdrawal lost metadata or filled old pin with new body", old, err)
	}
	if _, err = a.Repo.LoadDramaKnowledge(ctx, run, b); err == nil {
		t.Fatal("withdrawn knowledge still authorized original task")
	}
	if strings.Contains(string(marshal(old)), m.Summary) {
		t.Fatal("invalid old preview disclosed body")
	}
	var meta map[string]any
	if json.Unmarshal(marshal(old), &meta) != nil {
		t.Fatal("preview JSON")
	}
}

func TestDramaKnowledgePGConcurrentOriginalPreviewAndNoWriteReads(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target, other := create("同一批次原目标。"), create("另一个目标。")
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	if _, err := a.Repo.DramaKnowledgeSources(ctx, scope, target, "episode.draft", "", ""); err == nil {
		t.Fatal("default disabled role read workspace source bodies")
	}
	d := creativeTeamTestDefinition("episode_writer", "固定知识仅作创作建议。")
	d.KnowledgePolicy = creativeteam.RetrievalPolicy{Mode: "confirmed_workspace", MaxEntries: 3, MaxCharacters: 12000}
	creativeTeamTestPublish(t, s, p, d, 0, 0)
	m := dramaKnowledgeGrant(t, s, p)
	ref, err := data.KnowledgeReferenceForMeme(m, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	in := DramaKnowledgePreviewRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: target, TaskType: "episode.draft", Goal: " original complete goal ", Entries: []data.KnowledgeReference{ref}}
	type result struct {
		preview DramaKnowledgePreview
		err     error
	}
	results := make(chan result, 4)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); v, e := a.Repo.DramaKnowledgePreview(ctx, scope, in); results <- result{v, e} }()
	}
	wg.Wait()
	close(results)
	var pin DramaKnowledgePreviewPin
	for v := range results {
		if v.err != nil || !v.preview.Usable {
			t.Fatal(v.preview, v.err)
		}
		if pin.ID == "" {
			pin = v.preview.Selection.Pin
		}
		if v.preview.Selection.Pin != pin {
			t.Fatal("same id allocated different pins")
		}
	}
	var previews, runs, attempts, prepares int
	counts := func() {
		t.Helper()
		if err = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM drama_knowledge_previews),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts),(SELECT count(*) FROM drama_agent_prepares)`).Scan(&previews, &runs, &attempts, &prepares); err != nil {
			t.Fatal(err)
		}
	}
	counts()
	if previews != 1 || runs != 0 || attempts != 0 || prepares != 0 {
		t.Fatal("preview performed execution or duplicate write", previews, runs, attempts, prepares)
	}
	for i := 0; i < 2; i++ {
		if _, err = a.Repo.DramaKnowledgeSources(ctx, scope, target, in.TaskType, "", ""); err != nil {
			t.Fatal(err)
		}
		if _, err = a.Repo.DramaKnowledgePreviewRecord(ctx, scope, target, in.TaskType, pin.ID, imageHash([]byte(strings.TrimSpace(in.Goal)))); err != nil {
			t.Fatal(err)
		}
	}
	counts()
	if previews != 1 || runs != 0 || attempts != 0 || prepares != 0 {
		t.Fatal("GET wrote or prepared execution", previews, runs, attempts, prepares)
	}
	wrong := in
	wrong.TargetObjectID = other
	if _, err = a.Repo.DramaKnowledgePreview(ctx, scope, wrong); err == nil {
		t.Fatal("same id changed original target")
	}
	if _, err = a.Repo.DramaKnowledgePreviewRecord(ctx, scope, target, in.TaskType, pin.ID, imageHash([]byte("changed full goal"))); err == nil {
		t.Fatal("recovery borrowed current goal")
	}
	wrong = in
	wrong.ID = uuid.NewString()
	wrong.Entries = append(wrong.Entries, ref)
	if _, err = a.Repo.DramaKnowledgePreview(ctx, scope, wrong); err == nil {
		t.Fatal("duplicate source silently reduced to one")
	}
	counts()
	if previews != 1 {
		t.Fatal("rejected preview persisted a replacement", previews)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.DramaKnowledgePreviewRecord(ctx, scope, target, in.TaskType, pin.ID, imageHash([]byte(strings.TrimSpace(in.Goal)))); err == nil {
		t.Fatal("original author with revoked membership still recovered source")
	}
}
