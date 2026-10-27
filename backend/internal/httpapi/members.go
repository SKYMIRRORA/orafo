package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
)

func (s *Server) members(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.Members(r.Context(), p)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"items": v})
}
func (s *Server) updateMember(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var b domain.Row
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	v, e := s.Store.UpdateMember(r.Context(), p, chi.URLParam(r, "memberID"), b)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) invitations(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.Invitations(r.Context(), p)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"items": v})
}
func (s *Server) createInvitation(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var b struct {
		Role           string `json:"role"`
		ExpiresInHours int    `json:"expiresInHours"`
	}
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	v, e := s.Store.CreateInvitation(r.Context(), p, b.Role, b.ExpiresInHours)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 201, v)
}
func (s *Server) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.RevokeInvitation(r.Context(), p, chi.URLParam(r, "invitationID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) inspectInvitation(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	v, e := s.Store.InspectInvitation(r.Context(), r.URL.Query().Get("token"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Token    string `json:"token"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	ss, e := s.Store.AcceptInvitation(r.Context(), b.Token, b.Name, b.Password)
	if e != nil {
		fail(w, r, e)
		return
	}
	s.setCookie(w, r, ss.Token)
	w.Header().Set("Cache-Control", "no-store")
	respond(w, 201, s.projectSession(ss, false))
}
func (s *Server) workspaceAudit(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.WorkspaceAudit(r.Context(), p)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"items": v})
}
func (s *Server) workspaces(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.Workspaces(r.Context(), p)
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, domain.Row{"workspaces": v})
}
func (s *Server) switchWorkspace(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	ss, e := s.Store.SwitchWorkspace(r.Context(), p, chi.URLParam(r, "workspaceID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	s.setCookie(w, r, ss.Token)
	respond(w, 200, s.projectSession(ss, false))
}
