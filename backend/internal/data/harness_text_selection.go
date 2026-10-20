package data

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"orafo/internal/domain"
)

// ReadTextRevisionSelectionTx shares the runtime Run creation transaction. The
// caller holds the project/membership locks until sources and Run are persisted.
// It never changes a text resource or creates a business command.
func (s *Store) ReadTextRevisionSelectionTx(ctx context.Context, tx pgx.Tx, p Principal, scope domain.TextRevisionScope) ([]domain.TextRevisionSource, []domain.TextRevisionSpeechSource, []domain.TextRevisionSpeechOwner, error) {
	if !CanEdit(p) || p.UserID != scope.ActorID || p.WorkspaceID != scope.WorkspaceID {
		return nil, nil, nil, domain.E("forbidden", "当前身份不能冻结文字选择")
	}
	scope, err := domain.NormalizeTextRevisionSelection(scope)
	if err != nil {
		return nil, nil, nil, err
	}
	if _, err = branchRow(ctx, tx, scope.ProjectID, scope.BranchID); err != nil {
		return nil, nil, nil, err
	}
	var role string
	err = tx.QueryRow(ctx, `SELECT m.role FROM memberships m JOIN projects p ON p.workspace_id=m.workspace_id WHERE p.id=$1 AND p.workspace_id=$2 AND m.user_id=$3 AND m.disabled_at IS NULL AND p.status<>'archived' FOR SHARE OF m,p`, scope.ProjectID, scope.WorkspaceID, scope.ActorID).Scan(&role)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil, err
	}
	if err != nil || !editRole(role) {
		return nil, nil, nil, domain.E("forbidden", "当前成员编辑权限已变化")
	}
	reads := newTextRevisionReads(ctx, tx, p, scope.ProjectID, scope.BranchID)
	sources, speech, err := reads.read(scope)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, source := range sources {
		if err = domain.ValidateTextRevisionSelectionSource(source, scope); err != nil {
			return nil, nil, nil, err
		}
	}
	owners := []domain.TextRevisionSpeechOwner{}
	seen := map[string]bool{}
	for _, target := range scope.SpeechSegments {
		if seen[target.DocumentID] {
			continue
		}
		seen[target.DocumentID] = true
		doc, e := reads.row("speechDocument", target.DocumentID)
		if e != nil {
			return nil, nil, nil, e
		}
		owner, e := reads.row("entity", domain.String(doc, "entity_id"))
		if e != nil {
			return nil, nil, nil, e
		}
		label := domain.String(owner, "title")
		if label == "" {
			label = "未命名配音"
		}
		owners = append(owners, domain.TextRevisionSpeechOwner{DocumentID: target.DocumentID, OwnerEntityID: domain.String(owner, "id"), Label: label})
	}
	return sources, speech, owners, nil
}
