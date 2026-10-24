package data

import (
	"encoding/json"
	"testing"
)

func TestLegacyProjectionOnlyAcceptsExactAppendAndCompleteTopicMove(t *testing.T) {
	old := `{"format":"orafo-script-v1","text":"正文","messages":[{"role":"user","text":"原🙂\n话"}],"studio":{"conversationHeads":{"node":{"id":"original-topic"}}}}`
	for _, value := range []string{
		`{"format":"orafo-script-v1","text":"新正文","messages":[],"studio":{"conversationHeads":{"node":{"id":"new-topic"}}}}`,
		`{"format":"orafo-script-v1","text":"新正文","messages":[{"role":"user","text":"改过的话"}]}`,
	} {
		out, err := protectLegacyConversationProjection(old, value, "node")
		if err != nil {
			t.Fatal(err)
		}
		parsed := legacyProjectionObject([]byte(out))
		if !legacyMessagesPrefix(legacyProjectionObject([]byte(old))["messages"], parsed["messages"]) || legacyProjectionString(parsed["text"]) != "新正文" {
			t.Fatal("shortened or changed original accepted", out)
		}
		heads := legacyProjectionObject(legacyProjectionObject(parsed["studio"])["conversationHeads"])
		if legacyProjectionString(legacyProjectionObject(heads["node"])["id"]) != "original-topic" {
			t.Fatal("unarchived topic identity replaced", out)
		}
	}
	appendValue := `{"format":"orafo-script-v1","text":"新正文","messages":[{"role":"user","text":"原🙂\n话"},{"role":"agent","text":"新答复"}],"studio":{"conversationHeads":{"node":{"id":"original-topic"}}}}`
	out, err := protectLegacyConversationProjection(old, appendValue, "node")
	if err != nil || len(legacyProjectionArray(legacyProjectionObject([]byte(out))["messages"])) != 2 {
		t.Fatal("exact append refused", out, err)
	}
	moveValue := `{"format":"orafo-script-v1","text":"新正文","messages":[],"studio":{"conversationHeads":{"node":{"id":"new-topic"}},"conversationHistory":[{"id":"original-topic","cardId":"node","messages":[{"role":"user","text":"原🙂\n话"}]}]}}`
	out, err = protectLegacyConversationProjection(old, moveValue, "node")
	var moved map[string]json.RawMessage
	_ = json.Unmarshal([]byte(out), &moved)
	heads := legacyProjectionObject(legacyProjectionObject(moved["studio"])["conversationHeads"])
	if err != nil || len(legacyProjectionArray(moved["messages"])) != 0 || legacyProjectionString(legacyProjectionObject(heads["node"])["id"]) != "new-topic" {
		t.Fatal("complete archive prevented new topic", out, err)
	}
}
