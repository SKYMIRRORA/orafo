package httpapi

import (
	"context"
	"net/http"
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

func TestBotsOpenAPIDocumentsListCreate(t *testing.T) {
	contract := OpenAPI()
	paths := domain.DecodeRow(contract["paths"])
	bots := domain.DecodeRow(paths["/bots"])
	if bots["get"] == nil || bots["post"] == nil {
		t.Fatal("GET/POST /bots missing")
	}
	schemas := domain.DecodeRow(domain.DecodeRow(contract["components"])["schemas"])
	for _, name := range []string{"Bot", "BotList", "CreateBot"} {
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