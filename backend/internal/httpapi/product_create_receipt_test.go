package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
)

func productReceiptState(t *testing.T, f assetSearchHTTPFixture) map[string]string {
	t.Helper()
	ctx := context.Background()
	rows, e := f.store.Pool.Query(ctx, `SELECT tablename FROM pg_tables WHERE schemaname=current_schema() ORDER BY tablename`)
	if e != nil {
		t.Fatal(e)
	}
	var names []string
	for rows.Next() {
		var n string
		if e = rows.Scan(&n); e != nil {
			t.Fatal(e)
		}
		names = append(names, n)
	}
	rows.Close()
	if rows.Err() != nil {
		t.Fatal(rows.Err())
	}
	out := map[string]string{}
	for _, name := range names {
		var sum string
		e = f.store.Pool.QueryRow(ctx, `SELECT md5(COALESCE(string_agg(v,'' ORDER BY v),'')) FROM (SELECT to_jsonb(t)::text AS v FROM `+pgx.Identifier{name}.Sanitize()+` t) q`).Scan(&sum)
		if e != nil {
			t.Fatal(e)
		}
		out[name] = sum
	}
	return out
}

func TestProductCreateReceiptDroppedHTTPOriginalAndNoWrites(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	entity := domain.ID()
	c := textHTTPCommand(f, "entity.create", domain.Row{"id": entity, "type": "product", "title": "合成商品 😀", "content": "作者原字 <>&\nUUID 123 不删", "properties": domain.Row{}, "x": 80, "y": 60}, []string{entity}, map[string]int64{})
	base := "/api/v1/projects/" + f.project.ID
	path := base + "/products/" + entity + "/create-commands/" + c.CommandID + "?branchId=" + f.project.BranchID
	before := productReceiptState(t, f)
	prepared := httpLeaseCommand(t, f.api, f.cookie, f.csrf, c)
	if !reflect.DeepEqual(before, productReceiptState(t, f)) {
		t.Fatal("preflight changed persistent rows")
	}
	var posts atomic.Int32
	actual := make(chan []byte, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts.Add(1)
			rr := httptest.NewRecorder()
			f.api.ServeHTTP(rr, r)
			if rr.Code != 200 {
				t.Errorf("POST %d %s", rr.Code, rr.Body.String())
			}
			actual <- append([]byte{}, rr.Body.Bytes()...)
			conn, _, e := w.(http.Hijacker).Hijack()
			if e != nil {
				t.Error(e)
				return
			}
			conn.Close()
			return
		}
		f.api.ServeHTTP(w, r)
	}))
	defer srv.Close()
	b, _ := json.Marshal(prepared)
	req, _ := http.NewRequest("POST", srv.URL+base+"/commands", bytes.NewReader(b))
	req.AddCookie(f.cookie)
	req.Header.Set("X-CSRF-Token", f.csrf)
	req.Header.Set("Content-Type", "application/json")
	response, e := srv.Client().Do(req)
	if e == nil {
		response.Body.Close()
		t.Fatal("expected lost original reply")
	}
	raw := <-actual
	var expected domain.Result
	if e = json.Unmarshal(raw, &expected); e != nil {
		t.Fatal(e)
	}
	before = productReceiptState(t, f)
	get := func(url string, status int) []byte {
		t.Helper()
		w := request(f.api, "GET", url, nil, f.cookie, "")
		if w.Code != status {
			t.Fatalf("GET %d %s", w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	got := get(path, 200)
	var receipt domain.CommandReceiptV1
	if e = json.Unmarshal(got, &receipt); e != nil {
		t.Fatal(e)
	}
	if receipt.State != "accepted" || receipt.Request == nil || receipt.Result == nil || !reflect.DeepEqual(*receipt.Result, expected) || receipt.Request.Actor.ID != f.actor.UserID || data.Hash(receipt.CanonicalRequest) != receipt.RequestHash {
		t.Fatal("original result not fully proven")
	}
	if !bytes.Equal(got, get(path, 200)) || !reflect.DeepEqual(before, productReceiptState(t, f)) || posts.Load() != 1 {
		t.Fatal("GET changed rows, reply or resent original")
	}
	get(base+"/commands/"+c.CommandID+"/receipt?branchId="+f.project.BranchID, 409) // Original adoption-only entry stays narrow.
	get(base+"/products/"+domain.ID()+"/create-commands/"+c.CommandID+"?branchId="+f.project.BranchID, 409)
	get(base+"/products/"+entity+"/create-commands/"+domain.ID()+"?branchId="+f.project.BranchID, 200)
	if w := request(f.api, "GET", path, nil, nil, ""); w.Code == 200 {
		t.Fatal("unauthenticated read")
	}
	branch := domain.ID()
	textHTTPExecute(t, f, textHTTPCommand(f, "branch.create", domain.Row{"id": branch, "name": "other synthetic branch"}, []string{entity}, map[string]int64{f.project.BranchID: expected.BranchHeadRevision}))
	get(base+"/products/"+entity+"/create-commands/"+c.CommandID+"?branchId="+branch, 409)
	otherProject := request(f.api, "POST", "/api/v1/projects", domain.Row{"name": "other scope", "kind": "blank"}, f.cookie, f.csrf)
	var op domain.Project
	if otherProject.Code != 201 || json.Unmarshal(otherProject.Body.Bytes(), &op) != nil {
		t.Fatal("other project fixture")
	}
	get("/api/v1/projects/"+op.ID+"/products/"+entity+"/create-commands/"+c.CommandID+"?branchId="+op.BranchID, 409)
	get(path, 200)
	other := domain.ID()
	if _, e = f.store.Pool.Exec(ctx, `WITH u AS (INSERT INTO users(id,name,password_hash) VALUES($1,'synthetic other','disabled') RETURNING id) INSERT INTO memberships(id,workspace_id,user_id,role) SELECT $2,$3,id,'viewer' FROM u`, other, domain.ID(), f.actor.WorkspaceID); e != nil {
		t.Fatal(e)
	}
	if _, e = f.store.ProductCreateCommandReceipt(ctx, data.Principal{UserID: other, WorkspaceID: f.actor.WorkspaceID, Role: "viewer"}, f.project.ID, f.project.BranchID, entity, c.CommandID); e == nil {
		t.Fatal("other actor read original")
	}
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET role='viewer' WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	get(path, 200)
	if _, e = f.store.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE user_id=$1`, f.actor.UserID); e != nil {
		t.Fatal(e)
	}
	if w := request(f.api, "GET", path, nil, f.cookie, ""); w.Code == 200 {
		t.Fatal("revoked read original")
	}
}

func TestProductCreateReceiptConcurrentRejectionLegacyAndTamper(t *testing.T) {
	f := newAssetSearchHTTPFixture(t)
	ctx := context.Background()
	entity := domain.ID()
	c := textHTTPCommand(f, "entity.create", domain.Row{"id": entity, "type": "product", "title": "原商品", "content": "", "properties": domain.Row{}, "x": 80, "y": 60}, []string{entity}, map[string]int64{})
	var wg sync.WaitGroup
	errors := make(chan error, 4)
	for range 4 {
		wg.Add(1)
		go func() { defer wg.Done(); _, e := f.store.Execute(ctx, f.actor, c); errors <- e }()
	}
	wg.Wait()
	close(errors)
	for e := range errors {
		if e != nil {
			t.Fatal(e)
		}
	}
	var count int
	if e := f.store.Pool.QueryRow(ctx, `SELECT count(*) FROM commands WHERE id=$1`, c.CommandID).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	changed := c
	changed.Payload = json.RawMessage(fmt.Sprintf(`{"id":%q,"type":"product","title":"changed"}`, entity))
	if _, e := f.store.Execute(ctx, f.actor, changed); e == nil {
		t.Fatal("same id changed payload accepted")
	}
	base := "/api/v1/projects/" + f.project.ID
	get := func(id, ent string, status int) domain.CommandReceiptV1 {
		t.Helper()
		w := request(f.api, "GET", base+"/products/"+ent+"/create-commands/"+id+"?branchId="+f.project.BranchID, nil, f.cookie, "")
		if w.Code != status {
			t.Fatalf("GET %d %s", w.Code, w.Body.String())
		}
		var v domain.CommandReceiptV1
		if status == 200 {
			if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
				t.Fatal(e)
			}
		}
		return v
	}
	original := get(c.CommandID, entity, 200)
	badEntity := domain.ID()
	bad := textHTTPCommand(f, "entity.create", domain.Row{"id": badEntity, "type": "product", "title": ""}, []string{badEntity}, map[string]int64{})
	pre := productReceiptState(t, f)
	if _, e := f.store.RequiredEditLeases(ctx, f.actor, bad); e == nil {
		t.Fatal("invalid preflight accepted")
	}
	if !reflect.DeepEqual(pre, productReceiptState(t, f)) {
		t.Fatal("invalid preflight wrote rejection")
	}
	w := request(f.api, "POST", base+"/commands", bad, f.cookie, f.csrf)
	if w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	r := get(bad.CommandID, badEntity, 200)
	if r.State != "rejected" || r.Request == nil || r.Code != "invalid_argument" {
		t.Fatal("missing durable original rejection")
	}
	pre = productReceiptState(t, f)
	get(bad.CommandID, badEntity, 200)
	if !reflect.DeepEqual(pre, productReceiptState(t, f)) {
		t.Fatal("GET rejected wrote rows")
	}
	w2 := request(f.api, "POST", base+"/commands", bad, f.cookie, f.csrf)
	if w2.Code != 409 {
		t.Fatal(w2.Code)
	}
	var savedCanonical string
	var savedResult, savedChanges, savedEvent []byte
	if e := f.store.Pool.QueryRow(ctx, `SELECT command_request_json,result,changes FROM commands WHERE id=$1`, c.CommandID).Scan(&savedCanonical, &savedResult, &savedChanges); e != nil {
		t.Fatal(e)
	}
	if e := f.store.Pool.QueryRow(ctx, `SELECT payload FROM domain_events WHERE seq=$1`, original.Result.EventID).Scan(&savedEvent); e != nil {
		t.Fatal(e)
	}
	for _, test := range []struct {
		name, sql string
		restore   string
		args      []any
	}{
		{"canonical", `UPDATE commands SET command_request_json=jsonb_set(command_request_json::jsonb,'{payload,title}','"tampered"')::text WHERE id=$1`, `UPDATE commands SET command_request_json=$2 WHERE id=$1`, []any{c.CommandID, savedCanonical}},
		{"result", `UPDATE commands SET result=jsonb_set(result,'{changes}','[]') WHERE id=$1`, `UPDATE commands SET result=$2 WHERE id=$1`, []any{c.CommandID, savedResult}},
		{"changes", `UPDATE commands SET changes='[]' WHERE id=$1`, `UPDATE commands SET changes=$2 WHERE id=$1`, []any{c.CommandID, savedChanges}},
		{"event", `UPDATE domain_events SET payload='{}' WHERE seq=$1`, `UPDATE domain_events SET payload=$2 WHERE seq=$1`, []any{original.Result.EventID, savedEvent}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, e := f.store.Pool.Exec(ctx, test.sql, test.args[0]); e != nil {
				t.Fatal(e)
			}
			pre := productReceiptState(t, f)
			get(c.CommandID, entity, 503)
			if !reflect.DeepEqual(pre, productReceiptState(t, f)) {
				t.Fatal("unavailable read mutated rows")
			}
			if _, e := f.store.Pool.Exec(ctx, test.restore, test.args...); e != nil {
				t.Fatal(e)
			}
		})
	}
	if _, e := f.store.Pool.Exec(ctx, `UPDATE commands SET command_request_json=NULL WHERE id=$1`, c.CommandID); e != nil {
		t.Fatal(e)
	}
	pre = productReceiptState(t, f)
	legacy := get(c.CommandID, entity, 200)
	if legacy.State != "legacy_unverifiable" || legacy.Request != nil || legacy.Result != nil {
		t.Fatal("legacy fabricated")
	}
	if !reflect.DeepEqual(pre, productReceiptState(t, f)) {
		t.Fatal("legacy backfilled")
	}
	if _, e := f.store.Pool.Exec(ctx, `ALTER TABLE commands RENAME COLUMN command_request_json TO hidden_product_test`); e != nil {
		t.Fatal(e)
	}
	get(c.CommandID, entity, 503)
}
