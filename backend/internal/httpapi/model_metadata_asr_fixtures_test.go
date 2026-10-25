package httpapi

// Existing isolated workflow fixtures explicitly name their fixed ASR adapter;
// unknown production adapters fail closed instead of bypassing model admission.
func (*interviewHTTPASR) TranscriptionModelIdentity() (string, string) { return "audio.asr", "asr-1.0" }
func (*longVideoHTTPASR) TranscriptionModelIdentity() (string, string) { return "audio.asr", "asr-1.0" }
func (*narrationLiveASR) TranscriptionModelIdentity() (string, string) { return "audio.asr", "asr-1.0" }
func (*narrationPackageASR) TranscriptionModelIdentity() (string, string) {
	return "audio.asr", "asr-1.0"
}
func (*narrationRegenASR) TranscriptionModelIdentity() (string, string) {
	return "audio.asr", "asr-1.0"
}
func (*referenceASRFixture) TranscriptionModelIdentity() (string, string) {
	return "audio.asr", "asr-1.0"
}
