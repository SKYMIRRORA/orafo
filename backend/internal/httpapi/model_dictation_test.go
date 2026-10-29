package httpapi

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/gateway"
	"strings"
	"sync/atomic"
	"testing"
)

func TestModelMetadataPGDictationRejectsDisabledAdapterBeforeAnyProvider(t *testing.T) {
	api, store := testAPI(t)
	ctx := context.Background()
	session, err := store.Setup(ctx, "dictation-metadata-fixture", "dictation-metadata-password")
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1); w.WriteHeader(500) }))
	defer provider.Close()
	api.Gateway = &gateway.Gateway{Dictation: gateway.Channel{Endpoint: provider.URL, Model: "qwen3-asr-flash", APIKey: "fixture-only", AllowHTTP: true}, Client: provider.Client()}
	row := domain.ModelMetadata{ID: gateway.CustomModelID("audio.dictate", "qwen3-asr-flash"), Modality: "dictation", Name: "已停用的语音输入", Vendor: "custom", Endpoint: "audio.dictate", Upstream: "qwen3-asr-flash", Status: 0}
	if _, err = store.SaveModelMetadata(ctx, session.Principal, data.SaveModelMetadataInput{CommandID: domain.ID(), Metadata: row}, row); err != nil {
		t.Fatal(err)
	}
	body := &bytes.Buffer{}
	form := multipart.NewWriter(body)
	part, err := form.CreateFormFile("audio", "fixture.wav")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(dictationWAV())
	form.Close()
	req := httptest.NewRequest("POST", "/api/v1/dictation", body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req = req.WithContext(context.WithValue(ctx, sessionKey, session))
	rec := httptest.NewRecorder()
	api.dictate(rec, req)
	if rec.Code != 503 || !strings.Contains(rec.Body.String(), "已停用") || calls.Load() != 0 {
		t.Fatal("dictation model disabled yet request dispatched", rec.Code, rec.Body.String(), calls.Load())
	}
}
