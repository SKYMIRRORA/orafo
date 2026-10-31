package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func knowledgeDecode(w http.ResponseWriter, r *http.Request, out any, required ...string) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	raw, e := io.ReadAll(r.Body)
	if e != nil || !utf8.Valid(raw) || !personalValidEscapes(raw) {
		fail(w, r, domain.E("invalid_argument", "知识库请求须为不超过64 KiB的有效JSON"))
		return false
	}
	var fields map[string]json.RawMessage
	if e = json.Unmarshal(raw, &fields); e != nil || fields == nil {
		fail(w, r, domain.E("invalid_argument", "知识库请求须为JSON对象"))
		return false
	}
	check := json.NewDecoder(bytes.NewReader(raw))
	_, _ = check.Token()
	seen := map[string]bool{}
	for check.More() {
		key, e := check.Token()
		name, ok := key.(string)
		var value json.RawMessage
		if e != nil || !ok || seen[name] {
			fail(w, r, domain.E("invalid_argument", "请求不能重复字段"))
			return false
		}
		seen[name] = true
		if e = check.Decode(&value); e != nil || bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			fail(w, r, domain.E("invalid_argument", "请求字段不能为null"))
			return false
		}
	}
	for _, key := range required {
		if _, ok := fields[key]; !ok {
			fail(w, r, domain.E("invalid_argument", "知识库请求缺少必要字段"))
			return false
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(out); e != nil {
		fail(w, r, domain.E("invalid_argument", "知识库请求字段无效"))
		return false
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		fail(w, r, domain.E("invalid_argument", "请求只能包含一个JSON对象"))
		return false
	}
	return true
}

func (s *Server) registerKnowledgeMemes(r chi.Router) {
	r.Get("/knowledge/memes/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.KnowledgeMeme(r.Context(), p, chi.URLParam(r, "id"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/knowledge/memes", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		q := r.URL.Query()
		limit := 500
		if q.Get("limit") != "" {
			var err error
			limit, err = strconv.Atoi(q.Get("limit"))
			if err != nil || limit < 1 || limit > 500 {
				fail(w, r, domain.E("invalid_argument", "limit须为1至500"))
				return
			}
		}
		out, e := s.Knowledge.List(r.Context(), p, q.Get("q"), q.Get("status"), q.Get("mechanism"), data.KnowledgeMemePage{Cursor: q.Get("cursor"), Limit: limit})
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/knowledge/memes/refresh", func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		if !knowledgeDecode(w, r, &in) {
			return
		}
		p, _ := Principal(r)
		out, e := s.Knowledge.Refresh(r.Context(), p)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/knowledge/memes/import", func(w http.ResponseWriter, r *http.Request) {
		var in data.KnowledgeMemeInput
		if !knowledgeDecode(w, r, &in, "id", "title", "observedAt", "expiresAt", "sources") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.ImportKnowledgeMeme(r.Context(), p, in)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 201, out)
	})
	r.Patch("/knowledge/memes/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ExpectedRevision int64                    `json:"expectedRevision"`
			Status           string                   `json:"status"`
			Content          *data.KnowledgeMemeInput `json:"content,omitempty"`
		}
		if !knowledgeDecode(w, r, &in, "expectedRevision", "status") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.PatchKnowledgeMeme(r.Context(), p, chi.URLParam(r, "id"), in.ExpectedRevision, in.Status, in.Content)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Delete("/knowledge/memes/{id}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		// Soft archive is PATCH status=archived. Hard delete is not implemented - never fake a purge.
		_ = chi.URLParam(r, "id")
		fail(w, r, domain.E("not_implemented", "hard delete of knowledge memes is not implemented; soft-archive via PATCH status=archived"))
	})
	r.Post("/knowledge/upload", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		// No dedicated knowledge file/document upload/storage path. Do not fake-complete.
		fail(w, r, domain.E("not_implemented", "dedicated knowledge document upload is not implemented; do not fake-complete storage - import curated candidates via POST /knowledge/memes/import"))
	})
	r.Post("/knowledge/memes/automation", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Enabled bool `json:"enabled"`
		}
		if !knowledgeDecode(w, r, &in, "enabled") {
			return
		}
		p, _ := Principal(r)
		if e := s.Store.SetMemeAutomation(r.Context(), p, in.Enabled); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Knowledge.List(r.Context(), p, "", "", "")
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
}
