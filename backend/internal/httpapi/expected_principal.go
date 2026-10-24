package httpapi

import (
	"net/http"

	"github.com/google/uuid"
	"orafo/internal/data"
)

const expectedWorkspaceHeader = "X-ORAFO-Workspace-ID"
const expectedActorHeader = "X-ORAFO-Actor-ID"

func canonicalExpectedPrincipalID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && id.String() == value
}

// Browser tabs share cookies but not their in-memory account scope. These
// optional headers only narrow a verified session's authority: stale tabs must
// receive no other account's private response, even before a cross-tab event.
// Existing CLI/bearer clients may omit both; neither header grants access.
func expectedPrincipalMatches(r *http.Request, principal data.Principal) bool {
	workspaces, actors := r.Header.Values(expectedWorkspaceHeader), r.Header.Values(expectedActorHeader)
	if len(workspaces) == 0 && len(actors) == 0 {
		return true
	}
	return len(workspaces) == 1 && len(actors) == 1 &&
		canonicalExpectedPrincipalID(workspaces[0]) && canonicalExpectedPrincipalID(actors[0]) &&
		workspaces[0] == principal.WorkspaceID && actors[0] == principal.UserID
}
