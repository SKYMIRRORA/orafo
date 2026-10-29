package data

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type migrationDecision int

const (
	migrationApply migrationDecision = iota
	migrationBaseline
	migrationSkip
)

// migrationChecksum identifies the SQL text. Newlines are normalized so a
// checkout that only changes CR LF does not look like a different migration.
func migrationChecksum(body []byte) string {
	text := bytes.TrimPrefix(body, []byte{0xEF, 0xBB, 0xBF})
	text = bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n"))
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:])
}

func decideMigration(applied, hasChecksum bool, recorded, current string) (migrationDecision, error) {
	if current == "" {
		return 0, fmt.Errorf("迁移校验和为空")
	}
	if !applied {
		if hasChecksum {
			return 0, fmt.Errorf("未执行的迁移却有校验记录")
		}
		return migrationApply, nil
	}
	if !hasChecksum {
		return migrationBaseline, nil
	}
	if recorded != current {
		return 0, fmt.Errorf("记录 %s，当前 %s", recorded, current)
	}
	return migrationSkip, nil
}

func (s *Store) MigrationHead(ctx context.Context) (string, error) {
	if s == nil || s.Pool == nil {
		return "", errors.New("没有数据库连接")
	}
	var version string
	err := s.Pool.QueryRow(ctx, `SELECT version FROM schema_migrations ORDER BY COALESCE(substring(version from '^([0-9]+)')::int, 0) DESC, version DESC LIMIT 1`).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return version, err
}

func ExpectedMigrationHead(dir string) (string, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return "", err
	}
	best, bestN := "", -1
	for _, path := range files {
		name := filepath.Base(path)
		prefix := strings.SplitN(name, "_", 2)[0]
		number, conv := strconv.Atoi(prefix)
		if conv != nil {
			continue
		}
		if number > bestN || (number == bestN && name > best) {
			best, bestN = name, number
		}
	}
	if best == "" {
		return "", fmt.Errorf("migrations directory has no *.sql files: %s", dir)
	}
	return best, nil
}

// AutoMigrateEnabled parses ORAFO_AUTO_MIGRATE. Empty means false (production
// default: apply schema with cmd/migrate, then let API/worker only verify).
func AutoMigrateEnabled(raw string) (bool, error) {
	if strings.TrimSpace(raw) == "" {
		return false, nil
	}
	enabled, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return false, errors.New("ORAFO_AUTO_MIGRATE must be a boolean")
	}
	return enabled, nil
}

// verifyMigrationLedger proves every complete filename and its current SQL.
// Exact published aliases may prove a rename without modifying either ledger
// row. A damaged legacy row must still fail even when its canonical row is good.
func verifyMigrationLedger(current map[string]string, ledger map[string]*string) error {
	provenAliases, legacyNames := map[string]bool{}, map[string]bool{}
	for _, alias := range knownMigrationAliases {
		checksum, relevant := current[alias.canonical]
		if !relevant {
			continue
		}
		recorded, applied := ledger[alias.legacy]
		if !applied {
			continue
		}
		if recorded == nil || *recorded != alias.checksum || checksum != alias.checksum {
			return fmt.Errorf("unproven migration alias %s -> %s", alias.legacy, alias.canonical)
		}
		provenAliases[alias.canonical], legacyNames[alias.legacy] = true, true
	}
	names := make([]string, 0, len(current))
	for name := range current {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		recorded, applied := ledger[name]
		if !applied && provenAliases[name] {
			continue
		}
		value := ""
		if recorded != nil {
			value = *recorded
		}
		decision, err := decideMigration(applied, recorded != nil, value, current[name])
		if err != nil {
			return fmt.Errorf("migration %s checksum: %w", name, err)
		}
		if decision != migrationSkip {
			return fmt.Errorf("migration %s is missing or has no proven checksum", name)
		}
	}
	for name := range ledger {
		if _, expected := current[name]; !expected && !legacyNames[name] {
			return fmt.Errorf("unknown migration ledger filename %s", name)
		}
	}
	return nil
}

// EnsureMigrated only reads a consistent ledger snapshot. Every current SQL
// file needs exact checksum evidence; no baseline, alias row, or DDL is written.
func (s *Store) EnsureMigrated(ctx context.Context, dir string) error {
	expected, err := ExpectedMigrationHead(dir)
	if err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.sql"))
	if err != nil {
		return err
	}
	current := make(map[string]string, len(files))
	for _, path := range files {
		body, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", filepath.Base(path), err)
		}
		current[filepath.Base(path)] = migrationChecksum(body)
	}
	if s == nil || s.Pool == nil {
		return errors.New("schema migrations unavailable (run cmd/migrate): no database connection")
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return fmt.Errorf("schema migrations unavailable (run cmd/migrate): %w", err)
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT version,checksum FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("schema migrations unavailable (run cmd/migrate): %w", err)
	}
	ledger := map[string]*string{}
	for rows.Next() {
		var name string
		var checksum *string
		if err = rows.Scan(&name, &checksum); err != nil {
			rows.Close()
			return fmt.Errorf("read migration ledger (run cmd/migrate): %w", err)
		}
		ledger[name] = checksum
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return fmt.Errorf("read migration ledger (run cmd/migrate): %w", err)
	}
	if err = verifyMigrationLedger(current, ledger); err != nil {
		return fmt.Errorf("schema not verified through %s (run cmd/migrate): %w", expected, err)
	}
	return tx.Commit(ctx)
}

// PrepareSchema either applies migrations (local/dev opt-in) or verifies the
// schema is already at the expected head.
func (s *Store) PrepareSchema(ctx context.Context, dir string, autoMigrate bool) error {
	if autoMigrate {
		return s.Migrate(ctx, dir)
	}
	return s.EnsureMigrated(ctx, dir)
}
