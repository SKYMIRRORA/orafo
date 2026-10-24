package data

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
)

// Maintenance requires the HTTP Developer gate as well as current membership.
// The data boundary never treats an owner role or API token as a Developer.
func CheckCreativeTeamMembershipTx(ctx context.Context, q PropOriginQuerier, p Principal) error {
	if !domain.ValidID(p.WorkspaceID) || !domain.ValidID(p.UserID) || p.TokenScope != "" {
		return domain.E("forbidden", "创作团队维护需要当前工作室登录成员")
	}
	var role string
	if err := q.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL FOR SHARE`, p.WorkspaceID, p.UserID).Scan(&role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.E("forbidden", "工作室成员资格已失效")
		}
		return err
	}
	return nil
}

func creativeTeamIntent(input any) ([]byte, string, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, "", domain.E("invalid_argument", "维护命令无效")
	}
	hash := creativeteam.Digest(raw)
	if hash == "" {
		return nil, "", domain.E("invalid_argument", "维护命令须为完整JSON")
	}
	return raw, hash, nil
}

// Load and Save must run in the same transaction. The global ID lock includes
// actor/scope/intent, so concurrent retries cannot create a second receipt.
func LoadCreativeTeamCommandTx(ctx context.Context, tx pgx.Tx, p Principal, id, kind string, input any) (json.RawMessage, bool, error) {
	if !domain.ValidID(id) {
		return nil, false, domain.E("invalid_argument", "commandId必须是UUID")
	}
	if err := CheckCreativeTeamMembershipTx(ctx, tx, p); err != nil {
		return nil, false, err
	}
	_, hash, err := creativeTeamIntent(input)
	if err != nil {
		return nil, false, err
	}
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('creative-team-command:'||$1,0))`, id); err != nil {
		return nil, false, err
	}
	var workspace, actor, originalKind, originalHash string
	var receipt []byte
	err = tx.QueryRow(ctx, `SELECT workspace_id::text,user_id::text,kind,request_hash,receipt FROM creative_team_commands WHERE id=$1`, id).Scan(&workspace, &actor, &originalKind, &originalHash, &receipt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if workspace != p.WorkspaceID || actor != p.UserID || originalKind != kind || originalHash != hash {
		return nil, false, domain.E("idempotency_conflict", "原commandId的作者、范围或完整意图不同")
	}
	return receipt, true, nil
}
func SaveCreativeTeamCommandTx(ctx context.Context, tx pgx.Tx, p Principal, id, kind string, input any, receipt any) error {
	raw, hash, err := creativeTeamIntent(input)
	if err != nil {
		return err
	}
	result, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO creative_team_commands(id,workspace_id,user_id,kind,request_hash,request,receipt) VALUES($1,$2,$3,$4,$5,$6,$7)`, id, p.WorkspaceID, p.UserID, kind, hash, raw, result)
	return err
}
func (s *Store) CreativeTeamCommandReceipt(ctx context.Context, p Principal, id string) (json.RawMessage, error) {
	if !domain.ValidID(id) {
		return nil, domain.E("invalid_argument", "commandId无效")
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// Read-only transactions cannot take row locks; current membership is read in
	// the same snapshot as the receipt and is never inferred from stored authorship.
	if err = creativeTeamReadMember(ctx, tx, p); err != nil {
		return nil, err
	}
	var raw []byte
	var kind string
	err = tx.QueryRow(ctx, `SELECT kind,receipt FROM creative_team_commands WHERE id=$1 AND workspace_id=$2 AND user_id=$3`, id, p.WorkspaceID, p.UserID).Scan(&kind, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.E("not_found", "原维护命令尚无可读回执；不要换ID重派")
	}
	if err != nil {
		return nil, err
	}
	if kind == "evaluation.create" {
		if err = CheckCreativeTeamEvaluationReceiptTx(ctx, tx, p, raw); err != nil {
			return nil, err
		}
	}
	return raw, tx.Commit(ctx)
}
func creativeTeamReadMember(ctx context.Context, q PropOriginQuerier, p Principal) error {
	if !domain.ValidID(p.WorkspaceID) || !domain.ValidID(p.UserID) || p.TokenScope != "" {
		return domain.E("forbidden", "需要当前工作室登录成员")
	}
	var ok bool
	if err := q.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL)`, p.WorkspaceID, p.UserID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return domain.E("forbidden", "工作室成员资格已失效")
	}
	return nil
}
