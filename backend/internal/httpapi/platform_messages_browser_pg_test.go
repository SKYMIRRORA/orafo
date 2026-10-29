package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

// Opt-in real React/HTTP/PG pagination fixture. No provider or Runtime is wired.
func TestPlatformMessagePaginationBrowserFixturePG(t *testing.T) {
	dir := os.Getenv("ORAFO_MESSAGE_PAGINATION_FIXTURE_DIR")
	if dir == "" {
		t.Skip("opt-in isolated message pagination browser fixture")
	}
	if os.Getenv("ORAFO_TEST_DATABASE_URL") == "" {
		t.Fatal("owned PostgreSQL required")
	}
	if e := os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	ready, stop := filepath.Join(dir, "runtime.json"), filepath.Join(dir, "stop")
	for _, p := range []string{ready, stop} {
		if _, e := os.Stat(p); e == nil {
			t.Fatal("use a fresh fixture directory", p)
		}
	}
	api, s := testAPI(t)
	a, e := s.Setup(t.Context(), "message-browser-A", "message-browser-only-password")
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.Register(t.Context(), "message-browser-B", "message-browser-only-password")
	if e != nil {
		t.Fatal(e)
	}
	for index, ss := range []data.Session{a, b} {
		count := 225
		if index == 1 {
			count = 4
		}
		_, e = s.Pool.Exec(t.Context(), `INSERT INTO platform_messages(id,workspace_id,author_id,kind,title,summary,body,status,pinned,starts_at,published_at,created_at,updated_at)
		   SELECT ($5||lpad(to_hex(n),12,'0'))::uuid,$1,$2,'notice',$3||'-'||lpad(n::text,3,'0'),'summary',CASE WHEN n=4 THEN 'deep-body-browser-needle' ELSE 'original body' END,'published',n<=3,'2001-01-01Z','2001-01-01Z','2001-01-01Z','2001-01-01Z' FROM generate_series(1,$4::int)n`, ss.Principal.WorkspaceID, ss.Principal.UserID, []string{"A", "B"}[index], count, []string{"30000000-0000-4000-8000-", "40000000-0000-4000-8000-"}[index])
		if e != nil {
			t.Fatal(e)
		}
	}
	api.AllowedOrigins["http://127.0.0.1:5446"] = true
	var mu sync.Mutex
	events := []domain.Row{}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" && r.URL.Path == "/__fixture/edit-A-004" {
			_, e := s.Pool.Exec(r.Context(), `UPDATE platform_messages SET body='fresh-query-revision',revision=revision+1,updated_at=clock_timestamp() WHERE workspace_id=$1 AND id='30000000-0000-4000-8000-000000000004'`, a.Principal.WorkspaceID)
			if e != nil {
				http.Error(w, e.Error(), 500)
				return
			}
			w.WriteHeader(204)
			return
		}
		if r.Method == "GET" && r.URL.Path == "/__fixture/stats" {
			var readsA, readsB int
			if e := s.Pool.QueryRow(r.Context(), `SELECT count(*) FILTER(WHERE user_id=$1),count(*) FILTER(WHERE user_id=$2) FROM platform_message_reads`, a.Principal.UserID, b.Principal.UserID).Scan(&readsA, &readsB); e != nil {
				http.Error(w, e.Error(), 500)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			json.NewEncoder(w).Encode(domain.Row{"readsA": readsA, "readsB": readsB, "events": events})
			return
		}
		if r.URL.Path == "/api/v1/messages/read" && r.Method == "POST" {
			var body struct {
				IDs []string `json:"ids"`
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil {
				http.Error(w, "bad fixture observation", 500)
				return
			}
			raw, _ := json.Marshal(domain.Row{"ids": body.IDs})
			r.Body = io.NopCloser(bytes.NewReader(raw))
			mu.Lock()
			events = append(events, domain.Row{"method": "POST", "path": r.URL.Path, "ids": body.IDs})
			mu.Unlock()
		}
		api.ServeHTTP(w, r)
	})
	listener, e := net.Listen("tcp", "127.0.0.1:19446")
	if e != nil {
		t.Fatal(e)
	}
	server := &http.Server{Handler: handler}
	go server.Serve(listener)
	defer server.Close()
	info := domain.Row{"api": "http://127.0.0.1:19446", "isolatedSchema": true, "schema": s.Pool.Config().ConnConfig.RuntimeParams["search_path"], "sessions": domain.Row{"A": domain.Row{"cookie": a.Token}, "B": domain.Row{"cookie": b.Token}}}
	raw, _ := json.Marshal(info)
	if e = os.WriteFile(ready, raw, 0600); e != nil {
		t.Fatal(e)
	}
	defer os.Remove(ready)
	deadline := time.Now().Add(8 * time.Minute)
	for time.Now().Before(deadline) {
		if _, e = os.Stat(stop); e == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("browser fixture did not stop")
}
