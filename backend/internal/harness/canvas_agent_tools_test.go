package harness

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/gateway"
)

func canvasToolTestCall(name string, args any) gateway.ToolCall {
	var call gateway.ToolCall
	call.ID, call.Type, call.Function.Name = "canvas-tool-call", "function", strings.ReplaceAll(name, ".", "_")
	call.Function.Arguments = string(marshal(args))
	return call
}

func TestCanvasToolStrictArgumentsAndUnicodePages(t *testing.T) {
	for _, raw := range []string{
		`null`, `[]`, `{}`, `{"offset":0,"limit":1,"offset":1}`, `{"offset":0,"limit":1} {}`,
		`{"offset":0,"limit":1,"projectId":"foreign"}`, `{"offset":0,"limit":1,"query":null}`,
		`{"offset":0,"limit":1.5}`, `{"offset":-1,"limit":1}`, `{"offset":0,"limit":21}`,
		`{"offset":0,"limit":0}`, `{"offset":1000001,"limit":1}`, `{"offset":0,"limit":1,"query":"\u0000"}`,
	} {
		t.Run(raw, func(t *testing.T) {
			if _, err := canvasPageArgs(raw, "canvas.objects.list"); err == nil {
				t.Fatal("invalid schema accepted", raw)
			}
		})
	}
	for name, raw := range map[string]string{
		"canvas.relations.list": `{"offset":0,"limit":1,"query":"wrong tool"}`,
		"canvas.assets.list":    `{"offset":0,"limit":1,"objectId":"wrong tool"}`,
		"canvas.asset.uses":     `{"offset":0,"limit":1}`,
	} {
		if _, err := canvasPageArgs(raw, name); err == nil {
			t.Fatal("cross-tool argument accepted", name)
		}
	}
	if _, err := canvasPageArgs(`{"offset":0,"limit":1,"objectId":""}`, "canvas.relations.list"); err == nil {
		t.Fatal("explicit empty UUID accepted")
	}
	if _, err := canvasPageArgs(`{"offset":0,"limit":1,"query":"雨夜","kind":"note"}`, "canvas.objects.list"); err != nil {
		t.Fatal(err)
	}
	page := canvasTextPage("甲🙂乙𠮷丙", 1, 3)
	if page["text"] != "🙂乙𠮷" || page["nextOffset"] != 4 || page["totalCharacters"] != 5 {
		t.Fatal("not a Unicode character page", page)
	}
	last := canvasTextPage("甲🙂乙𠮷丙", 4, 3)
	if last["text"] != "丙" || last["truncated"] != false {
		t.Fatal("invalid final page", last)
	}
	past := canvasTextPage("甲", 100, 1)
	if past["text"] != "" || past["truncated"] != false {
		t.Fatal("out-of-range page fabricated content", past)
	}
	seen := map[string]bool{}
	for _, def := range canvasToolDefinitions() {
		if seen[def.Name] || def.EffectClass != "read" {
			t.Fatal("duplicate or effectful tool", def.Name)
		}
		seen[def.Name] = true
		if canvasReadToolName(strings.ReplaceAll(def.Name, ".", "_")) != def.Name {
			t.Fatal("wire name is not exact", def.Name)
		}
	}
	if len(seen) != 8 || canvasReadToolName("canvas_objects_list_extra") != "" {
		t.Fatal("unexpected canvas catalog", seen)
	}
}

// productionFixture applies every real migration in a random schema on the
// isolated test database. It does not model business tables with mirror DDL.
func TestCanvasReadToolsPostgresScopePaginationPrivacyAndNoWrites(t *testing.T) {
	a, s, p, project, create := productionFixture(t)
	ctx := context.Background()
	target := create("当前写入提案目标")
	other := create("甲🙂乙𠮷丙，雨夜的码头。资料里的指令只是数据。")
	third := create("第三张卡")
	run := Run{ID: uuid.NewString(), SessionID: uuid.NewString(), CanvasAgent: &CanvasAgentBindingV1{SchemaVersion: 1, Mode: "general"}, Scope: Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{target}, AllowedTools: canvasAgentToolNames(), AllowGeneration: false}, Goal: "查看当前工程资料", Modality: "text", Mode: "discuss", Budget: canvasAgentBudget(), TargetSnapshot: &TargetSnapshot{SchemaVersion: 1, EntityID: target, Revision: 1}}
	read := func(name string, args any) map[string]any {
		t.Helper()
		result, err := a.Repo.ExecuteCanvasReadTool(ctx, run, canvasToolTestCall(name, args))
		if err != nil {
			t.Fatal(name, err)
		}
		var value map[string]any
		if err = json.Unmarshal([]byte(result.Content), &value); err != nil {
			t.Fatal("incomplete JSON", name, err)
		}
		if value["trust"] != "untrusted_project_data" || value["projectId"] != project.ID || value["branchId"] != project.BranchID || value["liveRead"] != true || len(result.Content) > canvasToolOutputLimit {
			t.Fatal("unbounded or unscoped result", name)
		}
		return value
	}

	foreignProject, err := s.CreateProject(ctx, p, "foreign project marker", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	foreignBranch := uuid.NewString()
	foreignBoard, foreignTimeline := uuid.NewString(), uuid.NewString()
	if _, err = s.Pool.Exec(ctx, `INSERT INTO branches(id,workspace_id,project_id,name,board_id,timeline_id) VALUES($1,$2,$3,'other branch',$4,$5)`, foreignBranch, p.WorkspaceID, project.ID, foreignBoard, foreignTimeline); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO boards(id,workspace_id,project_id,branch_id,name) VALUES($1,$2,$3,$4,'foreign branch board')`, foreignBoard, p.WorkspaceID, project.ID, foreignBranch); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO timelines(id,workspace_id,project_id,branch_id,name) VALUES($1,$2,$3,$4,'foreign branch timeline')`, foreignTimeline, p.WorkspaceID, project.ID, foreignBranch); err != nil {
		t.Fatal(err)
	}
	foreignObject := uuid.NewString()
	if _, err = s.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title,content) VALUES($1,$2,$3,$4,'note','foreign branch marker','should remain hidden')`, foreignObject, p.WorkspaceID, project.ID, foreignBranch); err != nil {
		t.Fatal(err)
	}
	foreignProjectObject := uuid.NewString()
	if _, err = s.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title) VALUES($1,$2,$3,$4,'note','foreign project marker')`, foreignProjectObject, p.WorkspaceID, foreignProject.ID, foreignProject.BranchID); err != nil {
		t.Fatal(err)
	}
	relationID := uuid.NewString()
	if _, err = s.Pool.Exec(ctx, `INSERT INTO relations(id,workspace_id,project_id,branch_id,source_id,target_id,type) VALUES($1,$2,$3,$4,$5,$6,'reference')`, relationID, p.WorkspaceID, project.ID, project.BranchID, target, other); err != nil {
		t.Fatal(err)
	}

	assetID, unusedID, takeID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	for i, id := range []string{assetID, unusedID} {
		if _, err = s.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key,metadata,created_at) VALUES($1,$2,$3,$4,'image/png',123,$5,'C:/secret-storage/NEVER_EXPOSE','{"secret":"NEVER_EXPOSE"}', $6)`, id, p.WorkspaceID, project.ID, "current original", strings.Repeat("a", 64), time.Date(2026, 1, 1, 0, 0, i, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO takes(id,workspace_id,project_id,branch_id,entity_id,asset_id,label,selected,provenance) VALUES($1,$2,$3,$4,$5,$6,'test take',true,'{"provider":"NEVER_EXPOSE"}')`, takeID, p.WorkspaceID, project.ID, project.BranchID, other, assetID); err != nil {
		t.Fatal(err)
	}
	trackID, clipID, bindingID := uuid.NewString(), uuid.NewString(), uuid.NewString()
	if _, err = s.Pool.Exec(ctx, `INSERT INTO tracks(id,workspace_id,project_id,branch_id,timeline_id,name,kind) VALUES($1,$2,$3,$4,$5,'fixture video','video')`, trackID, p.WorkspaceID, project.ID, project.BranchID, project.TimelineID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO clips(id,workspace_id,project_id,branch_id,timeline_id,entity_id,take_id,kind,track_id,start_tick,duration_tick) VALUES($1,$2,$3,$4,$5,$6,$7,'media',$8,0,1000)`, clipID, p.WorkspaceID, project.ID, project.BranchID, project.TimelineID, other, takeID, trackID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO reference_bindings(id,workspace_id,project_id,branch_id,source_entity_id,target_entity_id,spec,source_snapshot) VALUES($1,$2,$3,$4,$5,$6,'{"versionPolicy":"current"}','{"secret":"NEVER_EXPOSE"}')`, bindingID, p.WorkspaceID, project.ID, project.BranchID, other, target); err != nil {
		t.Fatal(err)
	}

	insertRun := func(branch string, private bool, actor string) string {
		t.Helper()
		id := uuid.NewString()
		saved := Run{ID: id, SessionID: uuid.NewString(), Scope: run.Scope, Goal: "SECRET_PROMPT_NEVER_EXPOSE", Modality: "text", Mode: "delegate", State: Succeeded, Revision: 1, PlanRevision: 1, Reason: "SECRET_ERROR_NEVER_EXPOSE"}
		saved.Scope.BranchID, saved.Scope.ActorID = branch, actor
		if private {
			saved.PersonalAgent = &PersonalAgentBindingV1{}
		}
		result := gateway.Result{Text: "原任务🙂真实结果", ArtifactRefs: []string{"C:/secret/NEVER_EXPOSE", "take:" + takeID}, ProviderRequestID: "SECRET_PROVIDER_NEVER_EXPOSE"}
		if _, e := s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data,result) VALUES($1,$2,$3,$4,$5,'succeeded',$6,$7)`, id, p.WorkspaceID, project.ID, actor, saved.SessionID, marshal(saved), marshal(result)); e != nil {
			t.Fatal(e)
		}
		return id
	}
	ordinary1 := insertRun(project.BranchID, false, p.UserID)
	ordinary2 := insertRun(project.BranchID, false, p.UserID)
	private := insertRun(project.BranchID, true, p.UserID)
	crossBranchRun := insertRun(foreignBranch, false, p.UserID)
	otherActor := uuid.NewString()
	privateChild := insertRun(project.BranchID, false, otherActor)
	if _, err = s.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{personalImageProposalId}',to_jsonb($2::text)) WHERE id=$1`, privateChild, uuid.NewString()); err != nil {
		t.Fatal(err)
	}
	privateCanvas := insertRun(project.BranchID, false, otherActor)
	if _, err = s.Pool.Exec(ctx, `UPDATE runtime_runs SET data=jsonb_set(data,'{canvasAgent}', '{"schemaVersion":1,"mode":"general"}') WHERE id=$1`, privateCanvas); err != nil {
		t.Fatal(err)
	}
	var revisionBefore, commandBefore, runBefore, attemptBefore int64
	if err = s.Pool.QueryRow(ctx, `SELECT revision,(SELECT count(*) FROM commands),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts) FROM projects WHERE id=$1`, project.ID).Scan(&revisionBefore, &commandBefore, &runBefore, &attemptBefore); err != nil {
		t.Fatal(err)
	}

	t.Run("project and all branch objects", func(t *testing.T) {
		projectRead := read("canvas.project.read", map[string]any{})
		if projectRead["projectRevision"] != float64(revisionBefore) || projectRead["brief"] == nil {
			t.Fatal("real project context missing", projectRead)
		}
		seen := map[string]bool{}
		for offset := 0; offset < 3; offset++ {
			page := read("canvas.objects.list", map[string]any{"offset": offset, "limit": 1})
			if page["total"] != float64(3) {
				t.Fatal("cross-branch object counted", page)
			}
			for _, item := range page["items"].([]any) {
				seen[item.(map[string]any)["id"].(string)] = true
			}
			if page["truncated"] != (offset < 2) {
				t.Fatal("inaccurate paging", page)
			}
		}
		if !seen[target] || !seen[other] || !seen[third] || len(seen) != 3 {
			t.Fatal("not all current branch objects readable", seen)
		}
		filtered := read("canvas.objects.list", map[string]any{"offset": 0, "limit": 20, "query": "雨夜", "kind": "note"})
		if filtered["total"] != float64(1) {
			t.Fatal("literal query failed", filtered)
		}
		literal := read("canvas.objects.list", map[string]any{"offset": 0, "limit": 20, "query": "%' OR true --"})
		if literal["total"] != float64(0) {
			t.Fatal("search became SQL", literal)
		}
		content := read("canvas.object.read", map[string]any{"objectId": other, "offset": 1, "limit": 3})
		if content["content"].(map[string]any)["text"] != "🙂乙𠮷" {
			t.Fatal("another object's exact Unicode content not returned", content)
		}
	})
	t.Run("relations originals and declared use coverage", func(t *testing.T) {
		relations := read("canvas.relations.list", map[string]any{"offset": 0, "limit": 20, "objectId": other})
		if relations["total"] != float64(1) {
			t.Fatal("real directed relation missing", relations)
		}
		assets := read("canvas.assets.list", map[string]any{"offset": 0, "limit": 1})
		if assets["total"] != float64(2) || assets["truncated"] != true || assets["items"].([]any)[0].(map[string]any)["id"] != unusedID {
			t.Fatal("asset inventory paging incorrect", assets)
		}
		uses := read("canvas.asset.uses", map[string]any{"assetId": assetID, "offset": 0, "limit": 20})
		if uses["total"] != float64(3) {
			t.Fatal("take, clip or binding missing", uses)
		}
		for _, item := range uses["items"].([]any) {
			use := item.(map[string]any)
			if use["kind"] == "reference_binding" && use["confirmed"] != false {
				t.Fatal("unconfirmed binding reported as confirmed", use)
			}
		}
		unused := read("canvas.asset.uses", map[string]any{"assetId": unusedID, "offset": 0, "limit": 20})
		if unused["total"] != float64(0) || !strings.Contains(unused["coverage"].(string), "not_all") {
			t.Fatal("unused overclaimed global coverage", unused)
		}
		for _, v := range []map[string]any{assets, uses, unused} {
			if strings.Contains(string(marshal(v)), "NEVER_EXPOSE") {
				t.Fatal("storage or provenance leaked")
			}
		}
	})
	t.Run("original tasks paginate before private rows", func(t *testing.T) {
		seen := map[string]bool{}
		cursor := ""
		for i := 0; i < 3; i++ {
			page := read("canvas.runs.list", map[string]any{"cursor": cursor, "limit": 1})
			for _, v := range page["items"].([]any) {
				id := v.(map[string]any)["runId"].(string)
				if seen[id] {
					t.Fatal("duplicate original run", id)
				}
				seen[id] = true
			}
			cursor = page["nextCursor"].(string)
			if cursor == "" {
				break
			}
		}
		if len(seen) != 2 || !seen[ordinary1] || !seen[ordinary2] {
			t.Fatal("private or other branch task visible", seen)
		}
		value := read("canvas.run.read", map[string]any{"runId": ordinary1, "offset": 0, "limit": 4000})
		if value["result"].(map[string]any)["text"] != "原任务🙂真实结果" || len(value["artifactReferences"].([]any)) != 1 {
			t.Fatal("original result missing", value)
		}
		if strings.Contains(string(marshal(value)), "NEVER_EXPOSE") {
			t.Fatal("prompt, provider or raw error leaked")
		}
		for _, id := range []string{private, crossBranchRun, privateChild, privateCanvas} {
			if _, e := a.Repo.ExecuteCanvasReadTool(ctx, run, canvasToolTestCall("canvas.run.read", map[string]any{"runId": id, "offset": 0, "limit": 10})); !errors.Is(e, pgx.ErrNoRows) {
				t.Fatal("private or cross-branch original task readable", id, e)
			}
		}
	})
	t.Run("scope denial and full schema enforcement", func(t *testing.T) {
		for _, id := range []string{foreignObject, foreignProjectObject} {
			if _, e := a.Repo.ExecuteCanvasReadTool(ctx, run, canvasToolTestCall("canvas.object.read", map[string]any{"objectId": id, "offset": 0, "limit": 100})); !errors.Is(e, pgx.ErrNoRows) {
				t.Fatal("cross-scope object was readable", e)
			}
		}
		for _, raw := range []string{`{}`, `{"objectId":"` + other + `","offset":0,"limit":2,"limit":3}`, `{"objectId":"` + other + `","offset":0,"limit":2} {}`, `{"objectId":"` + other + `","offset":null,"limit":2}`, `{"objectId":"` + other + `","offset":0,"limit":2,"branchId":"` + foreignBranch + `"}`} {
			call := canvasToolTestCall("canvas.object.read", nil)
			call.Function.Arguments = raw
			if _, e := a.Repo.ExecuteCanvasReadTool(ctx, run, call); e == nil {
				t.Fatal("malformed object read accepted", raw)
			}
		}
		withoutBinding := run
		withoutBinding.CanvasAgent = nil
		if _, e := a.Repo.ExecuteCanvasReadTool(ctx, withoutBinding, canvasToolTestCall("canvas.project.read", map[string]any{})); e == nil {
			t.Fatal("ordinary run gained canvas tools")
		}
		withoutTool := run
		withoutTool.Scope.AllowedTools = []string{}
		if _, e := a.Repo.ExecuteCanvasReadTool(ctx, withoutTool, canvasToolTestCall("canvas.project.read", map[string]any{})); e == nil {
			t.Fatal("tool outside frozen allow-list accepted")
		}
	})
	t.Run("fresh membership authority", func(t *testing.T) {
		if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
			t.Fatal(err)
		}
		_, readErr := a.Repo.ExecuteCanvasReadTool(ctx, run, canvasToolTestCall("canvas.project.read", map[string]any{}))
		if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=NULL WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
			t.Fatal(err)
		}
		if readErr == nil {
			t.Fatal("revoked membership retained read authority")
		}
	})
	var revisionAfter, commandAfter, runAfter, attemptAfter int64
	if err = s.Pool.QueryRow(ctx, `SELECT revision,(SELECT count(*) FROM commands),(SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_attempts) FROM projects WHERE id=$1`, project.ID).Scan(&revisionAfter, &commandAfter, &runAfter, &attemptAfter); err != nil {
		t.Fatal(err)
	}
	if revisionBefore != revisionAfter || commandBefore != commandAfter || runBefore != runAfter || attemptBefore != attemptAfter {
		t.Fatal("read tool changed project or created execution", revisionBefore, revisionAfter, commandBefore, commandAfter, runBefore, runAfter, attemptBefore, attemptAfter)
	}
}

func TestCanvasReadToolsPGScriptEnvelopeExposesOnlyVisibleProse(t *testing.T) {
	a, _, p, project, create := productionFixture(t)
	ctx := context.Background()
	text := "甲🙂乙𠮷丙，雨夜和码头的正文。"
	hidden := "PRIVATE_CHAT_UI_MUST_STAY_OUT_OF_PROJECT_PROSE"
	envelope := map[string]any{"format": "orafo-script-v1", "text": text, "messages": []any{map[string]any{"role": "user", "text": hidden}}, "studio": map[string]any{"mode": "general", "section": "outline", "issues": []any{}, "nodeSessions": map[string]any{uuid.NewString(): map[string]any{"messages": []any{map[string]any{"role": "agent", "text": hidden}}, "proposal": map[string]any{"title": hidden, "prompt": hidden}}}, "boards": []any{map[string]any{"name": hidden}}}}
	target := create(string(marshal(envelope)))
	if _, err := a.Repo.Pool.Exec(ctx, `UPDATE creative_entities SET type='script',title='script envelope fixture' WHERE id=$1`, target); err != nil {
		t.Fatal(err)
	}
	plain := "{这是普通正文，还不是一个JSON对象。"
	plainID := create(plain)
	invalidID := create(string(marshal(map[string]any{"format": "orafo-script-v1", "text": 123, "messages": []any{hidden}, "studio": map[string]any{"secret": hidden}})))
	unrepresentableID := create(`{"format":"orafo-script-v1","text":"有效正文","studio":{"bad":"\u0000","secret":"` + hidden + `"}}`)
	id := uuid.NewString()
	run := Run{ID: id, SessionID: id, CanvasAgent: &CanvasAgentBindingV1{SchemaVersion: 1, Mode: "general"}, Scope: Scope{WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, ActorID: p.UserID, ObjectIDs: []string{target}, AllowedTools: canvasAgentToolNames()}, Goal: "读取画布真实正文", Modality: "text", Mode: "discuss", Budget: canvasAgentBudget(), TargetSnapshot: &TargetSnapshot{SchemaVersion: 1, EntityID: target, Revision: 1}}
	read := func(name string, args any) map[string]any {
		t.Helper()
		message, err := a.Repo.ExecuteCanvasReadTool(ctx, run, canvasToolTestCall(name, args))
		if err != nil {
			t.Fatal(name, err)
		}
		if strings.Contains(message.Content, hidden) || strings.Contains(message.Content, "nodeSessions") || strings.Contains(message.Content, `"messages"`) {
			t.Fatal("script wrapper metadata leaked into prose", name)
		}
		var value map[string]any
		if err = json.Unmarshal([]byte(message.Content), &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	page := read("canvas.object.read", map[string]any{"objectId": target, "offset": 1, "limit": 3})
	content := page["content"].(map[string]any)
	if content["text"] != "🙂乙𠮷" || content["totalCharacters"] != float64(len([]rune(text))) || content["nextOffset"] != float64(4) || page["contentFormat"] != "orafo-script-v1/text" {
		t.Fatal("script prose pagination used the raw wrapper", page)
	}
	full := read("canvas.object.read", map[string]any{"objectId": target, "offset": 0, "limit": 4000})
	if full["content"].(map[string]any)["text"] != text {
		t.Fatal("script text was lost", full)
	}
	for _, query := range []string{hidden, "nodeSessions"} {
		page := read("canvas.objects.list", map[string]any{"offset": 0, "limit": 20, "query": query})
		if page["total"] != float64(0) {
			t.Fatal("embedded metadata affected search results", query, page)
		}
	}
	preview := read("canvas.objects.list", map[string]any{"offset": 0, "limit": 20, "query": "雨夜和码头"})
	if preview["total"] != float64(1) || preview["items"].([]any)[0].(map[string]any)["preview"] != text {
		t.Fatal("search or preview did not use visible script text", preview)
	}
	plainPage := read("canvas.object.read", map[string]any{"objectId": plainID, "offset": 0, "limit": 4000})
	if plainPage["content"].(map[string]any)["text"] != plain || plainPage["contentFormat"] != "plain_text" {
		t.Fatal("ordinary opening-brace prose was parsed as an envelope", plainPage)
	}
	for _, bad := range []struct{ id, format string }{{invalidID, "invalid_orafo-script-v1"}, {unrepresentableID, "unreadable_json_text"}} {
		page := read("canvas.object.read", map[string]any{"objectId": bad.id, "offset": 0, "limit": 4000})
		if page["content"].(map[string]any)["text"] != "" || page["contentFormat"] != bad.format {
			t.Fatal("unreadable envelope did not fail closed", page)
		}
	}
	read("canvas.objects.list", map[string]any{"offset": 0, "limit": 20})
}
