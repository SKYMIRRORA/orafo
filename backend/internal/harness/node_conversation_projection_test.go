package harness

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"orafo/internal/domain"
)

func TestNodeConversationUnimportedLegacySurvivesShortProjectSave(t *testing.T) {
	a, store, p, project, create := productionFixture(t)
	ctx := context.Background()
	source, target := create("legacy script source"), create("legacy node target")
	messages := []CanvasConversationTurnV1{}
	for i := 0; i < 43; i++ {
		messages = append(messages, CanvasConversationTurnV1{Role: "user", Text: fmt.Sprintf("原要求 %d", i)}, CanvasConversationTurnV1{Role: "agent", Text: fmt.Sprintf("完整原答复 %d", i)})
	}
	messages[0].Text = strings.Repeat("未迁移原始长消息🙂\n", 1000)
	old := map[string]any{"format": "orafo-script-v1", "text": "原正文", "messages": messages, "studio": map[string]any{
		"conversationHeads":   map[string]any{source: map[string]any{"id": "topic-script"}, target: map[string]any{"id": "topic-node"}},
		"nodeSessions":        map[string]any{target: map[string]any{"messages": messages}},
		"conversationHistory": []any{map[string]any{"id": "topic-archived", "cardId": target, "messages": messages}},
	}}
	if _, err := store.Pool.Exec(ctx, `UPDATE creative_entities SET content=$2,properties=jsonb_build_object('tags',jsonb_build_array('orafo:story')) WHERE id=$1`, source, string(marshal(old))); err != nil {
		t.Fatal(err)
	}
	var canonical int
	if err := store.Pool.QueryRow(ctx, `SELECT count(*) FROM node_conversation_turns`).Scan(&canonical); err != nil || canonical != 0 {
		t.Fatal("fixture already imported", canonical, err)
	}
	short := map[string]any{"format": "orafo-script-v1", "text": "普通正文编辑照常保存", "messages": messages[len(messages)-1:], "studio": map[string]any{
		"conversationHeads": map[string]any{source: map[string]any{"id": "topic-script"}, target: map[string]any{"id": "topic-node"}},
		"nodeSessions":      map[string]any{target: map[string]any{"messages": messages[len(messages)-1:]}}, "conversationHistory": []any{},
	}}
	command := domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: "entity.update", WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{source}}, ExpectedRevisions: map[string]int64{source: 1}, Payload: marshal(domain.Row{"id": source, "content": string(marshal(short))})}
	for i := 0; i < 2; i++ {
		result, err := store.Execute(ctx, p, command)
		if err != nil || result.Replayed != (i == 1) {
			t.Fatal("old projection CAS/replay", result, err)
		}
	}
	var content string
	var revision int64
	if err := store.Pool.QueryRow(ctx, `SELECT content,revision FROM creative_entities WHERE id=$1`, source).Scan(&content, &revision); err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Text     string                     `json:"text"`
		Messages []CanvasConversationTurnV1 `json:"messages"`
	}
	if json.Unmarshal([]byte(content), &saved) != nil || saved.Text != "普通正文编辑照常保存" || len(saved.Messages) != len(messages) || saved.Messages[0].Text != messages[0].Text || revision != 2 {
		t.Fatal("unimported history lost or ordinary text blocked", revision, content)
	}
	s := personalTestService(t, a, p)
	for _, topic := range []struct{ target, id string }{{source, "topic-script"}, {target, "topic-node"}, {target, "topic-archived"}} {
		w := personalHTTP(t, s, "POST", "/node-conversations/import-legacy", NodeConversationLegacyRequest{ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: topic.target, SourceEntityID: source, ExpectedSourceRevision: revision, LegacyTopicID: topic.id}, "")
		var imported nodeConversationResult
		if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &imported) != nil {
			t.Fatalf("legacy import %s: %d %s", topic.id, w.Code, w.Body.String())
		}
		w = personalHTTP(t, s, "GET", "/node-conversations/"+imported.Conversation.ID, nil, "")
		var detail NodeConversationDetail
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil || len(detail.Turns) != 1 || detail.Turns[0].Legacy == nil || len(detail.Turns[0].Legacy.Messages) != len(messages) || detail.Turns[0].Legacy.Messages[0].Text != messages[0].Text {
			t.Fatalf("protected original import %s: %d %s", topic.id, w.Code, w.Body.String())
		}
	}
	// A current-CAS whole-format replacement must not silently erase these
	// compatibility sources, and a stale-CAS write still fails normally.
	command.CommandID, command.CorrelationID = uuid.NewString(), uuid.NewString()
	command.ExpectedRevisions[source] = revision
	command.Payload = marshal(domain.Row{"id": source, "content": "plain replacement would drop all legacy arrays"})
	if _, err := store.Execute(ctx, p, command); err == nil || !strings.Contains(err.Error(), "先迁移") {
		t.Fatal("unprotected format replacement", err)
	}
	command.CommandID = uuid.NewString()
	command.Payload = marshal(domain.Row{"id": source, "content": map[string]any{"format": "orafo-script-v1", "messages": []any{}}})
	if _, err := store.Execute(ctx, p, command); err == nil {
		t.Fatal("non-string JSON bypassed old transcript protection")
	}
	command.CommandID = uuid.NewString()
	command.ExpectedRevisions[source] = 1
	command.Payload = marshal(domain.Row{"id": source, "content": string(marshal(short))})
	if _, err := store.Execute(ctx, p, command); err == nil {
		t.Fatal("stale project CAS bypassed")
	}
	var runs, starts int
	if err := store.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM runtime_runs),(SELECT count(*) FROM runtime_outbox)`).Scan(&runs, &starts); err != nil || runs != 0 || starts != 0 {
		t.Fatal("save/import executed work", runs, starts, err)
	}
}

func TestNodeConversationNativeUntaggedScriptLegacyImport(t *testing.T) {
	a, store, p, otherProject, otherCreate := productionFixture(t)
	ctx := context.Background()
	project, err := store.CreateProject(ctx, p, "native visual editor legacy history", "visual", "")
	if err != nil {
		t.Fatal(err)
	}
	messages := []CanvasConversationTurnV1{}
	for i := 0; i < 61; i++ {
		messages = append(messages, CanvasConversationTurnV1{Role: []string{"user", "agent"}[i%2], Text: fmt.Sprintf("native original %d", i)})
	}
	messages[0].Text = strings.Repeat("native完整长原话🙂\n", 700)
	full := string(marshal(map[string]any{"format": "orafo-script-v1", "text": "原正文", "messages": messages}))
	execute := func(id, kind, content string, revision int64) {
		t.Helper()
		payload := domain.Row{"id": id, "content": content}
		commandType := "entity.update"
		expected := map[string]int64{id: revision}
		if kind != "" {
			commandType = "entity.create"
			payload["type"] = kind
			payload["title"] = "native editor source"
			payload["properties"] = domain.Row{}
			expected = nil
		}
		_, err := store.Execute(ctx, p, domain.Command{CommandID: uuid.NewString(), CorrelationID: uuid.NewString(), SchemaVersion: 1, Type: commandType, WorkspaceID: p.WorkspaceID, ProjectID: project.ID, BranchID: project.BranchID, Actor: domain.Actor{Kind: "user", ID: p.UserID}, Scope: domain.Scope{EntityIDs: []string{id}}, ExpectedRevisions: expected, Payload: marshal(payload)})
		if err != nil {
			t.Fatal(commandType, err)
		}
	}
	source, textSource := uuid.NewString(), uuid.NewString()
	execute(source, "script", full, 0)
	execute(textSource, "text", full, 0)
	var tagged bool
	if err = store.Pool.QueryRow(ctx, `SELECT COALESCE(properties->'tags' ? 'orafo:story',false) FROM creative_entities WHERE id=$1`, source).Scan(&tagged); err != nil || tagged {
		t.Fatal("native source acquired legacy-only tag", tagged, err)
	}
	short := string(marshal(map[string]any{"format": "orafo-script-v1", "text": "native正文仍可修改", "messages": messages[len(messages)-1:]}))
	execute(source, "", short, 1)
	s := personalTestService(t, a, p)
	in := NodeConversationLegacyRequest{ProjectID: project.ID, BranchID: project.BranchID, TargetObjectID: source, SourceEntityID: source, ExpectedSourceRevision: 2, LegacyTopicID: "current:" + source}
	stale := in
	stale.ExpectedSourceRevision = 1
	if w := personalHTTP(t, s, "POST", "/node-conversations/import-legacy", stale, ""); w.Code != 409 {
		t.Fatal("native source CAS bypassed", w.Code, w.Body.String())
	}
	wrong := in
	wrong.SourceEntityID = textSource
	if w := personalHTTP(t, s, "POST", "/node-conversations/import-legacy", wrong, ""); w.Code != 404 {
		t.Fatal("untagged non-script source accepted", w.Code, w.Body.String())
	}
	foreign := otherCreate("foreign source")
	if _, err = store.Pool.Exec(ctx, `UPDATE creative_entities SET type='script',content=$2 WHERE id=$1 AND project_id=$3`, foreign, full, otherProject.ID); err != nil {
		t.Fatal(err)
	}
	wrong = in
	wrong.SourceEntityID = foreign
	if w := personalHTTP(t, s, "POST", "/node-conversations/import-legacy", wrong, ""); w.Code != 404 {
		t.Fatal("cross-project native source accepted", w.Code, w.Body.String())
	}
	w := personalHTTP(t, s, "POST", "/node-conversations/import-legacy", in, "")
	var imported nodeConversationResult
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &imported) != nil {
		t.Fatal("native untagged script could not import", w.Code, w.Body.String())
	}
	w = personalHTTP(t, s, "GET", "/node-conversations/"+imported.Conversation.ID, nil, "")
	var detail NodeConversationDetail
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &detail) != nil || len(detail.Turns) != 1 || detail.Turns[0].Legacy == nil || len(detail.Turns[0].Legacy.Messages) != 61 || detail.Turns[0].Legacy.Messages[0].Text != messages[0].Text {
		t.Fatal("native legacy long original lost", w.Code, w.Body.String())
	}
	var content string
	if err = store.Pool.QueryRow(ctx, `SELECT content FROM creative_entities WHERE id=$1`, source).Scan(&content); err != nil || !strings.Contains(content, "native正文仍可修改") {
		t.Fatal("native normal editor save blocked", err)
	}
	var runs int
	if err = store.Pool.QueryRow(ctx, `SELECT count(*) FROM runtime_runs`).Scan(&runs); err != nil || runs != 0 {
		t.Fatal("legacy import dispatched model work", runs, err)
	}
}
