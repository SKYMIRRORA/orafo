package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestFixedVideoFrameDoesNotBecomeSpeechControl(t *testing.T) {
	f := newRefRuntimeFixture(t, "fixed")
	ctx := context.Background()
	var spec domain.ReferenceSpec
	var raw []byte
	if err := f.s.Pool.QueryRow(ctx, `SELECT spec FROM reference_bindings WHERE id=$1`, f.binding).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	spec.Role = "firstFrame"
	f.command(t, "reference.update", domain.Row{"id": f.binding, "spec": spec}, map[string]int64{f.binding: 1, f.source: spec.SourceRevision})
	var before string
	if err := f.s.Pool.QueryRow(ctx, `SELECT row_to_json(r)::text FROM reference_bindings r WHERE id=$1`, f.binding).Scan(&before); err != nil {
		t.Fatal(err)
	}
	f.a.Gateway.Video = gateway.Channel{Endpoint: "https://example.invalid/v2", Model: "MiniMax-H3", APIKey: "fixture-only"}
	f.a.Gateway.VideoProtocol = "minimax"
	video := f.request(t)
	video.Modality, video.ExpectedReferenceModel, video.Size = "video", "MiniMax-H3", ""
	video.ReferenceInputs[0].ExpectedRevision = 2
	video.Budget.MaxImages, video.Budget.MaxVideos = 0, 1
	video.Video = &gateway.VideoInput{DurationSeconds: 5, Resolution: "768P", Ratio: "adaptive"}
	if response := f.send(video); response.Code != 202 {
		t.Fatal("fixed video admission", response.Code, response.Body.String())
	}
	var posts atomic.Int32
	var server *httptest.Server
	const line = "我找不到家了。"
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			w.Write(mediaTestWAV())
			return
		}
		posts.Add(1)
		var body struct {
			Input struct {
				Text, Voice string
				Language    string `json:"language_type"`
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Input.Text != line || body.Input.Voice != "Cherry" || body.Input.Language != "Chinese" {
			t.Errorf("TTS must receive only the actual spoken line: %+v %v", body, err)
		}
		json.NewEncoder(w).Encode(domain.Row{"request_id": "same-shot-speech", "output": domain.Row{"audio": domain.Row{"url": server.URL + "/speech.wav"}}})
	}))
	t.Cleanup(server.Close)
	f.a.Gateway.Speech = gateway.Channel{Endpoint: server.URL, Model: "qwen3-tts-flash", APIKey: "fixture-only", AllowHTTP: true}
	f.a.Gateway.SpeechProtocol = "dashscope"
	f.a.Gateway.DownloadClient = server.Client()
	speech := CreateRunRequest{ID: uuid.NewString(), ProjectID: f.project.ID, BranchID: f.project.BranchID, TargetObjectID: f.target, Goal: line, Modality: "speech", Mode: "delegate", Speech: &gateway.SpeechInput{Text: line, Voice: "Cherry", Language: "Chinese"}, Budget: Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 1, MaxDurationSeconds: 60}}
	run := f.start(t, speech)
	step, err := f.a.ExecuteStep(ctx, StepInput{RunID: run.ID, Step: 1})
	if err != nil || step.Outcome != "completed" || posts.Load() != 1 || f.calls.Load() != 0 {
		t.Fatal("same-shot speech blocked or unexpected image dispatch", step, err, posts.Load(), f.calls.Load())
	}
	var after string
	if err = f.s.Pool.QueryRow(ctx, `SELECT row_to_json(r)::text FROM reference_bindings r WHERE id=$1`, f.binding).Scan(&after); err != nil || after != before {
		t.Fatal("speech altered or removed the fixed video binding", err)
	}
	// Explicitly claiming that the image is a speech control must still fail at
	// admission; the implicit, modality-inapplicable binding is the only skip.
	wrong := speech
	wrong.ID, wrong.ReferenceInputs = uuid.NewString(), []ReferenceInputSelection{{f.binding, 2}}
	wrong.ExpectedReferenceModel, wrong.ExpectedBriefDigest = video.ExpectedReferenceModel, video.ExpectedBriefDigest
	if response := f.send(wrong); response.Code < 400 || !strings.Contains(response.Body.String(), "CONTROL_UNSUPPORTED") {
		t.Fatal("explicit image-as-speech selection accepted", response.Code, response.Body.String())
	}
	// Other unsupported image-control roles retain their previous fail-closed
	// semantics; do not hide them under a broad `speech ignores references` rule.
	spec.Role = "identity"
	f.command(t, "reference.update", domain.Row{"id": f.binding, "spec": spec}, map[string]int64{f.binding: 2, f.source: spec.SourceRevision})
	speech.ID = uuid.NewString()
	blocked := f.start(t, speech)
	step, err = f.a.ExecuteStep(ctx, StepInput{RunID: blocked.ID, Step: 1})
	if err != nil || step.Outcome != "requires_input" || !strings.Contains(step.Reason, "CONTROL_UNSUPPORTED") || posts.Load() != 1 {
		t.Fatal("unrelated unsupported control silently dropped", step, err, posts.Load())
	}
	spec.Role, spec.Polarity = "firstFrame", "exclude"
	f.command(t, "reference.update", domain.Row{"id": f.binding, "spec": spec}, map[string]int64{f.binding: 3, f.source: spec.SourceRevision})
	speech.ID = uuid.NewString()
	blocked = f.start(t, speech)
	step, err = f.a.ExecuteStep(ctx, StepInput{RunID: blocked.ID, Step: 1})
	if err != nil || step.Outcome != "requires_input" || !strings.Contains(step.Reason, "CONTROL_UNSUPPORTED") || posts.Load() != 1 {
		t.Fatal("negative first-frame constraint silently dropped", step, err, posts.Load())
	}
}
