package httpapi

import (
	"net/http"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) personalAgentPreferences(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	prefs, e := s.Store.PersonalAgentPreferences(r.Context(), ss.Principal)
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, prefs)
}

func (s *Server) savePersonalAgentPreferences(w http.ResponseWriter, r *http.Request) {
	ss, ok := requireSession(w, r)
	if !ok {
		return
	}
	if ss.Principal.TokenScope == "read" {
		fail(w, r, domain.E("forbidden", "只读凭据不能修改个人记忆偏好"))
		return
	}
	var in struct {
		ExpectedRevision *int64 `json:"expectedRevision"`
		Preferences      *struct {
			PersonalMemoryEnabled *bool `json:"personalMemoryEnabled"`
		} `json:"preferences"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	if decode(w, r, &in) != nil || in.ExpectedRevision == nil || in.Preferences == nil || in.Preferences.PersonalMemoryEnabled == nil {
		fail(w, r, domain.E("invalid_argument", "个人记忆偏好内容无效"))
		return
	}
	prefs, e := s.Store.SavePersonalAgentPreferences(r.Context(), ss.Principal, *in.ExpectedRevision, data.PersonalAgentPreferences{
		PersonalMemoryEnabled: *in.Preferences.PersonalMemoryEnabled,
	})
	if e != nil {
		fail(w, r, e)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond(w, http.StatusOK, prefs)
}
