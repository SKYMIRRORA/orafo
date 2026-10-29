package harness

import (
	"context"
	"errors"
	"log/slog"
	"unicode/utf8"

	"orafo/internal/domain"
	"orafo/internal/gateway"
	"orafo/internal/pricelist"
)

type ProviderMeter interface {
	AdmitProvider(ctx context.Context, workspace, action, slot string) error
	EndProvider(ctx context.Context, workspace, action, slot string) error
	ReserveProvider(ctx context.Context, workspace, operationID string, quote pricelist.Quote) error
	FinishProvider(ctx context.Context, workspace, operationID, outcome string, actual int64) error
}

func (a *Activities) gateProvider(ctx context.Context, run Run, operation string, req gateway.Request) error {
	if a.Meter == nil {
		if run.Decision != nil {
			return &RuntimeError{"DECISION_METER_REQUIRED", "决策派发必须使用工作区账本。"}
		}
		if run.ImageBatch != nil {
			return imageBatchUnavailable()
		}
		return nil
	}
	if !domain.ValidID(run.Scope.WorkspaceID) {
		return &RuntimeError{Code: "PRICE_UNAVAILABLE", Message: "这次生成没有工作区账本，不会发给供应商"}
	}
	quote, err := QuoteProvider(a.Gateway, req)
	if err != nil {
		return meterFailure(err)
	}
	if run.Decision != nil {
		if run.DecisionQuote == nil || quote != decisionPricelistQuote(*run.DecisionQuote) {
			return &RuntimeError{"DECISION_QUOTE_CONFLICT", "原决策报价不一致，未新冻结积分。"}
		}
	}
	if run.ImageBatch != nil {
		if quote != run.ImageBatch.Quote {
			return imageBatchError("IMAGE_BATCH_QUOTE_CONFLICT", "原批次图片报价已变化，未新冻结积分")
		}
		if err = a.Repo.checkImageBatchReservation(ctx, run, operation); err != nil {
			return err
		}
		// This exact original operation already owns a batch capacity slot/hit.
		// Credit reservation retains its original per-child worker timing.
		return meterFailure(a.Meter.ReserveProvider(ctx, run.Scope.WorkspaceID, operation, quote))
	}
	if err = a.Meter.AdmitProvider(ctx, run.Scope.WorkspaceID, "generation", operation); err != nil {
		return meterFailure(err)
	}
	if err = a.Meter.ReserveProvider(ctx, run.Scope.WorkspaceID, operation, quote); err != nil {
		if endErr := a.Meter.EndProvider(ctx, run.Scope.WorkspaceID, "generation", operation); endErr != nil {
			// The reservation failed AND its rollback failed: the admitted slot
			// may stay occupied. Surface both facts instead of dropping one.
			slog.Error("provider slot rollback failed after reserve error", "workspace", run.Scope.WorkspaceID, "operation", operation, "reserve_error", err, "rollback_error", endErr)
		}
		return meterFailure(err)
	}
	return nil
}

func (a *Activities) finishMeter(ctx context.Context, run Run, req gateway.Request, result gateway.Result, err error) {
	if a.Meter == nil || !domain.ValidID(run.Scope.WorkspaceID) || req.OperationID == "" {
		return
	}
	outcome := "held"
	actual := int64(0)
	if err != nil {
		certainty := "unknown_outcome"
		var ge *gateway.Error
		if errors.As(err, &ge) && ge.Certainty != "" {
			certainty = ge.Certainty
		}
		if certainty == "confirmed_failed" || certainty == "not_dispatched" {
			outcome = "released"
		}
	} else {
		outcome = "settled"
		if run.Decision != nil && run.DecisionQuote != nil {
			actual = run.DecisionQuote.Credits
			if result.UsageCertainty == "reported" && result.InputTokens >= 0 && result.InputTokens <= run.DecisionQuote.InputTokenBound {
				actual = (int64(result.InputTokens)*run.DecisionQuote.InputCreditsPerMillion + 999999) / 1000000
			}
		} else if run.ImageBatch != nil {
			actual = run.ImageBatch.Quote.Credits
		} else if run.AgentMedia != nil {
			// Retrieval settles the originally approved media price even when
			// a later deployment changes provider configuration or the price list.
			actual = run.AgentMedia.Quote.Credits
		} else {
			quote, quoteErr := QuoteProvider(a.Gateway, req)
			actual = quote.Credits
			if quoteErr == nil && req.Modality == "text" && result.UsageCertainty == "reported" {
				again, againErr := pricelist.QuoteCall(pricelist.Call{Modality: "text", Model: quote.Model, InputTokens: result.InputTokens, OutputTokens: result.OutputTokens})
				if againErr == nil && again.Credits < actual {
					actual = again.Credits
				}
			}
		}
	}
	if finishErr := a.Meter.FinishProvider(ctx, run.Scope.WorkspaceID, req.OperationID, outcome, actual); finishErr != nil {
		// A failed finish can leave the hold dangling while the run already
		// carries its terminal state. Log with full context and record a run
		// event so the drift is visible in the run's own history, not only in
		// process logs. The run's settlement semantics do not change.
		slog.Error("provider credit finish failed", "workspace", run.Scope.WorkspaceID, "run", run.ID, "operation", req.OperationID, "outcome", outcome, "credits", actual, "error", finishErr)
		a.recordMeterEvent(ctx, run.ID, "meter.finish_failed", map[string]any{"operation": req.OperationID, "outcome": outcome, "credits": actual, "error": finishErr.Error()})
		if run.ImageBatch != nil {
			return
		}
	}
	if run.ImageBatch != nil && outcome == "held" {
		return
	}
	if endErr := a.Meter.EndProvider(ctx, run.Scope.WorkspaceID, "generation", req.OperationID); endErr != nil {
		slog.Error("provider slot release failed", "workspace", run.Scope.WorkspaceID, "run", run.ID, "operation", req.OperationID, "error", endErr)
		a.recordMeterEvent(ctx, run.ID, "meter.end_failed", map[string]any{"operation": req.OperationID, "error": endErr.Error()})
	}
}

// recordMeterEvent appends one observability event in a short isolated
// transaction. It never changes settlement or the run's terminal state, and a
// failed write only logs; billing failure handling must not depend on it.
func (a *Activities) recordMeterEvent(ctx context.Context, runID, kind string, payload any) {
	tx, e := a.Repo.Pool.Begin(ctx)
	if e != nil {
		slog.Error("meter event transaction failed", "run", runID, "kind", kind, "error", e)
		return
	}
	defer tx.Rollback(ctx)
	if e = appendEvent(ctx, tx, runID, kind, payload); e != nil {
		slog.Error("meter event append failed", "run", runID, "kind", kind, "error", e)
		return
	}
	if e = tx.Commit(ctx); e != nil {
		slog.Error("meter event commit failed", "run", runID, "kind", kind, "error", e)
	}
}

func gateDenied(err error) error {
	code, message := "GENERATION_NOT_ADMITTED", err.Error()
	var re *RuntimeError
	if errors.As(err, &re) {
		if re.Code != "" {
			code = re.Code
		}
		if re.Message != "" {
			message = re.Message
		}
	}
	return &gateway.Error{Code: code, Message: message, Certainty: "not_dispatched"}
}

func meterFailure(err error) error {
	var de *domain.Error
	if errors.As(err, &de) {
		return &RuntimeError{Code: de.Code, Message: de.Message}
	}
	return err
}

func QuoteProvider(g *gateway.Gateway, req gateway.Request) (pricelist.Quote, error) {
	if g == nil {
		return pricelist.Quote{}, domain.E("price_unavailable", "生成通道还没有配置，不会发给供应商")
	}
	call := pricelist.Call{Modality: req.Modality}
	switch req.Modality {
	case "decision":
		if req.Decision == nil {
			return pricelist.Quote{}, decisionInvalid()
		}
		q, err := g.DecisionQuote(*req.Decision)
		if err != nil {
			return pricelist.Quote{}, err
		}
		if req.Decision.ConfigurationID != q.ConfigurationID || req.Decision.QuoteCredits != q.Credits {
			return pricelist.Quote{}, &RuntimeError{"DECISION_QUOTE_CONFLICT", "原决策报价不一致。"}
		}
		return decisionPricelistQuote(q), nil
	case "text":
		call.Model = g.Text.Model
		for _, message := range req.Messages {
			call.InputTokens += utf8.RuneCountInString(message.Content) * 2
			// Low-detail visual input is bounded and reserved explicitly; image
			// descriptors and base64 size are not a token measurement. Actual
			// reported usage may settle below this conservative estimate.
			call.InputTokens += len(message.Images) * gateway.VisionImageTokenEstimate
		}
		call.OutputTokens = req.MaxOutputTokens
		if call.OutputTokens < 1 {
			call.OutputTokens = 1
		}
	case "image":
		call.Images = 1
		if req.ImageProvider != "" {
			route, ok := g.OpenImageProvider(req.ImageProvider)
			if !ok {
				return pricelist.Quote{}, domain.E("price_unavailable", "这个图像模型还没有配置，不会发给供应商")
			}
			call.Model = route.Model
			call.Width, call.Height = sizePair(req.Size)
			if req.ImageReferences != nil {
				call.InputImages = len(req.ImageReferences.Images)
			}
			break
		}
		if req.ImageEdit != nil {
			call.Model = g.ImageEditModel
			call.Width = req.ImageEdit.Width
			call.Height = req.ImageEdit.Height
			call.InputImages = 1
		} else if req.ImageReferencePlan != nil || req.ImageReferences != nil {
			call.Model = g.ImageEditModel
			if req.ImageReferences != nil {
				call.InputImages = len(req.ImageReferences.Images)
			}
			call.Width, call.Height = sizePair(req.Size)
		} else {
			call.Model = g.Image.Model
			if req.Count > 0 {
				call.Images = req.Count
			}
		}
	case "speech":
		call.Model = g.Speech.Model
		if req.Speech != nil {
			if req.Speech.Model != "" {
				call.Model = req.Speech.Model
			}
			call.Characters = utf8.RuneCountInString(req.Speech.Text)
		}
	case "video":
		call.Model = g.Video.Model
		if req.Video != nil {
			model, modelErr := g.SelectedVideoModel(req)
			if modelErr != nil {
				return pricelist.Quote{}, domain.E("invalid_argument", "这个视频模型不在当前通道上。")
			}
			call.Model = model
			call.DurationSeconds = req.Video.DurationSeconds
			call.Resolution = req.Video.Resolution
		}
		if req.Reference != nil {
			call.InputImages = 1
		}
	default:
		return pricelist.Quote{}, domain.E("price_unavailable", "这个模型还没有公开单价，这次不会发给供应商")
	}
	return pricelist.QuoteCall(call)
}

func sizePair(size string) (int, int) {
	w, h := 0, 0
	sep := -1
	for i := 0; i < len(size); i++ {
		if size[i] == 'x' {
			sep = i
			break
		}
	}
	if sep <= 0 || sep == len(size)-1 {
		return 0, 0
	}
	for _, c := range size[:sep] {
		if c < '0' || c > '9' {
			return 0, 0
		}
		w = w*10 + int(c-'0')
	}
	for _, c := range size[sep+1:] {
		if c < '0' || c > '9' {
			return 0, 0
		}
		h = h*10 + int(c-'0')
	}
	return w, h
}
