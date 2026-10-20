package harness

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

// The adapter deliberately exposes source reads and Preview, never Store.Execute.
func (r *Repository) ConfigureTextRevisionStore(store *data.Store) {
	r.ReadTextRevisionReceipt = func(ctx context.Context, scope Scope, id string) (TextRevisionReceiptProof, error) {
		var role string
		if err := store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, scope.WorkspaceID, scope.ActorID).Scan(&role); err != nil {
			return TextRevisionReceiptProof{}, err
		}
		p := data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: role}
		if !data.CanEdit(p) {
			return TextRevisionReceiptProof{}, &RuntimeError{"AUTH_REVOKED", "当前身份不能处理文字提案"}
		}
		receipt, err := store.TextRevisionCommandReceipt(ctx, p, scope.ProjectID, scope.BranchID, id)
		if err == nil {
			return TextRevisionReceiptProof{Accepted: &receipt}, nil
		}
		var de *domain.Error
		if errors.As(err, &de) {
			if de.Code == "not_found" {
				return TextRevisionReceiptProof{}, &RuntimeError{"TEXT_REVISION_RESULT_UNKNOWN", "尚未查到原命令完整回执；保留原身份，本次未发送命令"}
			}
			if de.Code == "text_revision_rejected" {
				if details, ok := de.Details.(domain.Row); ok {
					if rejected, ok := details["textRevisionAdmission"].(data.TextRevisionRejectedReceipt); ok {
						return TextRevisionReceiptProof{Rejected: &rejected}, nil
					}
				}
				return TextRevisionReceiptProof{}, &RuntimeError{"TEXT_REVISION_RESULT_UNKNOWN", "原拒绝回执暂不可读"}
			}
		}
		return TextRevisionReceiptProof{}, runtimeDomainError(err)
	}
	r.LoadTextRevisionSources = func(ctx context.Context, tx pgx.Tx, scope domain.TextRevisionScope) ([]domain.TextRevisionSource, []domain.TextRevisionSpeechSource, []domain.TextRevisionSpeechOwner, error) {
		var role string
		if err := tx.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, scope.WorkspaceID, scope.ActorID).Scan(&role); err != nil {
			return nil, nil, nil, err
		}
		return store.ReadTextRevisionSelectionTx(ctx, tx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: role}, scope)
	}
	r.PreviewTextRevision = func(ctx context.Context, scope Scope, in domain.TextRevisionRequestV1) (data.TextRevisionPreview, error) {
		var role string
		if err := store.Pool.QueryRow(ctx, `SELECT role FROM memberships WHERE workspace_id=$1 AND user_id=$2 AND disabled_at IS NULL`, scope.WorkspaceID, scope.ActorID).Scan(&role); err != nil {
			return data.TextRevisionPreview{}, err
		}
		return store.PreviewTextRevision(ctx, data.Principal{WorkspaceID: scope.WorkspaceID, UserID: scope.ActorID, Role: role}, scope.ProjectID, in)
	}
}
