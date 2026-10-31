package httpapi

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
	"time"
)

func (s *Server) registerCouncil(r chi.Router) {
	r.Get("/council", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.CouncilOverview(r.Context(), p)
		if e != nil {
			fail(w, r, e)
			return
		}
		out.Capabilities.AISupported = s.CouncilGenerate != nil && s.CouncilAIAvailable != nil && s.CouncilAIAvailable()
		out.Capabilities.SchedulerSupported = s.CouncilSchedulerSupported
		out.Capabilities.ObservationToolsSupported = s.CouncilObservationAvailable != nil && s.CouncilObservationAvailable()
		out.Capabilities.AutomaticFixes = s.CouncilExecutionAvailable != nil && s.CouncilExecutionAvailable(p)
		out.ObservationLimits = data.CouncilV2Limits()
		out.Tools = harness.CouncilToolsCatalog(s.CouncilSourceCatalog != nil)
		if !out.Capabilities.ObservationToolsSupported {
			for i := range out.Tools {
				out.Tools[i].Availability = "unavailable"
				out.Tools[i].Gaps = append(out.Tools[i].Gaps, "当前服务未接通v2观测Runtime")
			}
		}
		out.Sources = []data.CouncilExternalSource{}
		if s.CouncilSourceCatalog != nil {
			out.Sources = s.CouncilSourceCatalog()
		}
		for i := range out.Reports {
			s.decorateCouncilReport(&out.Reports[i], out.Config)
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Patch("/council/config", func(w http.ResponseWriter, r *http.Request) {
		var in data.CouncilConfigInput
		if !knowledgeDecode(w, r, &in, "enabled", "aiEnabled", "dailyHour", "timezone", "maxModelCalls", "maxOutputTokens", "expectedRevision") {
			return
		}
		if in.Enabled && !s.CouncilSchedulerSupported {
			fail(w, r, domain.E("dependency_unavailable", "当前服务尚未接通每日调度，设置未改变"))
			return
		}
		if in.AIEnabled && (s.CouncilGenerate == nil || s.CouncilAIAvailable == nil || !s.CouncilAIAvailable()) {
			fail(w, r, domain.E("dependency_unavailable", "当前服务尚未接通模型讨论，设置未改变"))
			return
		}
		if in.ObservationVersion >= 2 && in.AIEnabled && (s.CouncilObservationAvailable == nil || !s.CouncilObservationAvailable()) {
			fail(w, r, domain.E("dependency_unavailable", "v2观测工具尚未接通，设置未改变"))
			return
		}
		p, _ := Principal(r)
		if in.ExecutionEnabled && (s.CouncilExecutionAvailable == nil || !s.CouncilExecutionAvailable(p)) {
			fail(w, r, domain.E("dependency_unavailable", "固定源码执行器与检查尚未配置，设置未改变"))
			return
		}
		out, e := s.Store.UpdateCouncilConfig(r.Context(), p, in, time.Now())
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/council/signals", func(w http.ResponseWriter, r *http.Request) {
		var in data.CouncilSignalInput
		if !knowledgeDecode(w, r, &in, "id", "kind", "title", "body", "evidenceType", "sourceLabel", "observedAt") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.CreateCouncilSignal(r.Context(), p, in, time.Now())
		if e != nil {
			fail(w, r, e)
			return
		}
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 201, out)
	})
	r.Get("/council/reports/{id}", func(w http.ResponseWriter, r *http.Request) {
		p, _ := Principal(r)
		out, e := s.Store.CouncilReport(r.Context(), p, chi.URLParam(r, "id"))
		if e != nil {
			fail(w, r, e)
			return
		}
		if view, e := s.Store.CouncilOverview(r.Context(), p); e == nil {
			s.decorateCouncilReport(&out, view.Config)
		}
		sanitizeCouncilReport(&out)
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/council/reports", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ID   string `json:"id"`
			Mode string `json:"mode"`
		}
		if !knowledgeDecode(w, r, &in, "id", "mode") {
			return
		}
		if !domain.ValidID(in.ID) || (in.Mode != "rules" && in.Mode != "ai") {
			fail(w, r, domain.E("invalid_argument", "报告编号或模式无效"))
			return
		}
		p, _ := Principal(r)
		var out data.CouncilReport
		var e error
		if s.CouncilGenerate != nil {
			out, e = s.CouncilGenerate(r.Context(), p, in.ID, in.Mode)
		} else if in.Mode == "rules" {
			overview, err := s.Store.CouncilOverview(r.Context(), p)
			if err != nil {
				fail(w, r, err)
				return
			}
			day, _ := data.CouncilDay(overview.Config, time.Now())
			out, e = s.Store.GenerateCouncilRuleReportWithID(r.Context(), p, in.ID, day, time.Now())
		} else {
			e = domain.E("dependency_unavailable", "模型讨论尚未接通")
		}
		if e != nil {
			fail(w, r, e)
			return
		}
		sanitizeCouncilReport(&out)
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Patch("/council/reports/{id}/actions/{actionId}", func(w http.ResponseWriter, r *http.Request) {
		var in data.CouncilActionInput
		if !knowledgeDecode(w, r, &in, "status", "verification", "expectedRevision") {
			return
		}
		p, _ := Principal(r)
		out, e := s.Store.UpdateCouncilAction(r.Context(), p, chi.URLParam(r, "id"), chi.URLParam(r, "actionId"), in, time.Now())
		if e != nil {
			fail(w, r, e)
			return
		}
		sanitizeCouncilReport(&out)
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	r.Post("/council/reports/{id}/repair", func(w http.ResponseWriter, r *http.Request) {
		var in data.CouncilRepairInput
		if !knowledgeDecode(w, r, &in, "id", "expectedRevision") {
			return
		}
		if s.CouncilRepair == nil {
			fail(w, r, domain.E("dependency_unavailable", "独立综合修订尚未接通"))
			return
		}
		p, _ := Principal(r)
		out, e := s.CouncilRepair(r.Context(), p, chi.URLParam(r, "id"), in)
		if e != nil {
			fail(w, r, e)
			return
		}
		if view, e := s.Store.CouncilOverview(r.Context(), p); e == nil {
			s.decorateCouncilReport(&out, view.Config)
		}
		sanitizeCouncilReport(&out)
		w.Header().Set("Cache-Control", "private, no-store")
		respond(w, 200, out)
	})
	s.registerAdminTasks(r)
}

func (s *Server) decorateCouncilReport(report *data.CouncilReport, cfg data.CouncilConfig) {
	if report.ValidationErrors == nil {
		report.ValidationErrors = []data.CouncilValidationError{}
	}
	if s.CouncilRepairStatus != nil {
		status := s.CouncilRepairStatus(*report, cfg)
		report.RepairEligibility = &status
	}
	sanitizeCouncilReport(report)
}

// Keep frozen source and patch bytes in the private execution journal, not in
// HTTP receipts. Copy slices and pointed-to receipts so presentation cannot
// mutate the original report retained by the scheduler or persistence layer.
func sanitizeCouncilReport(report *data.CouncilReport) {
	copyActions := func(actions []data.CouncilAction) []data.CouncilAction {
		if actions == nil {
			return nil
		}
		out := append([]data.CouncilAction{}, actions...)
		for i := range out {
			if out[i].Execution != nil {
				receipt := publicCouncilExecution(*out[i].Execution)
				out[i].Execution = &receipt
			}
			if out[i].ExecutionAttempts != nil {
				out[i].ExecutionAttempts = append([]data.CouncilActionExecution{}, out[i].ExecutionAttempts...)
				for j := range out[i].ExecutionAttempts {
					out[i].ExecutionAttempts[j] = publicCouncilExecution(out[i].ExecutionAttempts[j])
				}
			}
		}
		return out
	}
	report.Actions = copyActions(report.Actions)
	if report.CarryoverActions != nil {
		report.CarryoverActions = append([]data.CouncilCarryoverAction{}, report.CarryoverActions...)
		for i := range report.CarryoverActions {
			report.CarryoverActions[i].Action = copyActions([]data.CouncilAction{report.CarryoverActions[i].Action})[0]
		}
	}
	if report.RepairReviews != nil {
		report.RepairReviews = append([]data.CouncilRepairReview{}, report.RepairReviews...)
		for i := range report.RepairReviews {
			report.RepairReviews[i].PreviousActions = copyActions(report.RepairReviews[i].PreviousActions)
		}
	}
}

func publicCouncilExecution(receipt data.CouncilActionExecution) data.CouncilActionExecution {
	receipt.Sources, receipt.PlanJSON = nil, nil
	receipt.SourceViews = nil
	receipt.RunIDs = append([]string{}, receipt.RunIDs...)
	receipt.ChangedFiles = append([]string{}, receipt.ChangedFiles...)
	receipt.Checks = append([]data.CouncilExecutionCheck{}, receipt.Checks...)
	return receipt
}
