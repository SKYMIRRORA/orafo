package httpapi

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func dictationWAV() []byte {
	const samples = 1600
	buf := make([]byte, 44+samples*2)
	copy(buf[0:], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:], uint32(36+samples*2))
	copy(buf[8:], "WAVE")
	copy(buf[12:], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:], 16)
	binary.LittleEndian.PutUint16(buf[20:], 1)
	binary.LittleEndian.PutUint16(buf[22:], 1)
	binary.LittleEndian.PutUint32(buf[24:], 16000)
	binary.LittleEndian.PutUint32(buf[28:], 32000)
	binary.LittleEndian.PutUint16(buf[32:], 2)
	binary.LittleEndian.PutUint16(buf[34:], 16)
	copy(buf[36:], "data")
	binary.LittleEndian.PutUint32(buf[40:], uint32(samples*2))
	return buf
}

func postDictation(s *Server, payload []byte, name string) *httptest.ResponseRecorder {
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	part, err := form.CreateFormFile("audio", name)
	if err != nil {
		panic(err)
	}
	if _, err = part.Write(payload); err != nil {
		panic(err)
	}
	if err = form.Close(); err != nil {
		panic(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/dictation", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	rec := httptest.NewRecorder()
	s.dictate(rec, req)
	return rec
}

func TestDictationReturnsQwenTextAndDropsAudio(t *testing.T) {
	var calls int
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		_ = json.NewEncoder(w).Encode(map[string]any{"request_id": "req-http", "output": map[string]any{"choices": []any{map[string]any{"message": map[string]any{"content": []any{map[string]any{"text": "港口起风了"}}}}}}})
	}))
	defer provider.Close()
	s := &Server{Gateway: &gateway.Gateway{Dictation: gateway.Channel{Endpoint: provider.URL, Model: "qwen3-asr-flash", APIKey: "test-only", AllowHTTP: true}, Client: provider.Client()}}
	rec := postDictation(s, dictationWAV(), "dictation.wav")
	if rec.Code != 200 || calls != 1 {
		t.Fatal(rec.Code, rec.Body.String(), calls)
	}
	var body map[string]string
	if json.Unmarshal(rec.Body.Bytes(), &body) != nil || body["text"] != "港口起风了" {
		t.Fatal(rec.Body.String())
	}
	bad := postDictation(s, []byte("not-wav"), "clip.wav")
	if bad.Code != 400 || calls != 1 {
		t.Fatal(bad.Code, bad.Body.String(), calls)
	}
	var failure domain.Error
	if json.Unmarshal(bad.Body.Bytes(), &failure) != nil || failure.Code != "invalid_argument" || failure.Message != "这段录音无法识别，请再用语音按钮说一次" {
		t.Fatal(bad.Body.String())
	}
}

func TestDictationRejectsViewerAndReadTokenBeforeProvider(t *testing.T) {
	var calls int
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))
	defer provider.Close()
	s := &Server{Gateway: &gateway.Gateway{Dictation: gateway.Channel{Endpoint: provider.URL, Model: "qwen3-asr-flash", APIKey: "test-only", AllowHTTP: true}, Client: provider.Client()}}
	for _, principal := range []data.Principal{
		{UserID: "user", WorkspaceID: "workspace", Role: "viewer"},
		{UserID: "user", WorkspaceID: "workspace", Role: "reviewer"},
		{UserID: "user", WorkspaceID: "workspace", Role: "owner", TokenScope: "read"},
	} {
		body := &bytes.Buffer{}
		form := multipart.NewWriter(body)
		part, err := form.CreateFormFile("audio", "dictation.wav")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = part.Write(dictationWAV()); err != nil {
			t.Fatal(err)
		}
		if err = form.Close(); err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/dictation", body)
		req.Header.Set("Content-Type", form.FormDataContentType())
		req = req.WithContext(context.WithValue(req.Context(), sessionKey, data.Session{Principal: principal}))
		rec := httptest.NewRecorder()
		s.dictate(rec, req)
		if rec.Code != 403 || calls != 0 {
			t.Fatal(principal.Role, principal.TokenScope, rec.Code, rec.Body.String(), calls)
		}
	}
}

func TestDictationUnconfiguredStaysChinese(t *testing.T) {
	s := &Server{Gateway: &gateway.Gateway{}}
	rec := postDictation(s, dictationWAV(), "dictation.wav")
	if rec.Code != 503 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	var failure domain.Error
	if json.Unmarshal(rec.Body.Bytes(), &failure) != nil || failure.Code != "capability_unavailable" || failure.Message != "语音输入还没有接上千问。在 backend/.env.local 填写 ORAFO_TTS_* 后重新运行 npm run dev" {
		t.Fatal(rec.Body.String())
	}
}
