package harness

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"orafo/internal/gateway"
)

func TestBuiltinDraftRevisionKeepsPublishedOriginal(t *testing.T) {
	old, err := ResolveSkill("orafo.research-draft@1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	// Hash captured from the original immutable dependency lock in the real
	// 2026-09-21 Run, not recomputed from the new implementation as an expectation.
	if methodSkillHash(old) != "59410934b89ea03a73ca7df892543c84e4c5242e05a2c865e7cff2b68f8af58d" {
		t.Fatal("published 1.0.0 changed, invalidating historical dependency locks")
	}
	next, err := ResolveSkill("orafo.research-draft@1.0.1")
	if err != nil {
		t.Fatal(err)
	}
	if methodSkillHash(next) == methodSkillHash(old) || !reflect.DeepEqual(next.Tools, old.Tools) || !reflect.DeepEqual(next.Capabilities, old.Capabilities) || !reflect.DeepEqual(next.Checks, old.Checks) {
		t.Fatal("revision must change its source identity without granting tools or claiming new quality validators")
	}
	if next.Verification != "adapter_implemented_live_unverified" {
		t.Fatal("prompt wording is not creative quality verification")
	}
}

func TestBuiltinDraftPGExplicitRevisionKeepsOriginalRequest(t *testing.T) {
	f := newPromptFixture(t)
	ctx := context.Background()
	var mu sync.Mutex
	var sent []gateway.Request
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []gateway.Message `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		mu.Lock()
		sent = append(sent, gateway.Request{Messages: body.Messages})
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "explicit-mock-draft-revision", "choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "EXPLICIT MOCK: candidate transport only, no creative-quality claim."}, "finish_reason": "stop"}}, "usage": map[string]int{"prompt_tokens": 19, "completion_tokens": 12}})
	}))
	defer server.Close()
	f.a.Gateway.Text = gateway.Channel{Endpoint: server.URL, Model: "explicit-mock-text", APIKey: "test-only", AllowHTTP: true}
	f.a.Gateway.Client = server.Client()
	old, _ := ResolveSkill("orafo.research-draft@1.0.0")
	next, _ := ResolveSkill("orafo.research-draft@1.0.1")
	install := methodEnabled(t, f, old)
	before := methodHTTPRun(t, f, old, install)
	expectedVersions := map[string]string{}
	for _, builtin := range BuiltinSkills() {
		if builtin.ID == old.ID {
			if expectedVersions[builtin.Version] != "" {
				t.Fatal("published registry duplicated an explicit version", builtin.Version)
			}
			expectedVersions[builtin.Version] = methodSkillHash(builtin)
		}
	}
	versions, cursor := map[string]string{}, ""
	for {
		page, err := f.a.Repo.MethodSourcePage(ctx, f.scope, old.ID, cursor)
		if err != nil {
			t.Fatal(err)
		}
		for _, version := range page.Versions {
			if version.ID != old.ID || versions[version.Version] != "" {
				t.Fatal("version page returned another method or duplicate revision", version.ID, version.Version)
			}
			versions[version.Version] = methodSkillHash(version)
		}
		if page.NextCursor == "" {
			break
		}
		if page.NextCursor == cursor {
			t.Fatal("explicit builtin revision pagination did not advance")
		}
		cursor = page.NextCursor
	}
	if !reflect.DeepEqual(versions, expectedVersions) {
		t.Fatal("all exact builtin revisions and immutable definitions must be selectable", versions, expectedVersions)
	}
	unchanged, err := f.a.Repo.MethodInstalls(ctx, f.scope, f.a.Gateway)
	if err != nil || len(unchanged) != 1 || unchanged[0].Install.SelectedVersion != "1.0.0" || unchanged[0].Install.DependencyLockID != install.DependencyLockID {
		t.Fatal("listing a new revision silently changed the installation", unchanged, err)
	}
	selected := methodApply(t, f, methodPreviewCommand(t, f, "install.select_version", install.InstallID, methodRef(next)))
	after := methodHTTPRun(t, f, next, selected)
	for index, run := range []Run{before, after} {
		if _, err = f.a.Repo.Transition(ctx, run.ID, Running, ""); err != nil {
			t.Fatal(err)
		}
		out, err := f.a.executeStep(ctx, StepInput{RunID: run.ID, Step: 1})
		if err != nil || out.Outcome != "completed" {
			t.Fatal(out, err)
		}
		stored, err := f.a.Repo.Get(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		expected := []Skill{old, next}[index]
		if stored.Method.SkillRef != methodRef(expected) || stored.Method.DependencyLock.Skill.Instructions != expected.Instructions {
			t.Fatal("accepted Run lost its fixed source")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sent) != 2 {
		t.Fatalf("expected exactly one mock call per explicit Run, got %d", len(sent))
	}
	for index, request := range sent {
		expected := []Skill{old, next}[index]
		body := string(marshal(request.Messages))
		if !strings.Contains(body, expected.Instructions) || !strings.Contains(body, "按原固定来源写候选") {
			t.Fatal("actual HTTP request lost the chosen revision or user goal")
		}
		if index == 0 && strings.Contains(body, next.Instructions) {
			t.Fatal("new instructions entered a previously accepted Run")
		}
	}
}
