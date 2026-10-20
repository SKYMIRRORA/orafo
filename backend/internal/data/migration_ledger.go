package data

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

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
