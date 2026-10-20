package httpapi

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) projectRecipeContext(ctx context.Context) context.Context {
	if s.Assets == nil {
		return ctx
	}
	return data.WithProjectRecipeSourceVerifier(ctx, data.ProjectRecipeSourceVerifier(s.Assets.VerifyProjectRecipeSource))
}
func (s *Server) registerProjectRecipes(r chi.Router) {
	r.Get("/project-recipes", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, domain.Row{"schemaVersion": 1, "items": []domain.ProjectRecipeDescriptor{domain.ProductCardRecipe()}})
	})
	r.Post("/projects/{projectID}/recipes/preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.ProjectRecipeRequest
		if e := decode(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PreviewProjectRecipe(s.projectRecipeContext(r.Context()), p, chi.URLParam(r, "projectID"), in)
		if auth := s.textRevisionFreshReply(r); auth != nil {
			fail(w, r, auth)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/projects/{projectID}/recipes/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := renderQuery(r, false)
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.ProjectRecipeCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "commandID"))
		if auth := s.textRevisionFreshReply(r); auth != nil {
			fail(w, r, auth)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
}
