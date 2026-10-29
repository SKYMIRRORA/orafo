package httpapi

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestPlatformMessagePageQueryBoundaries(t *testing.T) {
	for _, raw := range []string{"limit=0", "limit=101", "limit=01", "limit=-1", "limit=x", "q=a&q=b", "cursor=x&cursor=y", "unknown=1", "q=%XX", strings.Repeat("a", 4097)} {
		r := httptest.NewRequest("GET", "/api/v1/messages", nil)
		r.URL.RawQuery = raw
		if _, e := messagePageQuery(r); e == nil {
			t.Fatal("query accepted", raw)
		}
	}
	r := httptest.NewRequest("GET", "/api/v1/messages?q=needle&kind=notice&read=unread&limit=25", nil)
	query, e := messagePageQuery(r)
	if e != nil || query.Query != "needle" || query.Limit != 25 || query.Kind != "notice" || query.Read != "unread" {
		t.Fatal(query, e)
	}
}

func TestPlatformMessagePaginationOpenAPI(t *testing.T) {
	spec := OpenAPI()
	paths := domain.DecodeRow(spec["paths"])
	schemas := domain.DecodeRow(domain.DecodeRow(spec["components"])["schemas"])
	for _, path := range []string{"/messages", "/messages/manage"} {
		operation := domain.DecodeRow(domain.DecodeRow(paths[path])["get"])
		raw, ok := operation["parameters"].([]any)
		if !ok || len(raw) != 6 {
			t.Fatal(path, operation)
		}
	}
	for _, name := range []string{"PlatformInbox", "PlatformManagedMessages"} {
		props := domain.DecodeRow(domain.DecodeRow(schemas[name])["properties"])
		if props["nextCursor"] == nil || props["pageScope"] == nil {
			t.Fatal(name)
		}
	}
	read := domain.DecodeRow(domain.DecodeRow(domain.DecodeRow(schemas["PlatformMessageRead"])["properties"])["ids"])
	if domain.Number(read, "maxItems") != 40 {
		t.Fatal("existing40 read limit changed", read)
	}
}

func TestPlatformMessagePaginationHTTP(t *testing.T) {
	api, s := testAPI(t)
	session, e := s.Setup(t.Context(), "http-page-owner", "http-page-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	_, e = s.Pool.Exec(t.Context(), `INSERT INTO platform_messages(id,workspace_id,author_id,kind,title,summary,body,status,pinned,starts_at,published_at,created_at,updated_at)
	SELECT ('20000000-0000-4000-8000-'||lpad(to_hex(n),12,'0'))::uuid,$1,$2,'notice','message-'||n,'summary',CASE WHEN n=4 THEN 'needle-old-message' ELSE 'body' END,'published',n<=3,'2001-01-01Z','2001-01-01Z','2001-01-01Z','2001-01-01Z' FROM generate_series(1,225)n`, session.Principal.WorkspaceID, session.Principal.UserID)
	if e != nil {
		t.Fatal(e)
	}
	cookie := &http.Cookie{Name: "orafo_session", Value: session.Token}
	firstResponse := request(api, "GET", "/api/v1/messages", nil, cookie, "")
	first := asRow(t, firstResponse, 200)
	items := first["items"].([]any)
	if len(items) != 100 || domain.String(first, "nextCursor") == "" || firstResponse.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(first)
	}
	seen := map[string]bool{}
	for _, item := range items {
		seen[domain.String(domain.DecodeRow(item), "id")] = true
	}
	cursor := domain.String(first, "nextCursor")
	for cursor != "" {
		page := asRow(t, request(api, "GET", "/api/v1/messages?cursor="+cursor, nil, cookie, ""), 200)
		for _, raw := range page["items"].([]any) {
			id := domain.String(domain.DecodeRow(raw), "id")
			if seen[id] {
				t.Fatal("duplicate", id)
			}
			seen[id] = true
		}
		cursor = domain.String(page, "nextCursor")
	}
	if len(seen) != 225 {
		t.Fatal(len(seen))
	}
	search := asRow(t, request(api, "GET", "/api/v1/messages?q=needle-old-message", nil, cookie, ""), 200)
	if len(search["items"].([]any)) != 1 || domain.String(domain.DecodeRow(search["pageScope"]), "q") != "needle-old-message" {
		t.Fatal(search)
	}
	model := api.Gateway.ModelCatalog()[0]
	if _, e = s.Pool.Exec(t.Context(), `UPDATE platform_messages SET model_id=$1 WHERE id='20000000-0000-4000-8000-000000000005'`, model.ID); e != nil {
		t.Fatal(e)
	}
	byName := asRow(t, request(api, "GET", "/api/v1/messages?q="+url.QueryEscape(model.Name), nil, cookie, ""), 200)
	if len(byName["items"].([]any)) != 1 {
		t.Fatal("actual local model display name search", model.Name, byName)
	}
	t.Run("saved_display_name_rename_and_cursor_scope", func(t *testing.T) {
		api.developerUserIDs = map[string]bool{session.Principal.UserID: true}
		defer func() { api.developerUserIDs = nil }()
		metadata := gateway.ModelMetadata{ID: model.ID, Modality: model.Modality, Name: "暮色镜头初名", Summary: "message name search fixture", Status: 1}
		for _, row := range api.Gateway.ModelDesk().Models {
			if row.ID == model.ID {
				metadata.Vendor = row.Vendor
				break
			}
		}
		saved := asRow(t, request(api, "POST", "/api/v1/developer/models", data.SaveModelMetadataInput{CommandID: domain.ID(), Metadata: metadata}, cookie, session.CSRFToken), 200)
		if domain.Number(saved, "revision") != 1 {
			t.Fatal("metadata save receipt", saved)
		}
		if _, err := s.Pool.Exec(t.Context(), `UPDATE platform_messages SET model_id=$1 WHERE id='20000000-0000-4000-8000-000000000006'`, model.ID); err != nil {
			t.Fatal(err)
		}
		firstName := "/api/v1/messages?q=" + url.QueryEscape(metadata.Name)
		page := asRow(t, request(api, "GET", firstName+"&limit=1", nil, cookie, ""), 200)
		if len(page["items"].([]any)) != 1 || domain.String(page, "nextCursor") == "" {
			t.Fatal("saved model name must find model-id-only messages across the original full range", page)
		}
		cursor := domain.String(page, "nextCursor")
		rest := asRow(t, request(api, "GET", firstName+"&limit=1&cursor="+cursor, nil, cookie, ""), 200)
		if len(rest["items"].([]any)) != 1 {
			t.Fatal("saved model name continuation", rest)
		}
		metadata.Revision = 1
		metadata.Name = "暮色镜头现名"
		asRow(t, request(api, "POST", "/api/v1/developer/models", data.SaveModelMetadataInput{CommandID: domain.ID(), ExpectedRevision: 1, Metadata: metadata}, cookie, session.CSRFToken), 200)
		// The same old query now resolves a different local model set; a cursor
		// cannot silently cross that catalog change, even with unchanged actor.
		asRow(t, request(api, "GET", firstName+"&limit=1&cursor="+cursor, nil, cookie, ""), 400)
		currentName := "/api/v1/messages?q=" + url.QueryEscape(metadata.Name)
		asRow(t, request(api, "GET", currentName+"&limit=1&cursor="+cursor, nil, cookie, ""), 400)
		current := asRow(t, request(api, "GET", currentName, nil, cookie, ""), 200)
		if len(current["items"].([]any)) != 2 {
			t.Fatal("renamed current catalog must find the two model-id-only messages", current)
		}
		old := asRow(t, request(api, "GET", firstName, nil, cookie, ""), 200)
		if len(old["items"].([]any)) != 0 {
			t.Fatal("old name is not silently retained as a current alias", old)
		}
		managed := asRow(t, request(api, "GET", "/api/v1/messages/manage?q="+url.QueryEscape(metadata.Name), nil, cookie, ""), 200)
		if len(managed["items"].([]any)) != 2 {
			t.Fatal("management uses the same current model catalog", managed)
		}
	})
	t.Run("metadata_failure_is_not_an_empty_search_or_legacy_read_failure", func(t *testing.T) {
		if _, err := s.Pool.Exec(t.Context(), `ALTER TABLE model_metadata RENAME TO message_test_unavailable_metadata`); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if _, err := s.Pool.Exec(t.Context(), `ALTER TABLE message_test_unavailable_metadata RENAME TO model_metadata`); err != nil {
				t.Error(err)
			}
		}()
		asRow(t, request(api, "GET", "/api/v1/messages", nil, cookie, ""), 200)
		failure := asRow(t, request(api, "GET", "/api/v1/messages?q=body", nil, cookie, ""), 503)
		if domain.String(failure, "code") != "dependency_unavailable" {
			t.Fatal("search must report unavailable metadata", failure)
		}
		asRow(t, request(api, "GET", "/api/v1/messages/manage?q=body", nil, cookie, ""), 503)
	})
	for _, query := range []string{"limit=0", "limit=101", "q=a&q=b", "kind=unknown", "read=unknown", "status=draft", "cursor=invalid", "q=" + strings.Repeat("a", 201)} {
		asRow(t, request(api, "GET", "/api/v1/messages?"+query, nil, cookie, ""), 400)
	}
	for _, query := range []string{"q=changed", "kind=notice", "read=unread", "limit=50"} {
		asRow(t, request(api, "GET", "/api/v1/messages?cursor="+domain.String(first, "nextCursor")+"&"+query, nil, cookie, ""), 400)
	}
	asRow(t, request(api, "GET", "/api/v1/messages/manage?cursor="+domain.String(first, "nextCursor"), nil, cookie, ""), 400)
	other, e := s.Register(t.Context(), "foreign-page-user", "foreign-page-password")
	if e != nil {
		t.Fatal(e)
	}
	asRow(t, request(api, "GET", "/api/v1/messages?cursor="+domain.String(first, "nextCursor"), nil, &http.Cookie{Name: "orafo_session", Value: other.Token}, ""), 400)
	asRow(t, request(api, "GET", "/api/v1/messages?cursor="+domain.String(first, "nextCursor"), nil, nil, ""), 401)
	var reads int
	if e = s.Pool.QueryRow(t.Context(), `SELECT count(*) FROM platform_message_reads`).Scan(&reads); e != nil || reads != 0 {
		t.Fatal("listing wrote read receipts", reads, e)
	}
	ids := []string{}
	for _, raw := range items[:41] {
		ids = append(ids, domain.String(domain.DecodeRow(raw), "id"))
	}
	asRow(t, request(api, "POST", "/api/v1/messages/read", domain.Row{"ids": ids}, cookie, session.CSRFToken), 400)
	asRow(t, request(api, "POST", "/api/v1/messages/read", domain.Row{"ids": ids[:40]}, cookie, ""), 403)
	asRow(t, request(api, "POST", "/api/v1/messages/read", domain.Row{"ids": ids[:40]}, cookie, session.CSRFToken), 200)
	unread := asRow(t, request(api, "GET", "/api/v1/messages?read=read", nil, cookie, ""), 200)
	if len(unread["items"].([]any)) != 40 {
		t.Fatal(unread)
	}
}
