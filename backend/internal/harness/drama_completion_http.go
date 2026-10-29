package harness

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (s *Service) dramaCompletionRoutes(r chi.Router) {
	r.Get("/plans/{planID}/completion", func(w http.ResponseWriter, request *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		plan, scope, err := s.dramaHTTPPlan(request)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		out, err := s.Repo.DramaCompletion(request.Context(), scope, plan.ID)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		// Snapshot evidence must not be published after a newly observed revocation.
		if _, err = s.dramaHTTPScope(request, scope.ProjectID, scope.BranchID); err != nil {
			writeDramaError(w, err)
			return
		}
		if err = s.authorizeProfessionalPlanHTTP(request, plan.ID); err != nil {
			writeDramaError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, out)
	})
}
