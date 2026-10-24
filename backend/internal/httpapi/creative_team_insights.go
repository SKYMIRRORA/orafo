package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/drama"
)

type creativeTeamInsightsStore interface {
	CreativeTeamTraces(context.Context, data.Principal, creativeteam.TraceQuery) (creativeteam.TraceList, error)
	CreativeTeamTrace(context.Context, data.Principal, creativeteam.TraceQuery, string, int) (creativeteam.TraceDetail, error)
	CreativeTeamComparison(context.Context, data.Principal, creativeteam.ComparisonQuery) (creativeteam.ConfigurationComparison, error)
	CreativeTeamEvaluations(context.Context, data.Principal, creativeteam.TraceQuery) (creativeteam.EvaluationList, error)
	RecordCreativeTeamEvaluation(context.Context, data.Principal, creativeteam.EvaluationRequest) (creativeteam.EvaluationReceipt, error)
}

func (s *Server) registerCreativeTeamInsights(r chi.Router) {
	registerCreativeTeamInsightHandlers(r, s.Store)
}

func creativeTeamInsightPrincipal(w http.ResponseWriter, r *http.Request) (data.Principal, bool) {
	w.Header().Set("Cache-Control", "private, no-store")
	ss, ok := Session(r)
	if !ok || !ss.Developer || ss.Principal.TokenScope != "" {
		fail(w, r, domain.E("forbidden", "此功能仅当前登录的开发者可访问"))
		return data.Principal{}, false
	}
	return ss.Principal, true
}
func creativeTeamInsightQuery(r *http.Request, extra ...string) (creativeteam.TraceQuery, url.Values, error) {
	var q creativeteam.TraceQuery
	values, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return q, nil, domain.E("invalid_argument", "查询编码无效")
	}
	allowed := map[string]bool{"projectId": true, "branchId": true, "limit": true, "cursor": true}
	for _, key := range extra {
		allowed[key] = true
	}
	for key, v := range values {
		if !allowed[key] || len(v) != 1 {
			return q, nil, domain.E("invalid_argument", "查询参数未知或重复")
		}
	}
	q.ProjectID = values.Get("projectId")
	q.BranchID = values.Get("branchId")
	q.Cursor = values.Get("cursor")
	if !domain.ValidID(q.ProjectID) || !domain.ValidID(q.BranchID) || len(q.Cursor) > 2048 {
		return q, nil, domain.E("invalid_argument", "请选择明确工程与分支，或检查游标长度")
	}
	q.Limit = 20
	if raw, ok := values["limit"]; ok {
		q.Limit, err = strconv.Atoi(raw[0])
		if err != nil || q.Limit < 1 || q.Limit > 50 {
			return q, nil, domain.E("invalid_argument", "每页数量必须为1到50")
		}
	}
	if r.Body != nil {
		raw, e := io.ReadAll(io.LimitReader(r.Body, 1))
		if e != nil || len(raw) > 0 {
			return q, nil, domain.E("invalid_argument", "只读查询不接受请求体")
		}
	}
	return q, values, nil
}
func registerCreativeTeamInsightHandlers(router chi.Router, store creativeTeamInsightsStore) {
	router.Get("/traces", func(w http.ResponseWriter, r *http.Request) {
		p, ok := creativeTeamInsightPrincipal(w, r)
		if !ok {
			return
		}
		q, _, err := creativeTeamInsightQuery(r)
		if err != nil {
			fail(w, r, err)
			return
		}
		out, err := store.CreativeTeamTraces(r.Context(), p, q)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	router.Get("/traces/{taskId}/generations/{generation}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := creativeTeamInsightPrincipal(w, r)
		if !ok {
			return
		}
		q, _, err := creativeTeamInsightQuery(r)
		if err != nil {
			fail(w, r, err)
			return
		}
		task := chi.URLParam(r, "taskId")
		generation, e := strconv.Atoi(chi.URLParam(r, "generation"))
		if e != nil || generation < 1 || !domain.ValidID(task) {
			fail(w, r, domain.E("invalid_argument", "任务代次无效"))
			return
		}
		out, err := store.CreativeTeamTrace(r.Context(), p, q, task, generation)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	router.Get("/comparison", func(w http.ResponseWriter, r *http.Request) {
		p, ok := creativeTeamInsightPrincipal(w, r)
		if !ok {
			return
		}
		base, values, err := creativeTeamInsightQuery(r, "kind", "key", "leftRevision", "rightRevision")
		if err != nil {
			fail(w, r, err)
			return
		}
		q := creativeteam.ComparisonQuery{TraceQuery: base, Kind: values.Get("kind"), Key: values.Get("key")}
		q.LeftRevision, err = strconv.ParseInt(values.Get("leftRevision"), 10, 64)
		q.RightRevision, _ = strconv.ParseInt(values.Get("rightRevision"), 10, 64)
		if err != nil || (q.Kind != "definition" && q.Kind != "recipe") || q.Key == "" || len(q.Key) > 100 || q.LeftRevision < 1 || q.RightRevision < 1 || q.LeftRevision == q.RightRevision {
			fail(w, r, domain.E("invalid_argument", "请选择同一配置的两个不同固定版本"))
			return
		}
		out, err := store.CreativeTeamComparison(r.Context(), p, q)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	router.Get("/evaluations", func(w http.ResponseWriter, r *http.Request) {
		p, ok := creativeTeamInsightPrincipal(w, r)
		if !ok {
			return
		}
		q, _, err := creativeTeamInsightQuery(r)
		if err != nil {
			fail(w, r, err)
			return
		}
		out, err := store.CreativeTeamEvaluations(r.Context(), p, q)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	router.Post("/evaluations", func(w http.ResponseWriter, r *http.Request) {
		p, ok := creativeTeamInsightPrincipal(w, r)
		if !ok {
			return
		}
		if r.URL.RawQuery != "" {
			fail(w, r, domain.E("invalid_argument", "评价不接受查询参数"))
			return
		}
		raw, err := io.ReadAll(io.LimitReader(r.Body, 65537))
		var in creativeteam.EvaluationRequest
		if err != nil || len(raw) > 65536 || drama.StrictDecode(raw, &in) != nil {
			fail(w, r, domain.E("invalid_argument", "评价JSON无效、超长、重复或含未知字段"))
			return
		}
		if err = in.Validate(); err != nil {
			fail(w, r, domain.E("invalid_argument", err.Error()))
			return
		}
		for _, id := range []string{in.CommandID, in.ProjectID, in.BranchID, in.TaskID} {
			if !domain.ValidID(id) {
				fail(w, r, domain.E("invalid_argument", "评价身份必须为原UUID"))
				return
			}
		}
		if in.ArtifactID != "" && !domain.ValidID(in.ArtifactID) {
			fail(w, r, domain.E("invalid_argument", "产物身份无效"))
			return
		}
		out, err := store.RecordCreativeTeamEvaluation(r.Context(), p, in)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
}
