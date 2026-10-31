package data

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// PersonalAgentPreferences is the durable personal-memory master toggle for one
// owner in one workspace. It is not the per-turn useMemories flag on a message.
type PersonalAgentPreferences struct {
	Revision              int64 `json:"revision"`
	PersonalMemoryEnabled bool  `json:"personalMemoryEnabled"`
}

func DefaultPersonalAgentPreferences() PersonalAgentPreferences {
	return PersonalAgentPreferences{PersonalMemoryEnabled: true}
}

// PersonalAgentPreferences returns defaults when no row exists yet (revision 0).
func (s *Store) PersonalAgentPreferences(ctx context.Context, p Principal) (PersonalAgentPreferences, error) {
	var active bool
	err := s.Pool.QueryRow(ctx, `SELECT true FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, p.WorkspaceID, p.UserID).Scan(&active)
	if errors.Is(err, pgx.ErrNoRows) {
		return PersonalAgentPreferences{}, domain.E("forbidden", "当前成员已被停用")
	}
	if err != nil {
		return PersonalAgentPreferences{}, err
	}
	out := DefaultPersonalAgentPreferences()
	err = s.Pool.QueryRow(ctx, `SELECT revision, personal_memory_enabled FROM personal_agent_preferences WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID).Scan(&out.Revision, &out.PersonalMemoryEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return PersonalAgentPreferences{}, err
	}
	return out, nil
}

func (s *Store) readPersonalAgentPreferences(ctx context.Context, tx pgx.Tx, p Principal) (PersonalAgentPreferences, error) {
	out := DefaultPersonalAgentPreferences()
	err := tx.QueryRow(ctx, `SELECT revision, personal_memory_enabled FROM personal_agent_preferences WHERE workspace_id=$1 AND user_id=$2`, p.WorkspaceID, p.UserID).Scan(&out.Revision, &out.PersonalMemoryEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return PersonalAgentPreferences{}, err
	}
	return out, nil
}

// SavePersonalAgentPreferences CAS-updates the personal-memory master toggle.
func (s *Store) SavePersonalAgentPreferences(ctx context.Context, p Principal, expectedRevision int64, in PersonalAgentPreferences) (PersonalAgentPreferences, error) {
	if p.TokenScope == "read" {
		return PersonalAgentPreferences{}, domain.E("forbidden", "只读身份不能保存个人记忆偏好")
	}
	if expectedRevision < 0 {
		return PersonalAgentPreferences{}, domain.E("invalid_argument", "缺少有效的偏好版本")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return PersonalAgentPreferences{}, err
	}
	defer tx.Rollback(ctx)
	var active bool
	if err = tx.QueryRow(ctx, `SELECT true FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&active); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PersonalAgentPreferences{}, domain.E("forbidden", "当前账号已不能访问这个工作室")
		}
		return PersonalAgentPreferences{}, err
	}
	current, err := s.readPersonalAgentPreferences(ctx, tx, p)
	if err != nil {
		return PersonalAgentPreferences{}, err
	}
	if current.Revision > 0 && expectedRevision <= current.Revision && current.PersonalMemoryEnabled == in.PersonalMemoryEnabled {
		if err = tx.Commit(ctx); err != nil {
			return PersonalAgentPreferences{}, err
		}
		return current, nil
	}
	if current.Revision != expectedRevision {
		return PersonalAgentPreferences{}, domain.E("revision_conflict", "个人记忆偏好已在另一处更新，请先读取当前版本并保留本次修改")
	}
	prefs := PersonalAgentPreferences{PersonalMemoryEnabled: in.PersonalMemoryEnabled}
	if current.Revision == 0 {
		tag, insertErr := tx.Exec(ctx, `INSERT INTO personal_agent_preferences(workspace_id,user_id,personal_memory_enabled,revision) VALUES($1,$2,$3,1) ON CONFLICT(workspace_id,user_id) DO NOTHING`, p.WorkspaceID, p.UserID, prefs.PersonalMemoryEnabled)
		if insertErr != nil {
			return PersonalAgentPreferences{}, insertErr
		}
		if tag.RowsAffected() != 1 {
			return PersonalAgentPreferences{}, domain.E("revision_conflict", "个人记忆偏好已在另一处创建，请先读取当前版本")
		}
	} else {
		tag, updateErr := tx.Exec(ctx, `UPDATE personal_agent_preferences SET personal_memory_enabled=$3, revision=revision+1, updated_at=now() WHERE workspace_id=$1 AND user_id=$2 AND revision=$4`, p.WorkspaceID, p.UserID, prefs.PersonalMemoryEnabled, expectedRevision)
		if updateErr != nil {
			return PersonalAgentPreferences{}, updateErr
		}
		if tag.RowsAffected() != 1 {
			return PersonalAgentPreferences{}, domain.E("revision_conflict", "个人记忆偏好已在另一处更新，请先读取当前版本")
		}
	}
	prefs.Revision = current.Revision + 1
	if err = tx.Commit(ctx); err != nil {
		return PersonalAgentPreferences{}, err
	}
	return prefs, nil
}
