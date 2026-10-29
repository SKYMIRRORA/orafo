package httpapi

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestStoryStateHTTPFullZIPReopensCharacterAndPreservesOriginalEvidence(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "故事状态完整工程回开", "password": "story-state-zip-test-only"}, nil, "")
	session := asRow(t, setup, 201)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(session, "csrfToken")
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "三集秘密与伏笔", "kind": "blank"}, cookie, csrf), 201)
	projectID, branchID := domain.String(project, "id"), domain.String(project, "branchId")
	principal := data.Principal{UserID: domain.String(domain.DecodeRow(session["user"]), "id"), WorkspaceID: domain.String(project, "workspaceId"), Role: "owner"}
	scriptID, entityID, characterID := domain.ID(), domain.ID(), domain.ID()
	command := func(kind string, payload domain.Row, expected map[string]int64) {
		t.Helper()
		raw, _ := json.Marshal(payload)
		c := domain.Command{CommandID: domain.ID(), CorrelationID: domain.ID(), SchemaVersion: 1, Type: kind, WorkspaceID: principal.WorkspaceID, ProjectID: projectID, BranchID: branchID, Actor: domain.Actor{Kind: "user", ID: principal.UserID}, Scope: domain.Scope{EntityIDs: []string{entityID}}, ExpectedRevisions: expected, Payload: raw}
		asRow(t, request(api, "POST", "/api/v1/projects/"+projectID+"/commands", c, cookie, csrf), 200)
	}
	command("entity.create", domain.Row{"id": characterID, "type": "character", "title": "林禾", "content": "人物设定", "properties": domain.Row{}}, nil)
	command("entity.create", domain.Row{"id": entityID, "type": "script", "title": "正文", "content": "", "properties": domain.Row{}}, nil)
	document := domain.ParseScript("第一集：林禾看见歪针补丁。\n\n第二集：林禾得知母亲来过。\n\n第三集：林禾说出秘密。", false)
	command("script.initialize", domain.Row{"id": scriptID, "entityId": entityID, "blocks": document.Blocks, "scenes": document.Scenes}, map[string]int64{entityID: 1})
	current, err := store.StoryState(ctx, principal, projectID, branchID, scriptID)
	if err != nil {
		t.Fatal(err)
	}
	anchor := func(index int) domain.ScriptAnchor {
		block := current.Document.Blocks[index]
		return domain.ScriptAnchor{SourceScriptID: scriptID, SourceBranchID: branchID, ScriptRevision: current.Revision, BlockID: block.ID, BlockContentRevision: block.ContentRevision, BlockSHA256: domain.ScriptHash(block.Text), Start: 0, End: len([]rune(block.Text)), OffsetUnit: "unicode_scalar", Quote: block.Text, SHA256: domain.ScriptHash(block.Text)}
	}
	factID, learned := domain.ID(), 2
	state := domain.StoryState{SchemaVersion: 1, Facts: []domain.StoryFact{{ID: factID, Claim: "母亲曾经来过", Evidence: []domain.ScriptAnchor{anchor(1)}}}, Knowledge: []domain.StoryKnowledge{{ID: domain.ID(), FactID: factID, SubjectKind: "character", SubjectID: characterID, State: "known", AcquiredAt: anchor(1), Uses: []domain.ScriptAnchor{anchor(2)}, AcquiredOrder: &learned, UseOrders: []int{3}}}, Obligations: []domain.StoryObligation{{ID: domain.ID(), Promise: "解释补丁来历", Setup: []domain.ScriptAnchor{anchor(0)}, PayoffPlan: "第二集揭晓", Payoff: []domain.ScriptAnchor{anchor(1)}, Disposition: "completed", Reason: "已登记实际回收正文"}}}
	command("script.story-state.save", domain.Row{"id": scriptID, "state": state}, map[string]int64{scriptID: 1})
	original, err := store.StoryState(ctx, principal, projectID, branchID, scriptID)
	if err != nil || len(original.Projection.Issues) != 0 {
		t.Fatal("original state not current", err, original.Projection)
	}
	snapshot, err := store.Snapshot(ctx, principal, projectID)
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/projects/" + projectID
	version := asRow(t, request(api, "POST", base+"/creation-versions", domain.Row{"operationId": domain.ID(), "name": "固定故事状态版", "branchId": branchID, "expectedRevision": snapshot.Project.Revision}, cookie, csrf), 201)
	archive := request(api, "GET", base+"/creation-versions/"+domain.String(version, "id")+"/archive", nil, cookie, "")
	if archive.Code != 200 {
		t.Fatal(archive.Code, archive.Body.String())
	}
	operation := domain.ID()
	imported := asRow(t, importRequest(api, archive.Body.Bytes(), "回开继续编剧", operation, cookie, csrf), 201)
	reopenedProject, idMap := domain.DecodeRow(imported["project"]), domain.DecodeRow(imported["idMap"])
	reopenedID, reopenedBranch := domain.String(reopenedProject, "id"), domain.String(reopenedProject, "branchId")
	mappedScript, mappedCharacter := domain.String(idMap, scriptID), domain.String(idMap, characterID)
	response := request(api, "GET", "/api/v1/projects/"+reopenedID+"/scripts/"+mappedScript+"/story-state?branchId="+reopenedBranch, nil, cookie, "")
	if response.Code != 200 {
		t.Fatal(response.Code, response.Body.String())
	}
	var reopened data.StoryStateContext
	if err = json.Unmarshal(response.Body.Bytes(), &reopened); err != nil {
		t.Fatal(err)
	}
	expected := state
	expected.Knowledge = append([]domain.StoryKnowledge(nil), state.Knowledge...)
	expected.Knowledge[0].SubjectID = mappedCharacter
	if mappedCharacter == characterID || !reflect.DeepEqual(reopened.Document.StoryState, &expected) {
		t.Fatal("ZIP failed to remap the live character without rewriting original evidence", mappedCharacter, reopened.Document.StoryState)
	}
	if len(reopened.Characters) != 1 || reopened.Characters[0]["id"] != mappedCharacter {
		t.Fatal("reopened character cannot be resolved", reopened.Characters)
	}
	if reopened.Projection.Facts[0].State != "needs_review" || reopened.Projection.Knowledge[0].State != "needs_review" || reopened.Projection.Obligations[0].State != "needs_review" {
		t.Fatal("import silently renewed original evidence", reopened.Projection)
	}
	replay := asRow(t, importRequest(api, archive.Body.Bytes(), "回开继续编剧", operation, cookie, csrf), 200)
	if replay["replayed"] != true || domain.String(domain.DecodeRow(replay["project"]), "id") != reopenedID {
		t.Fatal("same ZIP intent created another project", replay)
	}
	after, err := store.StoryState(ctx, principal, projectID, branchID, scriptID)
	if err != nil || !reflect.DeepEqual(after.Document, original.Document) {
		t.Fatal("roundtrip mutated original", err)
	}
	var runs int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE project_id=$1 OR project_id=$2`, projectID, reopenedID).Scan(&runs); err != nil || runs != 0 {
		t.Fatal("ZIP dispatched creative work", runs, err)
	}
}
