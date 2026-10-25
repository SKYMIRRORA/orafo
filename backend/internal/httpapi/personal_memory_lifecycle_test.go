package httpapi

import (
	"context"
	"net/http"
	"testing"

	"orafo/internal/domain"
)

// This is authoring and local context compilation only: no Runtime or Gateway
// is configured. The counters below independently prove the HTTP lifecycle did
// not create work or reserve money.
func TestPersonalMemoryHTTPReviewedLifecycleAndAccountIsolation(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	a, e := store.Setup(ctx, "memory-lifecycle-a", "memory-lifecycle-password")
	if e != nil {
		t.Fatal(e)
	}
	b, e := store.Register(ctx, "memory-lifecycle-b", "memory-lifecycle-password")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = store.Pool.Exec(ctx, `INSERT INTO memberships(id,workspace_id,user_id,role) VALUES($1,$2,$3,'viewer')`, domain.ID(), a.Principal.WorkspaceID, b.Principal.UserID); e != nil {
		t.Fatal(e)
	}
	b, e = store.LoginWorkspace(ctx, "memory-lifecycle-b", "memory-lifecycle-password", a.Principal.WorkspaceID)
	if e != nil {
		t.Fatal(e)
	}
	ac := &http.Cookie{Name: "orafo_session", Value: a.Token}
	bc := &http.Cookie{Name: "orafo_session", Value: b.Token}
	base := "/api/v1/personal-agent/memories"
	create := domain.Row{"id": domain.ID(), "messageId": domain.ID(), "text": "自然光与克制对白"}
	old := asRow(t, request(api, "POST", base, create, ac, a.CSRFToken), 201)
	correction := domain.Row{"id": domain.ID(), "messageId": domain.ID(), "text": "侧光与克制对白", "supersedesId": old["id"], "supersedesRevision": 1}
	current := asRow(t, request(api, "POST", base, correction, ac, a.CSRFToken), 201)
	oldPath, currentPath := base+"/"+domain.String(old, "id"), base+"/"+domain.String(current, "id")
	refusal := asRow(t, request(api, "PATCH", oldPath, domain.Row{"messageId": domain.ID(), "expectedRevision": 2, "status": "active"}, ac, a.CSRFToken), 409)
	if refusal["currentRevision"] != nil || refusal["message"] != "同一更正链中已有启用的记忆，请先核对并停用当前值" {
		t.Fatal("business refusal falsely claims CAS", refusal)
	}
	cas := asRow(t, request(api, "PATCH", currentPath, domain.Row{"messageId": domain.ID(), "expectedRevision": 2, "text": "stale"}, ac, a.CSRFToken), 409)
	if domain.Number(cas, "currentRevision") != 1 {
		t.Fatal("CAS did not report actual revision", cas)
	}
	for _, status := range []string{"inactive", "active"} {
		rev := 1
		if status == "active" {
			rev = 2
		}
		asRow(t, request(api, "PATCH", currentPath, domain.Row{"messageId": domain.ID(), "expectedRevision": rev, "status": status}, ac, a.CSRFToken), 200)
		material, err := store.PersonalAgentContext(ctx, a.Principal, "", nil)
		want := 0
		if status == "active" {
			want = 1
		}
		if err != nil || len(material.Memories) != want {
			t.Fatal("current state not compiled", material, err)
		}
	}
	foreign := asRow(t, request(api, "GET", base, nil, bc, ""), 200)
	if len(foreign["memories"].([]any)) != 0 {
		t.Fatal("same-workspace private memory leaked", foreign)
	}
	asRow(t, request(api, "DELETE", currentPath, domain.Row{"messageId": domain.ID(), "expectedRevision": 3}, bc, b.CSRFToken), 404)
	deleted := asRow(t, request(api, "DELETE", currentPath, domain.Row{"messageId": domain.ID(), "expectedRevision": 3}, ac, a.CSRFToken), 200)
	if deleted["text"] != "" || deleted["status"] != "deleted" {
		t.Fatal(deleted)
	}
	replay := asRow(t, request(api, "POST", base, correction, ac, a.CSRFToken), 201)
	if replay["text"] != "" || replay["status"] != "deleted" {
		t.Fatal("original receipt revived forgotten text", replay)
	}
	material, e := store.PersonalAgentContext(ctx, a.Principal, "", nil)
	if e != nil || len(material.Memories) != 0 {
		t.Fatal("forgotten text entered current context", material, e)
	}
	list := asRow(t, request(api, "GET", base, nil, ac, ""), 200)
	if len(list["memories"].([]any)) != 1 || domain.DecodeRow(list["memories"].([]any)[0])["status"] != "inactive" {
		t.Fatal("refresh did not preserve inactive predecessor", list)
	}
	for _, table := range []string{"runtime_runs", "runtime_attempts", "billing_holds", "provider_usage"} {
		var count int
		if e = store.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); e != nil || count != 0 {
			t.Fatal("authoring dispatched or charged", table, count, e)
		}
	}
}
