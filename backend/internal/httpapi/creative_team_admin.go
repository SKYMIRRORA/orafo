package httpapi

import (
	"bytes"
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

// Mounted only beneath /api/v1/developer/creative-team by the shared router.
// Keep a local defense so a future mount cannot silently expose maintenance.
func (s *Server) registerCreativeTeamAdministration(r chi.Router) {
	r.Get("/catalog", func(w http.ResponseWriter, r *http.Request) {
		p, ok := creativeTeamAdminPrincipal(w, r)
		if !ok {
			return
		}
		if _, err := creativeTeamQuery(r); err != nil {
			fail(w, r, err)
			return
		}
		out, err := s.Store.CreativeTeamCatalog(r.Context(), p)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	r.Get("/documents", func(w http.ResponseWriter, r *http.Request) {
		p, ok := creativeTeamAdminPrincipal(w, r)
		if !ok {
			return
		}
		q, err := creativeTeamQuery(r, "kind", "key", "cursor", "limit")
		if err != nil {
			fail(w, r, err)
			return
		}
		limit := 20
		if q.Has("limit") {
			limit, err = strconv.Atoi(q.Get("limit"))
			if err != nil {
				fail(w, r, domain.E("invalid_argument", "limit必须是整数"))
				return
			}
		}
		out, err := s.Store.CreativeTeamDocuments(r.Context(), p, creativeteam.DocumentKind(q.Get("kind")), q.Get("key"), q.Get("cursor"), limit)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	r.Post("/documents", func(w http.ResponseWriter, r *http.Request) {
		p, ok := creativeTeamAdminPrincipal(w, r)
		if !ok {
			return
		}
		var in creativeteam.SaveInput
		if err := decodeCreativeTeam(w, r, &in); err != nil {
			fail(w, r, err)
			return
		}
		out, err := s.Store.SaveCreativeTeamDocument(r.Context(), p, in)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	r.Post("/documents/{kind}/{key}/actions", func(w http.ResponseWriter, r *http.Request) {
		p, ok := creativeTeamAdminPrincipal(w, r)
		if !ok {
			return
		}
		var in creativeteam.ActionInput
		if err := decodeCreativeTeam(w, r, &in); err != nil {
			fail(w, r, err)
			return
		}
		out, err := s.Store.ActCreativeTeamDocument(r.Context(), p, creativeteam.DocumentKind(chi.URLParam(r, "kind")), chi.URLParam(r, "key"), in)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	r.Post("/preview", func(w http.ResponseWriter, r *http.Request) {
		p, ok := creativeTeamAdminPrincipal(w, r)
		if !ok {
			return
		}
		var in creativeteam.PreviewInput
		if err := decodeCreativeTeam(w, r, &in); err != nil {
			fail(w, r, err)
			return
		}
		out, err := s.Store.CreativeTeamPreview(r.Context(), p, in)
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
	r.Get("/commands/{commandID}", func(w http.ResponseWriter, r *http.Request) {
		p, ok := creativeTeamAdminPrincipal(w, r)
		if !ok {
			return
		}
		if _, err := creativeTeamQuery(r); err != nil {
			fail(w, r, err)
			return
		}
		out, err := s.Store.CreativeTeamCommandReceipt(r.Context(), p, chi.URLParam(r, "commandID"))
		if err != nil {
			fail(w, r, err)
			return
		}
		respond(w, 200, out)
	})
}
func creativeTeamAdminPrincipal(w http.ResponseWriter, r *http.Request) (data.Principal, bool) {
	w.Header().Set("Cache-Control", "no-store")
	ss, ok := Session(r)
	if !ok || !ss.Developer || ss.Principal.TokenScope != "" || !domain.ValidID(ss.Principal.UserID) || !domain.ValidID(ss.Principal.WorkspaceID) {
		fail(w, r, domain.E("forbidden", "创作团队中心仅向当前登录的开发者开放"))
		return data.Principal{}, false
	}
	return ss.Principal, true
}
func creativeTeamQuery(r *http.Request, allowed ...string) (url.Values, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, domain.E("invalid_argument", "查询编码无效")
	}
	for key, values := range q {
		found := false
		for _, a := range allowed {
			if key == a {
				found = true
			}
		}
		if !found || len(values) != 1 {
			return nil, domain.E("invalid_argument", "查询含未知或重复字段")
		}
	}
	return q, nil
}
func decodeCreativeTeam(w http.ResponseWriter, r *http.Request, v any) error {
	if _, err := creativeTeamQuery(r); err != nil {
		return err
	}
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		return domain.E("invalid_argument", "配置请求过大或不可读取")
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) == 0 || trimmed[0] != '{' {
		return domain.E("invalid_argument", "配置请求必须是JSON对象")
	}
	if err = drama.StrictDecode(raw, v); err != nil {
		return domain.E("invalid_argument", "配置JSON含未知字段、重复字段或无效值")
	}
	return nil
}
