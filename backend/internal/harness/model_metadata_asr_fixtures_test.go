package harness

func (*interviewMockASR) TranscriptionModelIdentity() (string, string) { return "audio.asr", "asr-1.0" }
func (*longVideoASR) TranscriptionModelIdentity() (string, string)     { return "audio.asr", "asr-1.0" }
func (*narrationASRProvider) TranscriptionModelIdentity() (string, string) {
	return "audio.asr", "asr-1.0"
}
func (*narrationSentenceASR) TranscriptionModelIdentity() (string, string) {
	return "audio.asr", "asr-1.0"
}
func (*seriesSentenceASR) TranscriptionModelIdentity() (string, string) {
	return "audio.asr", "asr-1.0"
}
func (*storyASRFixture) TranscriptionModelIdentity() (string, string) { return "audio.asr", "asr-1.0" }
