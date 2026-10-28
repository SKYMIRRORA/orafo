package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
	"time"
)

func (s *Server) registerProjectSpending(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(s.authenticate)
		r.Get("/projects/{projectID}/spending", func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			defer cancel()
			out, err := s.Store.ProjectSpending(ctx, p, chi.URLParam(r, "projectID"))
			if err != nil {
				fail(w, r, err)
				return
			}
			respond(w, 200, out)
		})
	})
}
func registerProjectSpendingOpenAPI(paths, schemas domain.Row) {
	schemas["ProjectSpending"] = obj(domain.Row{"projectId": UUIDSchema(), "settledCredits": intSchema(), "heldCredits": intSchema(), "releasedCredits": intSchema(), "operations": intSchema(), "asOf": domain.Row{"type": "string", "format": "date-time"}, "scope": domain.Row{"type": "string", "const": "runtime-attempts-and-transcription"}}, "projectId", "settledCredits", "heldCredits", "releasedCredits", "operations", "asOf", "scope")
	paths["/projects/{projectID}/spending"] = domain.Row{"get": domain.Row{"summary": "Read exact settled, held and released credits attributed by persisted Runtime attempt and transcription operation IDs; active browser membership only; no estimate, dispatch or ledger write", "parameters": []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": UUIDSchema()}}, "responses": domain.Row{"200": domain.Row{"description": "Current attributable project ledger totals; held is not settled", "content": domain.Row{"application/json": domain.Row{"schema": ref("ProjectSpending")}}}}}}
}
