package data

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

type SaveModelMetadataInput struct {
	CommandID        string               `json:"commandId"`
	ExpectedRevision int64                `json:"expectedRevision"`
	StatusOnly       bool                 `json:"statusOnly"`
	Metadata         domain.ModelMetadata `json:"metadata"`
}

func (s *Store) ModelMetadata(ctx context.Context) ([]domain.ModelMetadata, error) {
	if s == nil || s.Pool == nil {
		return nil, domain.E("dependency_unavailable", "模型资料暂时无法读取")
	}
	rows, err := s.Pool.Query(ctx, `SELECT document,revision FROM model_metadata ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.ModelMetadata{}
	for rows.Next() {
		var raw []byte
		var row domain.ModelMetadata
		if err = rows.Scan(&raw, &row.Revision); err != nil {
			return nil, err
		}
		revision := row.Revision
		if err = json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		row.Revision = revision
		out = append(out, row)
	}
	return out, rows.Err()
}

// SaveModelMetadata uses both a stable command receipt and row CAS. A lost HTTP
// response is recovered with the original command ID, never a second write.
func (s *Store) SaveModelMetadata(ctx context.Context, p Principal, in SaveModelMetadataInput, candidate domain.ModelMetadata) (domain.ModelMetadata, error) {
	var out domain.ModelMetadata
	if !domain.ValidID(in.CommandID) || !domain.ValidID(p.UserID) || p.TokenScope != "" || in.ExpectedRevision < 0 || in.Metadata.Revision != in.ExpectedRevision {
		return out, domain.E("invalid_argument", "模型命令身份或资料版本无效")
	}
	raw, _ := json.Marshal(in)
	digest := fmt.Sprintf("%x", sha256.Sum256(raw))
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('model-metadata',0))`); err != nil {
		return out, err
	}
	var hash, actor string
	var receipt []byte
	err = tx.QueryRow(ctx, `SELECT actor_id::text,request_hash,response FROM model_metadata_commands WHERE id=$1`, in.CommandID).Scan(&actor, &hash, &receipt)
	if err == nil {
		if actor != p.UserID || hash != digest {
			return out, domain.E("conflict", "原模型命令已用于其他内容，请先回读原结果")
		}
		err = json.Unmarshal(receipt, &out)
		return out, err
	}
	if err != pgx.ErrNoRows {
		return out, err
	}
	var revision int64
	var previous []byte
	err = tx.QueryRow(ctx, `SELECT revision,document FROM model_metadata WHERE id=$1 FOR UPDATE`, in.Metadata.ID).Scan(&revision, &previous)
	if err != nil && err != pgx.ErrNoRows {
		return out, err
	}
	if revision != in.ExpectedRevision {
		return out, domain.E("conflict", "模型资料已被其他开发者修改，请刷新后核对")
	}
	// Keep an active workspace membership even for an explicitly granted developer.
	var member bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM memberships WHERE user_id=$1 AND workspace_id=$2 AND disabled_at IS NULL)`, p.UserID, p.WorkspaceID).Scan(&member); err != nil {
		return out, err
	}
	if !member {
		return out, domain.E("forbidden", "当前工作室权限已失效")
	}
	out = candidate
	if in.StatusOnly && len(previous) > 0 {
		if err = json.Unmarshal(previous, &out); err != nil {
			return out, err
		}
		out.Status = in.Metadata.Status
	}
	out.Revision = revision + 1
	document, _ := json.Marshal(out)
	_, err = tx.Exec(ctx, `INSERT INTO model_metadata(id,revision,document,updated_by) VALUES($1,$2,$3,$4) ON CONFLICT(id) DO UPDATE SET revision=excluded.revision,document=excluded.document,updated_by=excluded.updated_by,updated_at=now()`, out.ID, out.Revision, document, p.UserID)
	if err != nil {
		return out, err
	}
	if _, err = tx.Exec(ctx, `INSERT INTO model_metadata_commands(id,actor_id,request_hash,response) VALUES($1,$2,$3,$4)`, in.CommandID, p.UserID, digest, document); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

func (s *Store) ModelMetadataCommand(ctx context.Context, p Principal, id string) (domain.ModelMetadata, error) {
	var out domain.ModelMetadata
	var raw []byte
	if !domain.ValidID(id) {
		return out, domain.E("invalid_argument", "模型命令ID无效")
	}
	err := s.Pool.QueryRow(ctx, `SELECT response FROM model_metadata_commands WHERE id=$1 AND actor_id=$2`, id, p.UserID).Scan(&raw)
	if err == pgx.ErrNoRows {
		return out, domain.E("not_found", "原模型命令尚未找到，请保留原ID查询")
	}
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(raw, &out)
	return out, err
}
