package harness

import "net/http"

func (s *Service) projectRunDisplay(r *http.Request, project string, runs []Run) ([]Run, error) {
	need := false
	for _, run := range runs {
		need = need || run.ProductionTaskID != ""
	}
	if !need {
		return runs, nil
	}
	// Reuse the runtime's existing current-session/project verifier for this
	// added read projection. The request identity, not the original producer,
	// authorizes collaborative reads; only the stored association supplies text.
	scope, e := s.authorSkillCatalogIdentity(r, project)
	if e != nil {
		return nil, e
	}
	out, e := s.Repo.ProjectRunDisplay(r.Context(), scope, runs)
	if e != nil {
		return nil, e
	}
	fresh, e := s.authorSkillCatalogIdentity(r, project)
	if e != nil {
		return nil, e
	}
	if fresh.WorkspaceID != scope.WorkspaceID || fresh.ActorID != scope.ActorID {
		return nil, invocationError("AUTH_REVOKED", "当前账户或项目读取权限已变化")
	}
	return out, nil
}
