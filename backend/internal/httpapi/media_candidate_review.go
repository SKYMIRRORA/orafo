package httpapi

import (
	"net/http"
	"reflect"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) registerMediaCandidateReviews(r chi.Router) {
	r.Get("/projects/{projectID}/media-candidate-reviews/source", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := storySeriesQuery(r, "branchId", "usageId", "takeId")
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.MediaCandidateSource(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), q.Get("usageId"), q.Get("takeId"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/projects/{projectID}/media-candidate-reviews/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := storySeriesQuery(r, "branchId")
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.MediaCandidateReviewCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/projects/{projectID}/media-candidate-reviews/{reviewID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := storySeriesQuery(r, "branchId")
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.MediaCandidateReview(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "reviewID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	s.registerMediaCandidateRechecks(r)
}
func mediaCandidateReviewCommandPayloadSchemas() map[string]domain.Row {
	return map[string]domain.Row{domain.MediaCandidateReviewSaveCommand: briefTypeSchema(reflect.TypeOf(domain.MediaCandidateReviewSaveInput{}))}
}
func registerMediaCandidateReviewsOpenAPI(paths, schemas domain.Row) {
	for name, v := range map[string]any{"MediaCandidateReview": domain.MediaCandidateReview{}, "MediaCandidateSource": data.MediaCandidateSource{}, "MediaCandidateReviewView": data.MediaCandidateReviewView{}, "MediaCandidateReviewCommandReceipt": data.MediaCandidateReviewReceipt{}, "MediaCandidateReviewUsePin": domain.MediaCandidateReviewUsePin{}} {
		schemas[name] = briefTypeSchema(reflect.TypeOf(v))
	}
	for path, schema := range map[string]string{"/projects/{projectID}/media-candidate-reviews/source": "MediaCandidateSource", "/projects/{projectID}/media-candidate-reviews/{reviewID}": "MediaCandidateReviewView", "/projects/{projectID}/media-candidate-reviews/commands/{commandID}": "MediaCandidateReviewCommandReceipt"} {
		parameters := []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": UUIDSchema()}, {"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
		switch schema {
		case "MediaCandidateSource":
			for _, key := range []string{"usageId", "takeId"} {
				parameters = append(parameters, domain.Row{"name": key, "in": "query", "required": true, "schema": UUIDSchema()})
			}
		case "MediaCandidateReviewView":
			parameters = append(parameters, domain.Row{"name": "reviewID", "in": "path", "required": true, "schema": UUIDSchema()})
		case "MediaCandidateReviewCommandReceipt":
			parameters = append(parameters, domain.Row{"name": "commandID", "in": "path", "required": true, "schema": UUIDSchema()})
		}
		paths[path] = domain.Row{"get": domain.Row{"summary": "Read fixed-media human review metadata and actual-byte source identity; never imply AI observation or adopt", "parameters": parameters, "responses": domain.Row{"200": domain.Row{"description": "Explicit source scope and human declared observation limits", "content": domain.Row{"application/json": domain.Row{"schema": ref(schema)}}}}}}
	}
	registerMediaCandidateRechecksOpenAPI(paths, schemas)
}
