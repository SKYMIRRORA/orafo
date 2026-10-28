package data

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"orafo/internal/domain"
)

func TestPlatformMessagePageCursorContract(t *testing.T) {
	p := Principal{WorkspaceID: domain.ID(), UserID: domain.ID()}
	page, err := preparePlatformMessagePage(p, "inbox", nil)
	if err != nil || page.Scope.Limit != 100 || page.Scope.Kind != "all" || page.Scope.Read != "all" {
		t.Fatal(page, err)
	}
	at := time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC)
	cursor := page.next(p, "inbox", at, at.Add(-time.Hour).Format(time.RFC3339Nano), domain.ID(), true)
	if _, err = preparePlatformMessagePage(p, "inbox", []PlatformMessagePageQuery{{Cursor: cursor}}); err != nil {
		t.Fatal(err)
	}
	for name, query := range map[string]PlatformMessagePageQuery{
		"limit": {Limit: 101}, "negative": {Limit: -1}, "kind": {Kind: "invalid"}, "read": {Read: "invalid"}, "status": {Status: "draft"},
		"query-size": {Query: strings.Repeat("字", 201)}, "query-control": {Query: "a\x00b"}, "cursor-size": {Cursor: strings.Repeat("a", 1025)},
		"cursor-base64": {Cursor: "??"}, "cursor-json": {Cursor: base64.RawURLEncoding.EncodeToString([]byte(`{"v":1,"extra":true}`))},
		"different-limit": {Cursor: cursor, Limit: 50}, "different-query": {Cursor: cursor, Query: "needle"}, "different-kind": {Cursor: cursor, Kind: "notice"}, "different-read": {Cursor: cursor, Read: "unread"},
		"changed-catalog-resolution": {Cursor: cursor, ModelIDs: []string{"image-01"}}, "invalid-model-resolution": {ModelIDs: []string{"not a model"}},
	} {
		t.Run(name, func(t *testing.T) {
			if _, e := preparePlatformMessagePage(p, "inbox", []PlatformMessagePageQuery{query}); errorCode(e) != "invalid_argument" {
				t.Fatal(e)
			}
		})
	}
	for name, principal := range map[string]Principal{"workspace": {WorkspaceID: domain.ID(), UserID: p.UserID}, "actor": {WorkspaceID: p.WorkspaceID, UserID: domain.ID()}} {
		t.Run(name, func(t *testing.T) {
			if _, e := preparePlatformMessagePage(principal, "inbox", []PlatformMessagePageQuery{{Cursor: cursor}}); errorCode(e) != "invalid_argument" {
				t.Fatal(e)
			}
		})
	}
	if _, e := preparePlatformMessagePage(p, "manage", []PlatformMessagePageQuery{{Cursor: cursor}}); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
}

func seedMessagePageRows(t *testing.T, s *Store, p Principal) {
	t.Helper()
	_, err := s.Pool.Exec(context.Background(), `INSERT INTO platform_messages(id,workspace_id,author_id,kind,title,summary,body,status,model_id,subject,pinned,starts_at,published_at,created_at,updated_at)
	SELECT ('10000000-0000-4000-8000-'||lpad(to_hex(n),12,'0'))::uuid,$1,$2,
	CASE WHEN n=6 THEN 'model_update' ELSE 'notice' END,
	CASE WHEN n=4 THEN 'deep-title-needle' ELSE 'message-'||n END,
	CASE WHEN n=5 THEN 'deep-summary-needle' ELSE 'summary' END,
	CASE WHEN n=4 THEN 'deep-body-needle' WHEN n=7 THEN 'literal %_ needle' ELSE 'body' END,'published',
	CASE WHEN n=6 THEN 'deep-model-needle' ELSE '' END,CASE WHEN n=6 THEN 'model' ELSE 'studio' END,n<=3,'2001-01-01T00:00:00.123456Z','2001-01-01T00:00:00.123456Z','2001-01-01T00:00:00.123456Z','2001-01-01T00:00:00.123456Z'
	FROM generate_series(1,225) n`, p.WorkspaceID, p.UserID)
	if err != nil {
		t.Fatal(err)
	}
}

func TestPlatformMessagePaginationPG(t *testing.T) {
	s := testStore(t)
	ss, err := s.Setup(t.Context(), "page-owner", "page-owner-password")
	if err != nil {
		t.Fatal(err)
	}
	p := ss.Principal
	seedMessagePageRows(t, s, p)
	first, err := s.PlatformInbox(t.Context(), p)
	if err != nil || len(first.Items) != 100 || first.NextCursor == "" || !first.Truncated || first.Unread != 225 {
		t.Fatal(len(first.Items), first.NextCursor, first.Unread, err)
	}
	if !first.Items[0].Pinned || !first.Items[1].Pinned || !first.Items[2].Pinned || first.Items[3].Pinned {
		t.Fatal("pin sorting changed")
	}
	for i := 1; i < 3; i++ {
		if first.Items[i-1].ID <= first.Items[i].ID {
			t.Fatal("tied timestamp must use descending UUID")
		}
	}
	seen := map[string]bool{}
	for _, x := range first.Items {
		seen[x.ID] = true
	}
	cursor := first.NextCursor
	for cursor != "" {
		page, e := s.PlatformInbox(t.Context(), p, PlatformMessagePageQuery{Cursor: cursor})
		if e != nil {
			t.Fatal(e)
		}
		for _, x := range page.Items {
			if seen[x.ID] {
				t.Fatal("duplicate", x.ID)
			}
			seen[x.ID] = true
		}
		cursor = page.NextCursor
	}
	if len(seen) != 225 {
		t.Fatal("missing tied rows", len(seen))
	}
	for _, q := range []string{"deep-title-needle", "deep-body-needle", "deep-summary-needle", "deep-model-needle", "%_"} {
		page, e := s.PlatformInbox(t.Context(), p, PlatformMessagePageQuery{Query: q})
		if e != nil || len(page.Items) != 1 {
			t.Fatal("full range literal search", q, len(page.Items), e)
		}
	}
	var reads int
	if e := s.Pool.QueryRow(t.Context(), `SELECT count(*) FROM platform_message_reads`).Scan(&reads); e != nil || reads != 0 {
		t.Fatal("listing marked messages read", reads, e)
	}
	model, e := s.PlatformInbox(t.Context(), p, PlatformMessagePageQuery{Kind: "model_update", Read: "unread"})
	if e != nil || len(model.Items) != 1 {
		t.Fatal(model, e)
	}
	if _, e = s.MarkPlatformMessagesRead(t.Context(), p, []string{model.Items[0].ID}); e != nil {
		t.Fatal(e)
	}
	read, e := s.PlatformInbox(t.Context(), p, PlatformMessagePageQuery{Kind: "model_update", Read: "read"})
	if e != nil || len(read.Items) != 1 {
		t.Fatal(read, e)
	}
	ids := []string{}
	for _, x := range first.Items {
		ids = append(ids, x.ID)
	}
	if _, e = s.MarkPlatformMessagesRead(t.Context(), p, ids[:41]); errorCode(e) != "invalid_argument" {
		t.Fatal("existing40 limit changed", e)
	}
	viewer := insertMessageMember(t, s, p.WorkspaceID, "page-viewer", "viewer")
	view, e := s.PlatformInbox(t.Context(), viewer, PlatformMessagePageQuery{Limit: 2})
	if e != nil || view.NextCursor == "" {
		t.Fatal(view, e)
	}
	if _, e = s.PlatformManaged(t.Context(), viewer); errorCode(e) != "forbidden" {
		t.Fatal(e)
	}
	if _, e = s.PlatformInbox(t.Context(), viewer, PlatformMessagePageQuery{Cursor: first.NextCursor}); errorCode(e) != "invalid_argument" {
		t.Fatal("foreign actor cursor", e)
	}
	if _, e = s.PlatformInbox(t.Context(), insertMessageWorkspace(t, s), PlatformMessagePageQuery{Cursor: first.NextCursor}); errorCode(e) != "invalid_argument" {
		t.Fatal("foreign workspace cursor", e)
	}
	if _, e = s.Pool.Exec(t.Context(), `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, viewer.WorkspaceID, viewer.UserID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.PlatformInbox(t.Context(), viewer, PlatformMessagePageQuery{Cursor: view.NextCursor, Limit: 2}); errorCode(e) != "forbidden" {
		t.Fatal("revoked page authorized", e)
	}
}

func TestPlatformMessageManagedPaginationPG(t *testing.T) {
	s := testStore(t)
	ss, e := s.Setup(t.Context(), "manage-page-owner", "manage-page-password")
	if e != nil {
		t.Fatal(e)
	}
	p := ss.Principal
	seedMessagePageRows(t, s, p)
	for _, status := range []string{"draft", "archived"} {
		_, e = s.Pool.Exec(t.Context(), `INSERT INTO platform_messages(id,workspace_id,author_id,kind,title,summary,body,status) VALUES($1,$2,$3,'notice',$4,'summary','body',$4)`, domain.ID(), p.WorkspaceID, p.UserID, status)
		if e != nil {
			t.Fatal(e)
		}
	}
	first, e := s.PlatformManaged(t.Context(), p)
	if e != nil || len(first.Items) != 100 || first.NextCursor == "" {
		t.Fatal(len(first.Items), e)
	}
	seen := map[string]bool{}
	cursor := ""
	for {
		page, e := s.PlatformManaged(t.Context(), p, PlatformMessagePageQuery{Cursor: cursor})
		if e != nil {
			t.Fatal(e)
		}
		for _, x := range page.Items {
			if seen[x.ID] {
				t.Fatal("duplicate", x.ID)
			}
			seen[x.ID] = true
		}
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
	}
	if len(seen) != 227 {
		t.Fatal(len(seen))
	}
	for _, status := range []string{"draft", "archived"} {
		page, e := s.PlatformManaged(t.Context(), p, PlatformMessagePageQuery{Status: status, Query: status})
		if e != nil || len(page.Items) != 1 || page.Items[0].Status != status {
			t.Fatal(status, page, e)
		}
	}
	if _, e = s.PlatformManaged(t.Context(), p, PlatformMessagePageQuery{Cursor: first.NextCursor, Status: "draft"}); errorCode(e) != "invalid_argument" {
		t.Fatal(e)
	}
}

func TestPlatformMessagePaginationFencePG(t *testing.T) {
	s := testStore(t)
	ss, e := s.Setup(t.Context(), "fence-owner", "fence-owner-password")
	if e != nil {
		t.Fatal(e)
	}
	p := ss.Principal
	seedMessagePageRows(t, s, p)
	first, e := s.PlatformInbox(t.Context(), p, PlatformMessagePageQuery{Limit: 10})
	if e != nil {
		t.Fatal(e)
	}
	changed := first.Items[0].ID
	if _, e = s.Pool.Exec(t.Context(), `UPDATE platform_messages SET pinned=false,updated_at=clock_timestamp() WHERE id=$1`, changed); e != nil {
		t.Fatal(e)
	}
	seen := map[string]bool{}
	for _, x := range first.Items {
		seen[x.ID] = true
	}
	cursor := first.NextCursor
	for cursor != "" {
		page, e := s.PlatformInbox(t.Context(), p, PlatformMessagePageQuery{Limit: 10, Cursor: cursor})
		if e != nil {
			t.Fatal(e)
		}
		for _, x := range page.Items {
			if seen[x.ID] {
				t.Fatal("moving pin duplicated row", x.ID)
			}
			seen[x.ID] = true
		}
		cursor = page.NextCursor
	}
	if len(seen) != 225 {
		t.Fatal("pin change lost other original rows", len(seen))
	}
}
