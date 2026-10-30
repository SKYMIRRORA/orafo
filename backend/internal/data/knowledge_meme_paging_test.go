package data

import (
	"context"
	"encoding/json"
	"orafo/internal/domain"
	"testing"
	"time"
)

func TestKnowledgeMemePGCursorReadsBeyondFiveHundredAndBindsSearch(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	base := knowledgeFixtureInput()
	base.ObservedAt = time.Now().UTC().Format(time.RFC3339Nano)
	base.Title = "分页同一时间资料"
	raw, _ := json.Marshal(KnowledgeMeme{KnowledgeMemeInput: base, Status: "candidate", Revision: 1})
	if _, err := s.Pool.Exec(ctx, `INSERT INTO knowledge_memes(workspace_id,id,author_id,origin_key,request_digest,document) SELECT $1,md5(n::text)::uuid,$2,'paging:'||n,'test',jsonb_set($3::jsonb,'{id}',to_jsonb(md5(n::text)::uuid::text)) FROM generate_series(1,513) n`, p.WorkspaceID, p.UserID, raw); err != nil {
		t.Fatal(err)
	}
	cursor := ""
	ids := map[string]bool{}
	pages := 0
	for {
		out, err := s.KnowledgeMemesPage(ctx, p, "分页", "candidate", "", KnowledgeMemePage{Cursor: cursor, Limit: 48})
		if err != nil {
			t.Fatal(err)
		}
		pages++
		if len(out.Items) > 48 {
			t.Fatal("page exceeded limit")
		}
		for _, row := range out.Items {
			if ids[row.ID] {
				t.Fatal("duplicate position", row.ID)
			}
			ids[row.ID] = true
		}
		if out.NextCursor == "" {
			if out.Truncated {
				t.Fatal("reported more rows without cursor")
			}
			break
		}
		if pages > 20 {
			t.Fatal("cursor did not advance")
		}
		cursor = out.NextCursor
	}
	if len(ids) != 513 || pages != 11 {
		t.Fatal("did not traverse beyond old 500 limit", len(ids), pages)
	}
	first, err := s.KnowledgeMemesPage(ctx, p, "分页", "candidate", "", KnowledgeMemePage{Limit: 48})
	if err != nil || first.NextCursor == "" {
		t.Fatal(first, err)
	}
	for _, in := range []struct {
		q, status, mechanism string
		limit                int
	}{{"其他", "candidate", "", 48}, {"分页", "verified", "", 48}, {"分页", "candidate", "其他", 48}, {"分页", "candidate", "", 24}} {
		if _, err := s.KnowledgeMemesPage(ctx, p, in.q, in.status, in.mechanism, KnowledgeMemePage{Cursor: first.NextCursor, Limit: in.limit}); errorCode(err) != "search_cursor_stale" {
			t.Fatal("cursor changed query silently", in, err)
		}
	}
	foreign := p
	foreign.UserID = domain.ID()
	if _, err = s.KnowledgeMemesPage(ctx, foreign, "分页", "candidate", "", KnowledgeMemePage{Cursor: first.NextCursor, Limit: 48}); err == nil {
		t.Fatal("another actor reused cursor")
	}
	if _, err = s.KnowledgeMemesPage(ctx, p, "分页", "candidate", "", KnowledgeMemePage{Cursor: "broken", Limit: 48}); err == nil {
		t.Fatal("bad cursor accepted")
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE memberships SET disabled_at=now() WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.KnowledgeMemesPage(ctx, p, "分页", "candidate", "", KnowledgeMemePage{Cursor: first.NextCursor, Limit: 48}); errorCode(err) != "forbidden" {
		t.Fatal("cursor bypassed revoked membership", err)
	}
}
