package httpapi

import (
	"context"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestAssetTrashHTTPRestoreReceiptCASAndProtection(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	setup := request(api, "POST", "/api/v1/auth/setup", domain.Row{"name": "回收站验收", "password": "trash-test-password"}, nil, "")
	session := asRow(t, setup, 201)
	cookie := setup.Result().Cookies()[0]
	csrf := domain.String(session, "csrfToken")
	wid := domain.String(domain.DecodeRow(session["workspace"]), "id")
	uid := domain.String(domain.DecodeRow(session["user"]), "id")
	project := asRow(t, request(api, "POST", "/api/v1/projects", domain.Row{"name": "回收站原工程", "kind": "blank"}, cookie, csrf), 201)
	pid, branch := domain.String(project, "id"), domain.String(project, "branchId")
	id := domain.ID()
	if _, e := store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'可恢复原件','image/png',32,$4,'keep-original-key')`, id, wid, pid, strings.Repeat("e", 64)); e != nil {
		t.Fatal(e)
	}
	// A normal unrelated placeholder clip has no graphic JSON. SQL NULL is
	// not an oversized record and must not fail the bounded reference scan.
	placeholder, track := domain.ID(), domain.ID()
	if _, e := store.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title) VALUES($1,$2,$3,$4,'video','无关普通片段')`, placeholder, wid, pid, branch); e != nil {
		t.Fatal(e)
	}
	if _, e := store.Pool.Exec(ctx, `INSERT INTO tracks(id,workspace_id,project_id,branch_id,timeline_id,name,kind) SELECT $1,$2,$3,$4,timeline_id,'无关轨','video' FROM projects WHERE id=$3`, track, wid, pid, branch); e != nil {
		t.Fatal(e)
	}
	if _, e := store.Pool.Exec(ctx, `INSERT INTO clips(id,workspace_id,project_id,branch_id,timeline_id,entity_id,kind,track_id,start_tick,duration_tick,graphic) SELECT $1,$2,$3,$4,timeline_id,$5,'placeholder',$6,0,1000,NULL FROM projects WHERE id=$3`, domain.ID(), wid, pid, branch, placeholder, track); e != nil {
		t.Fatal(e)
	}
	path := "/api/v1/assets/" + id + "/trash"
	asRow(t, request(api, "GET", path, nil, nil, ""), 401)
	initial := asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
	if initial["trashed"] != false || initial["revision"].(float64) != 0 {
		t.Fatal(initial)
	}
	req := domain.ID()
	body := domain.Row{"requestId": req, "action": "trash", "expectedRevision": 0}
	asRow(t, request(api, "POST", path, body, cookie, ""), 403)
	moved := asRow(t, request(api, "POST", path, body, cookie, csrf), 200)
	if moved["trashed"] != true || moved["revision"].(float64) != 1 {
		t.Fatal(moved)
	}
	replay := asRow(t, request(api, "POST", path, body, cookie, csrf), 200)
	if replay["revision"].(float64) != 1 {
		t.Fatal("duplicate operation", replay)
	}
	receipt := asRow(t, request(api, "GET", "/api/v1/assets/trash/requests/"+req, nil, cookie, ""), 200)
	if domain.String(receipt, "requestId") != req {
		t.Fatal(receipt)
	}
	asRow(t, request(api, "POST", path, domain.Row{"requestId": req, "action": "restore", "expectedRevision": 1}, cookie, csrf), 409)
	page := asRow(t, request(api, "GET", "/api/v1/assets/trash?limit=1", nil, cookie, ""), 200)
	if len(page["items"].([]any)) != 1 || page["releasesQuota"] != false {
		t.Fatal(page)
	}
	var size int64
	var storageKey string
	if e := store.Pool.QueryRow(ctx, `SELECT size,storage_key FROM assets WHERE id=$1`, id).Scan(&size, &storageKey); e != nil || size != 32 || storageKey != "keep-original-key" {
		t.Fatal("original mutated", size, storageKey, e)
	}
	restored := asRow(t, request(api, "POST", path, domain.Row{"requestId": domain.ID(), "action": "restore", "expectedRevision": 1}, cookie, csrf), 200)
	if restored["trashed"] != false || restored["revision"].(float64) != 2 {
		t.Fatal(restored)
	}
	// The original receipt remains immutable even after restore.
	old := asRow(t, request(api, "GET", "/api/v1/assets/trash/requests/"+req, nil, cookie, ""), 200)
	if old["trashed"] != true || old["revision"].(float64) != 1 {
		t.Fatal("receipt overwritten", old)
	}
	asRow(t, request(api, "POST", path, domain.Row{"requestId": domain.ID(), "action": "trash", "expectedRevision": 0}, cookie, csrf), 409)
	eid, tid := domain.ID(), domain.ID()
	if _, e := store.Pool.Exec(ctx, `INSERT INTO creative_entities(id,workspace_id,project_id,branch_id,type,title) VALUES($1,$2,$3,$4,'image','采用保护')`, eid, wid, pid, branch); e != nil {
		t.Fatal(e)
	}
	if _, e := store.Pool.Exec(ctx, `INSERT INTO takes(id,workspace_id,project_id,branch_id,entity_id,asset_id,label,status,selected) VALUES($1,$2,$3,$4,$5,$6,'采用','accepted',true)`, tid, wid, pid, branch, eid, id); e != nil {
		t.Fatal(e)
	}
	attempt := func() {
		t.Helper()
		asRow(t, request(api, "POST", path, domain.Row{"requestId": domain.ID(), "action": "trash", "expectedRevision": 2}, cookie, csrf), 409)
	}
	attempt()
	if _, e := store.Pool.Exec(ctx, `UPDATE takes SET selected=false,status='candidate' WHERE id=$1`, tid); e != nil {
		t.Fatal(e)
	}
	if _, e := store.Pool.Exec(ctx, `UPDATE creative_entities SET properties=jsonb_build_object('referenceAssetId',$2::text) WHERE id=$1`, eid, id); e != nil {
		t.Fatal(e)
	}
	attempt()
	if _, e := store.Pool.Exec(ctx, `UPDATE creative_entities SET properties='{}' WHERE id=$1`, eid); e != nil {
		t.Fatal(e)
	}
	rid := domain.ID()
	if _, e := store.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,project_id,actor_id,session_id,state,data) VALUES($1,$2,$3,$4,'trash-test','interrupted','{}')`, rid, wid, pid, uid); e != nil {
		t.Fatal(e)
	}
	attempt()
	if _, e := store.Pool.Exec(ctx, `UPDATE runtime_runs SET state='failed' WHERE id=$1`, rid); e != nil {
		t.Fatal(e)
	}
	if _, e := store.Pool.Exec(ctx, `UPDATE creative_entities SET properties=jsonb_build_object('large',repeat('x',1048576)) WHERE id=$1`, eid); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "POST", path, domain.Row{"requestId": domain.ID(), "action": "trash", "expectedRevision": 2}, cookie, csrf), 503)
	still := asRow(t, request(api, "GET", path, nil, cookie, ""), 200)
	if still["trashed"] != false || still["revision"].(float64) != 2 {
		t.Fatal("partial scan mutated marker", still)
	}
	if _, e := store.Pool.Exec(ctx, `UPDATE creative_entities SET properties='{}' WHERE id=$1`, eid); e != nil {
		t.Fatal(e)
	}
	if _, e := store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1 AND workspace_id=$2`, uid, wid); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "POST", path, domain.Row{"requestId": domain.ID(), "action": "trash", "expectedRevision": 2}, cookie, csrf), 403)
	// Explicitly scoped UUIDs cannot reveal another workspace's assets.
	other := domain.ID()
	if _, e := store.Pool.Exec(ctx, `INSERT INTO workspaces(id,name) VALUES($1,'其他私有')`, other); e != nil {
		t.Fatal(e)
	}
	otherProject := domain.ID()
	if _, e := store.Pool.Exec(ctx, `INSERT INTO projects(id,workspace_id,branch_id,board_id,timeline_id,name,kind) VALUES($1,$2,$3,$4,$5,'其他工程','blank')`, otherProject, other, domain.ID(), domain.ID(), domain.ID()); e != nil {
		t.Fatal(e)
	}
	otherAsset := domain.ID()
	if _, e := store.Pool.Exec(ctx, `INSERT INTO assets(id,workspace_id,project_id,name,mime_type,size,sha256,storage_key) VALUES($1,$2,$3,'其他原件','image/png',10,$4,'other-key')`, otherAsset, other, otherProject, strings.Repeat("f", 64)); e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "GET", "/api/v1/assets/"+otherAsset+"/trash", nil, cookie, ""), 404)
}
