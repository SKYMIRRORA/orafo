// contact-auth-synthetic is an isolated verification program, never an API mode.
// Its wrapper creates an owned, internal-network PostgreSQL container; this
// program refuses a database without the matching per-run ownership marker.
// Command contact-auth-synthetic is NON-PRODUCTION / fixture-only (CMD-02). See docs/ops/cmd-fixture-non-production.md.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/assets"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/httpapi"
)

const databaseName = "orafo_auth_synthetic"
const proofHeader = "X-ORAFO-Synthetic-Proof"

var runPattern = regexp.MustCompile(`^[a-f0-9]{24}$`)

type account struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}
type privateConfig struct {
	RunID        string             `json:"runId"`
	APIURL       string             `json:"apiURL"`
	ControlProof string             `json:"controlProof"`
	UIOrigin     string             `json:"uiOrigin"`
	Accounts     map[string]account `json:"accounts"`
}
type check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
}
type report struct {
	Version              int              `json:"version"`
	RunID                string           `json:"runId"`
	Mode                 string           `json:"mode"`
	Status               string           `json:"status"`
	StartedAt            time.Time        `json:"startedAt"`
	FinishedAt           time.Time        `json:"finishedAt"`
	Checks               []check          `json:"checks"`
	Delivery             sinkCounts       `json:"delivery"`
	Runtime              map[string]int64 `json:"runtime"`
	DefaultsBefore       map[string]bool  `json:"defaultsBefore"`
	DefaultsAfter        map[string]bool  `json:"defaultsAfter"`
	ExternalDelivery     bool             `json:"externalDelivery"`
	ProductionDeployment bool             `json:"productionDeployment"`
	FailureStep          string           `json:"failureStep,omitempty"`
}
type fixture struct {
	store        *data.Store
	sinks        *localSinks
	private      privateConfig
	localURL     string
	server       *http.Server
	report       report
	stop         chan struct{}
	stopOnce     sync.Once
	controlPeers map[string]bool
	admin        data.Principal
}

func randomSecret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("synthetic random source unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func validateDatabase(raw, runID string) (*pgxpool.Config, error) {
	if !runPattern.MatchString(runID) {
		return nil, errors.New("invalid-run-id")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "postgres" || u.Hostname() != "127.0.0.1" || u.Port() != "5432" || u.Path != "/"+databaseName || u.User == nil || u.User.Username() != databaseName || u.Query().Get("sslmode") != "disable" || u.Fragment != "" {
		return nil, errors.New("database-is-not-owned-synthetic-loopback")
	}
	for key, values := range u.Query() {
		if key != "sslmode" || len(values) != 1 {
			return nil, errors.New("unsupported-database-option")
		}
	}
	cfg, err := pgxpool.ParseConfig(raw)
	if err != nil {
		return nil, errors.New("invalid-synthetic-database")
	}
	cfg.MaxConns = 12
	return cfg, nil
}

func loopbackURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(raw, "#") || u.Path != "" || u.Port() == "" {
		return false
	}
	port, e := strconv.Atoi(u.Port())
	if e != nil || port < 1 || port > 65535 {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	return ip != nil && ip.IsLoopback()
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	step := run()
	if step != "" {
		fmt.Fprintln(os.Stderr, "synthetic verification failed at "+step)
		os.Exit(1)
	}
}

func run() (failure string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	runID := os.Getenv("ORAFO_AUTH_SYNTHETIC_RUN_ID")
	config, err := validateDatabase(os.Getenv("ORAFO_AUTH_SYNTHETIC_DATABASE_URL"), runID)
	if err != nil {
		return "database-guard"
	}
	publicURL := os.Getenv("ORAFO_AUTH_SYNTHETIC_PUBLIC_API_URL")
	if !loopbackURL(publicURL) {
		return "public-loopback-guard"
	}
	uiOrigin := os.Getenv("ORAFO_AUTH_SYNTHETIC_UI_ORIGIN")
	if uiOrigin != "http://contact-auth.localhost:5351" {
		return "ui-origin-guard"
	}
	mode := os.Getenv("ORAFO_AUTH_SYNTHETIC_MODE")
	if mode != "check" && mode != "serve" {
		return "mode-guard"
	}
	gateway := os.Getenv("ORAFO_AUTH_SYNTHETIC_GATEWAY")
	adminPool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return "database-open"
	}
	defer adminPool.Close()
	var marker string
	if err = adminPool.QueryRow(ctx, `SELECT run_id FROM public.orafo_auth_synthetic_owner`).Scan(&marker); err != nil || marker != runID {
		return "database-owner-marker"
	}
	schema := "auth_synthetic_" + runID
	if _, err = adminPool.Exec(ctx, "CREATE SCHEMA "+pgx.Identifier{schema}.Sanitize()); err != nil {
		return "create-owned-schema"
	}
	defer func() {
		end, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		var current string
		if adminPool.QueryRow(end, `SELECT run_id FROM public.orafo_auth_synthetic_owner`).Scan(&current) == nil && current == runID {
			if _, e := adminPool.Exec(end, "DROP SCHEMA "+pgx.Identifier{schema}.Sanitize()+" CASCADE"); e != nil && failure == "" {
				failure = "drop-owned-schema"
			}
		}
	}()
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return "owned-schema-open"
	}
	defer pool.Close()
	store := &data.Store{Pool: pool}
	if err = store.Migrate(ctx, "/migrations"); err != nil {
		return "owned-schema-migrate"
	}
	adminAccount := account{Name: "synthetic-admin-" + runID[:8], Password: randomSecret()}
	ordinaryAccount := account{Name: "synthetic-user-" + runID[:8], Password: randomSecret()}
	owner, err := store.Setup(ctx, adminAccount.Name, adminAccount.Password)
	if err != nil {
		return "seed-admin"
	}
	if _, err = store.Register(ctx, ordinaryAccount.Name, ordinaryAccount.Password); err != nil {
		return "seed-ordinary"
	}
	sinks, err := startLocalSinks()
	if err != nil {
		return "local-tls-sinks"
	}
	defer sinks.Close()
	// These values exist only in this isolated process. Inherited provider
	// settings are neither accepted nor used; no system CA is installed.
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		os.Unsetenv(key)
	}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "ORAFO_AUTH_") {
			os.Unsetenv(key)
		}
	}
	for key, value := range map[string]string{"ORAFO_AUTH_OTP_SECRET": randomSecret(), "ORAFO_AUTH_SMTP_HOST": "127.0.0.1", "ORAFO_AUTH_SMTP_PORT": "465", "ORAFO_AUTH_SMTP_USER": sinks.smtpUser, "ORAFO_AUTH_SMTP_PASSWORD": sinks.smtpPassword, "ORAFO_AUTH_SMTP_FROM": "sender@example.invalid", "ORAFO_AUTH_SMS_URL": sinks.smsURL, "ORAFO_AUTH_SMS_TOKEN": sinks.smsToken, "ORAFO_DEVELOPER_USER_IDS": owner.Principal.UserID, "ORAFO_ALLOWED_ORIGINS": uiOrigin} {
		os.Setenv(key, value)
	}
	assetRoot := "/tmp/orafo-auth-synthetic-assets-" + runID
	if os.MkdirAll(assetRoot, 0700) != nil {
		return "owned-asset-root"
	}
	api := httpapi.New(store, &assets.Service{Store: store, Root: assetRoot})
	f := &fixture{store: store, sinks: sinks, admin: owner.Principal, localURL: "http://127.0.0.1:8849", private: privateConfig{RunID: runID, APIURL: publicURL, ControlProof: randomSecret(), UIOrigin: uiOrigin, Accounts: map[string]account{"admin": adminAccount, "ordinary": ordinaryAccount}}, stop: make(chan struct{}), controlPeers: map[string]bool{"127.0.0.1": true}, report: report{Version: 1, RunID: runID, Mode: mode, Status: "running", StartedAt: time.Now().UTC(), Checks: []check{}}}
	if peer := net.ParseIP(gateway); peer != nil && peer.IsPrivate() {
		f.controlPeers[peer.String()] = true
	}
	mux := http.NewServeMux()
	mux.Handle("/__synthetic/", http.HandlerFunc(f.control))
	mux.Handle("/", api)
	f.server = &http.Server{Addr: "0.0.0.0:8849", Handler: mux, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 16 << 10}
	listener, err := net.Listen("tcp", f.server.Addr)
	if err != nil {
		return "owned-api-listen"
	}
	go f.server.Serve(listener)
	defer func() {
		end, done := context.WithTimeout(context.Background(), 3*time.Second)
		defer done()
		f.server.Shutdown(end)
	}()
	settings, err := store.LoginMethods(ctx)
	if err != nil || settings.EmailEnabled || settings.PhoneEnabled {
		return "default-off-before"
	}
	f.report.DefaultsBefore = map[string]bool{"email": settings.EmailEnabled, "phone": settings.PhoneEnabled}
	f.report.Checks = append(f.report.Checks, check{Name: "installation-default-off", Passed: true})
	defer func() {
		f.report.FinishedAt = time.Now().UTC()
		f.report.Delivery = sinks.Counts()
		f.report.Status = "passed"
		if failure != "" {
			f.report.Status = "failed"
			f.report.FailureStep = failure
		}
		encoded, _ := json.MarshalIndent(f.report, "", "  ")
		if os.WriteFile("/synthetic/report.json", append(encoded, '\n'), 0600) != nil && failure == "" {
			failure = "write-sanitized-report"
		}
	}()
	if mode == "serve" {
		encoded, _ := json.MarshalIndent(f.private, "", "  ")
		if os.WriteFile("/synthetic/private.json", append(encoded, '\n'), 0600) != nil {
			return "write-private-control"
		}
		fmt.Println(`{"status":"ready","mode":"serve"}`)
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
		defer signal.Stop(signals)
		select {
		case <-f.stop:
		case <-signals:
		case <-ctx.Done():
			return "serve-timeout"
		}
	} else if err = f.scenario(ctx); err != nil {
		return err.Error()
	}
	settings, err = store.LoginMethods(ctx)
	if err != nil || settings.EmailEnabled || settings.PhoneEnabled {
		return "default-off-after"
	}
	f.report.DefaultsAfter = map[string]bool{"email": settings.EmailEnabled, "phone": settings.PhoneEnabled}
	f.report.Checks = append(f.report.Checks, check{Name: "final-default-off", Passed: true})
	f.report.Runtime, err = f.runtimeCounts(ctx)
	if err != nil {
		return "runtime-ledger-read"
	}
	for _, count := range f.report.Runtime {
		if count != 0 {
			return "no-runtime-or-billing-writes"
		}
	}
	f.report.Checks = append(f.report.Checks, check{Name: "no-model-attempts-provider-usage-or-billing-holds", Passed: true})
	return ""
}

func (f *fixture) control(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", "application/json")
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !f.controlPeers[host] || subtle.ConstantTimeCompare([]byte(r.Header.Get(proofHeader)), []byte(f.private.ControlProof)) != 1 || r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		w.WriteHeader(403)
		return
	}
	write := func(value any) { json.NewEncoder(w).Encode(value) }
	if r.Method == "GET" && r.URL.Path == "/__synthetic/state" {
		settings, e := f.store.LoginMethods(r.Context())
		if e != nil {
			w.WriteHeader(500)
			return
		}
		counts, e := f.runtimeCounts(r.Context())
		if e != nil {
			w.WriteHeader(500)
			return
		}
		write(map[string]any{"runId": f.private.RunID, "settings": settings, "delivery": f.sinks.Counts(), "uiOrigin": f.private.UIOrigin, "runtime": counts})
		return
	}
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	if r.URL.Path == "/__synthetic/stop" {
		w.WriteHeader(204)
		f.stopOnce.Do(func() { close(f.stop) })
		return
	}
	var input struct {
		Method        string `json:"method"`
		Address       string `json:"address"`
		Purpose       string `json:"purpose"`
		AfterSequence int    `json:"afterSequence"`
		Kind          string `json:"kind"`
		ChallengeID   string `json:"challengeId"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil {
		w.WriteHeader(400)
		return
	}
	switch r.URL.Path {
	case "/__synthetic/mailbox/read":
		message, ok := f.sinks.Read(input.Method, input.Address, input.Purpose, input.AfterSequence)
		if !ok {
			w.WriteHeader(404)
			return
		}
		write(message)
	case "/__synthetic/advance":
		var err error
		if input.Kind == "cooldown" {
			_, err = f.store.Pool.Exec(r.Context(), `UPDATE auth_contact_limits SET window_start=clock_timestamp()-interval '2 days',last_hit=clock_timestamp()-interval '2 days' WHERE key LIKE 'send:%'`)
		} else if input.Kind == "expire" && domain.ValidID(input.ChallengeID) {
			_, err = f.store.Pool.Exec(r.Context(), `UPDATE auth_contact_codes SET expires_at=clock_timestamp()-interval '1 second' WHERE id=$1`, input.ChallengeID)
		} else {
			w.WriteHeader(400)
			return
		}
		if err != nil {
			w.WriteHeader(500)
			return
		}
		w.WriteHeader(204)
	default:
		w.WriteHeader(404)
	}
}

func (f *fixture) runtimeCounts(ctx context.Context) (map[string]int64, error) {
	counts := map[string]int64{}
	for _, table := range []string{"runtime_runs", "runtime_attempts", "provider_usage", "billing_holds"} {
		var count int64
		if err := f.store.Pool.QueryRow(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil {
			return nil, err
		}
		counts[table] = count
	}
	return counts, nil
}
