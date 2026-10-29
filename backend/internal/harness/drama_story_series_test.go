package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"orafo/internal/domain"
	"orafo/internal/drama"
	"orafo/internal/gateway"
)

func TestDramaStorySeriesContextCostOldRunsAndActualReadContract(t *testing.T) {
	_, b := dramaRuntimeFixture()
	if dramaStorySeriesInstructions(b) != "" {
		t.Fatal("old Run acquired a new instruction")
	}
	bytes, items := dramaContextCost(b.Resources, nil)
	if bytes != len(marshal(b.Resources)) || items != len(b.Resources)+1 {
		t.Fatal("old context cost changed")
	}
	b.Resources[0].InputRefID = "script-source"
	series := &DramaStorySeriesContext{SchemaVersion: 1, Interpretation: "editorial_metadata_and_complete_fixed_scripts_not_observation", Selection: domain.StorySeriesSelection{ID: domain.ID(), Revision: 1, Digest: strings.Repeat("a", 64)}, Count: 1, ManifestJSON: "{}", Documents: []DramaStorySeriesFrozenDocument{{MemberID: domain.ID(), Pin: domain.StorySeriesMember{ID: domain.ID(), ProjectID: domain.ID(), BranchID: domain.ID(), EntityID: domain.ID(), ScriptID: domain.ID(), Revision: 1, EntityRevision: 1, DocumentSHA256: strings.Repeat("a", 64), EpisodeOrder: 1}, DocumentJSON: "{\"fullOriginal\":true}"}}, Projection: domain.StorySeriesProjection{Members: []domain.StoryStateRecordStatus{}, Knowledge: []domain.StoryStateRecordStatus{}, Debts: []domain.StoryStateRecordStatus{}, Issues: []domain.StorySeriesIssue{}, Ready: true}}
	b.StorySeries = series
	read, err := dramaReadFrozen(b, dramaReadArgs{InputRefID: "script-source"}, "series-read", nil)
	if err != nil || read.StorySeriesContext == nil || read.StorySeriesContext.Documents[0].DocumentJSON != series.Documents[0].DocumentJSON {
		t.Fatal("actual source tool omitted complete series", read, err)
	}
	if err = drama.ValidateResult("drama.script.revision.read", marshal(read)); err != nil {
		t.Fatal(err)
	}
	bytes, items = dramaContextCost(b.Resources, series)
	if bytes != len(marshal(b.Resources))+len(marshal(series)) || items != len(b.Resources)+2 {
		t.Fatal("hidden source did not count toward exact limits")
	}
	var projected map[string]any
	if json.Unmarshal(marshal(dramaPreparedPublic(DramaPrepared{StorySeries: series})), &projected) != nil || strings.Contains(string(marshal(projected)), "fullOriginal") {
		t.Fatal("prepared receipt leaked a second cross-project prose copy")
	}
	if dramaSeriesSummary(series).ContextDigest != dramaHash(series) {
		t.Fatal("summary lost exact context identity")
	}
}

func TestDramaStorySeriesPGOriginalWireLimitsAndChangedSourceStop(t *testing.T) {
	a, s, p, project, _ := productionFixture(t)
	ctx := context.Background()
	a.DramaDeveloperAuthorize = professionalSyntheticDeveloper(p)
	second, err := s.CreateProject(ctx, p, "联合原稿第二工程", "narrative", "")
	if err != nil {
		t.Fatal(err)
	}
	blocks, scenes := directorSourceTestBlocks()
	target, script, revision := directorSourceTestEntity(t, s, p, project, "script", blocks, scenes)
	otherBlocks, otherScenes := directorSourceTestBlocks()
	otherBlocks[1].Text = "第二份原稿的独有原文，必须通过实际工具送达。"
	otherTarget, otherScript, _ := directorSourceTestEntity(t, s, p, second, "script", otherBlocks, otherScenes)
	series := domain.StorySeries{SchemaVersion: 1, Title: "固定两份原稿", Members: []domain.StorySeriesMember{}, Subjects: []domain.StorySeriesSubject{}, Knowledge: []domain.StorySeriesKnowledge{}, Debts: []domain.StorySeriesDebt{}}
	for i, input := range []struct {
		project        domain.Project
		entity, script string
	}{{project, target, script}, {second, otherTarget, otherScript}} {
		src, e := s.StorySeriesSource(ctx, p, project.ID, project.BranchID, domain.StorySeriesMember{ID: domain.ID(), ProjectID: input.project.ID, BranchID: input.project.BranchID, EntityID: input.entity, ScriptID: input.script, EpisodeOrder: i + 1})
		if e != nil {
			t.Fatal(e)
		}
		series.Members = append(series.Members, src.Pin)
	}
	seriesID := domain.ID()
	command := domain.Command{CommandID: domain.ID(), CorrelationID: domain.ID(), Type: domain.StorySeriesSaveCommand, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{}}, ExpectedRevisions: map[string]int64{seriesID: 0}, Payload: marshal(domain.Row{"id": seriesID, "document": series})}
	if _, err = s.Execute(ctx, p, command); err != nil {
		t.Fatal(err)
	}
	view, err := s.StorySeries(ctx, p, project.ID, project.BranchID, seriesID)
	if err != nil {
		t.Fatal(err)
	}
	selection := &domain.StorySeriesSelection{ID: seriesID, Revision: view.Revision, Digest: view.Digest}
	var calls atomic.Int32
	var inputDigest string
	payload := professionalPayloadFixtures(t)["episode_writer"]
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []gateway.Message `json:"messages"`
		}
		if r.URL.Path != "/v1/chat/completions" || json.NewDecoder(r.Body).Decode(&request) != nil {
			t.Error("unexpected local provider request")
			http.Error(w, "bad request", 400)
			return
		}
		n := calls.Add(1)
		switch n {
		case 1:
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("series-wire-read", "drama_professional_input_read", map[string]any{"inputRefId": "professional-source"})}, "")
		case 2:
			var read professionalRead
			actual := canvasObservedTool(t, request.Messages, "series-wire-read")
			if json.Unmarshal(marshal(actual), &read) != nil || read.StorySeriesContext == nil || read.StorySeriesContext.Count != 2 || len(read.StorySeriesContext.Documents) != 2 || !strings.Contains(string(marshal(read.StorySeriesContext)), otherBlocks[1].Text) || !read.Coverage.Complete || read.Coverage.ReadReceiptID != "series-wire-read" {
				t.Error("original Attempt did not consume both complete fixed scripts", actual)
				http.Error(w, "missing actual source read", 400)
				return
			}
			payload["evidence"] = map[string]any{"sourceRefIds": []string{"professional-source"}, "readReceiptIds": []string{read.Coverage.ReadReceiptID}}
			canvasMockReply(w, n, []gateway.ToolCall{canvasToolReply("series-wire-submit", "drama_professional_episode_writer_submit", map[string]any{"expectedInputDigest": inputDigest, "payload": payload, "replacesProposalId": nil})}, "")
		case 3:
			submission := canvasObservedTool(t, request.Messages, "series-wire-submit")
			if submission["notApplied"] != true || submission["proposalRefId"] == nil || submission["inputDigest"] != inputDigest {
				t.Error("missing real durable submission", submission)
				http.Error(w, "missing original submission", 400)
				return
			}
			canvasMockReply(w, n, nil, dramaE2ERoleResult("professional.episode_writer", inputDigest, payload))
		default:
			t.Error("unexpected additional model dispatch", n)
			http.Error(w, "extra step", 500)
		}
	}))
	defer provider.Close()
	a.Gateway = &gateway.Gateway{Text: gateway.Channel{Endpoint: provider.URL + "/v1/chat/completions", Model: "series-local-fixture", APIKey: "loopback-only", AllowHTTP: true}, Client: provider.Client()}
	_, configuration, err := a.Gateway.MethodConfiguration("text.generate")
	if err != nil {
		t.Fatal(err)
	}
	creativeTeamTestPublish(t, s, p, creativeTeamTestDefinition("episode_writer", "只依本次完整原稿提出待审方案。"), 0, 0)
	scope := dramaGuardScope(a, p.WorkspaceID, project.ID, project.BranchID, p.UserID, target)
	in := dramaE2EPrepare(target, "professional.episode_writer")
	in.ExpectedObjectRevision = revision
	legacy, err := a.Repo.PrepareDrama(ctx, scope, in, configuration)
	if err != nil || legacy.StorySeries != nil {
		t.Fatal("unselected prepare changed", err)
	}
	in.CommandID = domain.ID()
	in.StorySeriesSelection = selection
	prepared, err := a.Repo.PrepareDrama(ctx, scope, in, configuration)
	if err != nil || prepared.StorySeries == nil || prepared.StorySeries.Count != 2 || prepared.InputDigest == legacy.InputDigest || dramaHash(prepared.Resources[0]) != dramaHash(legacy.Resources[0]) {
		t.Fatal("series altered canonical source identity or lost intent binding", err)
	}
	inputDigest = prepared.InputDigest
	tooSmall := in
	tooSmall.CommandID = domain.ID()
	tooSmall.Limits = map[string]int{}
	for k, v := range in.Limits {
		tooSmall.Limits[k] = v
	}
	tooSmall.Limits["maxContextItems"] = 3
	if _, err = a.Repo.PrepareDrama(ctx, scope, tooSmall, configuration); err == nil || calls.Load() != 0 {
		t.Fatal("complete member count bypassed prepare limits", err, calls.Load())
	}
	admitted := dramaE2EAdmit(t, a, scope, prepared, configuration)
	tick, err := a.ProductionReconcile(ctx, ProductionTickInput{PlanID: admitted.PlanID})
	if err != nil || len(tick.Dispatch) != 1 || tick.Dispatch[0].RunID != admitted.RunID {
		t.Fatal("original coordinator dispatch", tick, err)
	}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Running, "owned series wire fixture"); err != nil {
		t.Fatal(err)
	}
	for step := 1; step <= 3; step++ {
		result, e := a.ExecuteStep(ctx, StepInput{RunID: admitted.RunID, Step: step})
		want := "continue"
		if step == 3 {
			want = "completed"
		}
		if e != nil || result.Outcome != want {
			t.Fatal(step, result, e)
		}
	}
	if _, err = a.Repo.Transition(ctx, admitted.RunID, Succeeded, "original fixed series final complete"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.ProductionFinish(ctx, tick.Dispatch[0]); err != nil {
		t.Fatal(err)
	}
	run, err := a.Repo.Get(ctx, admitted.RunID)
	if err != nil || run.State != Succeeded || calls.Load() != 3 {
		t.Fatal("original Run not complete", run.State, err, calls.Load())
	}
	plan, err := a.Repo.Production(ctx, admitted.PlanID)
	if err != nil || len(plan.Artifacts) != 1 || !plan.Artifacts[0].ContractPassed || plan.Artifacts[0].Disposition != "delivered" || plan.Artifacts[0].RunID != admitted.RunID {
		t.Fatal("original series artifact not delivered", plan, err)
	}
	// A second original prepare exists before the other manuscript changes.
	in.CommandID = domain.ID()
	stale, err := a.Repo.PrepareDrama(ctx, scope, in, configuration)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE script_documents SET revision=revision+1,document=jsonb_set(document,'{blocks,1,text}',to_jsonb($2::text)) WHERE id=$1`, otherScript, "已经换版的新原文"); err != nil {
		t.Fatal(err)
	}
	if _, err = a.Repo.AdmitDrama(ctx, scope, DramaAdmitRequest{CommandID: domain.ID(), PrepareCommandID: stale.CommandID, ExpectedInputDigest: stale.InputDigest, ApproveTextCalls: in.Budget.MaxSteps, ApproveOutputTokensPerCall: in.Budget.MaxOutputTokens}, configuration); err == nil {
		t.Fatal("changed cross-project source admitted")
	}
	if _, err = a.Repo.DramaContext(ctx, run); err == nil {
		t.Fatal("old selected Run regained live access after source changed")
	}
	if calls.Load() != 3 {
		t.Fatal("source conflict redispatched a model")
	}
}
