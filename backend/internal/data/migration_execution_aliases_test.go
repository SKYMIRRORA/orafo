package data

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func executionMigrationAliases() []migrationAlias {
	var result []migrationAlias
	for _, alias := range knownMigrationAliases {
		if strings.HasPrefix(alias.canonical, "129_") || strings.HasPrefix(alias.canonical, "130_") || strings.HasPrefix(alias.canonical, "131_") {
			result = append(result, alias)
		}
	}
	return result
}

func TestExecutionMigrationAliasesPGKeepOriginalUnknownAndWorkspaceBytes(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	workspace, run, operation, prepare := domain.ID(), domain.ID(), domain.ID(), domain.ID()
	hash := strings.Repeat("a", 64)
	if _, err := s.Pool.Exec(ctx, `INSERT INTO sandbox_execution_workspaces(id,workspace_id,actor_id,project_id,branch_id,name,profile_digest,revision,lease_epoch) VALUES($1,$2,$3,$4,$5,'original durable files',$6,7,3)`, workspace, p.WorkspaceID, p.UserID, project.ID, project.BranchID, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO runtime_runs(id,workspace_id,actor_id,project_id,session_id,state,data) VALUES($1,$2,$3,$4,$1,'waiting_external','{"original":"unknown outcome, never dispatch again"}')`, run, p.WorkspaceID, p.UserID, project.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO sandbox_web_reads(run_id,operation_id,request_hash,request,profile_digest,exec_hash,dispatch_count,state) VALUES($1,$2,$3,'{"urls":["https://example.com/"]}',$3,$3,1,'unknown')`, run, operation, hash); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO sandbox_web_read_artifacts(run_id,output_slot,media_type,sha256,size,data) VALUES($1,'page-0-text','text/plain; charset=utf-8',$2,5,$3)`, run, hash, []byte("  x\n ")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO collaboration_prepares(command_id,workspace_id,actor_id,project_id,branch_id,request_hash,input_digest,data) VALUES($1,$2,$3,$4,$5,$6,$6,'{"originalQuote":3504,"admitted":false}')`, prepare, p.WorkspaceID, p.UserID, project.ID, project.BranchID, hash); err != nil {
		t.Fatal(err)
	}
	read := func() string {
		t.Helper()
		var snapshot string
		if err := s.Pool.QueryRow(ctx, `SELECT jsonb_build_array((SELECT to_jsonb(w) FROM sandbox_execution_workspaces w WHERE id=$1),(SELECT to_jsonb(w) FROM sandbox_web_reads w WHERE run_id=$2),(SELECT to_jsonb(w) FROM sandbox_web_read_artifacts w WHERE run_id=$2),(SELECT to_jsonb(w) FROM collaboration_prepares w WHERE command_id=$3),(SELECT to_jsonb(w) FROM runtime_runs w WHERE id=$2))::text`, workspace, run, prepare).Scan(&snapshot); err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	before := read()
	for _, alias := range executionMigrationAliases() {
		if _, err := s.Pool.Exec(ctx, `UPDATE schema_migrations SET version=$1 WHERE version=$2`, alias.legacy, alias.canonical); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO schema_migrations(version,checksum) VALUES('097_unrelated.sql','unrelated')`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.Migrate(ctx, filepath.Join("..", "..", "migrations")); err != nil {
			t.Fatal(err)
		}
	}
	if after := read(); after != before {
		t.Fatal("migration changed original workspace, unknown operation, artifacts, quote or run", before, after)
	}
	var unrelated string
	if err := s.Pool.QueryRow(ctx, `SELECT checksum FROM schema_migrations WHERE version='097_unrelated.sql'`).Scan(&unrelated); err != nil || unrelated != "unrelated" {
		t.Fatal("numeric prefix was treated as an alias", unrelated, err)
	}
}

func TestExecutionMigrationAliasesPGRejectEachUnprovenOriginal(t *testing.T) {
	for _, broken := range executionMigrationAliases() {
		t.Run(broken.legacy, func(t *testing.T) {
			s := testStore(t)
			ctx := context.Background()
			for _, alias := range executionMigrationAliases() {
				if _, err := s.Pool.Exec(ctx, `UPDATE schema_migrations SET version=$1 WHERE version=$2`, alias.legacy, alias.canonical); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := s.Pool.Exec(ctx, `UPDATE schema_migrations SET checksum='unproven' WHERE version=$1`, broken.legacy); err != nil {
				t.Fatal(err)
			}
			if err := s.Migrate(ctx, filepath.Join("..", "..", "migrations")); err == nil {
				t.Fatal("unproven execution migration was accepted")
			}
			var count int
			if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM schema_migrations WHERE version IN ('129_sandbox_workspaces.sql','130_sandbox_web_reads.sql','131_agent_collaboration.sql')`).Scan(&count); err != nil || count != 0 {
				t.Fatal("failed preflight partially advanced execution aliases", count, err)
			}
		})
	}
}
