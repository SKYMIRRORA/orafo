package gateway

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sovitsTestPath = "/v1/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
const sovitsTestKey = "test-bridge-token-abcdefghijklmnopqrstuvwxyz"

func sovitsTestWAV(t *testing.T, seconds float64, rate int) []byte {
	t.Helper()
	dataBytes := int(float64(rate)*seconds) * 2
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataBytes))
	buf.WriteString("WAVEfmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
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

func sovitsTestGateway(t *testing.T, handler http.HandlerFunc) *Gateway {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(sovitsProtocolHeader, sovitsProtocol)
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	return &Gateway{AudioSovits: Channel{Endpoint: server.URL + sovitsTestPath, Model: sovitsModelID, APIKey: sovitsTestKey, AllowHTTP: true}, AudioSovitsVoices: []string{"宁国女帝", "v1"}, Client: server.Client()}
}

func sovitsTestRequest() Request {
	return Request{OperationID: "op-sovits", Modality: "speech", Count: 1, Speech: &SpeechInput{Text: "三更天，城门紧闭。", Voice: "宁国女帝", Language: "Chinese", Model: sovitsModelID, SampleRate: 24000, Format: "wav"}, Checkpoint: func(context.Context, ProviderJob) error { return nil }}
}

func sovitsTestEnvelope(w http.ResponseWriter, wav []byte, rate int) {
	_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"audio": base64.StdEncoding.EncodeToString(wav), "sample_rate": rate, "duration": 999999}})
}

func TestSovitsCapabilityRequiresPrivateBridgeConfiguration(t *testing.T) {
	valid := Channel{Endpoint: "http://127.0.0.1:9881" + sovitsTestPath, Model: sovitsModelID, APIKey: sovitsTestKey, AllowHTTP: true}
	if c := findCap(t, (&Gateway{}).Capabilities(), "audio.sovits"); c.Available || c.Model != sovitsModelID {
		t.Fatal(c)
	}
	if !sovitsValid(valid, []string{"宁国女帝"}) {
		t.Fatal("valid local bridge rejected")
	}
	for _, endpoint := range []string{"http://127.0.0.1:9880", "http://10.0.0.1:9881" + sovitsTestPath, "https://example.com" + sovitsTestPath, "http://user@127.0.0.1" + sovitsTestPath, valid.Endpoint + "?q=x", valid.Endpoint + "#x", "http://127.0.0.1:0" + sovitsTestPath} {
		c := valid
		c.Endpoint = endpoint
		if sovitsValid(c, []string{"v1"}) {
			t.Fatalf("unsafe/non-bridge endpoint accepted: %s", endpoint)
		}
	}
	for _, key := range []string{"", "short", strings.Repeat("k", 257), strings.Repeat("k", 31) + "\n"} {
		c := valid
		c.APIKey = key
		if sovitsValid(c, []string{"v1"}) {
			t.Fatal("invalid bridge token accepted")
		}
	}
	valid.AllowHTTP = false
	if sovitsValid(valid, []string{"v1"}) {
		t.Fatal("HTTP needs explicit opt-in")
	}
	valid.AllowHTTP = true
	for _, voices := range [][]string{nil, {"../secret.wav"}, {"https://evil/ref"}, {"bad,voice"}} {
		if sovitsValid(valid, voices) {
			t.Fatal("invalid operator voices accepted", voices)
		}
	}
	item := findCatalog(t, (&Gateway{AudioSovits: valid, AudioSovitsVoices: []string{"v1"}}).ModelCatalog(), sovitsModelID)
	if !item.Ready || item.Capability != "audio.sovits" {
		t.Fatal(item)
	}
}

func TestSovitsValidationNeverDispatchesInvalidInput(t *testing.T) {
	calls := 0
	g := sovitsTestGateway(t, func(http.ResponseWriter, *http.Request) { calls++ })
	for _, mutate := range []func(*SpeechInput){
		func(s *SpeechInput) { s.Voice = "missing" }, func(s *SpeechInput) { s.Voice = "../secret.wav" },
		func(s *SpeechInput) { s.Language = "Japanese" }, func(s *SpeechInput) { s.Format = "mp3" },
		func(s *SpeechInput) { s.Text = "" }, func(s *SpeechInput) { s.Text = strings.Repeat("字", 2001) },
		func(s *SpeechInput) { s.SampleRate = 44100 },
	} {
		r := sovitsTestRequest()
		mutate(r.Speech)
		_, err := g.Generate(context.Background(), r)
		if ge, ok := err.(*Error); !ok || ge.Certainty != "not_dispatched" {
			t.Fatal(err)
		}
	}
	if calls != 0 {
		t.Fatal("invalid input reached bridge", calls)
	}
	_, err := (&Gateway{}).Generate(context.Background(), sovitsTestRequest())
	if ge, ok := err.(*Error); !ok || ge.Code != "PROVIDER_NOT_CONFIGURED" {
		t.Fatal(err)
	}
}

func TestSovitsPrivateBridgeControlsAndLargeWAV(t *testing.T) {
	// >2 MiB base64: the old generic JSON reader incorrectly rejected this.
	wav := sovitsTestWAV(t, 60, 24000)
	calls := 0
	g := sovitsTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Method != "POST" || r.URL.Path != sovitsTestPath+"/tts" || r.Header.Get(sovitsProtocolHeader) != sovitsProtocol || r.Header.Get("Authorization") != "Bearer "+sovitsTestKey || r.Header.Get("X-Client-Request-Id") != "op-sovits" {
			t.Error("private bridge request headers/path invalid")
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body) != 5 || body["voice"] != "宁国女帝" || body["text_lang"] != "zh" || body["sample_rate"] != float64(24000) || body["media_type"] != "base64" {
			t.Error(body)
		}
		sovitsTestEnvelope(w, wav, 24000)
	})
	result, err := g.Generate(context.Background(), sovitsTestRequest())
	if err != nil || result.Outcome != "confirmed_succeeded" || len(result.Artifacts) != 1 || !bytes.Equal(result.Artifacts[0].Data, wav) {
		t.Fatal(err, result.Outcome)
	}
	if calls != 1 || result.ProviderJob.ID != "op-sovits" || result.ProviderJob.OutputSeconds != 60 {
		t.Fatal(calls, result.ProviderJob)
	}
}

func TestSovitsEnglishAndDefaultSampleRate(t *testing.T) {
	g := sovitsTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["text_lang"] != "en" || body["sample_rate"] != float64(24000) {
			t.Error(body)
		}
		sovitsTestEnvelope(w, sovitsTestWAV(t, 1, 24000), 24000)
	})
	r := sovitsTestRequest()
	r.Speech.Text = "Open the gate."
	r.Speech.Language = "English"
	r.Speech.SampleRate = 0
	if _, err := g.Generate(context.Background(), r); err != nil {
		t.Fatal(err)
	}
}

func TestSovitsAmbiguousResponsesRemainUnknownAndSinglePost(t *testing.T) {
	for _, kind := range []string{"native-binary", "missing-protocol", "flat", "empty", "bad-base64", "bad-wav", "wrong-rate", "oversize", "truncated", "500", "redirect", "drop"} {
		t.Run(kind, func(t *testing.T) {
			calls := 0
			g := sovitsTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				switch kind {
				case "native-binary":
					w.Header().Set("Content-Type", "audio/wav")
					_, _ = w.Write(sovitsTestWAV(t, 1, 24000))
				case "missing-protocol":
					w.Header().Del(sovitsProtocolHeader)
					sovitsTestEnvelope(w, sovitsTestWAV(t, 1, 24000), 24000)
				case "flat":
					_ = json.NewEncoder(w).Encode(map[string]any{"audio": base64.StdEncoding.EncodeToString(sovitsTestWAV(t, 1, 24000))})
				case "empty":
					_, _ = w.Write([]byte(`{"code":0}`))
				case "bad-base64":
					_, _ = w.Write([]byte(`{"code":0,"data":{"audio":"?"}}`))
				case "bad-wav":
					sovitsTestEnvelope(w, []byte("RIFF-not-WAV"), 24000)
				case "wrong-rate":
					sovitsTestEnvelope(w, sovitsTestWAV(t, 1, 32000), 32000)
				case "oversize":
					sovitsTestEnvelope(w, make([]byte, sovitsMaxAudioBytes+1), 24000)
				case "truncated":
					w.Header().Set("Content-Length", "1000")
					_, _ = w.Write([]byte(`{"code":0`))
				case "500":
					w.WriteHeader(500)
				case "redirect":
					http.Redirect(w, r, "/other", 307)
				case "drop":
					conn, _, _ := w.(http.Hijacker).Hijack()
					_ = conn.Close()
				}
			})
			_, err := g.Generate(context.Background(), sovitsTestRequest())
			if ge, ok := err.(*Error); !ok || ge.Certainty != "unknown_outcome" {
				t.Fatal(err)
			}
			if calls != 1 {
				t.Fatal("provider POST repeated", calls)
			}
		})
	}
}

func TestSovitsExplicitBridgeRejectionIsConfirmedFailed(t *testing.T) {
	calls := 0
	g := sovitsTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(422)
		_, _ = w.Write([]byte(`{"code":"UPSTREAM_REJECTED","certainty":"confirmed_failed"}`))
	})
	_, err := g.Generate(context.Background(), sovitsTestRequest())
	if ge, ok := err.(*Error); !ok || ge.Certainty != "confirmed_failed" || calls != 1 {
		t.Fatal(err, calls)
	}
}

func TestSovitsWAVIntegrity(t *testing.T) {
	valid := sovitsTestWAV(t, 1, 24000)
	if err := sovitsWAVCheck(valid); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func([]byte) []byte{
		func(b []byte) []byte { return b[:len(b)-2] },
		func(b []byte) []byte { b[4]++; return b },
		func(b []byte) []byte { b[28]++; return b },
		func(b []byte) []byte { b[32]++; return b },
		func(b []byte) []byte { b[40]++; return b },
	} {
		if err := sovitsWAVCheck(mutate(bytes.Clone(valid))); err == nil {
			t.Fatal("malformed WAV accepted")
		}
	}
}
