package data

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"orafo/internal/domain"
)

var candidateMigrationAliases = []migrationAlias{
	{"137_node_conversation_archive.sql", "136_node_conversation_archive.sql", "f46e024a17b13728a244e12feaf1884c0dc3758b30505c6d6ca9ba137d041355"},
	{"138_asset_verification_receipts.sql", "137_asset_verification_receipts.sql", "ba662e0c06da6826aa00cc08e1127df01f9931dad0bc00dfc72c41876cb1fc2e"},
}

const publishedProject136Checksum = "ab7e1c322aff128e78fa0af735b977c1629e56b177c9c322ae5bf4903c300a4b"

func TestCandidateMigrationAliasesMatchFrozenSQL(t *testing.T) {
	for _, want := range candidateMigrationAliases {
		found := false
		for _, alias := range knownMigrationAliases {
			if alias == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing exact candidate alias: %+v", want)
		}
		body, err := os.ReadFile(filepath.Join("..", "..", "migrations", want.canonical))
		if err != nil || migrationChecksum(body) != want.checksum {
			t.Fatal("renumbering changed candidate SQL", want, err)
		}
		if _, err = os.Stat(filepath.Join("..", "..", "migrations", want.legacy)); !os.IsNotExist(err) {
			t.Fatal("candidate SQL remains executable under its old name", want, err)
		}
	}
	body, err := os.ReadFile(filepath.Join("..", "..", "migrations", "136_project_collaboration.sql"))
	if err != nil || migrationChecksum(body) != publishedProject136Checksum {
		t.Fatal("published project migration 136 changed", err)
	}
}

// Build the real <=135 schema plus the original candidate filenames. The
// published project 136 is deliberately absent until the actual upgrade.
func candidateMigrationPredecessor(t *testing.T, archive, asset bool) *Store {
	t.Helper()
	dsn := os.Getenv("ORAFO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set ORAFO_TEST_DATABASE_URL to run real PostgreSQL candidate upgrade")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "test_candidate_alias_" + domain.ID()[:8]
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		admin.Close()
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close(); admin.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); admin.Close() })
	s := &Store{Pool: pool}
	dir := t.TempDir()
	source := filepath.Join("..", "..", "migrations")
	entries, err := os.ReadDir(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") || entry.Name() >= "136_" {
			continue
		}
		copyCandidateMigration(t, source, entry.Name(), dir, entry.Name(), false)
	}
	for index, included := range []bool{archive, asset} {
		if included {
			alias := candidateMigrationAliases[index]
			copyCandidateMigration(t, source, alias.canonical, dir, alias.legacy, false)
		}
	}
	if err = s.Migrate(ctx, dir); err != nil {
		t.Fatal("cannot build actual old candidate schema", err)
	}
	return s
}

func copyCandidateMigration(t *testing.T, source, name, dest, renamed string, changed bool) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(source, name))
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		body = append(body, []byte("\n-- unrecognized SQL edit\n")...)
	}
	if err = os.WriteFile(filepath.Join(dest, renamed), body, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestCandidateMigrationAliasesPGUpgrade(t *testing.T) {
	for _, mode := range []string{"archive_only", "asset_only", "both"} {
		t.Run(mode, func(t *testing.T) {
			archive, asset := mode != "asset_only", mode != "archive_only"
			s := candidateMigrationPredecessor(t, archive, asset)
			ctx := context.Background()
			ss, err := s.Setup(ctx, "candidate-owner", "candidate-password-1234")
			if err != nil {
				t.Fatal(err)
			}
			p := ss.Principal
			project, err := s.CreateProject(ctx, p, "original candidate project", "blank", "")
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,actor_id,project_id,session_id,state,data) VALUES($1,$2,$3,$4,$1,'waiting_external','{"original":"unknown, never resend"}')`, domain.ID(), p.WorkspaceID, p.UserID, project.ID); err != nil {
				t.Fatal(err)
			}
			archiveJSON, assetJSON := "NULL::jsonb", "NULL::jsonb"
			if archive {
				thread := domain.ID()
				if _, err = s.Pool.Exec(ctx, `INSERT INTO node_conversations(id,workspace_id,actor_id,project_id,branch_id,target_object_id,target_title,target_kind,archived,metadata_revision) VALUES($1,$2,$3,$4,$5,$6,'original private target','note',true,9)`, thread, p.WorkspaceID, p.UserID, project.ID, project.BranchID, domain.ID()); err != nil {
					t.Fatal(err)
				}
				if _, err = s.Pool.Exec(ctx, `INSERT INTO node_conversation_archive_operations(workspace_id,actor_id,operation_id,project_id,branch_id,target_object_id,conversation_id,request_digest,receipt) SELECT workspace_id,actor_id,$2,project_id,branch_id,target_object_id,id,$3,'{"original":"historical archive receipt"}' FROM node_conversations WHERE id=$1`, thread, domain.ID(), strings.Repeat("a", 64)); err != nil {
					t.Fatal(err)
				}
				archiveJSON = `(SELECT jsonb_build_array((SELECT jsonb_agg(to_jsonb(n) ORDER BY id) FROM node_conversations n),(SELECT jsonb_agg(to_jsonb(o) ORDER BY operation_id) FROM node_conversation_archive_operations o)))`
			}
			if asset {
				if _, err = s.Pool.Exec(ctx, `INSERT INTO console_asset_verification_receipts(id,authority_id,data_epoch,workspace_id,request_digest,index_digest,record_count,object_count,total_bytes,state) VALUES($1,$2,1,$3,$4,$4,2,1,7,'pending')`, domain.ID(), domain.ID(), p.WorkspaceID, strings.Repeat("b", 64)); err != nil {
					t.Fatal(err)
				}
				assetJSON = `(SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM console_asset_verification_receipts r)`
			}
			capture := func() string {
				t.Helper()
				var value string
				if err := s.Pool.QueryRow(ctx, `SELECT jsonb_build_array((SELECT jsonb_agg(to_jsonb(r) ORDER BY id) FROM runtime_runs r),`+archiveJSON+`,`+assetJSON+`)::text`).Scan(&value); err != nil {
					t.Fatal(err)
				}
				return value
			}
			before := capture()
			if _, err = s.Pool.Exec(ctx, `INSERT INTO schema_migrations(version,checksum) VALUES('136_unrelated_archive.sql','unrelated-sql'),('137_unrelated_asset.sql','other-unrelated-sql')`); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err = s.Migrate(ctx, filepath.Join("..", "..", "migrations")); err != nil {
					t.Fatal("exact old candidate upgrade or replay failed", err)
				}
			}
			if after := capture(); after != before {
				t.Fatal("upgrade changed original unknown run, archived metadata, receipt or pending verification", before, after)
			}
			for index, included := range []bool{archive, asset} {
				if !included {
					continue
				}
				alias := candidateMigrationAliases[index]
				var oldHash, newHash string
				var oldTime, newTime time.Time
				if err = s.Pool.QueryRow(ctx, `SELECT old.checksum,current.checksum,old.applied_at,current.applied_at FROM schema_migrations old JOIN schema_migrations current ON current.version=$2 WHERE old.version=$1`, alias.legacy, alias.canonical).Scan(&oldHash, &newHash, &oldTime, &newTime); err != nil || oldHash != alias.checksum || newHash != alias.checksum || !oldTime.Equal(newTime) {
					t.Fatal("original ledger evidence was lost or changed", alias, oldHash, newHash, oldTime, newTime, err)
				}
			}
			var published string
			var publishedApplied bool
			var unrelated int
			if err = s.Pool.QueryRow(ctx, `SELECT (SELECT checksum FROM schema_migrations WHERE version='136_project_collaboration.sql'),to_regclass('project_team_items') IS NOT NULL,(SELECT count(*) FROM schema_migrations WHERE (version='136_unrelated_archive.sql' AND checksum='unrelated-sql') OR (version='137_unrelated_asset.sql' AND checksum='other-unrelated-sql'))`).Scan(&published, &publishedApplied, &unrelated); err != nil || published != publishedProject136Checksum || !publishedApplied || unrelated != 2 {
				t.Fatal("published 136 or unrelated same-number ledger was misclassified", published, publishedApplied, unrelated, err)
			}
			if head, err := s.MigrationHead(ctx); err != nil || head != "138_asset_verification_receipts.sql" {
				t.Fatal("migration head lost canonical ordering", head, err)
			}
		})
	}
}

func TestCandidateMigrationAliasesPGRejectBeforeAnySQLOrAlias(t *testing.T) {
	for _, mode := range []string{"legacy_archive_null", "legacy_asset_wrong", "canonical_archive_null", "canonical_asset_wrong", "archive_sql_changed", "asset_sql_changed"} {
		t.Run(mode, func(t *testing.T) {
			s := testStore(t)
			ctx := context.Background()
			dir := t.TempDir()
			for index, alias := range candidateMigrationAliases {
				changed := index == 0 && mode == "archive_sql_changed" || index == 1 && mode == "asset_sql_changed"
				copyCandidateMigration(t, filepath.Join("..", "..", "migrations"), alias.canonical, dir, alias.canonical, changed)
				if _, err := s.Pool.Exec(ctx, `UPDATE schema_migrations SET version=$1 WHERE version=$2`, alias.legacy, alias.canonical); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "000_candidate_probe.sql"), []byte(`CREATE TABLE candidate_alias_probe(id integer);`), 0600); err != nil {
				t.Fatal(err)
			}
			mutations := map[string]string{
				"legacy_archive_null":    `UPDATE schema_migrations SET checksum=NULL WHERE version='136_node_conversation_archive.sql'`,
				"legacy_asset_wrong":     `UPDATE schema_migrations SET checksum='unproven' WHERE version='137_asset_verification_receipts.sql'`,
				"canonical_archive_null": `INSERT INTO schema_migrations(version,checksum) VALUES('137_node_conversation_archive.sql',NULL)`,
				"canonical_asset_wrong":  `INSERT INTO schema_migrations(version,checksum) VALUES('138_asset_verification_receipts.sql','unproven')`,
			}
			if mutation := mutations[mode]; mutation != "" {
				if _, err := s.Pool.Exec(ctx, mutation); err != nil {
					t.Fatal(err)
				}
			}
			ledger := func() string {
				t.Helper()
				var value string
				if err := s.Pool.QueryRow(ctx, `SELECT jsonb_agg(to_jsonb(m) ORDER BY version)::text FROM schema_migrations m`).Scan(&value); err != nil {
					t.Fatal(err)
				}
				return value
			}
			before := ledger()
			if err := s.Migrate(ctx, dir); err == nil {
				t.Fatal("unproven candidate alias accepted")
			}
			var probe bool
			if err := s.Pool.QueryRow(ctx, `SELECT to_regclass('candidate_alias_probe') IS NOT NULL`).Scan(&probe); err != nil || probe || ledger() != before {
				t.Fatal("failed alias preflight changed ledger or ran pending SQL", probe, err)
			}
		})
	}
}
