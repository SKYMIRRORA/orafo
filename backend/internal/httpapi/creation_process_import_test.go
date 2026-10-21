package httpapi

import (
	"context"
	"encoding/json"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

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
