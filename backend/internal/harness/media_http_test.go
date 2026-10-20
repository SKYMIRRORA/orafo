package harness

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"orafo/internal/gateway"
	"strings"
	"testing"
)

func TestMediaHTTPAdmissionFreezesRecipeAndRejectsTicketInjection(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	id := create("target")
	g := &gateway.Gateway{Speech: gateway.Channel{Endpoint: "https://example.invalid", Model: "qwen3-tts-flash", APIKey: "mock-contract-only"}, SpeechProtocol: "dashscope"}
	svc := NewService(store.Pool, nil, g)
	svc.SetAuthorize(func(r *http.Request) (string, string, error) {
		var role string
		e := store.Pool.QueryRow(r.Context(), `SELECT role FROM memberships WHERE user_id=$1`, p.UserID).Scan(&role)
		if e != nil || r.Method != "GET" && role != "owner" && role != "editor" {
			return "", "", &RuntimeError{"AUTH_REVOKED", "read only"}
		}
		return p.WorkspaceID, p.UserID, nil
	})
	svc.SetProjectAccess(a.Authorize)
	in := CreateRunRequest{ID: uuid.NewString(), ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: id, Goal: "原文 TTS", Mode: "delegate", Modality: "speech", Speech: &gateway.SpeechInput{Text: "不改变这段文字。", Voice: "Cherry", Language: "Chinese"}, Budget: Budget{MaxSteps: 1, MaxAudio: 1, MaxOutputTokens: 1, MaxDurationSeconds: 600}}
	send := func(value any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(value)
		req := httptest.NewRequest("POST", "/runs", bytes.NewReader(raw))
		rec := httptest.NewRecorder()
		svc.Handler().ServeHTTP(rec, req)
		return rec
	}
	if rec := send(in); rec.Code != 202 {
		t.Fatal(rec.Code, rec.Body.String())
	}
	stored, e := svc.Repo.Get(context.Background(), in.ID)
	if e != nil || stored.Speech == nil || stored.Speech.Text != in.Speech.Text || stored.Budget.MaxAudio != 1 || stored.Modality != "speech" {
		t.Fatal("recipe not frozen", e)
	}
	if rec := send(in); rec.Code != 202 {
		t.Fatal("idempotent create failed", rec.Code)
	}
	changed := in
	changed.Speech = &gateway.SpeechInput{Text: "changed", Voice: "Cherry", Language: "Chinese"}
	if rec := send(changed); rec.Code != 409 {
		t.Fatal("same run changed recipe", rec.Code)
	}
	raw := map[string]any{}
	json.Unmarshal(marshal(in), &raw)
	raw["id"] = uuid.NewString()
	raw["providerJob"] = map[string]any{"id": "user-supplied"}
	if rec := send(raw); rec.Code != 400 || !strings.Contains(rec.Body.String(), "INVALID_JSON") {
		t.Fatal("ticket injection accepted", rec.Code)
	}
	zero := in
	zero.ID = uuid.NewString()
	zero.Budget.MaxAudio = 0
	if rec := send(zero); rec.Code != 400 {
		t.Fatal("quantity missing accepted", rec.Code)
	}
	wrong := in
	wrong.ID = uuid.NewString()
	wrong.Video = &gateway.VideoInput{DurationSeconds: 4, Resolution: "768P", Ratio: "16:9"}
	if rec := send(wrong); rec.Code != 400 {
		t.Fatal("mixed media silently accepted", rec.Code)
	}
	_, e = store.Pool.Exec(context.Background(), `UPDATE memberships SET role='reviewer' WHERE user_id=$1`, p.UserID)
	if e != nil {
		t.Fatal(e)
	}
	in.ID = uuid.NewString()
	if rec := send(in); rec.Code != 403 {
		t.Fatal("reviewer started generation", rec.Code)
	}
}
