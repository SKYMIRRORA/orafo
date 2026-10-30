package gateway

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSovitsOriginalReceiptRecoveryIsReadOnly(t *testing.T) {
	var posts, gets, checkpoints atomic.Int32
	wav := sovitsTestWAV(t, 1, 24000)
	g := sovitsRecoveryTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			posts.Add(1)
		} else if r.Method == http.MethodGet {
			gets.Add(1)
			if r.URL.Path != sovitsTestPath+"/operations/op-sovits" || r.ContentLength > 0 || r.Header.Get("Authorization") != "Bearer "+sovitsTestKey || r.Header.Get(sovitsProtocolHeader) != sovitsProtocol || r.Header.Get("X-Client-Request-Id") != "op-sovits" {
				t.Error("recovery did not address the authenticated original operation")
			}
		} else {
			t.Error("unexpected request", r.Method)
		}
		sovitsTestEnvelope(w, wav, 24000)
	})
	r := sovitsTestRequest()
	var original ProviderJob
	r.Checkpoint = func(_ context.Context, job ProviderJob) error { original = job; checkpoints.Add(1); return nil }
	generated, err := g.Generate(context.Background(), r)
	if err != nil || len(generated.Artifacts) != 1 || original.ID != r.OperationID || original.ConfigurationID == "" {
		t.Fatalf("original accepted receipt missing: %+v %v", original, err)
	}
	// The worker's inline result/spool can disappear after this durable checkpoint.
	// Resume must use that receipt; no new generation or acceptance checkpoint.
	r.Checkpoint = func(context.Context, ProviderJob) error {
		t.Error("recovery checkpointed as new acceptance")
		return errors.New("unexpected checkpoint")
	}
	recovered, err := g.ResumeProvider(context.Background(), r, original)
	if err != nil || recovered.Outcome != "confirmed_succeeded" || len(recovered.Artifacts) != 1 || !bytes.Equal(recovered.Artifacts[0].Data, wav) {
		t.Fatalf("original inline receipt could not be recovered: %v %+v", err, recovered)
	}
	if posts.Load() != 1 || gets.Load() != 1 || checkpoints.Load() != 2 || recovered.ProviderJob.ID != original.ID || recovered.ProviderJob.ConfigurationID != original.ConfigurationID || recovered.ProviderJob.DownloadURL != "" || recovered.ProviderJob.OutputSeconds != 1 {
		t.Fatal("recovery changed receipt or dispatched again", posts.Load(), gets.Load(), checkpoints.Load(), recovered.ProviderJob)
	}
	if recovered.UsageCertainty != generated.UsageCertainty || recovered.Artifacts[0].Provenance["characters"] != generated.Artifacts[0].Provenance["characters"] {
		t.Fatal("recovery changed original usage basis")
	}
}

func TestSovitsRecoveryKeepsPendingReceiptForUnconfirmedReads(t *testing.T) {
	for _, scenario := range []string{"missing", "unknown", "wrong-rate", "truncated", "missing-protocol", "redirect"} {
		t.Run(scenario, func(t *testing.T) {
			var posts, gets atomic.Int32
			g := sovitsRecoveryTestGateway(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					posts.Add(1)
					t.Error("recovery must never POST")
					return
				}
				gets.Add(1)
				switch scenario {
				case "missing":
					w.WriteHeader(404)
				case "unknown":
					w.WriteHeader(502)
				case "wrong-rate":
					sovitsTestEnvelope(w, sovitsTestWAV(t, 1, 32000), 32000)
				case "truncated":
					w.Header().Set("Content-Length", "1000")
					_, _ = w.Write([]byte(`{"code":0`))
				case "missing-protocol":
					w.Header().Del(sovitsProtocolHeader)
					sovitsTestEnvelope(w, sovitsTestWAV(t, 1, 24000), 24000)
				case "redirect":
					http.Redirect(w, r, "/new-generation", 307)
				}
			})
			r := sovitsTestRequest()
			job := ProviderJob{ConfigurationID: channelFingerprint(g.AudioSovits), Kind: "gptsovits-tts", ID: r.OperationID, Characters: len([]rune(r.Speech.Text)), RequestHash: sovitsRequestHash(sovitsBody(r))}
			result, err := g.ResumeProvider(context.Background(), r, job)
			var ge *Error
			if !errors.As(err, &ge) || ge.Certainty != "accepted_pending" || len(result.Artifacts) != 0 || result.ProviderJob == nil || *result.ProviderJob != job || result.Outcome != "unknown_outcome" || posts.Load() != 0 || gets.Load() != 1 {
				t.Fatalf("unconfirmed read did not preserve original pending receipt: %v %+v posts=%d gets=%d", err, result, posts.Load(), gets.Load())
			}
		})
	}
}

func TestSovitsRecoveryRejectsChangedRequestOrConfigurationBeforeGET(t *testing.T) {
	for _, scenario := range []string{"operation", "operation-path", "model", "modality", "missing-speech", "key", "bridge-version", "voice-removed", "characters", "billing-track-collision"} {
		t.Run(scenario, func(t *testing.T) {
			var calls atomic.Int32
			g := sovitsRecoveryTestGateway(t, func(http.ResponseWriter, *http.Request) { calls.Add(1) })
			r := sovitsTestRequest()
			job := ProviderJob{ConfigurationID: channelFingerprint(g.AudioSovits), Kind: "gptsovits-tts", ID: r.OperationID, Characters: len([]rune(r.Speech.Text)), RequestHash: sovitsRequestHash(sovitsBody(r))}
			switch scenario {
			case "operation":
				r.OperationID = "different-original"
			case "operation-path":
				r.OperationID = "../different"
				job.ID = r.OperationID
			case "model":
				r.Speech.Model = "minimax-speech-2.8-hd"
			case "modality":
				r.Modality = "video"
			case "missing-speech":
				r.Speech = nil
			case "key":
				g.AudioSovits.APIKey = strings.Repeat("x", 40)
			case "bridge-version":
				g.AudioSovits.Endpoint = strings.TrimSuffix(g.AudioSovits.Endpoint, strings.Repeat("a", 64)) + strings.Repeat("b", 64)
			case "voice-removed":
				g.AudioSovitsVoices = []string{"different"}
			case "characters":
				job.Characters++
			case "billing-track-collision":
				g.billingTracks = map[string]DualTrack{"audio.tts": {Subscription: g.AudioSovits}}
				g.AudioSovits.APIKey = strings.Repeat("x", 40)
			}
			result, err := g.ResumeProvider(context.Background(), r, job)
			var ge *Error
			if !errors.As(err, &ge) || ge.Certainty != "accepted_pending" || len(result.Artifacts) != 0 || result.ProviderJob == nil || *result.ProviderJob != job || calls.Load() != 0 {
				t.Fatalf("changed original was dispatched: %v %+v calls=%d", err, result, calls.Load())
			}
		})
	}
}
