package harness

import (
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRunDiagnosticsRejectsNonDeveloperBeforeStorage(t *testing.T) {
	s := NewService(nil, nil, nil)
	request := httptest.NewRequest("GET", "/runs/"+uuid.NewString()+"/diagnostics?projectId="+uuid.NewString()+"&branchId="+uuid.NewString(), nil)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, request)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "RUN_DIAGNOSTICS_DEVELOPER_REQUIRED") {
		t.Fatal(w.Code, w.Body.String())
	}
}
func TestRunDiagnosticsStrictScopeBeforeStorage(t *testing.T) {
	s := NewService(nil, nil, nil)
	s.SetRunDiagnosticsAuthorize(func(*http.Request) error { return nil })
	project, branch := uuid.NewString(), uuid.NewString()
	for _, q := range []string{"", "projectId=" + project, "projectId=" + project + "&branchId=" + branch + "&extra=1", "projectId=" + project + "&branchId=" + branch + "&branchId=" + branch, "projectId=other&branchId=" + branch} {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/runs/"+uuid.NewString()+"/diagnostics?"+q, nil))
		if w.Code != 400 {
			t.Fatal(q, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/runs/"+uuid.NewString()+"/diagnostics?projectId="+project+"&branchId="+branch, strings.NewReader("{}")))
	if w.Code != 400 {
		t.Fatal("GET body accepted", w.Code)
	}
}
func TestRunDiagnosticsParametersAreBodyFree(t *testing.T) {
	run := map[string]any{"goal": "PRIVATE GOAL", "size": "small", "budget.maxSteps": 2, "budget.maxImages": 1, "budget.maxAudio": 0, "budget.maxVideos": 0, "budget.maxOutputTokens": 4000, "budget.maxDurationSeconds": 60}
	input, _ := json.Marshal(run)
	params := diagnosticParametersFromJSON(input, diagnosticRunFields, "run_snapshot")
	raw, _ := json.Marshal(params)
	if len(params) != 7 || strings.Contains(string(raw), "PRIVATE") {
		t.Fatal(string(raw))
	}
	for _, param := range params {
		if param.Source != "run_snapshot" {
			t.Fatal("inferred configuration provenance", param)
		}
	}
	for _, value := range []string{"https://private.example/token", "sk-secret", "private\nbody", strings.Repeat("a", 129)} {
		if diagnosticLabel(value) != "" {
			t.Fatal("unsafe metadata", value)
		}
	}
	for key, value := range map[string]any{"video.durationSeconds": 12, "video.resolution": "1080p", "video.ratio": "16:9", "video.model": "original-video", "speech.text": "PRIVATE SPEECH BODY", "speech.voice": "voice-1", "speech.language": "zh", "speech.model": "original-speech", "speech.sampleRate": 24000, "speech.format": "mp3", "text.thinking": "disabled"} {
		run[key] = value
	}
	input, _ = json.Marshal(run)
	params = diagnosticParametersFromJSON(input, diagnosticRunFields, "run_snapshot")
	raw, _ = json.Marshal(params)
	if len(params) != 17 || strings.Contains(string(raw), "PRIVATE") {
		t.Fatal("typed media projection lost or leaked", string(raw))
	}
	request := diagnosticParametersFromJSON([]byte(`{"size":"small","count":1,"maxOutputTokens":64,"speech.voice":"voice-1","speech.text":"PRIVATE","messages":"PRIVATE","text.thinking":"disabled"}`), diagnosticRequestFields, "attempt_request")
	raw, _ = json.Marshal(request)
	if len(request) != 5 || strings.Contains(string(raw), "PRIVATE") {
		t.Fatal("frozen request whitelist", string(raw))
	}
}
