package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
)

func (s *Server) redeemCode(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var in struct {
		Code string `json:"code"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if decode(w, r, &in) != nil {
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

func (s *Server) redemptionReceipt(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	result, err := s.Store.RedemptionReceipt(r.Context(), p, chi.URLParam(r, "codeDigest"))
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) savePlanIntent(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var in struct {
		ExpectedRevision *int64 `json:"expectedRevision"`
		Tier             string `json:"tier"`
		Cycle            string `json:"cycle"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if decode(w, r, &in) != nil || in.ExpectedRevision == nil {
		fail(w, r, domain.E("invalid_argument", "预约内容无效"))
		return
	}
	result, err := s.Store.SavePlanIntent(r.Context(), p, *in.ExpectedRevision, in.Tier, in.Cycle)
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, result)
}

func (s *Server) clearPlanIntent(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	var in struct {
		ExpectedRevision *int64 `json:"expectedRevision"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	if decode(w, r, &in) != nil || in.ExpectedRevision == nil {
		fail(w, r, domain.E("invalid_argument", "取消预约内容无效"))
		return
	}
	revision, err := s.Store.ClearPlanIntent(r.Context(), p, *in.ExpectedRevision)
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, domain.Row{"ok": true, "planIntent": nil, "planIntentRevision": revision})
}

func (s *Server) projectSettledCredits(w http.ResponseWriter, r *http.Request) {
	p, _ := Principal(r)
	projectID := chi.URLParam(r, "projectID")
	credits, err := s.Store.ProjectSettledCredits(r.Context(), p.WorkspaceID, projectID)
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, domain.Row{"projectId": projectID, "settledCredits": credits, "coverage": "runtime_attempt"})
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
	var in struct {
		ExpectedRevision *int64 `json:"expectedRevision"`
		Preferences      *struct {
			ComposerModels     *data.ComposerModelPreferences `json:"composerModels"`
			StarredSkillIds    *[]string                      `json:"starredSkillIds"`
			Appearance         string                         `json:"appearance"`
			WatermarkShow      bool                           `json:"watermarkShow"`
			WatermarkText      string                         `json:"watermarkText"`
			PluginIDs          []string                       `json:"pluginIds"`
			PluginsAllDisabled bool                           `json:"pluginsAllDisabled"`
			BudgetEnabled      bool                           `json:"budgetEnabled"`
			BudgetThreshold    int64                          `json:"budgetThreshold"`
			Generation         string                         `json:"generation"`
		} `json:"preferences"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if decode(w, r, &in) != nil || in.ExpectedRevision == nil || in.Preferences == nil {
		fail(w, r, domain.E("invalid_argument", "偏好内容无效"))
		return
	}
	v := in.Preferences
	prefs, err := s.Store.SaveAccountPreferences(r.Context(), p, *in.ExpectedRevision, data.AccountPreferences{ComposerModels: v.ComposerModels, StarredSkillIds: v.StarredSkillIds, Appearance: v.Appearance, WatermarkShow: v.WatermarkShow, WatermarkText: v.WatermarkText, PluginIDs: v.PluginIDs, PluginsAllDisabled: v.PluginsAllDisabled, BudgetEnabled: v.BudgetEnabled, BudgetThreshold: v.BudgetThreshold, Generation: v.Generation})
	if err != nil {
		fail(w, r, err)
		return
	}
	respond(w, 200, prefs)
}
