package data

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/jackc/pgx/v5"
)

type migrationAlias struct {
	canonical string
	legacy    string
	checksum  string
}

// These exact SQL files were published on task branches before mainline
// assigned its canonical migration names. Numbers alone are never aliases;
// schema_migrations.version is always the full filename. Keep the old ledger
// entries as evidence; never re-run or rewrite their SQL. Do not invent a
// bulk renumber of applied history unless each rename has a verified alias
// row (see migrations/README.md). Historical same-number distinct files on
// disk are unrelated and are frozen by TestMigrationNumberingConventions.
var knownMigrationAliases = []migrationAlias{
	{"129_sandbox_workspaces.sql", "097_sandbox_workspaces.sql", "f97919d6cb377e4013a3449d7f7b2df4005482b6b3e4542477994cd1a2d20712"},
	{"130_sandbox_web_reads.sql", "098_sandbox_web_reads.sql", "083394cfc4cafbee3c066b6712074ebb4c3aec106b8e77d25e5a2bb61db87bf6"},
	{"131_agent_collaboration.sql", "099_agent_collaboration.sql", "54daf648843defa308ebcae0081188d00f946cdc3da65355c32896da7401e464"},
	{"126_cache_drafts.sql", "123_cache_drafts.sql", "98ff085d8cc59d0197f68b730b2cda333b44b76867fd0e88defbbbc06e405b3d"},
	{"128_character_identities.sql", "124_character_identities.sql", "2463e323aea576366b11191997e2e9f2b79b46f7cdebc564ed12528fb8bd44ae"},
	{"114_personal_history.sql", "095_personal_history.sql", "5096e11bdd29082319f42b08d58bdac2a9103d1cc237d10787ae63508c6e38f4"},
	{"115_node_conversations.sql", "096_node_conversations.sql", "6da13c05490bc884eaad0053d653050c0ec0aa8268e99fc214ea05deb6148ff9"},
	{"126_cache_drafts.sql", "114_cache_drafts.sql", "98ff085d8cc59d0197f68b730b2cda333b44b76867fd0e88defbbbc06e405b3d"},
	{"137_node_conversation_archive.sql", "136_node_conversation_archive.sql", "f46e024a17b13728a244e12feaf1884c0dc3758b30505c6d6ca9ba137d041355"},
	{"138_asset_verification_receipts.sql", "137_asset_verification_receipts.sql", "ba662e0c06da6826aa00cc08e1127df01f9931dad0bc00dfc72c41876cb1fc2e"},
}

func (s *Store) reconcileKnownMigrationAliases(ctx context.Context, files []string) error {
	paths := make(map[string]string, len(files))
	for _, path := range files {
		paths[filepath.Base(path)] = path
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(84722341)`); err != nil {
		return err
	}
	// Validate every alias before writing any alias row or applying new SQL.
	// A damaged legacy checksum must not leave a partially advanced ledger.
	type pendingAlias struct {
		alias     migrationAlias
		appliedAt time.Time
	}
	var pending []pendingAlias
	pendingIndex := map[string]int{}
	for _, alias := range knownMigrationAliases {
		path, relevant := paths[alias.canonical]
		if !relevant {
			continue
		}
		var legacyChecksum *string
		var appliedAt time.Time
		err = tx.QueryRow(ctx, `SELECT checksum,applied_at FROM schema_migrations WHERE version=$1`, alias.legacy).Scan(&legacyChecksum, &appliedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		body, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		if legacyChecksum == nil || *legacyChecksum != alias.checksum || migrationChecksum(body) != alias.checksum {
			return fmt.Errorf("迁移别名 %s -> %s 缺少准确的已发布SQL校验，已停止全部新迁移", alias.legacy, alias.canonical)
		}
		var canonicalChecksum *string
		err = tx.QueryRow(ctx, `SELECT checksum FROM schema_migrations WHERE version=$1`, alias.canonical).Scan(&canonicalChecksum)
		if err == nil {
			if canonicalChecksum == nil || *canonicalChecksum != alias.checksum {
				return fmt.Errorf("迁移别名 %s 的现行校验不一致，已停止全部新迁移", alias.canonical)
			}
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if index, alreadyPending := pendingIndex[alias.canonical]; alreadyPending {
			// Several exactly verified historical names may describe the same SQL.
			// Keep every original row; the canonical timestamp records the first application.
			if appliedAt.Before(pending[index].appliedAt) {
				pending[index].appliedAt = appliedAt
			}
			continue
		}
		pendingIndex[alias.canonical] = len(pending)
		pending = append(pending, pendingAlias{alias, appliedAt})
	}
	for _, item := range pending {
		if _, err = tx.Exec(ctx, `INSERT INTO schema_migrations(version,checksum,applied_at) VALUES($1,$2,$3)`, item.alias.canonical, item.alias.checksum, item.appliedAt); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
