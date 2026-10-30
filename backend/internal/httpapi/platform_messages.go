package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func messagePageQuery(r *http.Request) (data.PlatformMessagePageQuery, error) {
	var out data.PlatformMessagePageQuery
	if len(r.URL.RawQuery) > 4096 {
		return out, domain.E("invalid_argument", "消息查询过长")
	}
	values, e := url.ParseQuery(r.URL.RawQuery)
	if e != nil {
		return out, domain.E("invalid_argument", "消息查询编码无效")
	}
	for key, entries := range values {
		if len(entries) != 1 {
			return out, domain.E("invalid_argument", "消息查询参数不能重复")
		}
		switch key {
		case "q":
			out.Query = entries[0]
		case "kind":
			out.Kind = entries[0]
		case "read":
			out.Read = entries[0]
		case "status":
			out.Status = entries[0]
		case "cursor":
			out.Cursor = entries[0]
		case "limit":
			limit, err := strconv.Atoi(entries[0])
			if err != nil || limit < 1 || limit > 100 || strconv.Itoa(limit) != entries[0] {
				return out, domain.E("invalid_argument", "每页消息为1到100条")
			}
			out.Limit = limit
		default:
			return out, domain.E("invalid_argument", "消息查询包含未知参数")
		}
	}
	return out, nil
}

func (s *Server) messagePageModels(r *http.Request, query *data.PlatformMessagePageQuery) error {
	needle := strings.ToLower(strings.TrimSpace(query.Query))
	if needle == "" {
		return nil
	}
	// Match the ordinary capabilities catalog, including saved display names.
	// Resolve only its public menu IDs; management-only fields stay internal.
	g, err := s.modelMetadataGateway(r)
	if err != nil {
		return err
	}
	for _, model := range g.ModelCatalog() {
		if strings.Contains(strings.ToLower(model.Name), needle) {
			query.ModelIDs = append(query.ModelIDs, model.ID)
		}
	}
	return nil
}

func messageDecode(w http.ResponseWriter, r *http.Request, out any, required ...string) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 48<<10)
	raw, e := io.ReadAll(r.Body)
	if e != nil || !utf8.Valid(raw) {
		fail(w, r, domain.E("invalid_argument", "消息请求须为不超过 48 KiB 的有效 JSON"))
		return false
	}
	var fields map[string]json.RawMessage
	if e = json.Unmarshal(raw, &fields); e != nil || fields == nil {
		fail(w, r, domain.E("invalid_argument", "消息请求须为 JSON 对象"))
		return false
	}
	for _, key := range required {
		if _, ok := fields[key]; !ok {
			fail(w, r, domain.E("invalid_argument", "消息请求缺少必要字段"))
			return false
		}
	}
	for _, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			fail(w, r, domain.E("invalid_argument", "请求字段不能为 null"))
			return false
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if e = decoder.Decode(out); e != nil {
		fail(w, r, domain.E("invalid_argument", "消息请求字段无效"))
		return false
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		fail(w, r, domain.E("invalid_argument", "请求只能包含一个 JSON 对象"))
		return false
	}
	return true
}

func (s *Server) registerPlatformMessages(r chi.Router) {
	r.Get("/messages/unread", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		n, e := s.Store.PlatformUnread(r.Context(), p)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, domain.Row{"count": n})
	})
	r.Get("/messages/manage", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		query, e := messagePageQuery(r)
		if e != nil {
			fail(w, r, e)
			return
		}
		if e = s.messagePageModels(r, &query); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PlatformManaged(r.Context(), p, query)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/messages", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		query, e := messagePageQuery(r)
		if e != nil {
			fail(w, r, e)
			return
		}
		if e = s.messagePageModels(r, &query); e != nil {
			fail(w, r, e)
			return
		}
		out, e := s.Store.PlatformInbox(r.Context(), p, query)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/messages/requests/{clientRequestId}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.PlatformMessageRequest(r.Context(), p, chi.URLParam(r, "clientRequestId"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/messages/{id}/recovery", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.PlatformMessageOriginal(r.Context(), p, chi.URLParam(r, "id"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Get("/messages/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.PlatformManagedMessage(r.Context(), p, chi.URLParam(r, "id"))
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/messages/read", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			IDs []string `json:"ids"`
		}
		if !messageDecode(w, r, &in, "ids") {
			return
		}
		p, _ := Principal(r)
		n, e := s.Store.MarkPlatformMessagesRead(r.Context(), p, in.IDs)
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, domain.Row{"unread": n})
	})
	r.Post("/messages", func(w http.ResponseWriter, r *http.Request) {
		var in data.PlatformMessageInput
		if !messageDecode(w, r, &in, "kind", "title", "summary", "body") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.CreatePlatformMessage(r.Context(), p, in, time.Now().UTC())
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 201, out)
	})
	r.Patch("/messages/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in data.PlatformMessagePatch
		if !messageDecode(w, r, &in, "expectedRevision", "kind", "title", "summary", "body") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.PatchPlatformMessage(r.Context(), p, chi.URLParam(r, "id"), in, time.Now().UTC())
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/messages/{id}/publish", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ExpectedRevision int64 `json:"expectedRevision"`
		}
		if !messageDecode(w, r, &in, "expectedRevision") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.PublishPlatformMessage(r.Context(), p, chi.URLParam(r, "id"), in.ExpectedRevision, time.Now().UTC())
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/messages/{id}/archive", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ExpectedRevision int64 `json:"expectedRevision"`
		}
		if !messageDecode(w, r, &in, "expectedRevision") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.ArchivePlatformMessage(r.Context(), p, chi.URLParam(r, "id"), in.ExpectedRevision, time.Now().UTC())
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
}
