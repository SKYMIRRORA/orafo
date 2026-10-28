package data

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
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

// EnsureMigrated is read-only: the applied ledger head must equal the highest
// migration filename on disk. It does not create tables or apply SQL.
func (s *Store) EnsureMigrated(ctx context.Context, dir string) error {
	expected, err := ExpectedMigrationHead(dir)
	if err != nil {
		return err
	}
	head, err := s.MigrationHead(ctx)
	if err != nil {
		return fmt.Errorf("schema migrations unavailable (run cmd/migrate): %w", err)
	}
	if head == "" {
		return fmt.Errorf("schema not migrated; expected %s (run cmd/migrate)", expected)
	}
	if head != expected {
		return fmt.Errorf("schema behind: applied %s, expected %s (run cmd/migrate)", head, expected)
	}
	return nil
}

// PrepareSchema either applies migrations (local/dev opt-in) or verifies the
// schema is already at the expected head.
func (s *Store) PrepareSchema(ctx context.Context, dir string, autoMigrate bool) error {
	if autoMigrate {
		return s.Migrate(ctx, dir)
	}
	return s.EnsureMigrated(ctx, dir)
}
