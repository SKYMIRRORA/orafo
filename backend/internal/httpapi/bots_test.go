package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestBotsListCreateAuthEmptyAndVisibility(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(context.Background(), "bots-http-owner", "bots-list-create-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	base := "/api/v1/bots"

	asRow(t, request(api, "GET", base, nil, nil, ""), 401)
	asRow(t, request(api, "POST", base, domain.Row{"name": "ghost"}, nil, ""), 401)

	empty := asRow(t, request(api, "GET", base, nil, cookie, ""), 200)
	items, ok := empty["items"].([]any)
	if !ok || items == nil || len(items) != 0 {
		t.Fatalf("empty list must be items:[] got %#v", empty["items"])
	}
	if request(api, "GET", base, nil, cookie, "").Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("list cache-control")
	}

	asRow(t, request(api, "POST", base, domain.Row{"name": "no-csrf"}, cookie, ""), 403)
	asRow(t, request(api, "POST", base, domain.Row{}, cookie, ss.CSRFToken), 400)
	asRow(t, request(api, "POST", base, domain.Row{"name": ""}, cookie, ss.CSRFToken), 400)

	created := asRow(t, request(api, "POST", base, domain.Row{"name": "Desk Bot", "summary": "P0"}, cookie, ss.CSRFToken), 201)
	id := domain.String(created, "id")
	if !domain.ValidID(id) || created["name"] != "Desk Bot" || created["summary"] != "P0" || domain.String(created, "createdAt") == "" {
		t.Fatal(created)
	}

	listed := asRow(t, request(api, "GET", base, nil, cookie, ""), 200)
	rows := listed["items"].([]any)
	if len(rows) != 1 {
		t.Fatal(listed)
	}
	row := domain.DecodeRow(rows[0])
	if domain.String(row, "id") != id || domain.String(row, "name") != "Desk Bot" {
		t.Fatal(listed)
	}

	key := domain.ID()
	first := asRow(t, request(api, "POST", base, domain.Row{"name": "Idem", "clientRequestId": key}, cookie, ss.CSRFToken), 201)
	second := asRow(t, request(api, "POST", base, domain.Row{"name": "Idem", "clientRequestId": key}, cookie, ss.CSRFToken), 201)
	if domain.String(first, "id") != domain.String(second, "id") {
		t.Fatal("idempotent replay must return same id", first, second)
	}
	asRow(t, request(api, "POST", base, domain.Row{"name": "Other", "clientRequestId": key}, cookie, ss.CSRFToken), 409)

	again := asRow(t, request(api, "POST", base, domain.Row{"name": "Idem"}, cookie, ss.CSRFToken), 201)
	if domain.String(again, "id") == domain.String(first, "id") {
		t.Fatal("absent clientRequestId must create a new bot")
	}
	final := asRow(t, request(api, "GET", base, nil, cookie, ""), 200)
	if len(final["items"].([]any)) != 3 {
		t.Fatal(final)
	}
}

func TestBotsGetByIDAuthOwnershipAndMissing(t *testing.T) {
	api, store := testAPI(t)
	owner, e := store.Setup(context.Background(), "bots-get-owner", "bots-get-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	other, e := store.Register(context.Background(), "bots-get-other", "bots-get-other-password")
	if e != nil {
		t.Fatal(e)
	}
	ownerCookie := &http.Cookie{Name: "orafo_session", Value: owner.Token}
	otherCookie := &http.Cookie{Name: "orafo_session", Value: other.Token}
	base := "/api/v1/bots"

	created := asRow(t, request(api, "POST", base, domain.Row{"name": "Preview Bot", "summary": "read-only", "instructions": "preview only"}, ownerCookie, owner.CSRFToken), 201)
	id := domain.String(created, "id")
	path := base + "/" + id

	asRow(t, request(api, "GET", path, nil, nil, ""), 401)

	got := asRow(t, request(api, "GET", path, nil, ownerCookie, ""), 200)
	if domain.String(got, "id") != id || got["name"] != "Preview Bot" || got["summary"] != "read-only" || got["instructions"] != "preview only" {
		t.Fatal(got)
	}
	if request(api, "GET", path, nil, ownerCookie, "").Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("get cache-control")
	}

	// Creator-private: foreign owner collapses to 404 (not 403) — same visibility as list.
	asRow(t, request(api, "GET", path, nil, otherCookie, ""), 404)
	asRow(t, request(api, "GET", base+"/"+domain.ID(), nil, ownerCookie, ""), 404)
	asRow(t, request(api, "GET", base+"/not-a-uuid", nil, ownerCookie, ""), 404)
}

func TestBotsOpenAPIDocumentsListCreateAndPatch(t *testing.T) {
	contract := OpenAPI()
	paths := domain.DecodeRow(contract["paths"])
	bots := domain.DecodeRow(paths["/bots"])
	if bots["get"] == nil || bots["post"] == nil {
		t.Fatal("GET/POST /bots missing")
	}
	byID := domain.DecodeRow(paths["/bots/{id}"])
	if byID["get"] == nil {
		t.Fatal("GET /bots/{id} missing")
	}
	if byID["patch"] == nil {
		t.Fatal("PATCH /bots/{id} missing")
	}
	if byID["put"] != nil || byID["delete"] != nil {
		t.Fatal("PUT/DELETE must stay deferred", byID)
	}
	getOp := domain.DecodeRow(byID["get"])
	params, _ := getOp["parameters"].([]any)
	if len(params) != 1 {
		t.Fatal("get-by-id needs id path param", params)
	}
	responses := domain.DecodeRow(getOp["responses"])
	for _, code := range []string{"200", "401", "403", "404"} {
		if responses[code] == nil {
			t.Fatal("missing get response", code)
		}
	}
	patchOp := domain.DecodeRow(byID["patch"])
	patchResponses := domain.DecodeRow(patchOp["responses"])
	for _, code := range []string{"200", "400", "401", "403", "404"} {
		if patchResponses[code] == nil {
			t.Fatal("missing patch response", code)
		}
	}
	schemas := domain.DecodeRow(domain.DecodeRow(contract["components"])["schemas"])
	for _, name := range []string{"Bot", "BotList", "CreateBot", "PatchBot"} {
		if domain.DecodeRow(schemas[name])["additionalProperties"] != false {
			t.Fatal("strict schema missing", name)
		}
	}
	create := domain.DecodeRow(schemas["CreateBot"])
	req := create["required"].([]any)
	if len(req) != 1 || req[0] != "name" {
		t.Fatal("CreateBot required must be name only", req)
	}
}

func TestBotsPatchByIDAuthOwnershipValidationAndPartial(t *testing.T) {
	api, store := testAPI(t)
	owner, e := store.Setup(context.Background(), "bots-patch-owner", "bots-patch-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	other, e := store.Register(context.Background(), "bots-patch-other", "bots-patch-other-password")
	if e != nil {
		t.Fatal(e)
	}
	ownerCookie := &http.Cookie{Name: "orafo_session", Value: owner.Token}
	otherCookie := &http.Cookie{Name: "orafo_session", Value: other.Token}
	base := "/api/v1/bots"

	created := asRow(t, request(api, "POST", base, domain.Row{"name": "Patch Bot", "summary": "before", "instructions": "keep-me"}, ownerCookie, owner.CSRFToken), 201)
	id := domain.String(created, "id")
	path := base + "/" + id

	asRow(t, request(api, "PATCH", path, domain.Row{"name": "X"}, nil, ""), 401)
	asRow(t, request(api, "PATCH", path, domain.Row{"name": "No CSRF"}, ownerCookie, ""), 403)

	asRow(t, request(api, "PATCH", path, domain.Row{}, ownerCookie, owner.CSRFToken), 400)
	asRow(t, request(api, "PATCH", path, domain.Row{"name": ""}, ownerCookie, owner.CSRFToken), 400)
	asRow(t, request(api, "PATCH", path, domain.Row{"name": strings.Repeat("n", 41)}, ownerCookie, owner.CSRFToken), 400)
	asRow(t, request(api, "PATCH", path, domain.Row{"summary": strings.Repeat("s", 501)}, ownerCookie, owner.CSRFToken), 400)
	asRow(t, request(api, "PATCH", path, domain.Row{"instructions": strings.Repeat("i", 2001)}, ownerCookie, owner.CSRFToken), 400)

	// Foreign owner collapses to 404 (not 403), matching GET.
	asRow(t, request(api, "PATCH", path, domain.Row{"name": "Hijack"}, otherCookie, other.CSRFToken), 404)
	asRow(t, request(api, "PATCH", base+"/"+domain.ID(), domain.Row{"name": "Ghost"}, ownerCookie, owner.CSRFToken), 404)
	asRow(t, request(api, "PATCH", base+"/not-a-uuid", domain.Row{"name": "Bad"}, ownerCookie, owner.CSRFToken), 404)

	partial := asRow(t, request(api, "PATCH", path, domain.Row{"name": "After Name"}, ownerCookie, owner.CSRFToken), 200)
	if partial["name"] != "After Name" || partial["summary"] != "before" || partial["instructions"] != "keep-me" {
		t.Fatal("partial name must leave summary/instructions", partial)
	}
	cleared := asRow(t, request(api, "PATCH", path, domain.Row{"summary": "", "instructions": "new-ins"}, ownerCookie, owner.CSRFToken), 200)
	if domain.String(cleared, "summary") != "" || cleared["instructions"] != "new-ins" || cleared["name"] != "After Name" {
		t.Fatal("clear summary + set instructions", cleared)
	}
	if request(api, "GET", path, nil, ownerCookie, "").Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("get cache-control after patch")
	}
	got := asRow(t, request(api, "GET", path, nil, ownerCookie, ""), 200)
	if got["name"] != "After Name" || domain.String(got, "summary") != "" || got["instructions"] != "new-ins" {
		t.Fatal("GET must reflect PATCH", got)
	}
}
