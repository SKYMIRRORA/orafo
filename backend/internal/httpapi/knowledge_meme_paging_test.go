package httpapi

import (
	"context"
	"net/http"
	"net/url"
	"orafo/internal/data"
	"orafo/internal/domain"
	"testing"
	"time"
)

func TestKnowledgeMemePGHTTPQueryBoundPaging(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	session, err := store.Setup(ctx, "knowledge-page-owner", "knowledge-page-test-password")
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: session.Token}
	now := time.Now().UTC()
	for i := 0; i < 3; i++ {
		_, err = store.ImportKnowledgeMeme(ctx, session.Principal, data.KnowledgeMemeInput{ID: domain.ID(), Title: "分页资料", Summary: "只读分页验收", ObservedAt: now.Add(-time.Hour).Format(time.RFC3339Nano), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339Nano), Sources: []data.MemeSource{{Title: "验收来源", URL: "https://example.com/test"}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	first := asRow(t, request(api, "GET", "/api/v1/knowledge/memes?q="+url.QueryEscape("分页")+"&limit=2", nil, cookie, ""), 200)
	cursor := domain.String(first, "nextCursor")
	if len(first["items"].([]any)) != 2 || cursor == "" || first["truncated"] != true {
		t.Fatal(first)
	}
	second := asRow(t, request(api, "GET", "/api/v1/knowledge/memes?q="+url.QueryEscape("分页")+"&limit=2&cursor="+url.QueryEscape(cursor), nil, cookie, ""), 200)
	if len(second["items"].([]any)) != 1 || domain.String(second, "nextCursor") != "" || second["truncated"] != false {
		t.Fatal(second)
	}
	asRow(t, request(api, "GET", "/api/v1/knowledge/memes?q="+url.QueryEscape("其他")+"&limit=2&cursor="+url.QueryEscape(cursor), nil, cookie, ""), 409)
	asRow(t, request(api, "GET", "/api/v1/knowledge/memes?limit=0", nil, cookie, ""), 400)
}
