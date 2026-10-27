package data

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// A supplied client request ID becomes the durable record ID. No secret is kept
// for replay: only the first committed creation response carries the secret.
func managementRequestID(ids []string) (string, error) {
	if len(ids) > 1 {
		return "", domain.E("invalid_argument", "只能提供一个 clientRequestId")
	}
	if len(ids) == 0 {
		return domain.ID(), nil
	}
	id, err := uuid.Parse(ids[0])
	if err != nil {
		return "", domain.E("invalid_argument", "clientRequestId 必须为 UUID")
	}
	return id.String(), nil
}

func activeMemberInTx(ctx context.Context, tx pgx.Tx, p Principal) error {
	var id string
	err := tx.QueryRow(ctx, `SELECT id FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.E("forbidden", "当前成员已被停用或不属于工作区")
	}
	return err
}

func (s *Store) Member(ctx context.Context, p Principal, id string) (domain.Row, error) {
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "成员 ID 无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = activeMemberInTx(ctx, tx, p); err != nil {
		return nil, err
	}
	var b []byte
	err = tx.QueryRow(ctx, `SELECT to_jsonb(m)||jsonb_build_object('name',u.name) FROM memberships m JOIN users u ON u.id=m.user_id WHERE m.id=$1 AND m.workspace_id=$2`, id, p.WorkspaceID).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "成员不存在或不属于当前工作区")
	}
	if err != nil {
		return nil, err
	}
	var row domain.Row
	if err = json.Unmarshal(b, &row); err != nil {
		return nil, err
	}
	return API(row), nil
}

func (s *Store) Invitation(ctx context.Context, p Principal, id string) (domain.Row, error) {
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "邀请 ID 无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = ownerInTx(ctx, tx, p); err != nil {
		return nil, err
	}
	var b []byte
	err = tx.QueryRow(ctx, `SELECT to_jsonb(i)-'token_hash' FROM workspace_invitations i WHERE id=$1 AND workspace_id=$2`, id, p.WorkspaceID).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "邀请不存在或不属于当前工作区")
	}
	if err != nil {
		return nil, err
	}
	var row domain.Row
	if err = json.Unmarshal(b, &row); err != nil {
		return nil, err
	}
	return invitationAPI(row), nil
}

func (s *Store) AccessToken(ctx context.Context, p Principal, id string) (domain.Row, error) {
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "密钥 ID 无效")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if err = activeMemberInTx(ctx, tx, p); err != nil {
		return nil, err
	}
	var b []byte
	err = tx.QueryRow(ctx, `SELECT jsonb_build_object('id',id,'name',name,'scope',scope,'expires_at',expires_at,'revoked_at',revoked_at,'created_at',created_at) FROM access_tokens WHERE id=$1 AND user_id=$2 AND workspace_id=$3`, id, p.UserID, p.WorkspaceID).Scan(&b)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "密钥不存在或不属于当前账户和工作区")
	}
	if err != nil {
		return nil, err
	}
	var row domain.Row
	if err = json.Unmarshal(b, &row); err != nil {
		return nil, err
	}
	return API(row), nil
}

func (s *Store) RevokeToken(ctx context.Context, p Principal, id string) (bool, error) {
	if !domain.ValidID(id) {
		return false, domain.E("invalid_argument", "密钥 ID 无效")
	}
	if p.TokenScope != "" && p.TokenScope != "write" {
		return false, domain.E("forbidden", "只读凭据不能撤销密钥")
	}
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	// Share the member-mutation lock order so a stale principal cannot revoke
	// credentials after the member is disabled. Any active role may revoke its own.
	if _, err = tx.Exec(ctx, `SELECT id FROM workspaces WHERE id=$1 FOR NO KEY UPDATE`, p.WorkspaceID); err != nil {
		return false, err
	}
	if err = activeMemberInTx(ctx, tx, p); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `UPDATE access_tokens SET revoked_at=coalesce(revoked_at,now()) WHERE id=$1 AND user_id=$2 AND workspace_id=$3`, id, p.UserID, p.WorkspaceID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, domain.E("not_found", "密钥不存在或不属于当前账户和工作区")
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
