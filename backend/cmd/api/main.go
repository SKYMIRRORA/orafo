package main

import (
	"context"
	"log/slog"
	"net/http"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/httpapi"
	"orafo/internal/opsready"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	secureSessionCookies, e := sessionCookieSecureSetting(os.Getenv("ORAFO_COOKIE_SECURE"))
	if e != nil {
		slog.Error("session cookie configuration invalid", "error", e)
		os.Exit(1)
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		slog.Error("DATABASE_URL is required; see rebuild deployment configuration")
		os.Exit(1)
	}
	store, e := data.Open(ctx, url)
	if e != nil {
		slog.Error("PostgreSQL unavailable", "error", e)
		os.Exit(1)
	}
	defer store.Pool.Close()
	migrations := os.Getenv("ORAFO_MIGRATIONS_DIR")
	if migrations == "" {
		migrations = "migrations"
	}
	autoMigrate, e := data.AutoMigrateEnabled(os.Getenv("ORAFO_AUTO_MIGRATE"))
	if e != nil {
		slog.Error("auto-migrate configuration invalid", "error", e)
		os.Exit(1)
	}
	if e = store.PrepareSchema(ctx, migrations, autoMigrate); e != nil {
		slog.Error("schema prepare failed", "error", e)
		os.Exit(1)
	}
	configureOnly := len(os.Args) > 1 && os.Args[1] == "--configure-developer-membership"
	developer := os.Getenv("ORAFO_PROFILE") == "dev" && os.Getenv("ORAFO_DEV_MEMBERSHIP_USER") != ""
	if configureOnly && !developer {
		slog.Error("developer membership requires local dev profile and named owner")
		os.Exit(1)
	}
	if developer {
		if e = store.ConfigureDeveloperMembership(ctx, os.Getenv("ORAFO_DEV_MEMBERSHIP_USER")); e != nil {
			slog.Warn("developer membership configuration skipped", "error", e)
			if configureOnly {
				os.Exit(1)
			}
		} else {
			slog.Info("developer membership ready", "tier", "yuhua", "monthlyCredits", 2400000)
		}
	}
	if configureOnly {
		return
	}
	root := os.Getenv("ORAFO_DATA_DIR")
	if root == "" {
		root = "data/assets"
	}
	assetService := &assets.Service{Store: store, Root: root}
	api := httpapi.New(store, assetService)
	api.SecureSessionCookies = secureSessionCookies
	if !startBackgroundJob(ctx, api.Knowledge.Run) {
		slog.Info("API background jobs disabled by operator")
	}
	startBackgroundJob(ctx, api.Uploads.RunCleanup)
	if e = configureRuntime(ctx, api, store, assetService); e != nil {
		slog.Error("Runtime configuration unavailable", "error", e)
		os.Exit(1)
	}
	configureMedia(ctx, api, store, assetService)
	configureCouncil(ctx, api, store)
	addr := os.Getenv("ORAFO_API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8789"
	}
	srv := &http.Server{Addr: addr, Handler: api, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	ready := opsready.FromEnv(os.Getenv)
	slog.Info("ORAFO ops readiness", "summary", ready.Summary(),
		"billingPaymentReady", ready.BillingPaymentReady,
		"sandboxConfigured", ready.SandboxConfigured,
		"objectStoreReady", ready.ObjectStoreReady)
	slog.Info("ORAFO API listening", "address", addr, "assetRoot", root)
	if e = srv.ListenAndServe(); e != nil && e != http.ErrServerClosed {
		slog.Error("HTTP stopped", "error", e)
		os.Exit(1)
	}
}
