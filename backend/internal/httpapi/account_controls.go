package httpapi

import (
	"encoding/json"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) redeemCode(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var in struct {
		Code string `json:"code"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil {
		fail(w, r, domain.E("invalid_argument", "兑换码无效"))
		return
	}
	result, err := s.Store.RedeemCode(r.Context(), p, in.Code)
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) savePlanIntent(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var in struct {
		Tier  string `json:"tier"`
		Cycle string `json:"cycle"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil {
		fail(w, r, domain.E("invalid_argument", "预约内容无效"))
		return
	}
	result, err := s.Store.SavePlanIntent(r.Context(), p, in.Tier, in.Cycle)
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) clearPlanIntent(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	if err := s.Store.ClearPlanIntent(r.Context(), p); err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, map[string]bool{"ok": true})
}

func (s *Server) accountPreferences(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	prefs, err := s.Store.AccountPreferences(r.Context(), p)
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, prefs)
}

func (s *Server) saveAccountPreferences(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var in data.AccountPreferences
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in) != nil {
		fail(w, r, domain.E("invalid_argument", "偏好内容无效"))
		return
	}
	prefs, err := s.Store.SaveAccountPreferences(r.Context(), p, in)
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, prefs)
}
