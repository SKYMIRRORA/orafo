package gateway

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func sovitsRecoveryTestGateway(t *testing.T, handler http.HandlerFunc) *Gateway {
	return sovitsTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			w.Header().Set(sovitsRequestHashHeader, r.Header.Get(sovitsRequestHashHeader))
		}
		handler(w, r)
	})
}

func TestSovitsOriginalReceiptSurvivesLostResponseAndOnlyGetsCachedAudio(t *testing.T) {
	var posts, gets, checkpoints int
	var saved ProviderJob
	wav := sovitsTestWAV(t, 1, 24000)
	g := sovitsRecoveryTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			posts++
			if saved.ID == "" || checkpoints != 1 {
				t.Error("original retrieval identity was not persisted before dispatch")
			}
			// The engine result has been cached, but the downstream response is
			// lost. A GET must recover these exact bytes, never another POST.
			connection, _, _ := w.(http.Hijacker).Hijack()
			_ = connection.Close()
			return
		}
		gets++
		if r.Method != "GET" || r.URL.Path != sovitsTestPath+"/operations/op-sovits" || r.Header.Get(sovitsRequestHashHeader) != saved.RequestHash || r.Header.Get("X-Client-Request-Id") != saved.ID || r.Header.Get("Authorization") != "Bearer "+sovitsTestKey || r.ContentLength != 0 {
			t.Error("recovery did not use the original authenticated read-only receipt", r.Method, r.URL.Path)
		}
		sovitsTestEnvelope(w, wav, 24000)
	})
	r := sovitsTestRequest()
	r.Checkpoint = func(_ context.Context, job ProviderJob) error {
		checkpoints++
		saved = job
		return nil
	}
	result, err := g.Generate(context.Background(), r)
	if ge, ok := err.(*Error); !ok || ge.Certainty != "unknown_outcome" || result.ProviderJob == nil || *result.ProviderJob != saved || posts != 1 || len(saved.RequestHash) != 64 {
		t.Fatal("lost response did not preserve original receipt", result, err)
	}
	// Simulate restart: only the serialized original request and private job
	// survive. Resume does not need a dispatch/checkpoint callback.
	jobRaw, _ := json.Marshal(saved)
	var persisted ProviderJob
	_ = json.Unmarshal(jobRaw, &persisted)
	r.Checkpoint = nil
	for i := 0; i < 2; i++ {
		recovered, e := g.ResumeProvider(context.Background(), r, persisted)
		if e != nil || recovered.Outcome != "confirmed_succeeded" || recovered.ProviderJob.ID != saved.ID || len(recovered.Artifacts) != 1 || !bytes.Equal(recovered.Artifacts[0].Data, wav) || recovered.ProviderJob.OutputSeconds != 1 || recovered.UsageCertainty != "characters_known_price_unknown" || recovered.ProviderJob.Characters != saved.Characters {
			t.Fatal(recovered, e)
		}
	}
	if posts != 1 || gets != 2 || checkpoints != 1 {
		t.Fatal("recovery redispatched or changed the original receipt", posts, gets, checkpoints)
	}
}

func TestSovitsCheckpointFailurePreventsDispatch(t *testing.T) {
	calls := 0
	g := sovitsRecoveryTestGateway(t, func(http.ResponseWriter, *http.Request) { calls++ })
	r := sovitsTestRequest()
	r.Checkpoint = func(context.Context, ProviderJob) error { return errors.New("storage unavailable") }
	result, err := g.Generate(context.Background(), r)
	if ge, ok := err.(*Error); !ok || ge.Certainty != "not_dispatched" || result.ProviderJob != nil || calls != 0 {
		t.Fatal(result, err, calls)
	}
}

func TestSovitsExplicitDispatchRejectionKeepsResultAndErrorConsistent(t *testing.T) {
	posts, checkpoints := 0, 0
	g := sovitsRecoveryTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			t.Error("dispatch unexpectedly retrieved or retried", r.Method)
		}
		posts++
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"code":"ORIGINAL_REQUEST_REJECTED","certainty":"confirmed_failed"}`))
	})
	r := sovitsTestRequest()
	r.Checkpoint = func(context.Context, ProviderJob) error { checkpoints++; return nil }
	result, err := g.Generate(context.Background(), r)
	if ge, ok := err.(*Error); !ok || ge.Certainty != "confirmed_failed" || result.Outcome != "confirmed_failed" || result.ProviderJob == nil || posts != 1 || checkpoints != 1 || len(result.Artifacts) != 0 {
		t.Fatal("dispatch rejection left contradictory outcome or retried", result, err, posts, checkpoints)
	}
}

func TestSovitsRecoveryRequiresOriginalConfigurationAndRequest(t *testing.T) {
	for _, kind := range []string{"configuration", "operation", "text", "voice", "rate", "language", "invalid-language", "format", "model", "legacy-no-hash", "nil-speech"} {
		t.Run(kind, func(t *testing.T) {
			calls := 0
			g := sovitsRecoveryTestGateway(t, func(http.ResponseWriter, *http.Request) { calls++ })
			r := sovitsTestRequest()
			job := ProviderJob{Kind: "gptsovits-tts", ID: r.OperationID, ConfigurationID: channelFingerprint(g.AudioSovits), RequestHash: sovitsRequestHash(sovitsBody(r)), Characters: len([]rune(r.Speech.Text))}
			switch kind {
			case "configuration":
				g.AudioSovits.APIKey += "changed"
			case "operation":
				r.OperationID = "another-operation"
			case "text":
				r.Speech.Text += "changed"
			case "voice":
				r.Speech.Voice = "v1"
			case "rate":
				r.Speech.SampleRate = 32000
			case "language":
				r.Speech.Language = "English"
			case "invalid-language":
				r.Speech.Language = "Japanese"
			case "format":
				r.Speech.Format = "mp3"
			case "model":
				r.Speech.Model = "other-model"
			case "legacy-no-hash":
				job.RequestHash = ""
			case "nil-speech":
				r.Speech = nil
			}
			result, err := g.ResumeProvider(context.Background(), r, job)
			if ge, ok := err.(*Error); !ok || ge.Certainty != "accepted_pending" || result.ProviderJob.ID != job.ID || calls != 0 {
				t.Fatal(result, err, calls)
			}
		})
	}
}

func TestSovitsRecoveryUnknownsNeverBecomeFailureOrAnotherPost(t *testing.T) {
	for _, kind := range []string{"404", "202", "409", "401", "500", "502", "wrong-422", "missing-protocol", "missing-hash", "wrong-hash", "bad-wav", "wrong-rate", "redirect", "drop"} {
		t.Run(kind, func(t *testing.T) {
			calls := 0
			g := sovitsRecoveryTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Method != "GET" {
					t.Error("recovery dispatched", r.Method)
				}
				switch kind {
				case "404":
					w.WriteHeader(404)
				case "202":
					w.WriteHeader(202)
					sovitsTestEnvelope(w, sovitsTestWAV(t, 1, 24000), 24000)
				case "409":
					w.WriteHeader(409)
				case "401":
					w.WriteHeader(401)
				case "500":
					w.WriteHeader(500)
				case "502":
					w.WriteHeader(502)
				case "wrong-422":
					w.WriteHeader(422)
					_, _ = w.Write([]byte(`{"code":"unrelated","certainty":"confirmed_failed"}`))
				case "missing-protocol":
					w.Header().Del(sovitsProtocolHeader)
					sovitsTestEnvelope(w, sovitsTestWAV(t, 1, 24000), 24000)
				case "missing-hash":
					w.Header().Del(sovitsRequestHashHeader)
					sovitsTestEnvelope(w, sovitsTestWAV(t, 1, 24000), 24000)
				case "wrong-hash":
					w.Header().Set(sovitsRequestHashHeader, strings.Repeat("0", 64))
					sovitsTestEnvelope(w, sovitsTestWAV(t, 1, 24000), 24000)
				case "bad-wav":
					sovitsTestEnvelope(w, []byte("not audio"), 24000)
				case "wrong-rate":
					sovitsTestEnvelope(w, sovitsTestWAV(t, 1, 32000), 32000)
				case "redirect":
					http.Redirect(w, r, "/other", 307)
				case "drop":
					conn, _, _ := w.(http.Hijacker).Hijack()
					_ = conn.Close()
				}
			})
			r := sovitsTestRequest()
			job := ProviderJob{Kind: "gptsovits-tts", ID: r.OperationID, ConfigurationID: channelFingerprint(g.AudioSovits), RequestHash: sovitsRequestHash(sovitsBody(r)), Characters: len([]rune(r.Speech.Text))}
			result, err := g.ResumeProvider(context.Background(), r, job)
			if ge, ok := err.(*Error); !ok || ge.Certainty != "accepted_pending" || result.Outcome == "confirmed_failed" || len(result.Artifacts) != 0 || calls != 1 {
				t.Fatal(result, err, calls)
			}
		})
	}
}

func TestSovitsRecoverySettlesOnlyExplicitOriginalJournalRejection(t *testing.T) {
	g := sovitsRecoveryTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error(r.Method)
		}
		w.WriteHeader(422)
		_, _ = w.Write([]byte(`{"code":"ORIGINAL_REQUEST_REJECTED","certainty":"confirmed_failed"}`))
	})
	r := sovitsTestRequest()
	job := ProviderJob{Kind: "gptsovits-tts", ID: r.OperationID, ConfigurationID: channelFingerprint(g.AudioSovits), RequestHash: sovitsRequestHash(sovitsBody(r)), Characters: len([]rune(r.Speech.Text))}
	result, err := g.ResumeProvider(context.Background(), r, job)
	if ge, ok := err.(*Error); !ok || ge.Certainty != "confirmed_failed" || result.Outcome != "confirmed_failed" {
		t.Fatal(result, err)
	}
}

func TestSovitsRequestHashMatchesPythonCanonicalUnicodeAndDefaults(t *testing.T) {
	r := sovitsTestRequest()
	r.Speech.Text = "中<>&\u2028\u2029\\u2028\n\""
	want := "{\"media_type\":\"base64\",\"sample_rate\":24000,\"text\":\"中<>&\u2028\u2029\\\\u2028\\n\\\"\",\"text_lang\":\"zh\",\"voice\":\"宁国女帝\"}"
	if actual := sovitsRequestHash(sovitsBody(r)); actual != fmt.Sprintf("%x", sha256.Sum256([]byte(want))) {
		t.Fatal("Python canonical digest mismatch", actual)
	}
	r.Speech.SampleRate, r.Speech.Format = 0, ""
	if sovitsRequestHash(sovitsBody(r)) != fmt.Sprintf("%x", sha256.Sum256([]byte(want))) {
		t.Fatal("equivalent defaults changed request identity")
	}
	job := ProviderJob{Kind: "gptsovits-tts", ID: r.OperationID, RequestHash: strings.Repeat("0", 64)}
	if SovitsReceiptMatches(r, job) {
		t.Fatal("caller hash trusted without matching original material")
	}
}
