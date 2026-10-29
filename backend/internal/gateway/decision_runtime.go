package gateway

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
)

// DecisionRuntimeInput is the explicit, immutable input of one standalone Run.
// A configured SDK never adds a request to an existing agent or Council Run.
type DecisionRuntimeInput struct {
	State           json.RawMessage             `json:"state"`
	Questions       map[string]DecisionQuestion `json:"questions"`
	ConfigurationID string                      `json:"configurationId"`
	QuoteCredits    int64                       `json:"quoteCredits"`
}

type DecisionRuntimeQuote struct {
	InputCreditsPerMillion int64  `json:"inputCreditsPerMillion"`
	ConfigurationID        string `json:"configurationId"`
	Version                string `json:"version"`
	Model                  string `json:"model"`
	Credits                int64  `json:"credits"`
	InputTokenBound        int    `json:"inputTokenBound"`
}

func configureDecisionPrice(g *Gateway) {
	g.DecisionPriceVersion = strings.TrimSpace(os.Getenv("ORAFO_DECISION_PRICE_VERSION"))
	g.DecisionInputCreditsPerMillion, _ = strconv.ParseInt(strings.TrimSpace(os.Getenv("ORAFO_DECISION_INPUT_CREDITS_PER_MILLION")), 10, 64)
}

// DecisionQuote never contacts a provider or reserves credit. A deployment must
// publish an explicit, positive tariff; preview/free claims are not a tariff.
func (g *Gateway) DecisionQuote(in DecisionRuntimeInput) (DecisionRuntimeQuote, error) {
	if !g.DecisionAvailable() {
		return DecisionRuntimeQuote{}, &Error{"PROVIDER_NOT_CONFIGURED", "决策通道未配置或未明确启用。", "not_dispatched", false}
	}
	if len(g.DecisionPriceVersion) == 0 || len(g.DecisionPriceVersion) > 128 || g.DecisionInputCreditsPerMillion < 1 || g.DecisionInputCreditsPerMillion > 1_000_000_000 {
		return DecisionRuntimeQuote{}, &Error{"PRICE_UNAVAILABLE", "决策模型尚无明确的版本化价格，本次不派发。", "not_dispatched", false}
	}
	if len(in.State) == 0 || !json.Valid(in.State) {
		return DecisionRuntimeQuote{}, &Error{"DECISION_INPUT_INVALID", "必须提供完整 JSON state。", "not_dispatched", false}
	}
	if err := validateDecisionRequest(DecisionRequest{State: in.State, Questions: in.Questions}); err != nil {
		return DecisionRuntimeQuote{}, err
	}
	if err := g.CheckNamedModelAdmission("decision.systemone", g.Decision.Model); err != nil {
		return DecisionRuntimeQuote{}, err
	}
	body, err := json.Marshal(struct {
		Model     string                      `json:"model"`
		State     json.RawMessage             `json:"state"`
		Questions map[string]DecisionQuestion `json:"questions"`
	}{g.Decision.Model, in.State, in.Questions})
	if err != nil || len(body) > 64000 {
		return DecisionRuntimeQuote{}, &Error{"DECISION_INPUT_INVALID", "决策输入不可编码或超过64000字节。", "not_dispatched", false}
	}
	// Twice the complete UTF-8 wire size is a conservative reservation, not a
	// claim about provider usage. Settlement uses the original frozen quote.
	bound := len(body) * 2
	keyHash := sha256.Sum256([]byte(g.Decision.APIKey))
	config, _ := json.Marshal([]any{g.Decision.Endpoint, g.Decision.Model, g.DecisionProvider, hex.EncodeToString(keyHash[:]), g.Decision.AllowHTTP, g.DecisionPriceVersion, g.DecisionInputCreditsPerMillion})
	h := sha256.Sum256(config)
	credits := (int64(bound)*g.DecisionInputCreditsPerMillion + 999999) / 1000000
	return DecisionRuntimeQuote{ConfigurationID: hex.EncodeToString(h[:]), Version: g.DecisionPriceVersion, Model: g.Decision.Model, Credits: credits, InputTokenBound: bound, InputCreditsPerMillion: g.DecisionInputCreditsPerMillion}, nil
}

func (g *Gateway) validateDecisionRuntime(r Request) error {
	if r.Decision == nil || r.OperationID == "" || r.Count != 1 || len(r.Messages) != 0 || len(r.Tools) != 0 || r.Text != nil || r.Speech != nil || r.Video != nil || r.ImageEdit != nil || r.Reference != nil || r.ImageReferences != nil || r.ImageReferencePlan != nil || r.ImageProvider != "" || len(r.ReferenceAssetIDs) != 0 || r.Size != "" {
		return &Error{"DECISION_INPUT_INVALID", "决策运行仅接受一份明确的结构化问题，不混用文字、媒体或工具派发。", "not_dispatched", false}
	}
	q, err := g.DecisionQuote(*r.Decision)
	if err != nil {
		return err
	}
	if r.Decision.ConfigurationID != q.ConfigurationID || r.Decision.QuoteCredits != q.Credits {
		return &Error{"DECISION_QUOTE_CONFLICT", "决策通道或报价已变化，请核对原报价，不自动换模型。", "not_dispatched", false}
	}
	return nil
}

func (g *Gateway) generateDecisionRuntime(ctx context.Context, r Request) (Result, error) {
	// Freeze the exact channel selected by the already reviewed configuration.
	// Reloads do not change this in-flight request's endpoint/model/key.
	selected := *g
	if err := selected.validateDecisionRuntime(r); err != nil {
		return Result{}, err
	}
	q, err := selected.DecisionQuote(*r.Decision)
	if err != nil {
		return Result{}, err
	}
	answer, err := selected.SystemOne(ctx, DecisionRequest{OperationID: r.OperationID, State: r.Decision.State, Questions: r.Decision.Questions})
	out := Result{Execution: &ExecutionSummary{SchemaVersion: 1, OperationID: r.OperationID, Modality: "decision", ProviderModel: q.Model, ProviderAdapter: "systemone", DispatchState: "attempted"}, ProviderRequestID: answer.RequestID, InputTokens: answer.InputTokens, UsageCertainty: "unreported", Outcome: "unknown_outcome"}
	if err != nil {
		var failure *Error
		if errors.As(err, &failure) && failure.Code == "PROVIDER_RESPONSE_INVALID" {
			// An unusable acknowledged body does not establish that the provider
			// did no work or charged nothing. Preserve the original hold/identity.
			err = &Error{failure.Code, failure.Message, "unknown_outcome", false}
		}
		return out, err
	}
	out.Decision = &answer
	out.Outcome = "succeeded"
	if answer.UsageReported {
		out.UsageCertainty = "reported"
	}
	return out, nil
}
