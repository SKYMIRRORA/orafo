// Local, task-owned UI review helper. This is not the production entry point.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/httpapi"
)

type privateFixture struct {
	Schema   string `json:"schema"`
	Username string `json:"username"`
	Password string `json:"password"`
	APIPort  int    `json:"apiPort"`
}

func must(e error) {
	if e != nil {
		panic(e)
	}
}

func main() {
	// Task-owned review environment uses the user's explicit Fake-IP TUN.
	must(os.Setenv("ORAFO_KNOWLEDGE_ALLOW_TUNNEL_DNS", "1"))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	root, err := filepath.Abs(filepath.Join("..", ".local", "knowledge-20261018"))
	must(err)
	must(os.MkdirAll(root, 0700))
	privatePath := filepath.Join(root, "private.json")
	fixture := privateFixture{Schema: "qa_knowledge_" + domain.ID()[:8], Username: "knowledge-review-" + domain.ID()[:8], Password: domain.ID() + "aA1!", APIPort: 8815}
	existing := false
	if raw, e := os.ReadFile(privatePath); e == nil {
		must(json.Unmarshal(raw, &fixture))
		existing = true
	}
	admin, e := pgxpool.New(ctx, os.Getenv("ORAFO_TEST_DATABASE_URL"))
	must(e)
	defer admin.Close()
	if !existing {
		_, e = admin.Exec(ctx, `CREATE SCHEMA `+fixture.Schema)
		must(e)
	}
	cfg, e := pgxpool.ParseConfig(os.Getenv("ORAFO_TEST_DATABASE_URL"))
	must(e)
	cfg.ConnConfig.RuntimeParams["search_path"] = fixture.Schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	must(e)
	defer pool.Close()
	store := &data.Store{Pool: pool}
	must(store.Migrate(ctx, "migrations"))
	var session data.Session
	if existing {
		session, e = store.Login(ctx, fixture.Username, fixture.Password)
	} else {
		session, e = store.Setup(ctx, fixture.Username, fixture.Password)
	}
	must(e)
	raw, e := json.MarshalIndent(fixture, "", "  ")
	must(e)
	must(os.WriteFile(privatePath, raw, 0600))
	raw, e = json.MarshalIndent(session, "", "  ")
	must(e)
	must(os.WriteFile(filepath.Join(root, "session.json"), raw, 0600))
	api := httpapi.New(store, &assets.Service{Store: store, Root: filepath.Join(root, "assets")})
	api.AllowedOrigins["http://knowledge.localhost:5194"] = true
	api.AllowedOrigins["http://localhost:5194"] = true
	go api.Knowledge.Run(ctx)
	go func() {
		result, e := api.Knowledge.Refresh(ctx, session.Principal)
		if e != nil {
			fmt.Println("initial public source check failed; source state is readable")
			return
		}
		fmt.Printf("initial public source check: state=%s candidates=%d\n", result.Refresh.State, len(result.Items))
	}()
	server := &http.Server{Addr: "127.0.0.1:8815", Handler: api, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	fmt.Println("knowledge review API listening on 127.0.0.1:8815; credentials remain in task-private files")
	if e = server.ListenAndServe(); e != nil && e != http.ErrServerClosed {
		panic(e)
	}
}
