package httpapi

import (
	"net/http"
	"net/url"

	"github.com/go-chi/chi/v5"
	"orafo/internal/domain"
)

func (s *Server) registerNovelEpisodeProps(r chi.Router) {
	r.Get("/projects/{projectID}/novel-episode-props", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		query, err := url.ParseQuery(r.URL.RawQuery)
		if err != nil {
			fail(w, r, domain.E("invalid_argument", "分集道具来源参数编码无效"))
			return
		}
		for key, values := range query {
			if key != "branchId" || len(values) != 1 {
				fail(w, r, domain.E("invalid_argument", "分集道具来源参数未知或重复"))
				return
			}
		}
		project, branch := chi.URLParam(r, "projectID"), query.Get("branchId")
		if !domain.ValidProjectRecipeID(project) || !domain.ValidProjectRecipeID(branch) {
			fail(w, r, domain.E("invalid_argument", "请选择明确的分集工程与分支"))
			return
		}
		p, _ := Principal(r)
		result, err := s.Store.NovelEpisodeProps(r.Context(), p, project, branch)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, http.StatusOK, result)
	})
}
