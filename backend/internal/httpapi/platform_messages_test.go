package httpapi

import (
	"net/http"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestPlatformMessageOpenAPI(t *testing.T) {
	spec := OpenAPI()
	paths := domain.DecodeRow(spec["paths"])
	schemas := domain.DecodeRow(domain.DecodeRow(spec["components"])["schemas"])
	for _, path := range []string{"/messages", "/messages/unread", "/messages/manage", "/messages/read", "/messages/{id}", "/messages/{id}/publish", "/messages/{id}/archive"} {
		if paths[path] == nil {
			t.Fatal("missing message route", path)
		}
	}
	for _, name := range []string{"PlatformMessageInput", "PlatformMessagePatch", "PlatformMessageRevision", "PlatformMessageRead"} {
		if domain.DecodeRow(schemas[name])["additionalProperties"] != false {
			t.Fatal("open input schema", name)
		}
	}
	input := domain.DecodeRow(domain.DecodeRow(schemas["PlatformMessageInput"])["properties"])
	if domain.DecodeRow(input["clientRequestId"])["format"] != "uuid" || domain.DecodeRow(paths["/messages/{id}"])["get"] == nil {
		t.Fatal("missing idempotent creation or exact owner read contract")
	}
}

func TestPlatformMessageHTTP(t *testing.T) {
	api, store := testAPI(t)
	ss, e := store.Setup(t.Context(), "message-owner", "message-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: ss.Token}
	asRow(t, request(api, "GET", "/api/v1/messages", nil, nil, ""), 401)
	asRow(t, request(api, "POST", "/api/v1/messages", domain.Row{"kind": "notice", "title": "没有令牌", "summary": "没有令牌", "body": "没有令牌", "publish": true}, cookie, ""), 403)
	created := asRow(t, request(api, "POST", "/api/v1/messages", domain.Row{"kind": "model_update", "title": "图像模型上新", "summary": "菜单里可以选 image-01", "body": "价目没变。", "modelId": "image-01", "publish": true}, cookie, ss.CSRFToken), 201)
	if created["status"] != "published" || created["modelId"] != "image-01" {
		t.Fatal(created)
	}
	inbox := asRow(t, request(api, "GET", "/api/v1/messages", nil, cookie, ""), 200)
	items, _ := inbox["items"].([]any)
	if len(items) != 1 || inbox["unread"] != float64(1) {
		t.Fatal(inbox)
	}
	asRow(t, request(api, "POST", "/api/v1/messages/read", domain.Row{"ids": []string{domain.String(created, "id")}}, cookie, ss.CSRFToken), 200)
	unread := asRow(t, request(api, "GET", "/api/v1/messages/unread", nil, cookie, ""), 200)
	if unread["count"] != float64(0) {
		t.Fatal(unread)
	}
	asRow(t, request(api, "POST", "/api/v1/messages", domain.Row{"kind": "discount", "title": "折扣", "summary": "没写结束", "body": "不该发出", "publish": true}, cookie, ss.CSRFToken), 400)
	key := domain.ID()
	draftInput := domain.Row{"clientRequestId": key, "kind": "discount", "title": "仅结束时间草稿", "summary": "默认立即发出", "body": "原草稿", "action": "membership", "endsAt": time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano), "publish": false}
	draft := asRow(t, request(api, "POST", "/api/v1/messages", draftInput, cookie, ss.CSRFToken), 201)
	replay := asRow(t, request(api, "POST", "/api/v1/messages", draftInput, cookie, ss.CSRFToken), 201)
	if draft["id"] != replay["id"] || draft["status"] != "draft" || domain.String(draft, "startsAt") != "" {
		t.Fatal("idempotent end-only draft creation failed", draft, replay)
	}
	exact := asRow(t, request(api, "GET", "/api/v1/messages/"+domain.String(draft, "id"), nil, cookie, ""), 200)
	if exact["id"] != draft["id"] {
		t.Fatal(exact)
	}
	draftInput["body"] = "不同内容"
	conflict := asRow(t, request(api, "POST", "/api/v1/messages", draftInput, cookie, ss.CSRFToken), 409)
	if conflict["code"] != "idempotency_conflict" {
		t.Fatal(conflict)
	}
	asRow(t, request(api, "GET", "/api/v1/messages/"+domain.String(draft, "id"), nil, nil, ""), 401)
	asRow(t, request(api, "GET", "/api/v1/messages/not-a-uuid", nil, cookie, ""), 400)
	draftInput["clientRequestId"] = "not-a-uuid"
	asRow(t, request(api, "POST", "/api/v1/messages", draftInput, cookie, ss.CSRFToken), 400)
}
