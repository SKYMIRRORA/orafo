package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

// Separate empty schemas and media roots exercise the portable archive boundary:
// the receiver has no access to the source database rows or original files.
// This is still a local integration test, not a cross-machine browser test.
func TestCreationHTTPFixedVersionZIPReopensInEmptyWorkspaceAndEdits(t *testing.T) {
	sourceAPI, sourceStore := testAPI(t)
	targetAPI, targetStore := testAPI(t)
	ctx := context.Background()
	setup := func(api *Server, name string) (data.Principal, *http.Cookie, string) {
		t.Helper()
		response := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": name, "password": "creation-archive-test-only"}, nil, "")
		session := asRow(t, response, 201)
		return data.Principal{UserID: domain.String(domain.DecodeRow(session["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(session["workspace"]), "id"), Role: "owner"}, response.Result().Cookies()[0], domain.String(session, "csrfToken")
	}
	sourcePrincipal, sourceCookie, sourceCSRF := setup(sourceAPI, "完整工程来源")
	targetPrincipal, targetCookie, targetCSRF := setup(targetAPI, "空工作室接收者")
	if sourcePrincipal.WorkspaceID == targetPrincipal.WorkspaceID {
		t.Fatal("source and receiver must be different workspaces")
	}
	project := asRow(t, request(sourceAPI, "POST", "/api/v1/projects", domain.Row{"name": "可携带固定工程", "kind": "narrative"}, sourceCookie, sourceCSRF), 201)
	projectID, branchID, boardID := domain.String(project, "id"), domain.String(project, "branchId"), domain.String(project, "boardId")
	source, err := sourceStore.Snapshot(ctx, sourcePrincipal, projectID)
	if err != nil || len(source.Clips) == 0 {
		t.Fatal("missing source timeline", err)
	}
	clip := source.Clips[0]
	shotID, scriptID, noteID := domain.String(clip, "entityId"), "", domain.ID()
	var scriptRevision int64
	for _, entity := range source.Entities {
		if entity["type"] == "script" {
			scriptID, scriptRevision = domain.String(entity, "id"), int64(domain.Number(entity, "revision"))
			break
		}
	}
	if scriptID == "" {
		t.Fatal("narrative template must provide the primary script used by the UI")
	}
	command := func(api *Server, p data.Principal, cookie *http.Cookie, csrf, id, branch, kind string, payload domain.Row, expected map[string]int64, scope domain.Scope) {
		t.Helper()
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		cmd := domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: id, BranchID: branch, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: scope, ExpectedRevisions: expected, Payload: raw, CorrelationID: domain.ID()}
		proven := httpLeaseCommand(t, api, cookie, csrf, cmd)
		asRow(t, request(api, "POST", "/api/v1/projects/"+id+"/commands", proven, cookie, csrf), 200)
	}
	execute := func(kind string, payload domain.Row, expected map[string]int64) {
		t.Helper()
		entityID := shotID
		if kind == "entity.create" || kind == "entity.update" {
			entityID = domain.String(payload, "id")
		}
		command(sourceAPI, sourcePrincipal, sourceCookie, sourceCSRF, projectID, branchID, kind, payload, expected, domain.Scope{EntityIDs: []string{entityID}})
	}
	const text = "固定版本正文，导入后可以继续编辑。"
	envelope, _ := json.Marshal(domain.Row{"format": "orafo-script-v1", "text": text, "messages": []domain.Row{}, "studio": domain.Row{
		"mode": "general", "section": "outline", "issues": []string{}, "pendingInstruction": "导入不得执行", "paintFirst": true,
		"boards": []domain.Row{{"id": boardID, "name": "主画布"}, {"id": "secondary-canvas", "name": "第二画布"}}, "board": "secondary-canvas",
		"boardNodes": domain.Row{scriptID: boardID, shotID: "secondary-canvas", noteID: "secondary-canvas"}, "sequence": []domain.Row{{"from": scriptID, "to": shotID}, {"from": shotID, "to": noteID}},
	}})
	// Update the template's actual primary script. Adding a second script would
	// preserve its JSON while the UI could still select the first empty script.
	execute("entity.update", domain.Row{"id": scriptID, "title": "固定正文", "content": string(envelope)}, map[string]int64{scriptID: scriptRevision})
	execute("entity.create", domain.Row{"id": noteID, "type": "note", "title": "第二画布说明", "content": "导入后保留"}, nil)
	img := image.NewRGBA(image.Rect(0, 0, 24, 16))
	img.Set(3, 4, color.RGBA{R: 71, G: 183, B: 129, A: 255})
	var media bytes.Buffer
	if err := png.Encode(&media, img); err != nil {
		t.Fatal(err)
	}
	asset, take, err := sourceAPI.Assets.RegisterOperation(ctx, sourcePrincipal, projectID, shotID, "fixed-import-source-image", "固定原件.png", "", bytes.NewReader(media.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	execute("take.select", domain.Row{"id": take.ID}, map[string]int64{take.ID: 1, shotID: 1})
	execute("clip.upsert", domain.Row{"id": clip["id"], "entityId": shotID, "takeId": take.ID, "kind": "media", "trackId": clip["trackId"], "startTick": clip["startTick"], "sourceInTick": 0, "durationTick": 4000, "volume": 0.65}, map[string]int64{domain.String(clip, "id"): 1})
	source, err = sourceStore.Snapshot(ctx, sourcePrincipal, projectID)
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/projects/" + projectID
	version := asRow(t, request(sourceAPI, "POST", base+"/creation-versions", domain.Row{"operationId": domain.ID(), "name": "可携带固定版", "branchId": branchID, "expectedRevision": source.Project.Revision}, sourceCookie, sourceCSRF), 201)
	// Later source edits must not become part of the downloaded fixed version.
	execute("entity.update", domain.Row{"id": noteID, "content": "保存版本之后的新内容"}, map[string]int64{noteID: 1})
	archive := request(sourceAPI, "GET", base+"/creation-versions/"+domain.String(version, "id")+"/archive", nil, sourceCookie, "")
	if archive.Code != 200 || archive.Header().Get("Content-Type") != "application/zip" {
		t.Fatal("fixed editable ZIP unavailable", archive.Code, archive.Body.String())
	}
	var before int
	if err := targetStore.Pool.QueryRow(ctx, `SELECT count(*) FROM projects`).Scan(&before); err != nil || before != 0 {
		t.Fatal("receiver must start with no projects", before, err)
	}
	const operation, name = "fixed-archive-reopen-stable-key", "空工作室回开的固定工程"
	imported := asRow(t, importRequest(targetAPI, archive.Body.Bytes(), name, operation, targetCookie, targetCSRF), 201)
	newProject := domain.DecodeRow(imported["project"])
	newID, newBranch := domain.String(newProject, "id"), domain.String(newProject, "branchId")
	ids := domain.DecodeRow(imported["idMap"])
	for _, old := range []string{projectID, branchID, boardID, source.Project.TimelineID, scriptID, noteID, shotID, asset.ID, take.ID, domain.String(clip, "id"), domain.String(clip, "trackId")} {
		if domain.String(ids, old) == "" || domain.String(ids, old) == old {
			t.Fatal("archive object did not acquire a new identity", old)
		}
	}
	if newID != ids[projectID] || newBranch != ids[branchID] {
		t.Fatal("new project head does not match remapped graph", newProject)
	}
	read := func() domain.Snapshot {
		t.Helper()
		response := request(targetAPI, "GET", "/api/v1/projects/"+newID, nil, targetCookie, "")
		if response.Code != 200 {
			t.Fatal(response.Code, response.Body.String())
		}
		var doc domain.Snapshot
		if err := json.Unmarshal(response.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	reopened := read()
	if reopened.Project.WorkspaceID != targetPrincipal.WorkspaceID || reopened.Project.BoardID != ids[boardID] || reopened.Project.TimelineID != ids[source.Project.TimelineID] || len(reopened.Clips) != len(source.Clips) || len(reopened.Takes) != 1 || len(reopened.Assets) != 1 {
		t.Fatal("receiver lost editable project graph", reopened.Project)
	}
	newScript, newNote, newShot, newAsset, newTake := domain.String(ids, scriptID), domain.String(ids, noteID), domain.String(ids, shotID), domain.String(ids, asset.ID), domain.String(ids, take.ID)
	var scriptFound, noteFound, clipFound bool
	var scriptCount int
	for _, entity := range reopened.Entities {
		if entity["type"] == "script" {
			scriptCount++
		}
		if entity["id"] == newNote {
			noteFound = entity["content"] == "导入后保留"
		}
		if entity["id"] != newScript {
			continue
		}
		var content domain.Row
		if err := json.Unmarshal([]byte(domain.String(entity, "content")), &content); err != nil || content["text"] != text {
			t.Fatal("fixed authoring text changed", err, content)
		}
		studio := domain.DecodeRow(content["studio"])
		nodes := domain.DecodeRow(studio["boardNodes"])
		links, ok := studio["sequence"].([]any)
		if nodes[newScript] != ids[boardID] || nodes[newShot] != "secondary-canvas" || nodes[newNote] != "secondary-canvas" || studio["board"] != "secondary-canvas" || !ok || len(links) != 2 || domain.DecodeRow(links[0])["from"] != newScript || domain.DecodeRow(links[0])["to"] != newShot || domain.DecodeRow(links[1])["to"] != newNote {
			t.Fatal("multi-canvas placements or sequence identities were lost", studio)
		}
		for _, key := range []string{"pendingInstruction", "paintFirst", "reveal"} {
			if _, exists := studio[key]; exists {
				t.Fatal("fixed archive reopened with executable intent", key)
			}
		}
		scriptFound = true
	}
	for _, importedClip := range reopened.Clips {
		if importedClip["id"] != ids[domain.String(clip, "id")] {
			continue
		}
		clipFound = importedClip["entityId"] == newShot && importedClip["takeId"] == newTake && importedClip["trackId"] == ids[domain.String(clip, "trackId")] && domain.Number(importedClip, "durationTick") == 4000 && domain.Number(importedClip, "volume") == 0.65
	}
	if scriptCount != 1 || !scriptFound || !noteFound || !clipFound || reopened.Takes[0]["id"] != newTake || reopened.Takes[0]["assetId"] != newAsset || reopened.Takes[0]["selected"] != true {
		t.Fatal("fixed primary script, contents or selected timeline media changed", scriptCount, scriptFound, noteFound, clipFound)
	}
	file := request(targetAPI, "GET", "/api/v1/assets/"+newAsset+"/file", nil, targetCookie, "")
	if file.Code != 200 || !bytes.Equal(file.Body.Bytes(), media.Bytes()) || data.Hash(file.Body.String()) != data.Hash(media.String()) {
		t.Fatal("receiver does not serve the actual archived PNG", file.Code)
	}
	rangeRequest := httptest.NewRequest("GET", "/api/v1/assets/"+newAsset+"/file", nil)
	rangeRequest.AddCookie(targetCookie)
	rangeRequest.Header.Set("Range", "bytes=4-19")
	rangeResponse := httptest.NewRecorder()
	targetAPI.ServeHTTP(rangeResponse, rangeRequest)
	if rangeResponse.Code != http.StatusPartialContent || rangeResponse.Header().Get("Content-Range") != "bytes 4-19/"+strconv.Itoa(media.Len()) || !bytes.Equal(rangeResponse.Body.Bytes(), media.Bytes()[4:20]) {
		t.Fatal("imported PNG Range differs", rangeResponse.Code, rangeResponse.Header())
	}
	asRow(t, request(targetAPI, "GET", "/api/v1/projects/"+projectID, nil, targetCookie, ""), 404)
	asRow(t, request(targetAPI, "GET", "/api/v1/assets/"+asset.ID+"/file", nil, targetCookie, ""), 404)
	command(targetAPI, targetPrincipal, targetCookie, targetCSRF, newID, newBranch, "entity.update", domain.Row{"id": newNote, "content": "新工作室编辑并保存的正文"}, map[string]int64{newNote: 1}, domain.Scope{EntityIDs: []string{newNote}})
	changed := read()
	var edited bool
	for _, entity := range changed.Entities {
		if entity["id"] == newNote {
			edited = entity["content"] == "新工作室编辑并保存的正文" && domain.Number(entity, "revision") == 2
		}
	}
	if !edited || changed.Project.Revision <= reopened.Project.Revision {
		t.Fatal("imported authoring graph cannot be saved and read back")
	}
	replayed := asRow(t, importRequest(targetAPI, archive.Body.Bytes(), name, operation, targetCookie, targetCSRF), 200)
	if replayed["replayed"] != true || domain.DecodeRow(replayed["project"])["id"] != newID {
		t.Fatal("same import retry created another project", replayed)
	}
	asRow(t, importRequest(targetAPI, archive.Body.Bytes(), "同键不同名称", operation, targetCookie, targetCSRF), 409)
	var projects int
	if err := targetStore.Pool.QueryRow(ctx, `SELECT count(*) FROM projects`).Scan(&projects); err != nil || projects != 1 {
		t.Fatal("import/replay left duplicate projects", projects, err)
	}
	for _, store := range []*data.Store{sourceStore, targetStore} {
		var runs int
		if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); err != nil || runs != 0 {
			t.Fatal("export/import/open/edit dispatched a Run", runs, err)
		}
	}
}

func TestCreationHTTPHandmadeLegacyZIPImportAndCopyKeepLayoutWithoutLaunch(t *testing.T) {
	s, store := testAPI(t)
	ctx := context.Background()
	setup := request(s, "POST", "/api/v1/auth/setup", domain.Row{"name": "导入布局安全验收", "password": "creation-import-test-only"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(ss, "csrfToken")
	p := data.Principal{UserID: domain.String(domain.DecodeRow(ss["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(ss["workspace"]), "id"), Role: "owner"}
	project, err := store.CreateProject(ctx, p, "手工旧包来源", "blank", "")
	if err != nil {
		t.Fatal(err)
	}
	script, first, second := domain.ID(), domain.ID(), domain.ID()
	for _, row := range []domain.Row{{"id": script, "type": "script", "title": "正文", "content": "原稿"}, {"id": first, "type": "note", "title": "节点一"}, {"id": second, "type": "note", "title": "节点二"}} {
		payload, _ := json.Marshal(row)
		c := domain.Command{CommandID: domain.ID(), Type: "entity.create", SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{}, Payload: payload, CorrelationID: domain.ID()}
		asRow(t, request(s, "POST", "/api/v1/projects/"+project.ID+"/commands", c, cookie, csrf), 200)
	}
	exported := request(s, "GET", "/api/v1/projects/"+project.ID+"/export?format=zip", nil, cookie, "")
	if exported.Code != 200 {
		t.Fatal(exported.Code, exported.Body.String())
	}
	// Rewrite the actual ZIP's project member to simulate a legacy or manually
	// authored file that did not pass the new fixed-version sanitizer.
	legacyStudio := domain.Row{"mode": "general", "section": "outline", "issues": []string{}, "pendingInstruction": "打开旧包后不得自动调用", "paintFirst": true, "reveal": true,
		"boards": []domain.Row{{"id": project.BoardID, "name": "主画布"}, {"id": "canvas-secondary", "name": "第二画布"}}, "board": "canvas-secondary",
		"boardNodes": domain.Row{script: project.BoardID, first: "canvas-secondary", second: "canvas-secondary"},
		"sequence":   []domain.Row{{"from": script, "to": first}, {"from": first, "to": second}},
	}
	text := "剧情编号保持原文：" + first
	legacyContent, _ := json.Marshal(domain.Row{"format": "orafo-script-v1", "text": text, "messages": []domain.Row{}, "studio": legacyStudio, "scriptStudio": legacyStudio, "literalId": first})
	objectContent := domain.Row{"content": []any{domain.Row{"text": "对象正文 " + first}, domain.Row{"text": "第二段"}}, "literalId": first}
	arrayContent := []any{domain.Row{"text": "数组正文"}, domain.Row{"content": []any{domain.Row{"text": "内层段落 " + second}}}}
	zipBytes := rewriteArchive(t, exported.Body.Bytes(), func(files map[string][]byte) {
		var doc domain.Snapshot
		if err := json.Unmarshal(files["project.orafo.json"], &doc); err != nil {
			t.Fatal(err)
		}
		for _, row := range doc.Entities {
			switch row["id"] {
			case script:
				row["content"] = string(legacyContent)
			case first:
				row["content"] = objectContent
			case second:
				row["content"] = arrayContent
			}
		}
		files["project.orafo.json"], err = json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
	})
	imported := asRow(t, importRequest(s, zipBytes, "外部旧包导入", domain.ID(), cookie, csrf), 201)
	importProject := domain.DecodeRow(imported["project"])
	importedID, importedBranch := domain.String(importProject, "id"), domain.String(importProject, "branchId")
	importIDs := domain.DecodeRow(imported["idMap"])
	newScript, newFirst, newSecond, newBoard := domain.String(importIDs, script), domain.String(importIDs, first), domain.String(importIDs, second), domain.String(importIDs, project.BoardID)
	read := func(id string) domain.Snapshot {
		r := request(s, "GET", "/api/v1/projects/"+id, nil, cookie, "")
		if r.Code != 200 {
			t.Fatal(r.Code, r.Body.String())
		}
		var doc domain.Snapshot
		if err := json.Unmarshal(r.Body.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	originalFirst := first
	assert := func(doc domain.Snapshot, script, first, second, board string) {
		t.Helper()
		var envelope domain.Row
		found := false
		for _, row := range doc.Entities {
			if row["id"] == script {
				found = true
				if err := json.Unmarshal([]byte(domain.String(row, "content")), &envelope); err != nil {
					t.Fatal(err)
				}
			}
		}
		if !found || envelope["text"] != text || envelope["literalId"] != originalFirst {
			t.Fatal("literal narrative or arbitrary UUID metadata changed", envelope)
		}
		for _, expected := range []struct {
			id   string
			body any
		}{{first, objectContent}, {second, arrayContent}} {
			matched := false
			for _, row := range doc.Entities {
				if row["id"] != expected.id {
					continue
				}
				matched = true
				var actual any
				if str, ok := row["content"].(string); ok {
					if err := json.Unmarshal([]byte(str), &actual); err != nil {
						t.Fatal("structured content became empty or plain text", row["content"], err)
					}
				} else {
					actual = row["content"]
				}
				wantJSON, _ := json.Marshal(expected.body)
				gotJSON, _ := json.Marshal(actual)
				if string(wantJSON) != string(gotJSON) {
					t.Fatal("object/array content changed during import or fixed copy", string(gotJSON), string(wantJSON))
				}
			}
			if !matched {
				t.Fatal("structured entity missing", expected.id)
			}
		}
		for _, alias := range []string{"studio", "scriptStudio"} {
			studio := domain.DecodeRow(envelope[alias])
			for _, key := range []string{"pendingInstruction", "paintFirst", "reveal"} {
				if _, exists := studio[key]; exists {
					t.Fatal("HTTP import retained executable launch intent", alias, key)
				}
			}
			boardNodes := domain.DecodeRow(studio["boardNodes"])
			if boardNodes[script] != board || boardNodes[first] != "canvas-secondary" || boardNodes[second] != "canvas-secondary" || studio["board"] != "canvas-secondary" {
				t.Fatal("HTTP import/copy lost multi-board node placement", boardNodes)
			}
			links := studio["sequence"].([]any)
			if domain.DecodeRow(links[0])["from"] != script || domain.DecodeRow(links[0])["to"] != first || domain.DecodeRow(links[1])["from"] != first || domain.DecodeRow(links[1])["to"] != second {
				t.Fatal("HTTP import/copy lost sequence endpoints", links)
			}
		}
		var runs int
		if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs WHERE project_id=$1`, doc.Project.ID).Scan(&runs); err != nil || runs != 0 {
			t.Fatal("import/copy dispatched a Run", runs, err)
		}
	}
	got := read(importedID)
	assert(got, newScript, newFirst, newSecond, newBoard)
	base := "/api/v1/projects/" + importedID
	version := asRow(t, request(s, "POST", base+"/creation-versions", domain.Row{"operationId": domain.ID(), "name": "导入后固定版", "branchId": importedBranch, "expectedRevision": got.Project.Revision}, cookie, csrf), 201)
	copied := asRow(t, request(s, "POST", base+"/creation-versions/"+domain.String(version, "id")+"/copy", domain.Row{"operationId": domain.ID(), "name": "再次另开方案"}, cookie, csrf), 201)
	copyIDs := domain.DecodeRow(copied["idMap"])
	assert(read(domain.String(domain.DecodeRow(copied["project"]), "id")), domain.String(copyIDs, newScript), domain.String(copyIDs, newFirst), domain.String(copyIDs, newSecond), domain.String(copyIDs, newBoard))
}
