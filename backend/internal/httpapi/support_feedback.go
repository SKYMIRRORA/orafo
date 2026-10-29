package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func supportFeedbackDecode(w http.ResponseWriter, r *http.Request, out *data.SupportFeedbackInput) error {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<10)
	raw, err := io.ReadAll(r.Body)
	if err != nil || !utf8.Valid(raw) {
		return domain.E("invalid_argument", "反馈须为不超过32 KiB的有效JSON")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return domain.E("invalid_argument", "反馈请求须为JSON对象")
	}
	for _, key := range []string{"requestId", "category", "title", "body"} {
		if _, ok := fields[key]; !ok {
			return domain.E("invalid_argument", "反馈缺少必要字段")
		}
	}
	for _, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return domain.E("invalid_argument", "反馈字段不能为null")
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(out) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		return domain.E("invalid_argument", "反馈包含未知或无效字段")
	}
	return nil
}

func supportContactEmail(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 254 || strings.ContainsAny(value, "\r\n") {
		return ""
	}
	address, err := mail.ParseAddress(value)
	if err != nil || address.Address != value {
		return ""
	}
	return value
}

func (s *Server) registerSupportFeedback(r chi.Router) {
	r.Get("/support/contact", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, domain.Row{"email": supportContactEmail(os.Getenv("ORAFO_SUPPORT_EMAIL")), "businessEmail": supportContactEmail(os.Getenv("ORAFO_BUSINESS_EMAIL"))})
	})
	list := func(manage bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			p, _ := Principal(r)
			cursor, err := data.ParseSupportFeedbackCursor(r.URL.Query().Get("before"))
			if err != nil {
				fail(w, r, err)
				return
			}
			out, err := s.Store.ListSupportFeedback(r.Context(), p, manage, cursor)
			if err != nil {
				fail(w, r, err)
				return
			}
			w.Header().Set("Cache-Control", "private, no-store")
			respond(w, 200, out)
		}
	}
	r.Get("/support/feedback", list(false))
	r.Get("/support/feedback/manage", list(true))
	r.Get("/support/feedback/requests/{requestId}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, err := s.Store.RecoverSupportFeedback(r.Context(), p, chi.URLParam(r, "requestId"))
		if err != nil {
			fail(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, domain.Row{"item": out})
	})
	r.Post("/support/feedback", func(w http.ResponseWriter, r *http.Request) {
		var in data.SupportFeedbackInput
		if err := supportFeedbackDecode(w, r, &in); err != nil {
			fail(w, r, err)
			return
		}
		p, _ := Principal(r)
		out, created, err := s.Store.CreateSupportFeedback(r.Context(), p, in, time.Now().UTC())
		if err != nil {
			fail(w, r, err)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		respond(w, status, domain.Row{"item": out})
	})
}
