package httpapi

import (
	"net/http"
	"net/url"
	"reflect"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func storySeriesQuery(r *http.Request, allowed ...string) (url.Values, error) {
	v, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		return nil, domain.E("invalid_argument", "联合核对查询无效")
	}
	keys := map[string]bool{}
	for _, k := range allowed {
		keys[k] = true
	}
	for k, items := range v {
		if !keys[k] || len(items) != 1 {
			return nil, domain.E("invalid_argument", "不接受未知或重复查询字段")
		}
	}
	if !domain.ValidProjectRecipeID(v.Get("branchId")) {
		return nil, domain.E("invalid_argument", "请明确当前工程分支")
	}
	return v, nil
}
func (s *Server) registerStorySeries(r chi.Router) {
	r.Get("/projects/{projectID}/story-series", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := storySeriesQuery(r, "branchId", "cursor")
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.StorySeriesList(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), q.Get("cursor"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/projects/{projectID}/story-series/source", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := storySeriesQuery(r, "branchId", "sourceProjectId", "sourceBranchId", "entityId", "scriptId", "memberId")
		if e != nil {
			fail(w, r, e)
			return
		}
		m := domain.StorySeriesMember{ID: q.Get("memberId"), ProjectID: q.Get("sourceProjectId"), BranchID: q.Get("sourceBranchId"), EntityID: q.Get("entityId"), ScriptID: q.Get("scriptId")}
		out, e := s.Store.StorySeriesSource(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), m)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/projects/{projectID}/story-series/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := storySeriesQuery(r, "branchId")
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.StorySeriesCommandReceipt(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "commandID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/projects/{projectID}/story-series/{seriesID}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q, e := storySeriesQuery(r, "branchId")
		if e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.StorySeries(r.Context(), p, chi.URLParam(r, "projectID"), q.Get("branchId"), chi.URLParam(r, "seriesID"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
}

func storySeriesCommandPayloadSchemas() map[string]domain.Row {
	return map[string]domain.Row{domain.StorySeriesSaveCommand: briefTypeSchema(reflect.TypeOf(domain.StorySeriesSaveInput{}))}
}
func registerStorySeriesOpenAPI(paths, schemas domain.Row) {
	for name, v := range map[string]any{"StorySeries": domain.StorySeries{}, "StorySeriesSource": domain.StorySeriesSource{}, "StorySeriesView": data.StorySeriesView{}, "StorySeriesList": data.StorySeriesList{}, "StorySeriesCommandReceipt": data.StorySeriesCommandReceipt{}} {
		schemas[name] = briefTypeSchema(reflect.TypeOf(v))
	}
	for path, schema := range map[string]string{"/projects/{projectID}/story-series": "StorySeriesList", "/projects/{projectID}/story-series/source": "StorySeriesSource", "/projects/{projectID}/story-series/{seriesID}": "StorySeriesView", "/projects/{projectID}/story-series/commands/{commandID}": "StorySeriesCommandReceipt"} {
		parameters := []domain.Row{{"name": "projectID", "in": "path", "required": true, "schema": UUIDSchema()}, {"name": "branchId", "in": "query", "required": true, "schema": UUIDSchema()}}
		if schema == "StorySeriesList" {
			parameters = append(parameters, domain.Row{"name": "cursor", "in": "query", "required": false, "schema": UUIDSchema()})
		}
		if schema == "StorySeriesView" {
			parameters = append(parameters, domain.Row{"name": "seriesID", "in": "path", "required": true, "schema": UUIDSchema()})
		}
		if schema == "StorySeriesCommandReceipt" {
			parameters = append(parameters, domain.Row{"name": "commandID", "in": "path", "required": true, "schema": UUIDSchema()})
		}
		if schema == "StorySeriesSource" {
			for _, key := range []string{"sourceProjectId", "sourceBranchId", "entityId", "scriptId", "memberId"} {
				parameters = append(parameters, domain.Row{"name": key, "in": "query", "required": true, "schema": UUIDSchema()})
			}
		}
		paths[path] = domain.Row{"get": domain.Row{"summary": "Read author-private cross-script story metadata and currently permitted fixed source references; never dispatch or adopt", "parameters": parameters, "responses": domain.Row{"200": domain.Row{"description": "Exact current-author source/metadata projection with explicit stale and unknown boundaries", "content": domain.Row{"application/json": domain.Row{"schema": ref(schema)}}}}}}
	}
}
