package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func sovitsTestWAV(t *testing.T, seconds float64, rate int) []byte {
	t.Helper()
	frames := int(float64(rate) * seconds)
	dataBytes := frames * 2 // 16-bit mono PCM
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataBytes))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(buf, binary.LittleEndian, uint16(1)) // mono
	_ = binary.Write(buf, binary.LittleEndian, uint32(rate))
	_ = binary.Write(buf, binary.LittleEndian, uint32(rate*2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataBytes))
	buf.Write(make([]byte, dataBytes))
	return buf.Bytes()
}

func findCap(t *testing.T, caps []Capability, id string) Capability {
	t.Helper()
	for _, c := range caps {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("capability %s missing", id)
	return Capability{}
}

func TestSovitsCapabilityFollowsEndpointAndVoices(t *testing.T) {
	if c := findCap(t, (&Gateway{}).Capabilities(), "audio.sovits"); c.Available || c.Model != sovitsModelID {
		t.Fatal(c)
	}
	blocked := &Gateway{AudioSovits: Channel{Endpoint: "http://127.0.0.1:9880", Model: sovitsModelID}, AudioSovitsVoices: []string{"v1"}}
	if findCap(t, blocked.Capabilities(), "audio.sovits").Available {
		t.Fatal("plain http endpoint without ORAFO_ALLOW_HTTP_PROVIDER must stay unavailable")
	}
	allowed := &Gateway{AudioSovits: Channel{Endpoint: "http://127.0.0.1:9880", Model: sovitsModelID, AllowHTTP: true}, AudioSovitsVoices: []string{"v1"}}
	if !findCap(t, allowed.Capabilities(), "audio.sovits").Available {
		t.Fatal("allowed self-hosted endpoint must be available")
	}
	noVoices := &Gateway{AudioSovits: Channel{Endpoint: "https://sovits.example.test", Model: sovitsModelID}}
	if findCap(t, noVoices.Capabilities(), "audio.sovits").Available {
		t.Fatal("empty operator voice list must stay unavailable")
	}
}

func TestSovitsValidationRejectsUnlistedVoiceFormatsAndUnconfiguredChannel(t *testing.T) {
	g := &Gateway{AudioSovits: Channel{Endpoint: "https://sovits.example.test", Model: sovitsModelID}, AudioSovitsVoices: []string{"宁国女帝"}}
	cases := []SpeechInput{
		{Text: "你好", Voice: "不存在", Language: "Chinese", Model: sovitsModelID, Format: "wav"},
		{Text: "你好", Voice: "../etc/passwd", Language: "Chinese", Model: sovitsModelID, Format: "wav"},
		{Text: "你好", Voice: "宁国女帝", Language: "Japanese", Model: sovitsModelID, Format: "wav"},
		{Text: "你好", Voice: "宁国女帝", Language: "Chinese", Model: sovitsModelID, Format: "mp3"},
		{Text: "", Voice: "宁国女帝", Language: "Chinese", Model: sovitsModelID, Format: "wav"},
	}
	for _, in := range cases {
		err := g.validateMedia(Request{Modality: "speech", Count: 1, Speech: &in})
		if err == nil {
			t.Fatalf("accepted invalid input %+v", in)
		}
		ge, ok := err.(*Error)
		if !ok || ge.Certainty != "not_dispatched" {
			t.Fatalf("not a not_dispatched error: %v", err)
		}
	}
	err := (&Gateway{}).validateMedia(Request{Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "你好", Voice: "宁国女帝", Language: "Chinese", Model: sovitsModelID, Format: "wav"}})
	if ge, ok := err.(*Error); !ok || ge.Code != "PROVIDER_NOT_CONFIGURED" {
		t.Fatal(err)
	}
}

func TestSovitsSpeechSendsPresetVoiceAndReadsBase64WAV(t *testing.T) {
	wav := sovitsTestWAV(t, 2.0, 32000)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/tts" {
			t.Error("sovits path", r.URL.Path)
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["text"] != "三更天，城门紧闭。" || body["text_lang"] != "zh" || body["voice"] != "宁国女帝" || body["media_type"] != "base64" {
			t.Error("sovits body", body)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "message": "Success", "data": map[string]any{"audio": base64.StdEncoding.EncodeToString(wav), "sample_rate": 32000, "duration": 2.0}})
	}))
	defer server.Close()
	g := &Gateway{AudioSovits: Channel{server.URL, sovitsModelID, "", true}, AudioSovitsVoices: []string{"宁国女帝", "少年将军"}, Client: server.Client()}
	req := Request{OperationID: "op-sovits", Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "三更天，城门紧闭。", Voice: "宁国女帝", Language: "Chinese", Model: sovitsModelID, SampleRate: 32000, Format: "wav"}, Checkpoint: func(context.Context, ProviderJob) error { return nil }}
	if err := g.validateMedia(req); err != nil {
		t.Fatal(err)
	}
	result, err := g.Generate(context.Background(), req)
	if err != nil || result.Outcome != "confirmed_succeeded" || result.UsageCertainty != "characters_known_price_unknown" || len(result.Artifacts) != 1 || string(result.Artifacts[0].Data) != string(wav) {
		t.Fatal(err, result.Outcome, result.UsageCertainty, len(result.Artifacts))
	}
	if result.ProviderJob == nil || result.ProviderJob.Kind != "gptsovits-tts" || result.ProviderJob.ID != "op-sovits" {
		t.Fatal(result.ProviderJob)
	}
}

func TestSovitsAcceptsFlatAudioEnvelopeAndEnglish(t *testing.T) {
	wav := sovitsTestWAV(t, 1.0, 24000)
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["text_lang"] != "en" || body["voice"] != "少年将军" {
			t.Error("sovits body", body)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"audio": base64.StdEncoding.EncodeToString(wav)})
	}))
	defer server.Close()
	g := &Gateway{AudioSovits: Channel{server.URL, sovitsModelID, "", true}, AudioSovitsVoices: []string{"少年将军"}, Client: server.Client()}
	req := Request{OperationID: "op-sovits-en", Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "Open the gate.", Voice: "少年将军", Language: "English", Model: sovitsModelID, SampleRate: 24000, Format: "wav"}, Checkpoint: func(context.Context, ProviderJob) error { return nil }}
	result, err := g.Generate(context.Background(), req)
	if err != nil || result.Outcome != "confirmed_succeeded" || string(result.Artifacts[0].Data) != string(wav) {
		t.Fatal(err, result.Outcome)
	}
}

func TestSovitsRejectsInvalidAndOversizeAudio(t *testing.T) {
	invalid := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"audio": base64.StdEncoding.EncodeToString([]byte("RIFF-not-a-wav"))}})
	}))
	defer invalid.Close()
	g := &Gateway{AudioSovits: Channel{invalid.URL, sovitsModelID, "", true}, AudioSovitsVoices: []string{"v1"}, Client: invalid.Client()}
	req := Request{OperationID: "op-bad", Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "你好", Voice: "v1", Language: "Chinese", Model: sovitsModelID, Format: "wav"}, Checkpoint: func(context.Context, ProviderJob) error { return nil }}
	if _, err := g.Generate(context.Background(), req); err == nil {
		t.Fatal("invalid WAV bytes were accepted")
	} else if ge, ok := err.(*Error); !ok || ge.Code != "PROVIDER_AUDIO_INVALID" || ge.Certainty != "confirmed_failed" {
		t.Fatal(err)
	}

	big := make([]byte, 9<<20)
	oversize := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"audio": base64.StdEncoding.EncodeToString(big)}})
	}))
	defer oversize.Close()
	g2 := &Gateway{AudioSovits: Channel{oversize.URL, sovitsModelID, "", true}, AudioSovitsVoices: []string{"v1"}, Client: oversize.Client()}
	if _, err := g2.Generate(context.Background(), req); err == nil {
		t.Fatal("oversize audio was accepted")
	} else if ge, ok := err.(*Error); !ok || ge.Code != "PROVIDER_RESPONSE_INVALID" || ge.Certainty != "unknown_outcome" {
		t.Fatal(err)
	}
}

func TestSovitsServerRejectionIsConfirmedFailed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"code": 500, "message": "no such preset"})
	}))
	defer server.Close()
	g := &Gateway{AudioSovits: Channel{server.URL, sovitsModelID, "", true}, AudioSovitsVoices: []string{"v1"}, Client: server.Client()}
	req := Request{OperationID: "op-rej", Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "你好", Voice: "v1", Language: "Chinese", Model: sovitsModelID, Format: "wav"}, Checkpoint: func(context.Context, ProviderJob) error { return nil }}
	if _, err := g.Generate(context.Background(), req); err == nil {
		t.Fatal("server rejection was accepted")
	} else if ge, ok := err.(*Error); !ok || ge.Code != "PROVIDER_AUDIO_FAILED" || ge.Certainty != "confirmed_failed" {
		t.Fatal(err)
	}
}

func TestSovitsCatalogRowFollowsChannel(t *testing.T) {
	unset := (&Gateway{}).ModelCatalog()
	if item := findCatalog(t, unset, "gptsovits-v2"); item.Ready || item.Capability != "" {
		t.Fatal(item)
	}
	ready := (&Gateway{AudioSovits: Channel{Endpoint: "https://sovits.example.test", Model: sovitsModelID}, AudioSovitsVoices: []string{"v1"}}).ModelCatalog()
	item := findCatalog(t, ready, "gptsovits-v2")
	if !item.Ready || item.Capability != "audio.sovits" || item.ConfiguredModel != sovitsModelID {
		t.Fatal(item)
	}
}
