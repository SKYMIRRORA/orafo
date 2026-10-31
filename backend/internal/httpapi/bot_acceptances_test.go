package httpapi

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func TestBotAcceptancesListAuthEmptyAndStatus(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(context.Background(), "ba-list-owner", "ba-list-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	base := "/api/v1/bot-acceptances"

	asRow(t, request(api, "GET", base+"?status=pending", nil, nil, ""), 401)

	empty := asRow(t, request(api, "GET", base+"?status=pending", nil, cookie, ""), 200)
	items, ok := empty["items"].([]any)
	if !ok || items == nil || len(items) != 0 {
		t.Fatalf("empty list must be items:[] got %#v", empty["items"])
	}
	if request(api, "GET", base+"?status=pending", nil, cookie, "").Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("list cache-control")
	}
	// Default status=pending when omitted.
	emptyDefault := asRow(t, request(api, "GET", base, nil, cookie, ""), 200)
	if len(emptyDefault["items"].([]any)) != 0 {
		t.Fatal(emptyDefault)
	}
	asRow(t, request(api, "GET", base+"?status=nope", nil, cookie, ""), 400)
}

func TestBotAcceptancesOwnershipAcceptRejectTransitions(t *testing.T) {
	api, store := testAPI(t)
	owner, e := store.Setup(context.Background(), "ba-decide-owner", "ba-decide-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	other, e := store.Register(context.Background(), "ba-decide-other", "ba-decide-other-password")
	if e != nil {
		t.Fatal(e)
	}
	ownerCookie := &http.Cookie{Name: "orafo_session", Value: owner.Token}
	otherCookie := &http.Cookie{Name: "orafo_session", Value: other.Token}

	bot := asRow(t, request(api, "POST", "/api/v1/bots", domain.Row{"name": "BA Bot"}, ownerCookie, owner.CSRFToken), 201)
	botID := domain.String(bot, "id")

	pending, e := store.InsertBotAcceptance(context.Background(), owner.Principal, data.InsertBotAcceptanceInput{
		BotID:   botID,
		Title:   "Ship supervise list",
		Summary: "pending for owner",
		TaskID:  domain.ID(),
	})
	if e != nil {
		t.Fatal(e)
	}
	id := pending.ID
	base := "/api/v1/bot-acceptances"
	path := base + "/" + id

	asRow(t, request(api, "GET", path, nil, nil, ""), 401)
	asRow(t, request(api, "POST", path+"/accept", nil, nil, ""), 401)

	listed := asRow(t, request(api, "GET", base+"?status=pending", nil, ownerCookie, ""), 200)
	if len(listed["items"].([]any)) != 1 {
		t.Fatal(listed)
	}
	row := domain.DecodeRow(listed["items"].([]any)[0])
	if domain.String(row, "id") != id || domain.String(row, "botId") != botID || row["status"] != "pending" || row["title"] != "Ship supervise list" {
		t.Fatal(listed)
	}

	got := asRow(t, request(api, "GET", path, nil, ownerCookie, ""), 200)
	if domain.String(got, "id") != id || got["status"] != "pending" || domain.String(got, "taskId") == "" {
		t.Fatal(got)
	}

	// Foreign owner: 404 not 403.
	asRow(t, request(api, "GET", path, nil, otherCookie, ""), 404)
	asRow(t, request(api, "POST", path+"/accept", nil, otherCookie, other.CSRFToken), 404)
	asRow(t, request(api, "GET", base+"/"+domain.ID(), nil, ownerCookie, ""), 404)
	asRow(t, request(api, "GET", base+"/not-a-uuid", nil, ownerCookie, ""), 404)

	asRow(t, request(api, "POST", path+"/accept", nil, ownerCookie, ""), 403)
	accepted := asRow(t, request(api, "POST", path+"/accept", nil, ownerCookie, owner.CSRFToken), 200)
	if accepted["status"] != "accepted" || domain.String(accepted, "id") != id {
		t.Fatal(accepted)
	}
	// Idempotent accept.
	again := asRow(t, request(api, "POST", path+"/accept", nil, ownerCookie, owner.CSRFToken), 200)
	if again["status"] != "accepted" || domain.String(again, "id") != id {
		t.Fatal(again)
	}
	// Pending list empty after accept.
	after := asRow(t, request(api, "GET", base+"?status=pending", nil, ownerCookie, ""), 200)
	if len(after["items"].([]any)) != 0 {
		t.Fatal(after)
	}
	reRead := asRow(t, request(api, "GET", path, nil, ownerCookie, ""), 200)
	if reRead["status"] != "accepted" {
		t.Fatal(reRead)
	}
	// Reject after accept → conflict.
	asRow(t, request(api, "POST", path+"/reject", nil, ownerCookie, owner.CSRFToken), 409)

	// Fresh pending for reject path.
	pending2, e := store.InsertBotAcceptance(context.Background(), owner.Principal, data.InsertBotAcceptanceInput{
		BotID: botID,
		Title: "Reject me",
	})
	if e != nil {
		t.Fatal(e)
	}
	rpath := base + "/" + pending2.ID
	asRow(t, request(api, "POST", rpath+"/reject", domain.Row{"reason": strings.Repeat("r", 2001)}, ownerCookie, owner.CSRFToken), 400)
	rejected := asRow(t, request(api, "POST", rpath+"/reject", domain.Row{"reason": "needs revision"}, ownerCookie, owner.CSRFToken), 200)
	if rejected["status"] != "rejected" || rejected["reason"] != "needs revision" {
		t.Fatal(rejected)
	}
	idem := asRow(t, request(api, "POST", rpath+"/reject", nil, ownerCookie, owner.CSRFToken), 200)
	if idem["status"] != "rejected" {
		t.Fatal(idem)
	}
	asRow(t, request(api, "POST", rpath+"/accept", nil, ownerCookie, owner.CSRFToken), 409)
}

func TestBotAcceptancesOpenAPIDocumentsListGetAcceptReject(t *testing.T) {
	contract := OpenAPI()
	paths := domain.DecodeRow(contract["paths"])
	list := domain.DecodeRow(paths["/bot-acceptances"])
	if list["get"] == nil {
		t.Fatal("GET /bot-acceptances missing")
	}
	byID := domain.DecodeRow(paths["/bot-acceptances/{id}"])
	if byID["get"] == nil {
		t.Fatal("GET /bot-acceptances/{id} missing")
	}
	accept := domain.DecodeRow(paths["/bot-acceptances/{id}/accept"])
	if accept["post"] == nil {
		t.Fatal("POST accept missing")
	}
	reject := domain.DecodeRow(paths["/bot-acceptances/{id}/reject"])
	if reject["post"] == nil {
		t.Fatal("POST reject missing")
	}
	schemas := domain.DecodeRow(domain.DecodeRow(contract["components"])["schemas"])
	for _, name := range []string{"BotAcceptance", "BotAcceptanceList", "RejectBotAcceptance"} {
		if domain.DecodeRow(schemas[name])["additionalProperties"] != false {
			t.Fatal("strict schema missing", name)
		}
	}
}
