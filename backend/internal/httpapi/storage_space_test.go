package httpapi

import (
	"context"
	"net/url"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestStorageFileQueryContract(t *testing.T) {
	for _, raw := range []string{"limit=0", "limit=101", "limit=a", "query=a&query=b", "extra=1", "cursor=%zz"} {
		if _, e := storageFileInput(raw); e == nil {
			t.Fatal("accepted", raw)
		}
	}
	in, e := storageFileInput("query=%25_&limit=1&media=image&order=size")
	if e != nil || in.Query != "%_" || in.Limit != 1 {
		t.Fatal(in, e)
	}
}

func TestStorageFilesHTTPAuthPagingAndSnapshotTotals(t *testing.T) {
	api, store := testAPI(t)
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "存储只读验收", "password": "storage-test-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	wid := domain.String(domain.DecodeRow(session["workspace"]), "id")
	uid := domain.String(domain.DecodeRow(session["user"]), "id")
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "归档工程原件", "kind": "blank"}, cookie, csrf), 201)
	pid, branch := domain.String(project, "id"), domain.String(project, "branchId")
	ctx := context.Background()
	for _, f := range []struct {
		name, mime string
		size       int
	}{{"图%_.png", "image/png", 30}, {"图二.png", "image/png", 30}, {"音频.wav", "audio/wav", 10}} {
		if _, e := store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, domain.ID(), wid, pid, f.name, f.mime, f.size, strings.Repeat("a", 64), "private-do-not-expose"); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := store.Pool.Exec(ctx, `UPDATE projects SET status='archived' WHERE id=$1`, pid); e != nil {
		t.Fatal(e)
	}
	otherWorkspace, otherProject := domain.ID(), domain.ID()
	if _, e := store.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'其他工作室')`, otherWorkspace); e != nil {
		t.Fatal(e)
	}
	if _, e := store.Pool.Exec(ctx, `INSERT INTO projects(id,workspace_id,branch_id,board_id,timeline_id,name,kind) VALUES($1,$2,$3,$4,$5,'其他私有工程','blank')`, otherProject, otherWorkspace, domain.ID(), domain.ID(), domain.ID()); e != nil {
		t.Fatal(e)
	}
	if _, e := store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'不应看见的文件','image/png',999,$4,'other-secret')`, domain.ID(), otherWorkspace, otherProject, strings.Repeat("d", 64)); e != nil {
		t.Fatal(e)
	}
	for _, state := range []string{"uploading", "checking", "cancelled"} {
		if _, e := store.Pool.Exec(ctx, `INSERT INTO upload_sessions(id,workspace_id,user_id,project_id,branch_id,name,kind,mime_type,size,sha256,chunk_size,state,expires_at) VALUES($1,$2,$3,$4,$5,'大文件','video','video/mp4',100,$6,8,$7,now()+interval '1 hour')`, domain.ID(), wid, uid, pid, branch, strings.Repeat("b", 64), state); e != nil {
			t.Fatal(e)
		}
	}
	for _, state := range []string{"uploading", "checking"} {
		if _, e := store.Pool.Exec(ctx, `INSERT INTO upload_sessions(id,workspace_id,user_id,project_id,branch_id,name,kind,mime_type,size,sha256,chunk_size,state,expires_at) VALUES($1,$2,$3,$4,$5,'过期','video','video/mp4',200,$6,8,$7,now()-interval '1 hour')`, domain.ID(), wid, uid, pid, branch, strings.Repeat("c", 64), state); e != nil {
			t.Fatal(e)
		}
	}
	unauth := request(api, "GET", "/api/v1/storage/files", nil, nil, "")
	if unauth.Code != 401 {
		t.Fatal("anonymous", unauth.Code)
	}
	firstResponse := request(api, "GET", "/api/v1/storage/files?limit=1&media=image", nil, cookie, "")
	first := asRow(t, firstResponse, 200)
	if firstResponse.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("private response cache")
	}
	summary := domain.DecodeRow(first["summary"])
	filtered := domain.DecodeRow(first["filtered"])
	if domain.Number(summary, "usedBytes") != 70 || domain.Number(summary, "reservedBytes") != 200 || domain.Number(summary, "fileCount") != 3 || domain.Number(filtered, "bytes") != 60 || domain.Number(filtered, "count") != 2 {
		t.Fatal(summary, filtered)
	}
	items := first["items"].([]any)
	if len(items) != 1 || domain.String(domain.DecodeRow(items[0]), "projectStatus") != "archived" {
		t.Fatal(items)
	}
	if strings.Contains(firstResponse.Body.String(), "private-do-not-expose") || strings.Contains(firstResponse.Body.String(), "sha256") {
		t.Fatal("private storage internals exposed")
	}
	cursor := domain.String(first, "nextCursor")
	if cursor == "" {
		t.Fatal("missing cursor")
	}
	second := asRow(t, request(api, "GET", "/api/v1/storage/files?limit=1&media=image&cursor="+url.QueryEscape(cursor), nil, cookie, ""), 200)
	if domain.String(second, "nextCursor") != "" || domain.String(domain.DecodeRow(second["items"].([]any)[0]), "id") == domain.String(domain.DecodeRow(items[0]), "id") {
		t.Fatal("paging duplicate/end", second)
	}
	asRow(t, request(api, "GET", "/api/v1/storage/files?media=audio&cursor="+url.QueryEscape(cursor), nil, cookie, ""), 400)
	literal := asRow(t, request(api, "GET", "/api/v1/storage/files?query=%25_", nil, cookie, ""), 200)
	if len(literal["items"].([]any)) != 1 {
		t.Fatal("literal wildcard query", literal)
	}
	for _, order := range []string{"name", "newest"} {
		seen := map[string]bool{}
		cursor := ""
		for page := 0; page < 4; page++ {
			result := asRow(t, request(api, "GET", "/api/v1/storage/files?limit=1&order="+order+"&cursor="+url.QueryEscape(cursor), nil, cookie, ""), 200)
			for _, item := range result["items"].([]any) {
				id := domain.String(domain.DecodeRow(item), "id")
				if seen[id] {
					t.Fatal("duplicate across pages", order, id)
				}
				seen[id] = true
			}
			cursor = domain.String(result, "nextCursor")
			if cursor == "" {
				break
			}
		}
		if len(seen) != 3 {
			t.Fatal("incomplete order paging", order, seen)
		}
	}
	// A member cannot reuse a workspace listing after being disabled.
	if _, e := store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, wid, uid); e != nil {
		t.Fatal(e)
	}
	revoked := request(api, "GET", "/api/v1/storage/files", nil, cookie, "")
	if revoked.Code != 401 && revoked.Code != 403 {
		t.Fatal("disabled membership", revoked.Code)
	}
}
