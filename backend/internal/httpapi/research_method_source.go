package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func decodeResearchMethod(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		var limit *http.MaxBytesError
		if errors.As(e, &limit) {
			return domain.E("file_too_large", "完整请求超过32MiB；请拆分资料或保存为文本原件后选择，未截断任何输入")
		}
		return domain.E("invalid_argument", "资料写作请求无效、字段缺失或包含额外内容")
	}
	if e := d.Decode(&struct{}{}); e != io.EOF {
		return domain.E("invalid_argument", "请求只能包含一个完整JSON对象")
	}
	return nil
}
func (s *Server) registerResearchMethodSources(r chi.Router) {
	r.Post("/projects/{projectID}/research-methods/source-preview", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.ResearchMethodSourcePreviewRequestV1
		if e := decodeResearchMethod(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		ctx := r.Context()
		if s.Assets != nil {
			ctx = data.WithResearchMethodTextLoader(ctx, s.Assets.LoadResearchMethodText)
		}
		out, e := s.Store.PreviewResearchMethodSources(ctx, p, chi.URLParam(r, "projectID"), in)
		if auth := s.textRevisionFreshReply(r); auth != nil {
			fail(w, r, auth)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, http.StatusOK, out)
	})
	// Before admission, provided text is not persisted. A read-only POST carries
	// that original selector in the body instead of leaking prose into a GET URL.
	r.Post("/projects/{projectID}/research-methods/source-original-page", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		var in domain.ResearchMethodOriginalPageRequestV1
		if e := decodeResearchMethod(w, r, &in); e != nil {
			fail(w, r, e)
			return
		}
		if in.SchemaVersion != 1 {
			fail(w, r, domain.E("invalid_argument", "来源读取版本无效"))
			return
		}
		ctx := r.Context()
		if s.Assets != nil {
			ctx = data.WithResearchMethodTextLoader(ctx, s.Assets.LoadResearchMethodText)
		}
		out, e := s.Store.ResearchMethodOriginalPage(ctx, p, chi.URLParam(r, "projectID"), in.BranchID, in.Source, in.Start, in.Limit)
		if auth := s.textRevisionFreshReply(r); auth != nil {
			fail(w, r, auth)
			return
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, http.StatusOK, out)
	})
}
