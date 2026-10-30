package httpapi

import (
	"encoding/json"
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/domain"
)

func managementClientRequestIDs(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var id string
	if string(raw) == "null" || json.Unmarshal(raw, &id) != nil || id == "" {
		return nil, domain.E("invalid_argument", "clientRequestId 必须为 UUID")
	}
	return []string{id}, nil
}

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
func (s *Server) member(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.Member(r.Context(), p, chi.URLParam(r, "memberID"))
	if e != nil {
		fail(w, r, e)
		return
	}
	respond(w, 200, v)
}
func (s *Server) invitation(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	v, e := s.Store.Invitation(r.Context(), p, chi.URLParam(r, "invitationID"))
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
		Role            string          `json:"role"`
		ExpiresInHours  int             `json:"expiresInHours"`
		ClientRequestID json.RawMessage `json:"clientRequestId"`
	}
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	ids, e := managementClientRequestIDs(b.ClientRequestID)
	if e != nil {
		fail(w, r, e)
		return
	}
	v, e := s.Store.CreateInvitation(r.Context(), p, b.Role, b.ExpiresInHours, ids...)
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
		Token       string          `json:"token"`
		Name        string          `json:"name"`
		Password    string          `json:"password"`
		AccountMode json.RawMessage `json:"accountMode"`
	}
	if e := decode(w, r, &b); e != nil {
		fail(w, r, e)
		return
	}
	mode := ""
	if len(b.AccountMode) != 0 {
		if json.Unmarshal(b.AccountMode, &mode) != nil || (mode != "existing" && mode != "new") {
			fail(w, r, domain.E("invalid_argument", "accountMode 必须为 existing 或 new"))
			return
		}
	}
	if !s.claimPasswordNetwork(w, r) {
		return
	}
	ss, e := s.Store.AcceptInvitationWithMode(r.Context(), b.Token, b.Name, b.Password, mode)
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
	current, ok := requireSession(w, r)
	if !ok {
		return
	}
	ss, e := s.Store.SwitchWorkspace(r.Context(), current.Principal, chi.URLParam(r, "workspaceID"), current.Token)
	if e != nil {
		fail(w, r, e)
		return
	}
	s.setCookie(w, r, ss.Token)
	respond(w, 200, s.projectSession(ss, false))
}
