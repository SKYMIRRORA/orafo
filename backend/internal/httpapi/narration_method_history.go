package httpapi

import (
	"errors"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
)

func (s *Server) registerNarrationMethodHistory(r chi.Router) {
	for _, records := range []bool{false, true} {
		path := "/projects/{projectID}/narration-method/invocations"
		if records {
			path += "/{invocationID}/records"
		}
		r.Get(path, func(w http.ResponseWriter, r *http.Request) {
			for key := range r.URL.Query() {
				if key != "branchId" && (records || (key != "cursor" && key != "limit")) {
					narrationHTTPError(w, r, domain.E("invalid_argument", "历史读取参数不受支持"))
					return
				}
			}
			scope, limit, _, e := storyHistoryHTTPQuery(r)
			if e != nil {
				narrationHTTPError(w, r, e)
				return
			}
			if s.DomainMethods == nil {
				narrationHTTPError(w, r, errors.New("method runtime unavailable"))
				return
			}
			if records {
				v, e := s.DomainMethods.Repo.NarrationMethodHistoryRecords(s.narrationContext(r.Context()), scope, chi.URLParam(r, "invocationID"))
				s.narrationResponse(w, r, v, e)
			} else {
				v, e := s.DomainMethods.Repo.NarrationMethodHistory(s.narrationContext(r.Context()), scope, r.URL.Query().Get("cursor"), limit)
				s.narrationResponse(w, r, v, e)
			}
		})
	}
}
