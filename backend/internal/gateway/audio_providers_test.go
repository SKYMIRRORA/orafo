package gateway

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMinimaxSpeechSendsModelRateAndFormat(t *testing.T) {
	for _, apiModel := range []string{"speech-2.8-hd", "speech-2.8-turbo", "speech-2.6-hd", "speech-2.6-turbo"} {
		t.Run(apiModel, func(t *testing.T) {
			var server *httptest.Server
			server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/t2a_v2" || r.Header.Get("Authorization") != "Bearer mm-key" {
					t.Error("minimax request", r.URL.Path, r.Header.Get("Authorization"))
				}
				var body map[string]any
				json.NewDecoder(r.Body).Decode(&body)
				if body["model"] != apiModel || body["language_boost"] != "English" {
					t.Error("minimax body", body["model"], body["language_boost"])
				}
				setting := body["audio_setting"].(map[string]any)
				if setting["sample_rate"] != float64(24000) || setting["format"] != "wav" {
					t.Error("audio setting", setting)
				}
				json.NewEncoder(w).Encode(map[string]any{"base_resp": map[string]any{"status_code": 0}, "data": map[string]any{"audio": hex.EncodeToString([]byte("RIFF")), "status": 2}})
			}))
			defer server.Close()
			g := &Gateway{AudioMinimax: Channel{server.URL, "speech-2.8-hd", "mm-key", true}, AudioMinimaxVoice: "Chinese_voice", Client: server.Client()}
			var stored bool
			req := Request{OperationID: "op-mm", Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "rain", Voice: "", Language: "English", Model: "minimax-" + apiModel, SampleRate: 24000, Format: "wav"}, Checkpoint: func(context.Context, ProviderJob) error { stored = true; return nil }}
			if err := g.validateMedia(req); err != nil {
				t.Fatal(err)
			}
			result, err := g.Generate(context.Background(), req)
			if err != nil || !stored || len(result.Artifacts) != 1 || string(result.Artifacts[0].Data) != "RIFF" {
				t.Fatal(err, stored, len(result.Artifacts))
			}
		})
	}
}

func TestSeedAudioUsesKeyHeaderAndDownloadURL(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			if r.Header.Get("X-Api-Key") != "seed-key" || r.Header.Get("Authorization") != "" {
				t.Error("seed auth", r.Header.Get("Authorization"), r.Header.Get("X-Api-Key"))
			}
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			if body["model"] != "seed-audio-1.0" || body["text_prompt"] != "雨声" {
				t.Error("seed body", body)
			}
			json.NewEncoder(w).Encode(map[string]any{"audio": base64.StdEncoding.EncodeToString([]byte("RIFF")), "original_duration": 2.2})
			return
		}
	}))
	defer server.Close()
	g := &Gateway{AudioSeed: Channel{server.URL, "seed-audio-1.0", "seed-key", true}, Client: server.Client()}
	req := Request{OperationID: "op-seed", Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "雨声", Language: "Chinese", Model: "seed-audio-1.0", SampleRate: 24000, Format: "wav"}, Checkpoint: func(context.Context, ProviderJob) error { return nil }}
	result, err := g.Generate(context.Background(), req)
	if err != nil || result.Outcome != "confirmed_succeeded" || len(result.Artifacts) != 1 || string(result.Artifacts[0].Data) != "RIFF" {
		t.Fatal(err, result.Outcome)
	}
}

func TestCatalogAudioRejectsUnconfiguredModel(t *testing.T) {
	g := &Gateway{}
	err := g.validateMedia(Request{Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "雨声", Language: "Chinese", Model: "mureka-v8"}})
	ge, ok := err.(*Error)
	if !ok || ge.Code != "PROVIDER_NOT_CONFIGURED" {
		t.Fatal(err)
	}
}
