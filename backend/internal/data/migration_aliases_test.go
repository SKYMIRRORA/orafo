package data

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"orafo/internal/domain"
)

func primaryMigrationAliases() []migrationAlias {
	seen := map[string]bool{}
	var result []migrationAlias
	for _, alias := range knownMigrationAliases {
		if !seen[alias.canonical] {
			seen[alias.canonical] = true
			result = append(result, alias)
		}
	}
	return result
}

func TestKnownMigrationAliasesMatchPublishedSQL(t *testing.T) {
	for _, alias := range knownMigrationAliases {
		body, err := os.ReadFile(filepath.Join("..", "..", "migrations", alias.canonical))
		if err != nil || migrationChecksum(body) != alias.checksum {
			t.Fatalf("published alias SQL changed: %s: %v", alias.canonical, err)
		}
		if _, err := os.Stat(filepath.Join("..", "..", "migrations", alias.legacy)); !os.IsNotExist(err) {
			t.Fatalf("legacy SQL remains executable: %s: %v", alias.legacy, err)
		}
	}
}

func TestKnownMigrationAliasesPGPreserveLegacyData(t *testing.T) {
	s, p, project := fixture(t)
	ctx := context.Background()
	var freshCanonical, freshLegacy int
	if err := s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM schema_migrations WHERE version IN ('114_personal_history.sql','115_node_conversations.sql','126_cache_drafts.sql','128_character_identities.sql','129_sandbox_workspaces.sql','130_sandbox_web_reads.sql','131_agent_collaboration.sql')),(SELECT count(*) FROM schema_migrations WHERE version IN ('095_personal_history.sql','096_node_conversations.sql','114_cache_drafts.sql','123_cache_drafts.sql','124_character_identities.sql','097_sandbox_workspaces.sql','098_sandbox_web_reads.sql','099_agent_collaboration.sql'))`).Scan(&freshCanonical, &freshLegacy); err != nil || freshCanonical != 7 || freshLegacy != 0 {
		t.Fatal("fresh migration did not use only canonical names", freshCanonical, freshLegacy, err)
	}
	boot, err := s.CacheBootstrap(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	in := draftInput(boot, DraftScope{Kind: "personal"}, "legacy private input stays exact\n  😀  ")
	saved, err := s.SaveUserDraft(ctx, p, in)
	if err != nil {
		t.Fatal(err)
	}
	personal, node, target := domain.ID(), domain.ID(), createEntity(t, s, p, project)
	if _, err = s.Pool.Exec(ctx, `INSERT INTO personal_agent_conversations(id,workspace_id,actor_id,title) VALUES($1,$2,$3,'legacy personal thread')`, personal, p.WorkspaceID, p.UserID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `INSERT INTO node_conversations(id,workspace_id,actor_id,project_id,branch_id,target_object_id,target_title,target_kind) VALUES($1,$2,$3,$4,$5,$6,'legacy node','note')`, node, p.WorkspaceID, p.UserID, project.ID, project.BranchID, target); err != nil {
		t.Fatal(err)
	}
	for _, alias := range primaryMigrationAliases() {
		if _, err = s.Pool.Exec(ctx, `UPDATE schema_migrations SET version=$1 WHERE version=$2`, alias.legacy, alias.canonical); err != nil {
			t.Fatal(err)
		}
	}
	// Another task's filename with the same numeric prefix is unrelated.
	if _, err = s.Pool.Exec(ctx, `INSERT INTO schema_migrations(version,checksum) VALUES('095_unrelated_history.sql','unrelated-hash')`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.Migrate(ctx, filepath.Join("..", "..", "migrations")); err != nil {
			t.Fatal("legacy upgrade or idempotent second migration failed", err)
		}
	}
	for _, alias := range primaryMigrationAliases() {
		var oldTime, newTime time.Time
		var oldHash, newHash string
		if err = s.Pool.QueryRow(ctx, `SELECT old.applied_at,current.applied_at,old.checksum,current.checksum FROM schema_migrations old JOIN schema_migrations current ON current.version=$2 WHERE old.version=$1`, alias.legacy, alias.canonical).Scan(&oldTime, &newTime, &oldHash, &newHash); err != nil || !oldTime.Equal(newTime) || oldHash != alias.checksum || newHash != alias.checksum {
			t.Fatal("alias rewrote old evidence", alias, oldTime, newTime, oldHash, newHash, err)
		}
	}
	after, err := s.UserDraft(ctx, p, boot.AuthorityID, boot.DataEpoch, in.Scope)
	if err != nil || !reflect.DeepEqual(after, saved) {
		t.Fatal("alias upgrade changed original draft", after, saved, err)
	}
	receipt, err := s.UserDraftRequest(ctx, p, boot.AuthorityID, boot.DataEpoch, in.RequestID)
	if err != nil || !reflect.DeepEqual(receipt, saved) {
		t.Fatal("alias upgrade changed original receipt", receipt, err)
	}
	var personalTitle, nodeTitle string
	if err = s.Pool.QueryRow(ctx, `SELECT title FROM personal_agent_conversations WHERE id=$1`, personal).Scan(&personalTitle); err != nil || personalTitle != "legacy personal thread" {
		t.Fatal("legacy personal identity lost", personalTitle, err)
	}
	if err = s.Pool.QueryRow(ctx, `SELECT target_title FROM node_conversations WHERE id=$1`, node).Scan(&nodeTitle); err != nil || nodeTitle != "legacy node" {
		t.Fatal("legacy node identity lost", nodeTitle, err)
	}
	newBoot, err := s.CacheBootstrap(ctx, p)
	if err != nil || newBoot.AuthorityID != boot.AuthorityID || newBoot.DataEpoch != boot.DataEpoch {
		t.Fatal("migration alias changed authority", newBoot, err)
	}
}

func TestKnownMigrationAliasesPGRejectUnprovenLedgerBeforeAnyNewSQL(t *testing.T) {
	for _, mode := range []string{"legacy_null", "legacy_wrong", "canonical_null", "canonical_wrong", "changed_sql"} {
		t.Run(mode, func(t *testing.T) {
			s := testStore(t)
			ctx := context.Background()
			dir := t.TempDir()
			for _, alias := range primaryMigrationAliases() {
				body, err := os.ReadFile(filepath.Join("..", "..", "migrations", alias.canonical))
				if err != nil {
					t.Fatal(err)
				}
				if mode == "changed_sql" && alias.canonical == "126_cache_drafts.sql" {
					body = append(body, []byte("\n-- unrecognized edited SQL\n")...)
				}
				if err = os.WriteFile(filepath.Join(dir, alias.canonical), body, 0o644); err != nil {
					t.Fatal(err)
				}
				if _, err = s.Pool.Exec(ctx, `UPDATE schema_migrations SET version=$1 WHERE version=$2`, alias.legacy, alias.canonical); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, "000_alias_probe.sql"), []byte(`CREATE TABLE alias_probe(id integer);`), 0o644); err != nil {
				t.Fatal(err)
			}
			var mutation string
			switch mode {
			case "legacy_null":
				mutation = `UPDATE schema_migrations SET checksum=NULL WHERE version='123_cache_drafts.sql'`
			case "legacy_wrong":
				mutation = `UPDATE schema_migrations SET checksum='wrong' WHERE version='123_cache_drafts.sql'`
			case "canonical_null":
				mutation = `INSERT INTO schema_migrations(version,checksum) VALUES('126_cache_drafts.sql',NULL)`
			case "canonical_wrong":
				mutation = `INSERT INTO schema_migrations(version,checksum) VALUES('126_cache_drafts.sql','wrong')`
			}
			if mutation != "" {
				if _, err := s.Pool.Exec(ctx, mutation); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.Migrate(ctx, dir); err == nil {
				t.Fatal("unproven legacy migration was accepted")
			}
			var probeCreated bool
			var canonicalRows int
			if err := s.Pool.QueryRow(ctx, `SELECT to_regclass('alias_probe') IS NOT NULL,(SELECT count(*) FROM schema_migrations WHERE version IN ('114_personal_history.sql','115_node_conversations.sql'))`).Scan(&probeCreated, &canonicalRows); err != nil || probeCreated || canonicalRows != 0 {
				t.Fatal("preflight rejection advanced schema or another alias", probeCreated, canonicalRows, err)
			}
		})
	}
}

func TestKnownMigrationAliasesPGReconcileBothCacheNamesWithoutRepeatingSQL(t *testing.T) {
	s, p, _ := fixture(t)
	ctx := context.Background()
	boot, err := s.CacheBootstrap(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	in := draftInput(boot, DraftScope{Kind: "personal"}, "two legacy names keep this exact draft\n  😀")
	saved, err := s.SaveUserDraft(ctx, p, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, `UPDATE schema_migrations SET version='123_cache_drafts.sql' WHERE version='126_cache_drafts.sql'; INSERT INTO schema_migrations(version,checksum,applied_at) SELECT '114_cache_drafts.sql',checksum,applied_at FROM schema_migrations WHERE version='123_cache_drafts.sql'`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = s.Migrate(ctx, filepath.Join("..", "..", "migrations")); err != nil {
			t.Fatal(err)
		}
	}
	var count, distinctHashes, distinctTimes int
	if err = s.Pool.QueryRow(ctx, `SELECT count(*),count(DISTINCT checksum),count(DISTINCT applied_at) FROM schema_migrations WHERE version IN ('114_cache_drafts.sql','123_cache_drafts.sql','126_cache_drafts.sql')`).Scan(&count, &distinctHashes, &distinctTimes); err != nil || count != 3 || distinctHashes != 1 || distinctTimes != 1 {
		t.Fatal(count, distinctHashes, distinctTimes, err)
	}
	after, err := s.UserDraft(ctx, p, boot.AuthorityID, boot.DataEpoch, in.Scope)
	if err != nil || !reflect.DeepEqual(saved, after) {
		t.Fatal("two exact legacy names changed the original draft", after, saved, err)
	}
}

func TestKnownMigrationAliasesPGRejectConflictingSecondCacheAlias(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	if _, err := s.Pool.Exec(ctx, `UPDATE schema_migrations SET version='123_cache_drafts.sql' WHERE version='126_cache_drafts.sql'; INSERT INTO schema_migrations(version,checksum) VALUES('114_cache_drafts.sql','different-sql')`); err != nil {
		t.Fatal(err)
	}
	if err := s.Migrate(ctx, filepath.Join("..", "..", "migrations")); err == nil {
		t.Fatal("a second legacy name with unproven SQL was accepted")
	}
	var canonical bool
	if err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version='126_cache_drafts.sql')`).Scan(&canonical); err != nil || canonical {
		t.Fatal("failed preflight advanced canonical ledger", canonical, err)
	}
}
