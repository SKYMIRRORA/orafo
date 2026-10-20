package harness

import (
	"context"
	"errors"
	"orafo/internal/data"
	"orafo/internal/domain"
	"strings"
)

func runtimeDomainError(e error) error {
	var de *domain.Error
	if errors.As(e, &de) {
		return &RuntimeError{strings.ToUpper(de.Code), de.Message}
	}
	return e
}
func checkProjectProduction(ctx context.Context, q data.ProjectProductionQuery, scope Scope) error {
	return runtimeDomainError(data.CheckProjectProductionAllowedTx(ctx, q, scope.WorkspaceID, scope.ProjectID))
}
