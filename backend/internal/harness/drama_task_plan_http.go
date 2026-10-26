package harness

import (
	"github.com/go-chi/chi/v5"
	"net/http"
)

func (s *Service) dramaTaskPlanRoutes(r chi.Router) {
	r.Post("/plan-proposals/validate", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		var proposal DramaTaskPlanProposal
		if err := decodeDramaHTTP(w, r, &proposal); err != nil {
			writeDramaError(w, err)
			return
		}
		scope, err := s.dramaHTTPScope(r, proposal.ProjectID, proposal.BranchID)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		configuration, err := s.dramaHTTPConfiguration()
		if err != nil {
			writeDramaError(w, err)
			return
		}
		report, err := s.Repo.ValidateDramaTaskPlan(r.Context(), scope, proposal, configuration)
		if err != nil {
			writeDramaError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, report)
	})
}
