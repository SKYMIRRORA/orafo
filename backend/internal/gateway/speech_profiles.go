package gateway

// Initial documented system-voice catalogue for the non-realtime Qwen3 Flash
// adapter. Capability verification is structural, never a claim of live quality.
// https://www.alibabacloud.com/help/en/model-studio/qwen-tts-voice-list (2026-09-16)
func SpeechVoiceOptions(model string) []string {
	switch model {
	case "qwen3-tts-flash", "qwen3-tts-flash-2025-11-27", "qwen-audio-3.0-tts-plus":
		return []string{"Cherry", "Serena", "Ethan", "Chelsie"}
	case "qwen3-tts-flash-2025-09-18":
		return []string{"Cherry", "Ethan"}
	default:
		return nil
	}
}
func (g *Gateway) SpeechConfiguration() (string, string, error) {
	if !channelValid(g.Speech) || g.SpeechProtocol != "dashscope" || len(SpeechVoiceOptions(g.Speech.Model)) == 0 {
		return "", "", &Error{"CONTROL_UNSUPPORTED", "逐句声线目前只适配已配置的非实时Qwen3-TTS-Flash；不会按同名换供应商", "not_dispatched", false}
	}
	return g.Speech.Model, channelFingerprint(g.Speech), nil
}
func (g *Gateway) ValidateSpeechVoice(model, voice string) error {
	current, _, e := g.SpeechConfiguration()
	if e != nil {
		return e
	}
	if current != model {
		return &Error{"SPEECH_CONFIGURATION_CONFLICT", "固定声线模型与当前配置不同，请恢复原配置或明确建立新声线版本", "not_dispatched", false}
	}
	for _, v := range SpeechVoiceOptions(model) {
		if voice == v {
			return nil
		}
	}
	return &Error{"CONTROL_UNSUPPORTED", "此声线不在当前模型已适配的系统声线目录中", "not_dispatched", false}
}
