package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestTranscriptionVerboseSegmentsPreserveSourceTime(t *testing.T) {
	var calls atomic.Int32
	badTime := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/v1/speech_to_text" || r.Header.Get("language") != "zh" {
			t.Error("native protocol mismatch")
		}
		if e := r.ParseMultipartForm(1 << 20); e != nil {
			t.Fatal(e)
		}
		defer r.MultipartForm.RemoveAll()
		if r.FormValue("response_format") != "verbose_json" || r.FormValue("timestamp_level") != "word" || r.FormValue("stream") != "false" {
			t.Error("timestamps not explicitly requested")
		}
		file, _, e := r.FormFile("file")
		if e != nil {
			t.Fatal(e)
		}
		data, _ := io.ReadAll(file)
		file.Close()
		if len(data) != len(mockWAV()) {
			t.Error("source changed")
		}
		end := 1.2
		if badTime {
			end = 5
		}
		json.NewEncoder(w).Encode(Transcript{Text: "你好。", Duration: 2, Speakers: 1, Segments: []TranscriptSegment{{ID: 0, Start: .3, End: end, Speaker: "S1", Text: "你好。"}}, ProviderRequestID: "explicit-mock-receipt"})
	}))
	defer server.Close()
	g := &Gateway{ASR: Channel{server.URL, "asr-1.0", "test-only", true}, Client: server.Client()}
	in := TranscriptionInput{OperationID: "test", FileName: "source.wav", MIME: "audio/wav", Data: mockWAV(), DurationMillis: 2000, Language: "zh", Granularity: "word"}
	result, err := g.Transcribe(context.Background(), in)
	if err != nil || len(result.Segments) != 1 || result.Segments[0].Start != .3 || result.Segments[0].Speaker != "S1" {
		t.Fatal("source timing lost", err)
	}
	badTime = true
	if _, err = g.Transcribe(context.Background(), in); err == nil {
		t.Fatal("out of bounds provider time accepted")
	}
	in.DurationMillis = 500001
	if _, err = g.Transcribe(context.Background(), in); err == nil || calls.Load() != 2 {
		t.Fatal("overlong audio dispatched")
	}
}
func TestTranscriptionUnknownDoesNotRetry(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		c, _, _ := w.(http.Hijacker).Hijack()
		c.Close()
	}))
	defer server.Close()
	g := &Gateway{ASR: Channel{server.URL, "asr-1.0", "test-only", true}, Client: server.Client()}
	_, err := g.Transcribe(context.Background(), TranscriptionInput{OperationID: "test", FileName: "source.wav", Data: mockWAV(), DurationMillis: 2000, Granularity: "sentence"})
	var ge *Error
	if !errors.As(err, &ge) || ge.Certainty != "unknown_outcome" || calls.Load() != 1 {
		t.Fatal("unsafe retry", err)
	}
}
