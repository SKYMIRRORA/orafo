package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) registerPersonalAgent(r chi.Router) {
	r.Get("/personal-agent", s.personalAgent)
	r.Put("/personal-agent", s.savePersonalAgent)
	r.Get("/personal-agent/profile", s.personalProfile)
	r.Patch("/personal-agent/profile", s.patchPersonalProfile)
	r.Get("/personal-agent/memories", s.personalMemories)
	r.Post("/personal-agent/memories", s.createPersonalMemory)
	r.Patch("/personal-agent/memories/{id}", s.patchPersonalMemory)
	r.Delete("/personal-agent/memories/{id}", s.deletePersonalMemory)
	r.Get("/personal-agent/commands/{messageId}", s.personalAgentCommand)
	r.Get("/personal-agent/preferences", s.personalAgentPreferences)
	r.Put("/personal-agent/preferences", s.savePersonalAgentPreferences)
}

func (s *Server) personalAgent(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	state, e := s.Store.PersonalAgent(r.Context(), ss.Principal)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, state)
}

func (s *Server) savePersonalAgent(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	if ss.Principal.TokenScope == "read" {
		fail(w, r, domain.E("forbidden", "只读凭据不能修改个人智能体"))
		return
	}
	var in data.PersonalAgentState
	r.Body = http.MaxBytesReader(w, r.Body, data.PersonalAgentMaxBytes)
	raw, e := io.ReadAll(r.Body)
	if e != nil || !utf8.Valid(raw) {
		fail(w, r, domain.E("invalid_argument", "个人智能体资料需为不超过 128 KiB 的有效 JSON"))
		return
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(&in); e != nil {
		fail(w, r, domain.E("invalid_argument", "个人智能体资料需为不超过 128 KiB 的有效 JSON"))
		return
	}
	if e := d.Decode(&struct{}{}); e != io.EOF {
		fail(w, r, domain.E("invalid_argument", "请求只能包含一个 JSON 对象"))
		return
	}
	state, e := s.Store.SavePersonalAgent(r.Context(), ss.Principal, in)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, state)
}
