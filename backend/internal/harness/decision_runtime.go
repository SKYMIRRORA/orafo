package harness

import (
	"context"
	"net/http"
	"reflect"
	"strings"

	"github.com/go-chi/chi/v5"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

func decisionInvalid() error {
	return &RuntimeError{"DECISION_INPUT_INVALID", "决策任务必须固定原身份、单步、原报价和结构化输入；不能混入其他创作或自动编排。"}
}

func validateDecisionCreate(in CreateRunRequest) error {
	if in.Decision == nil {
		if in.Modality == "decision" {
			return decisionInvalid()
		}
		return nil
	}
	if in.Modality != "decision" || in.Mode != "delegate" || !domain.ValidID(in.ID) || !domain.ValidID(in.SessionID) || in.Budget.MaxSteps != 1 || in.Budget.MaxImages != 0 || in.Budget.MaxAudio != 0 || in.Budget.MaxVideos != 0 || in.SkillRef != "" || in.Size != "" || in.Text != nil || in.Speech != nil || in.Video != nil || in.ImageEdit != nil || in.AgentMedia != nil || in.ScriptSetter != nil || in.ContextPolicy != nil || in.MethodSelection != nil || in.PromptSelection != nil || in.PromptPreviewID != "" || in.NodeConversation != nil || in.CanvasAgent != nil || in.CanvasGeneration != nil || in.SpeechSegment != nil || in.ReferenceInputs != nil || in.ReferenceAssetIDs != nil || in.ReferenceFence != nil || in.ImageCapabilityID != "" || in.ImageProvider != "" || in.ExpectedBriefDigest != "" || in.ExpectedReferenceModel != "" || !reflect.DeepEqual(in.Prompt, PromptDefinition{}) || !domain.ValidSHA256(in.Decision.ConfigurationID) || in.Decision.QuoteCredits < 1 || strings.Contains(in.Goal, "[[") {
		return decisionInvalid()
	}
	return nil
}

func validateDecisionRun(run Run) error {
	if run.Decision == nil {
		if run.Modality == "decision" || run.DecisionQuote != nil {
			return decisionInvalid()
		}
		return nil
	}
	if run.Modality != "decision" || run.Mode != "delegate" || run.Budget.MaxSteps != 1 || run.Budget.MaxImages != 0 || run.Budget.MaxAudio != 0 || run.Budget.MaxVideos != 0 || run.DecisionQuote == nil || run.Decision.ConfigurationID != run.DecisionQuote.ConfigurationID || run.Decision.QuoteCredits != run.DecisionQuote.Credits || run.DecisionQuote.Credits < 1 || run.DecisionQuote.Model == "" || run.DecisionQuote.Version == "" || len(run.Scope.AllowedTools) != 0 || !run.Scope.AllowGeneration || run.Text != nil || run.Speech != nil || run.Video != nil || run.ImageEdit != nil || run.SkillRef != "" || run.Method != nil || run.ContextPolicy != nil || run.FrozenPrompt != nil || run.CanvasAgent != nil || run.PersonalAgent != nil || run.AgentMedia != nil || run.ScriptSetter != nil || run.ProductionDomain != nil || run.CouncilReportID != "" {
		return decisionInvalid()
	}
	return nil
}

func validateDecisionAttempt(current, supplied Run, a Attempt) error {
	if current.Decision == nil && supplied.Decision == nil && a.Request.Decision == nil {
		return nil
	}
	if validateDecisionRun(current) != nil || !reflect.DeepEqual(current.Decision, supplied.Decision) || !reflect.DeepEqual(current.DecisionQuote, supplied.DecisionQuote) || !reflect.DeepEqual(current.Scope, supplied.Scope) || current.Goal != supplied.Goal || current.Budget != supplied.Budget || a.Step != 1 || a.OperationID != current.ID+"-step-0001" || a.Request.OperationID != a.OperationID || a.RunID != current.ID || a.Request.Modality != "decision" || a.Request.Count != 1 || !reflect.DeepEqual(a.Request.Decision, current.Decision) || len(a.Request.Messages) != 0 || len(a.Request.Tools) != 0 || a.Request.Text != nil || a.Request.Speech != nil || a.Request.Video != nil || a.Request.ImageEdit != nil {
		return decisionInvalid()
	}
	return nil
}

func (a *Activities) guardDecisionDispatch(ctx context.Context, run Run, attempt Attempt) error {
	if a.Meter == nil {
		return &RuntimeError{"DECISION_METER_REQUIRED", "决策派发必须使用工作区账本，不使用无账本运行。"}
	}
	current, err := a.Repo.Get(ctx, run.ID)
	if err != nil {
		return err
	}
	if current.Control != "" || current.State != Running || current.PlanRevision != run.PlanRevision {
		return &RuntimeError{"CONTROL_PENDING", "原决策任务已暂停、取消或换版。"}
	}
	if err = validateDecisionAttempt(current, run, attempt); err != nil {
		return err
	}
	if err = a.guard(ctx, current); err != nil {
		return err
	}
	if err = a.checkModelAdmission(ctx, attempt.Request); err != nil {
		return err
	}
	return a.Gateway.Validate(attempt.Request)
}

func decisionPricelistQuote(q gateway.DecisionRuntimeQuote) pricelist.Quote {
	return pricelist.Quote{Version: q.Version, SKU: "decision.systemone", Model: q.Model, Credits: q.Credits}
}

func (s *Service) systemOneRoutes(r chi.Router) {
	r.Post("/decision-quotes", func(w http.ResponseWriter, req *http.Request) {
		var in struct {
			ProjectID string                       `json:"projectId"`
			BranchID  string                       `json:"branchId"`
			Input     gateway.DecisionRuntimeInput `json:"input"`
		}
		if err := decodeJSON(w, req, &in); err != nil {
			writeError(w, err)
			return
		}
		workspace, _, err := s.access(req, in.ProjectID)
		if err != nil {
			writeError(w, err)
			return
		}
		if _, err = s.Repo.ResolveBranch(req.Context(), workspace, in.ProjectID, in.BranchID); err != nil {
			writeError(w, err)
			return
		}
		rows, err := (&data.Store{Pool: s.Repo.Pool}).ModelMetadata(req.Context())
		if err != nil {
			writeError(w, err)
			return
		}
		q, err := s.Gateway.WithModelMetadata(rows).DecisionQuote(in.Input)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, q)
	})
}
