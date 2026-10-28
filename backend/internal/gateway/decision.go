package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	decisionDefaultModel    = "decision-model-preview"
	decisionMaxQuestions    = 16
	decisionProviderBailian = "bailian"
	decisionProviderJev     = "jev"
)

// DecisionQuestion is one typed System One question.
type DecisionQuestion struct {
	Type         string `json:"type"`
	Instructions string `json:"instructions,omitempty"`
	Criteria     any    `json:"criteria,omitempty"`
}

// DecisionAnswer is one typed System One answer.
type DecisionAnswer struct {
	Type          string             `json:"type"`
	Choice        string             `json:"choice,omitempty"`
	Noul          float64            `json:"noul,omitempty"`
	Score         float64            `json:"score,omitempty"`
	Confidence    float64            `json:"confidence,omitempty"`
	Probabilities map[string]float64 `json:"probabilities,omitempty"`
	Legend        map[string]string  `json:"legend,omitempty"`
}

// DecisionRequest is one System One call. It never invents text.
type DecisionRequest struct {
	OperationID string
	State       any
	Questions   map[string]DecisionQuestion
}

// DecisionResult is the structured System One response.
type DecisionResult struct {
	Model       string                     `json:"model"`
	RequestID   string                     `json:"request_id"`
	Answers     map[string]DecisionAnswer  `json:"answers"`
	InputTokens int                        `json:"input_tokens"`
	LatencyMS   float64                    `json:"latency_ms"`
}

func decisionProviderOK(provider string) bool {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "", decisionProviderBailian, decisionProviderJev:
		return true
	default:
		return false
	}
}

func decisionFromEnv() (Channel, string) {
	provider := strings.ToLower(strings.TrimSpace(os.Getenv("ORAFO_DECISION_PROVIDER")))
	if provider == "" {
		provider = decisionProviderBailian
	}
	endpoint := strings.TrimSpace(os.Getenv("ORAFO_DECISION_ENDPOINT"))
	key := strings.TrimSpace(os.Getenv("ORAFO_DECISION_API_KEY"))
	if key == "" {
		key = strings.TrimSpace(os.Getenv("ORAFO_TTS_API_KEY"))
	}
	if endpoint == "" {
		endpoint = strings.TrimSpace(os.Getenv("ORAFO_TTS_ENDPOINT"))
	}
	if endpoint == "" && (provider == "" || provider == decisionProviderBailian) {
		// Mirror DashScope TTS / qwen-image key reuse: Bailian System One lives on the compatible-mode host.
		endpoint = "https://dashscope.aliyuncs.com/compatible-mode/v1"
	}
	model := strings.TrimSpace(os.Getenv("ORAFO_DECISION_MODEL"))
	if model == "" {
		model = decisionDefaultModel
	}
	if endpoint == "" || key == "" || !decisionProviderOK(provider) {
		return Channel{}, provider
	}
	return Channel{
		Endpoint:  resolveDecisionEndpoint(endpoint, provider),
		Model:     model,
		APIKey:    key,
		AllowHTTP: os.Getenv("ORAFO_ALLOW_HTTP_PROVIDER") == "true",
	}, provider
}

func resolveDecisionEndpoint(endpoint, provider string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(endpoint), "/")
	if strings.HasSuffix(trimmed, "/systemone") {
		return trimmed
	}
	root := apiRoot(trimmed)
	if strings.EqualFold(provider, decisionProviderJev) {
		return root + "/v1/systemone"
	}
	return root + "/compatible-mode/v1/systemone"
}


func DecisionEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("ORAFO_DECISION_ENABLED")))
	switch v {
	case "0", "false", "no", "off":
		return false
	case "1", "true", "yes", "on":
		return true
	default:
		// Unset: allow whenever the channel itself is configured.
		return true
	}
}

func (g *Gateway) DecisionAvailable() bool {
	return g != nil && DecisionEnabled() && channelValid(g.Decision) && decisionProviderOK(g.DecisionProvider)
}

func (g *Gateway) decisionCapability() Capability {
	c := Capability{
		ID:           "decision.systemone",
		Modality:     "decision",
		Model:        g.Decision.Model,
		Available:    g.DecisionAvailable(),
		Verification: "adapter_implemented_live_unverified",
		MaxOutputs:   1,
		Cancellation: "local_request_only_remote_outcome_may_be_unknown",
		Controls:     []string{"state", "questions"},
		Parameters: map[string]Parameter{
			"state":     {Type: "any", Required: true},
			"questions": {Type: "object", Required: true, Maximum: decisionMaxQuestions},
		},
	}
	if !c.Available {
		c.Reason = "Configure ORAFO_DECISION_ENDPOINT, model and API key (or reuse ORAFO_TTS_API_KEY). Optional ORAFO_DECISION_PROVIDER=bailian|jev."
	}
	return c
}

func (g *Gateway) decisionChooseCapability() Capability {
	base := g.decisionCapability()
	base.ID = "decision.choose"
	base.Controls = []string{"state", "choice"}
	return base
}

func (g *Gateway) decisionScoreCapability() Capability {
	base := g.decisionCapability()
	base.ID = "decision.score"
	base.Controls = []string{"state", "score"}
	return base
}

func validateDecisionRequest(in DecisionRequest) error {
	if len(in.Questions) == 0 {
		return &Error{"DECISION_QUESTIONS_REQUIRED", "Decision requires at least one typed question.", "not_dispatched", false}
	}
	if len(in.Questions) > decisionMaxQuestions {
		return &Error{"DECISION_QUESTIONS_LIMIT", "Decision accepts at most 16 questions.", "not_dispatched", false}
	}
	for id, q := range in.Questions {
		if strings.TrimSpace(id) == "" {
			return &Error{"DECISION_QUESTION_INVALID", "Question id must be non-empty.", "not_dispatched", false}
		}
		switch q.Type {
		case "choice":
			m, ok := q.Criteria.(map[string]string)
			if !ok {
				if raw, ok := q.Criteria.(map[string]any); ok {
					m = map[string]string{}
					for k, v := range raw {
						s, ok := v.(string)
						if !ok {
							return &Error{"DECISION_CRITERIA_INVALID", "choice criteria must map option to description.", "not_dispatched", false}
						}
						m[k] = s
					}
				} else {
					return &Error{"DECISION_CRITERIA_INVALID", "choice criteria must map option to description.", "not_dispatched", false}
				}
			}
			if len(m) == 0 || len(m) > 255 {
				return &Error{"DECISION_CRITERIA_INVALID", "choice criteria must have 1 to 255 options.", "not_dispatched", false}
			}
		case "noul":
			// criteria optional
		case "score":
			levels, ok := q.Criteria.([]string)
			if !ok {
				if raw, ok := q.Criteria.([]any); ok {
					levels = make([]string, 0, len(raw))
					for _, v := range raw {
						s, ok := v.(string)
						if !ok {
							return &Error{"DECISION_CRITERIA_INVALID", "score criteria must be level descriptions.", "not_dispatched", false}
						}
						levels = append(levels, s)
					}
				} else {
					return &Error{"DECISION_CRITERIA_INVALID", "score criteria must be level descriptions.", "not_dispatched", false}
				}
			}
			if len(levels) < 2 || len(levels) > 255 {
				return &Error{"DECISION_CRITERIA_INVALID", "score criteria must have 2 to 255 levels.", "not_dispatched", false}
			}
		default:
			return &Error{"DECISION_QUESTION_INVALID", "Question type must be choice, noul or score.", "not_dispatched", false}
		}
	}
	return nil
}

// SystemOne calls Bailian/Jev TypeSafe System One. It does not generate text.
func (g *Gateway) SystemOne(ctx context.Context, in DecisionRequest) (DecisionResult, error) {
	var empty DecisionResult
	if err := validateDecisionRequest(in); err != nil {
		return empty, err
	}
	if !g.DecisionAvailable() {
		return empty, &Error{"PROVIDER_NOT_CONFIGURED", "Decision channel is not configured.", "not_dispatched", false}
	}
	body := map[string]any{
		"model":     g.Decision.Model,
		"state":     in.State,
		"questions": in.Questions,
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return empty, &Error{"REQUEST_INVALID", "Invalid decision request.", "not_dispatched", false}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.Decision.Endpoint, bytes.NewReader(raw))
	if err != nil {
		return empty, &Error{"REQUEST_INVALID", "Invalid decision request.", "not_dispatched", false}
	}
	req.Header.Set("Authorization", "Bearer "+g.Decision.APIKey)
	req.Header.Set("Content-Type", "application/json")
	if in.OperationID != "" {
		req.Header.Set("X-Client-Request-Id", in.OperationID)
	}
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return empty, &Error{"PROVIDER_UNREACHABLE", "Decision provider request failed.", "unknown_outcome", true}
	}
	defer res.Body.Close()
	payload, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return empty, &Error{"PROVIDER_RESPONSE_INVALID", "Decision provider response could not be read.", "unknown_outcome", false}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		certainty := "confirmed_failed"
		if res.StatusCode >= 500 || res.StatusCode == 429 {
			certainty = "unknown_outcome"
		}
		return empty, &Error{"PROVIDER_HTTP_ERROR", "Decision provider returned HTTP " + res.Status, certainty, res.StatusCode >= 500 || res.StatusCode == 429}
	}
	var parsed struct {
		Model     string                    `json:"model"`
		RequestID string                    `json:"request_id"`
		Answers   map[string]DecisionAnswer `json:"answers"`
		Usage     struct {
			InputTokens int `json:"input_tokens"`
		} `json:"usage"`
		LatencyMS float64 `json:"latency_ms"`
	}
	if err := json.Unmarshal(payload, &parsed); err != nil || len(parsed.Answers) == 0 {
		return empty, &Error{"PROVIDER_RESPONSE_INVALID", "Decision provider returned an unusable body.", "confirmed_failed", false}
	}
	for id := range in.Questions {
		if _, ok := parsed.Answers[id]; !ok {
			return empty, &Error{"PROVIDER_RESPONSE_INVALID", "Decision provider omitted an answer.", "confirmed_failed", false}
		}
	}
	return DecisionResult{
		Model:       parsed.Model,
		RequestID:   parsed.RequestID,
		Answers:     parsed.Answers,
		InputTokens: parsed.Usage.InputTokens,
		LatencyMS:   parsed.LatencyMS,
	}, nil
}

// Choose asks one choice question. On any error the caller should fall back.
func (g *Gateway) Choose(ctx context.Context, state any, id, instructions string, options map[string]string) (DecisionAnswer, error) {
	result, err := g.SystemOne(ctx, DecisionRequest{State: state, Questions: map[string]DecisionQuestion{
		id: {Type: "choice", Instructions: instructions, Criteria: options},
	}})
	if err != nil {
		return DecisionAnswer{}, err
	}
	return result.Answers[id], nil
}

// Noul asks one yes/no question and returns P(yes).
func (g *Gateway) Noul(ctx context.Context, state any, id, instructions string) (DecisionAnswer, error) {
	result, err := g.SystemOne(ctx, DecisionRequest{State: state, Questions: map[string]DecisionQuestion{
		id: {Type: "noul", Instructions: instructions},
	}})
	if err != nil {
		return DecisionAnswer{}, err
	}
	return result.Answers[id], nil
}

// Score asks one ordinal score question.
func (g *Gateway) Score(ctx context.Context, state any, id, instructions string, levels []string) (DecisionAnswer, error) {
	result, err := g.SystemOne(ctx, DecisionRequest{State: state, Questions: map[string]DecisionQuestion{
		id: {Type: "score", Instructions: instructions, Criteria: levels},
	}})
	if err != nil {
		return DecisionAnswer{}, err
	}
	return result.Answers[id], nil
}
