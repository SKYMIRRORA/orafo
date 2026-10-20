package httpapi

import (
	"net/http"
	"testing"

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
}
