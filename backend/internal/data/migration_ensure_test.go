package data

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

func TestExpectedMigrationHeadMatchesHighestNumberedFile(t *testing.T) {
	dir := filepath.Join("..", "..", "migrations")
	got, err := ExpectedMigrationHead(dir)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	best, bestN := "", -1
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".sql") {
			continue
		}
		number, conv := strconv.Atoi(strings.SplitN(name, "_", 2)[0])
		if conv != nil {
			continue
		}
		if number > bestN || (number == bestN && name > best) {
			best, bestN = name, number
		}
	}
	if got != best || best == "" {
		t.Fatalf("expected head %s, got %s", best, got)
	}
}

func TestExpectedMigrationHeadMissingDir(t *testing.T) {
	if _, err := ExpectedMigrationHead(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing directory should fail")
	}
}

func TestExpectedMigrationHeadEmptyDir(t *testing.T) {
	if _, err := ExpectedMigrationHead(t.TempDir()); err == nil {
		t.Fatal("empty directory should fail")
	}
}

func TestAutoMigrateEnabled(t *testing.T) {
	cases := []struct {
		raw  string
		want bool
		bad  bool
	}{
		{"", false, false},
		{"true", true, false},
		{"TRUE", true, false},
		{"1", true, false},
		{"false", false, false},
		{"0", false, false},
		{"maybe", false, true},
	}
	for _, tc := range cases {
		got, err := AutoMigrateEnabled(tc.raw)
		if tc.bad {
			if err == nil {
				t.Fatalf("%q should be invalid", tc.raw)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("%q => %v %v, want %v", tc.raw, got, err, tc.want)
		}
	}
}

func TestPrepareSchemaEmptyDirFailsWithoutDB(t *testing.T) {
	store := &Store{}
	if err := store.PrepareSchema(t.Context(), t.TempDir(), false); err == nil {
		t.Fatal("empty migrations dir should fail EnsureMigrated")
	}
}

func migrationEnsureFixture(t *testing.T, dir string) *Store {
	t.Helper()
	url := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL for isolated migration readiness tests")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	schema := "ensure_" + domain.ID()[:8]
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		admin.Close()
		t.Fatal(err)
	}
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		admin.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	s := &Store{Pool: pool}
	if err = s.Migrate(ctx, dir); err != nil {
		t.Fatal(err)
	}
	return s
}

func copyMigrationDirectory(t *testing.T, from, omit string) string {
	t.Helper()
	dir := t.TempDir()
	files, err := filepath.Glob(filepath.Join(from, "*.sql"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		if filepath.Base(path) == omit {
			continue
		}
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, filepath.Base(path)), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestEnsureMigratedReadOnlyCompleteLedgerPostgres(t *testing.T) {
	for _, mode := range []string{"physical_head_hole", "same_number_filename_hole", "normal", "checksum_mismatch", "missing_checksum", "unknown_ledger", "alias_only", "alias_bad_with_good_canonical", "alias_null_with_good_canonical", "checksum_column_missing"} {
		t.Run(mode, func(t *testing.T) {
			ctx := context.Background()
			currentDir := filepath.Join("..", "..", "migrations")
			appliedDir := currentDir
			if mode == "physical_head_hole" {
				appliedDir = copyMigrationDirectory(t, currentDir, "139_drama_writing_plan_handoff.sql")
			}
			if mode == "same_number_filename_hole" {
				currentDir = t.TempDir()
				for name, sql := range map[string]string{"001_alpha.sql": "CREATE TABLE ensure_alpha(id integer);", "001_beta.sql": "CREATE TABLE ensure_beta(id integer);", "002_head.sql": "CREATE TABLE ensure_head(id integer);"} {
					if err := os.WriteFile(filepath.Join(currentDir, name), []byte(sql), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				appliedDir = copyMigrationDirectory(t, currentDir, "001_beta.sql")
			}
			s := migrationEnsureFixture(t, appliedDir)
			if mode == "physical_head_hole" {
				var constraint string
				if err := s.Pool.QueryRow(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conrelid='drama_agent_handoff_events'::regclass AND conname='drama_agent_handoff_events_purpose_check'`).Scan(&constraint); err != nil || strings.Contains(constraint, "reviewed_writing_plan_v1") {
					t.Fatal("fixture did not preserve the physical missing migration", constraint, err)
				}
				head, err := s.MigrationHead(ctx)
				expected, expectedErr := ExpectedMigrationHead(currentDir)
				if err != nil || expectedErr != nil || head != expected {
					t.Fatal("fixture head must already match", head, expected, err, expectedErr)
				}
				t.Log("physical migration 139 purpose is absent while applied head matches", head)
			}
			if mode == "same_number_filename_hole" {
				var missing bool
				if err := s.Pool.QueryRow(ctx, `SELECT to_regclass('ensure_beta') IS NULL`).Scan(&missing); err != nil || !missing {
					t.Fatal(missing, err)
				}
			}
			alias := knownMigrationAliases[0]
			var mutation string
			var args []any
			switch mode {
			case "checksum_mismatch":
				mutation = `UPDATE schema_migrations SET checksum='unproven' WHERE version='139_drama_writing_plan_handoff.sql'`
			case "missing_checksum":
				mutation = `UPDATE schema_migrations SET checksum=NULL WHERE version='139_drama_writing_plan_handoff.sql'`
			case "unknown_ledger":
				mutation = `INSERT INTO schema_migrations(version,checksum) VALUES('000_unknown_history.sql','unproven')`
			case "alias_only":
				mutation, args = `UPDATE schema_migrations SET version=$1 WHERE version=$2`, []any{alias.legacy, alias.canonical}
			case "alias_bad_with_good_canonical":
				mutation, args = `INSERT INTO schema_migrations(version,checksum) VALUES($1,'unproven')`, []any{alias.legacy}
			case "alias_null_with_good_canonical":
				mutation, args = `INSERT INTO schema_migrations(version,checksum) VALUES($1,NULL)`, []any{alias.legacy}
			case "checksum_column_missing":
				mutation = `ALTER TABLE schema_migrations DROP COLUMN checksum`
			}
			if mutation != "" {
				if _, err := s.Pool.Exec(ctx, mutation, args...); err != nil {
					t.Fatal(err)
				}
			}
			snapshot := func() string {
				t.Helper()
				var value string
				if err := s.Pool.QueryRow(ctx, `SELECT coalesce(jsonb_agg(to_jsonb(m) ORDER BY version),'[]'::jsonb)::text FROM schema_migrations m`).Scan(&value); err != nil {
					t.Fatal(err)
				}
				return value
			}
			before := snapshot()
			readOnlyConfig := s.Pool.Config()
			readOnlyConfig.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
			readOnlyPool, err := pgxpool.NewWithConfig(ctx, readOnlyConfig)
			if err != nil {
				t.Fatal(err)
			}
			defer readOnlyPool.Close()
			err = (&Store{Pool: readOnlyPool}).EnsureMigrated(ctx, currentDir)
			after := snapshot()
			if after != before || migrationChecksum([]byte(after)) != migrationChecksum([]byte(before)) {
				t.Fatal("readiness changed the original ledger")
			}
			allowed := mode == "normal" || mode == "alias_only"
			if allowed && err != nil {
				t.Fatal("proven ledger rejected", err)
			}
			if !allowed && (err == nil || !strings.Contains(err.Error(), "cmd/migrate")) {
				t.Fatalf("unproven ledger reported ready or lacked explicit migration guidance (%s): %v", mode, err)
			}
			if mode == "physical_head_hole" || mode == "same_number_filename_hole" {
				if err := s.PrepareSchema(ctx, currentDir, true); err != nil {
					t.Fatal("explicit migration repair failed", err)
				}
				if err := s.PrepareSchema(ctx, currentDir, false); err != nil {
					t.Fatal("explicitly repaired ledger not ready", err)
				}
			}
		})
	}
}

func TestVerifyMigrationLedgerCompleteProofs(t *testing.T) {
	proof := func(value string) *string { return &value }
	alias := knownMigrationAliases[0]
	current := map[string]string{"001_alpha.sql": "alpha", "001_beta.sql": "beta", "002_head.sql": "head"}
	for _, tc := range []struct {
		name   string
		files  map[string]string
		ledger map[string]*string
		valid  bool
	}{
		{"complete", current, map[string]*string{"001_alpha.sql": proof("alpha"), "001_beta.sql": proof("beta"), "002_head.sql": proof("head")}, true},
		{"same_prefix_is_not_identity", current, map[string]*string{"001_alpha.sql": proof("alpha"), "002_head.sql": proof("head")}, false},
		{"no_readonly_baseline", map[string]string{"001_alpha.sql": "alpha"}, map[string]*string{"001_alpha.sql": nil}, false},
		{"checksum_mismatch", map[string]string{"001_alpha.sql": "alpha"}, map[string]*string{"001_alpha.sql": proof("other")}, false},
		{"unknown_future", map[string]string{"001_alpha.sql": "alpha"}, map[string]*string{"001_alpha.sql": proof("alpha"), "999_unknown.sql": proof("unknown")}, false},
		{"exact_alias_at_effective_head", map[string]string{alias.canonical: alias.checksum}, map[string]*string{alias.legacy: proof(alias.checksum)}, true},
		{"alias_does_not_cover_changed_SQL", map[string]string{alias.canonical: "changed"}, map[string]*string{alias.legacy: proof(alias.checksum)}, false},
		{"alias_null_is_unproven", map[string]string{alias.canonical: alias.checksum}, map[string]*string{alias.legacy: nil}, false},
		{"good_canonical_does_not_hide_bad_alias", map[string]string{alias.canonical: alias.checksum}, map[string]*string{alias.canonical: proof(alias.checksum), alias.legacy: proof("bad")}, false},
		{"good_alias_does_not_hide_null_canonical", map[string]string{alias.canonical: alias.checksum}, map[string]*string{alias.canonical: nil, alias.legacy: proof(alias.checksum)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := verifyMigrationLedger(tc.files, tc.ledger); (err == nil) != tc.valid {
				t.Fatal("unexpected ledger proof", err)
			}
		})
	}
}
