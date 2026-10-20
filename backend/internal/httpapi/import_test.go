package httpapi

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"testing"
)

func importRequest(api *Server, b []byte, name, operation string, cookie *http.Cookie, csrf string) *httptest.ResponseRecorder {
	var body bytes.Buffer
	m := multipart.NewWriter(&body)
	f, _ := m.CreateFormFile("file", "project.zip")
	f.Write(b)
	if name != "" {
		m.WriteField("name", name)
	}
	m.Close()
	r := httptest.NewRequest("POST", "/api/v1/projects/import", &body)
	if cookie != nil {
		r.AddCookie(cookie)
	}
	r.Header.Set("X-CSRF-Token", csrf)
	r.Header.Set("Content-Type", m.FormDataContentType())
	r.Header.Set("Idempotency-Key", operation)
	w := httptest.NewRecorder()
	api.ServeHTTP(w, r)
	return w
}
func rewriteArchive(t *testing.T, b []byte, edit func(map[string][]byte)) []byte {
	t.Helper()
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		t.Fatal(e)
	}
	files := map[string][]byte{}
	for _, f := range z.File {
		r, e := f.Open()
		if e != nil {
			t.Fatal(e)
		}
		files[f.Name], e = io.ReadAll(r)
		r.Close()
		if e != nil {
			t.Fatal(e)
		}
	}
	edit(files)
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for name, content := range files {
		f, e := w.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		f.Write(content)
	}
	w.Close()
	return out.Bytes()
}
func TestEditableArchiveRoundTripRemapsIdentityAtomically(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "导入测试", "password": "local-import-password"}, nil, "")
	ss := asRow(t, setup, 201)
	cookie, csrf := setup.Result().Cookies()[0], domain.String(ss, "csrfToken")
	p := data.Principal{UserID: domain.String(domain.DecodeRow(ss["user"]), "id"), WorkspaceID: domain.String(domain.DecodeRow(ss["workspace"]), "id"), Role: "owner"}
	project, e := store.CreateProject(ctx, p, "四镜可编辑作品", "narrative", "保存全部使用位置")
	if e != nil {
		t.Fatal(e)
	}
	source, e := store.Snapshot(ctx, p, project.ID)
	if e != nil {
		t.Fatal(e)
	}
	clip := source.Clips[0]
	entity := domain.String(clip, "entityId")
	var imageBytes bytes.Buffer
	png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 16, 10)))
	asset, take, e := api.Assets.RegisterOperation(ctx, p, project.ID, entity, "source-original", "真正图片.png", "", bytes.NewReader(imageBytes.Bytes()))
	if e != nil {
		t.Fatal(e)
	}
	execute := func(kind string, payload domain.Row, expected map[string]int64) {
		t.Helper()
		b, _ := json.Marshal(payload)
		cmd := domain.Command{CommandID: domain.ID(), Type: kind, SchemaVersion: 1, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: expected, Payload: b, CorrelationID: domain.ID()}
		proven := httpLeaseCommand(t, api, cookie, csrf, cmd)
		encoded, _ := json.Marshal(proven)
		json.Unmarshal(encoded, &cmd)
		_, err := store.Execute(ctx, p, cmd)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	execute("take.select", domain.Row{"id": take.ID}, map[string]int64{take.ID: 1, entity: 1})
	execute("entity.update", domain.Row{"id": entity, "content": entity, "properties": domain.Row{"durationSeconds": 4, "editRecipe": domain.Row{"schemaVersion": 1, "sourceAssetId": asset.ID, "sourceTakeId": take.ID, "sourceRevision": 2, "crop": domain.Row{"x": 0, "y": 0, "width": 16, "height": 10}}}}, map[string]int64{entity: 2})
	execute("board.item.create", domain.Row{"entityId": entity, "x": 910, "y": 610, "width": 430, "height": 310}, nil)
	execute("clip.upsert", domain.Row{"id": clip["id"], "entityId": entity, "takeId": take.ID, "kind": "media", "trackId": clip["trackId"], "startTick": clip["startTick"], "sourceInTick": 0, "durationTick": 4000, "volume": 0.75}, map[string]int64{domain.String(clip, "id"): 1})
	execute("caption.upsert", domain.Row{"startTick": 500, "endTick": 2500, "text": "完整项目包字幕"}, nil)
	execute("constraint.set", domain.Row{"entityId": entity, "field": "content", "enabled": true, "reason": "审定文案"}, nil)
	execute("review.openRound", domain.Row{"title": "固定审核内容"}, nil)
	execute("checkpoint.create", domain.Row{"name": "导出前保留"}, nil)
	source, e = store.Snapshot(ctx, p, project.ID)
	if e != nil {
		t.Fatal(e)
	}
	archive := request(api, "GET", "/api/v1/projects/"+project.ID+"/export?format=zip", nil, cookie, "")
	if archive.Code != 200 {
		t.Fatal(archive.Body.String())
	}
	imported := asRow(t, importRequest(api, archive.Body.Bytes(), "全新独立作品", "stable-import", cookie, csrf), 201)
	newProject := domain.DecodeRow(imported["project"])
	newID := domain.String(newProject, "id")
	ids := domain.DecodeRow(imported["idMap"])
	if newID == project.ID || newProject["branchId"] == project.BranchID {
		t.Fatal("source identity reused")
	}
	restored, e := store.Snapshot(ctx, p, newID)
	if e != nil {
		t.Fatal(e)
	}
	if len(restored.Entities) != len(source.Entities) || len(restored.BoardItems) != len(source.BoardItems) || len(restored.Takes) != 1 || len(restored.Clips) != 4 || len(restored.Captions) != 1 || len(restored.Constraints) != 1 {
		t.Fatalf("editable graph missing: %+v", restored)
	}
	if len(restored.Reviews) != 0 || len(restored.Comments) != 0 {
		t.Fatal("historical decisions became active authority")
	}
	mappedEntity, mappedTake, mappedAsset := domain.String(ids, entity), domain.String(ids, take.ID), domain.String(ids, asset.ID)
	for _, ent := range restored.Entities {
		if ent["id"] == mappedEntity {
			if ent["content"] != entity {
				t.Fatal("UUID-shaped prose was rewritten")
			}
			recipe := domain.DecodeRow(domain.DecodeRow(ent["properties"])["editRecipe"])
			if recipe["sourceAssetId"] != mappedAsset || recipe["sourceTakeId"] != mappedTake {
				t.Fatal("recipe not remapped")
			}
		}
	}
	if restored.Takes[0]["id"] != mappedTake || restored.Takes[0]["selected"] != true || restored.Takes[0]["assetId"] != mappedAsset {
		t.Fatal("adopted take binding changed")
	}
	for _, c := range restored.Clips {
		if c["id"] == ids[domain.String(clip, "id")] && (c["takeId"] != mappedTake || domain.Number(c, "volume") != 0.75 || domain.Number(c, "durationTick") != 4000) {
			t.Fatal("clip usage changed")
		}
	}
	file := request(api, "GET", "/api/v1/assets/"+mappedAsset+"/file", nil, cookie, "")
	if file.Code != 200 || !bytes.Equal(file.Body.Bytes(), imageBytes.Bytes()) {
		t.Fatal("imported immutable bytes differ")
	}
	history := asRow(t, request(api, "GET", "/api/v1/projects/"+newID+"/import-source", nil, cookie, ""), 200)
	audit := domain.DecodeRow(history["sourceAudit"])
	if len(audit["checkpoints"].([]any)) != 1 || len(audit["reviews"].([]any)) != 1 {
		t.Fatal("frozen review/checkpoint evidence missing")
	}
	retry := asRow(t, importRequest(api, archive.Body.Bytes(), "全新独立作品", "stable-import", cookie, csrf), 200)
	if retry["replayed"] != true || domain.DecodeRow(retry["project"])["id"] != newID {
		t.Fatal("import retry duplicated project")
	}
	asRow(t, importRequest(api, archive.Body.Bytes(), "同键不同名称", "stable-import", cookie, csrf), 409)
	still, e := store.Snapshot(ctx, p, project.ID)
	if e != nil || still.Project.Revision != source.Project.Revision {
		t.Fatal("source project mutated")
	}
	countProjects := func() int {
		var n int
		if e := store.Pool.QueryRow(ctx, "SELECT count(*) FROM projects").Scan(&n); e != nil {
			t.Fatal(e)
		}
		return n
	}
	before := countProjects()
	cases := map[string]func(map[string][]byte){
		"path traversal": func(files map[string][]byte) { files["../outside.txt"] = []byte("never written") },
		"checksum": func(files map[string][]byte) {
			for name, b := range files {
				if len(name) > 7 && name[:7] == "assets/" {
					copy := append([]byte(nil), b...)
					copy[len(copy)-1] ^= 1
					files[name] = copy
					break
				}
			}
		},
		"transaction reference failure": func(files map[string][]byte) {
			var doc domain.Snapshot
			json.Unmarshal(files["project.orafo.json"], &doc)
			for _, ent := range doc.Entities {
				if ent["id"] == entity {
					props := domain.DecodeRow(ent["properties"])
					recipe := domain.DecodeRow(props["editRecipe"])
					recipe["sourceAssetId"] = domain.ID()
					props["editRecipe"] = recipe
					ent["properties"] = props
				}
			}
			files["project.orafo.json"], _ = json.Marshal(doc)
		},
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			bad := rewriteArchive(t, archive.Body.Bytes(), edit)
			r := importRequest(api, bad, "不能部分导入", domain.ID(), cookie, csrf)
			if r.Code < 400 {
				t.Fatalf("unsafe import accepted: %s", r.Body.String())
			}
			if countProjects() != before {
				t.Fatal("invalid archive left a partial project")
			}
		})
	}
	unauthorized := importRequest(api, archive.Body.Bytes(), "", "", nil, "")
	if unauthorized.Code != 401 {
		t.Fatal("unauthed import accepted")
	}
}

func TestArchiveRejectsUnsafePaths(t *testing.T) {
	for _, name := range []string{"../a", "/a", "C:/a", "assets/../a", "assets\\x", "assets//x", "assets/./x", "x\x00y"} {
		if archiveEntryName(name) {
			t.Fatal("unsafe path", name)
		}
	}
	if !archiveEntryName("assets/版本-一.png") {
		t.Fatal("safe unicode path rejected")
	}
}
