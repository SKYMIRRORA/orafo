package gateway

// TextInput is an explicit per-Run control. Its absence preserves the existing
// environment default; it never enables a tool or changes generation authority.
type TextInput struct {
	Thinking string `json:"thinking"`
}

func (g *Gateway) ValidateTextInput(modality string, input *TextInput) error {
	if input == nil {
		return nil
	}
	if modality != "text" || g == nil || (g.Text.Model != "MiniMax-M3" && !isQwenText(g.Text.Model)) || input.Thinking != "disabled" {
		return &Error{"CONTROL_UNSUPPORTED", "text.thinking 的逐任务控制仅支持 MiniMax-M3 或千问文字模型，且只能显式设为 disabled。", "not_dispatched", false}
	}
	return nil
}

// Empty environment configuration preserves the historical wire and identity.
func (g *Gateway) validateTextThinking() error {
	if g.TextThinking == "" {
		return nil
	}
	if isQwenText(g.Text.Model) && g.TextThinking == "disabled" {
		return nil
	}
	if g.Text.Model != "MiniMax-M3" || (g.TextThinking != "adaptive" && g.TextThinking != "disabled") {
		return &Error{"TEXT_THINKING_INVALID", "ORAFO_TEXT_THINKING 在精确模型 MiniMax-M3 上支持 adaptive 或 disabled，千问文字模型仅支持 disabled；请显式核对服务配置。", "not_dispatched", false}
	}
	return nil
}

func (g *Gateway) describeTextThinking(cap *Capability) {
	if err := g.validateTextThinking(); err != nil {
		cap.Available = false
		cap.Reason = err.(*Error).Message
		return
	}
	if cap.Available && (g.Text.Model == "MiniMax-M3" || isQwenText(g.Text.Model)) {
		cap.Controls = append(cap.Controls, "thinking")
		if cap.Parameters == nil {
			cap.Parameters = map[string]Parameter{}
		}
		cap.Parameters["thinking"] = Parameter{Type: "enum", Options: []string{"disabled"}}
	}
	if cap.Available && g.TextThinking != "" {
		// Report the configured default separately from the per-Run option,
		// without claiming a verified outcome or exposing route/credentials.
		cap.Reason = "文字服务已显式配置思考模式：" + g.TextThinking + "。真实输出仍以原服务回执为准。"
	}
}
