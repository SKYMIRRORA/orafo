package knowledge

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func knowledgeStore(t *testing.T) (*data.Store, data.Principal) {
	t.Helper()
	databaseURL := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL for isolated PostgreSQL scheduler integration")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, databaseURL)
	if e != nil {
		t.Fatal(e)
	}
	schema := "test_knowledge_" + domain.ID()[:8]
	if _, e = admin.Exec(ctx, `CREATE SCHEMA `+schema); e != nil {
		t.Fatal(e)
	}
	cfg, e := pgxpool.ParseConfig(databaseURL)
	if e != nil {
		t.Fatal(e)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = admin.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
		admin.Close()
	})
	store := &data.Store{Pool: pool}
	if e = store.Migrate(ctx, filepath.Join("..", "..", "migrations")); e != nil {
		t.Fatal(e)
	}
	session, e := store.Setup(ctx, "knowledge-scheduler-test", "knowledge-scheduler-test-password")
	if e != nil {
		t.Fatal(e)
	}
	return store, session.Principal
}

func TestKnowledgeAutomaticDiscoveryDurabilityAndFailure(t *testing.T) {
	store, p := knowledgeStore(t)
	ctx := context.Background()
	var calls atomic.Int32
	var failed atomic.Bool
	s := New(store)
	s.client = &http.Client{Transport: knowledgeRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		if failed.Load() {
			return &http.Response{StatusCode: 503, Body: io.NopCloser(strings.NewReader("unavailable")), Header: make(http.Header)}, nil
		}
		body := `{"code":0,"data":{"list":[{"bvid":"BV1234567890","title":"调度测试视频","pubdate":1700000000}]}}`
		if r.URL.Host == "www.iesdouyin.com" {
			stamp := time.Now().In(time.FixedZone("Asia/Shanghai", 8*60*60)).Format("2006-01-02 15:04:05")
			body = fmt.Sprintf(`{"status_code":0,"active_time":%q,"word_list":[{"word":"调度测试线索"}]}`, stamp)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	if e := store.SetMemeAutomation(ctx, p, true); e != nil {
		t.Fatal(e)
	}
	// Two actual Run startup scans exercise the database lease, rather than
	// assuming one API replica or simulating a browser-only polling callback.
	work, cancel := context.WithCancel(ctx)
	done1 := make(chan struct{})
	done2 := make(chan struct{})
	go func() { s.Run(work); close(done1) }()
	go func() { s.Run(work); close(done2) }()
	wait := func(state string) data.KnowledgeMemes {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			out, e := s.List(ctx, p, "", "", "")
			if e != nil {
				t.Fatal(e)
			}
			if out.Refresh.State == state {
				return out
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("scheduler did not publish", state)
		return data.KnowledgeMemes{}
	}
	initial := wait("completed")
	cancel()
	<-done1
	<-done2
	if calls.Load() != 2 || len(initial.Items) != 2 || !initial.Automation.Enabled {
		t.Fatal("duplicate dispatch or lost consent", calls.Load(), initial)
	}
	for _, item := range initial.Items {
		if item.Status != "candidate" || item.VerifiedAt != "" || item.Mechanism != "" {
			t.Fatal("automatic discovery pretended human verification", item)
		}
	}
	next, e := time.Parse(time.RFC3339Nano, initial.Automation.NextRefreshAt)
	if e != nil || time.Until(next) < 29*time.Minute {
		t.Fatal("production refresh interval was shortened", next, e)
	}
	// Simulate the next due scan in this task's schema only; production still
	// schedules 30 minutes. Restarted code reads the persisted enabled setting.
	if _, e = store.Pool.Exec(ctx, `UPDATE knowledge_meme_refresh SET next_refresh_at=now()-interval '1 second',state=jsonb_set(state,'{lastAttemptAt}',to_jsonb($2::text)) WHERE workspace_id=$1`, p.WorkspaceID, time.Now().UTC().Add(-2*time.Minute).Format(time.RFC3339Nano)); e != nil {
		t.Fatal(e)
	}
	failed.Store(true)
	work, cancel = context.WithCancel(ctx)
	done1 = make(chan struct{})
	go func() { s.Run(work); close(done1) }()
	after := wait("failed")
	cancel()
	<-done1
	if calls.Load() != 4 || len(after.Items) != 2 || after.Refresh.LastSuccessAt != initial.Refresh.LastSuccessAt {
		t.Fatal("failed scan renewed evidence or lost old leads", calls.Load(), after)
	}
	for i := range after.Sources {
		if after.Sources[i].LastSuccessAt != initial.Sources[i].LastSuccessAt || after.Sources[i].LastError == "" {
			t.Fatal("source failure lost old success", after.Sources)
		}
	}
}
