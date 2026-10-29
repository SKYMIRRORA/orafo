package harness

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"orafo/internal/creativeteam"
	"orafo/internal/domain"
	"orafo/internal/gateway"
)

func TestAgentMediaExactSpeechAndDeadlineIntersection(t *testing.T) {
	var definition creativeteam.Definition
	for _, p := range creativeteam.Catalog().Personas {
		if p.PersonaID == "voice_director" {
			definition = p.Definition
		}
	}
	definition.MediaLimits = &creativeteam.MediaLimits{MaxSpeechCharacters: 600, MaxDurationSeconds: 1800}
	definition.Limits["deadlineMs"] = 120000
	binding := AgentMediaBindingV1{Definition: definition, Source: AgentMediaSourceV1{Data: json.RawMessage(`{"source":"真实源"}`)}}
	in := AgentMediaPrepareRequestV1{RunID: "22222222-2222-4222-8222-222222222222", CommandID: "11111111-1111-4111-8111-111111111111", ProjectID: "33333333-3333-4333-8333-333333333333", BranchID: "44444444-4444-4444-8444-444444444444", TargetObjectID: "55555555-5555-4555-8555-555555555555", Modality: "speech", Goal: "为此对象生成一句配音"}
	// Only the exact spoken text is sent to TTS; professional instructions stay
	// in immutable provenance and cannot become additional spoken dialogue.
	in.Speech = &gateway.SpeechInput{Text: "你好，世界。", Voice: "Cherry", Language: "Chinese"}
	base, err := buildAgentMediaRequest(in, binding)
	if err != nil || base.Budget.MaxDurationSeconds != 120 || base.Budget.MaxSteps != 1 || base.Budget.MaxAudio != 1 || base.Budget.MaxImages != 0 || base.Speech.Text != in.Speech.Text {
		t.Fatalf("speech recipe changed: %+v %v", base, err)
	}
	if strings.Contains(base.Speech.Text, definition.ProfessionalPrompt) {
		t.Fatal("professional policy leaked into spoken text")
	}
	definition.Limits["deadlineMs"] = 999
	binding.Definition = definition
	if _, err = buildAgentMediaRequest(in, binding); err == nil {
		t.Fatal("subsecond configured deadline expanded")
	}
}

func TestAgentMediaPublicRunHasOnlyBoundedProvenance(t *testing.T) {
	run := Run{AgentMedia: &AgentMediaBindingV1{SchemaVersion: 1, Kind: AgentMediaKindV1, PersonaID: "art", InputDigest: strings.Repeat("a", 64), Definition: creativeteam.Definition{ProfessionalPrompt: "private-role-material"}, Source: AgentMediaSourceV1{Data: json.RawMessage(`{"private":"source-body"}`)}}}
	raw, err := json.Marshal(publicRuntimeValue(run))
	if err != nil || strings.Contains(string(raw), "private-role-material") || strings.Contains(string(raw), "source-body") {
		t.Fatalf("private binding disclosed: %v", err)
	}
	var value map[string]any
	if err = json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	meta := value["agentMedia"].(map[string]any)
	if meta["personaId"] != "art" || meta["inputDigest"] != strings.Repeat("a", 64) || meta["definition"] != nil || meta["source"] != nil {
		t.Fatal("bounded original identity missing or private fields retained")
	}
}

func TestAgentMediaStorageUncertaintyCannotLookLikeRejectedCreation(t *testing.T) {
	for _, row := range []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"commit receipt lost", errors.New("private driver failure"), 503, "AGENT_MEDIA_OUTCOME_UNKNOWN"},
		{"current membership revoked", domain.E("forbidden", "membership revoked"), 403, "forbidden"},
		{"different fixed request", agentMediaError("IDEMPOTENCY_CONFLICT", "fixed identity conflict"), 409, "AGENT_MEDIA_IDEMPOTENCY_CONFLICT"},
	} {
		t.Run(row.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			writeAgentMediaError(w, row.err)
			var body map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			envelope, _ := body["error"].(map[string]any)
			if w.Code != row.status || envelope["code"] != row.code || strings.Contains(w.Body.String(), "private driver failure") {
				t.Fatalf("unsafe receipt classification: %d %s", w.Code, w.Body.String())
			}
		})
	}
	w := httptest.NewRecorder()
	writeAgentMediaOutcomeUnknown(w)
	if w.Code != 503 || strings.Contains(w.Body.String(), "NOT_FOUND") {
		t.Fatal("post-commit read absence was presented as definite rejection")
	}
}

func TestAgentMediaAdmissionLookupUncertaintyKeepsOriginalIDs(t *testing.T) {
	for _, row := range []struct {
		name     string
		creation error
		lookup   error
		status   int
		code     string
	}{
		{"conflict but unreadable original", domain.E("conflict", "known conflict"), errors.New("private lookup SQL"), 503, "AGENT_MEDIA_OUTCOME_UNKNOWN"},
		{"revoked but timed out original", domain.E("forbidden", "known denial"), context.DeadlineExceeded, 503, "AGENT_MEDIA_OUTCOME_UNKNOWN"},
		{"authoritative absence and conflict", domain.E("conflict", "known conflict"), pgx.ErrNoRows, 409, "conflict"},
		{"authoritative absence and denial", domain.E("forbidden", "known denial"), errors.Join(pgx.ErrNoRows, errors.New("private lookup SQL")), 403, "forbidden"},
		{"authoritative absence but lost commit", errors.New("private commit SQL"), pgx.ErrNoRows, 503, "AGENT_MEDIA_OUTCOME_UNKNOWN"},
	} {
		t.Run(row.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			writeAgentMediaAdmissionLookupError(response, row.creation, row.lookup)
			var body map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			envelope, _ := body["error"].(map[string]any)
			if response.Code != row.status || envelope["code"] != row.code || strings.Contains(response.Body.String(), "private") {
				t.Fatalf("unsafe concurrent admission receipt: %d %s", response.Code, response.Body.String())
			}
		})
	}
}
