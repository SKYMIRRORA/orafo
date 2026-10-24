package data

import (
	"encoding/json"
	"reflect"

	"orafo/internal/domain"
)

// Old editors still save bounded chat projections alongside script text. Those
// arrays are the only source for an unimported legacy topic. Preserve their
// original messages under the existing entity CAS, while allowing ordinary
// script text and other fields to change. New canonical transcripts are owned
// by Runtime and never depend on this compatibility projection.
func protectLegacyConversationProjection(before, next, entity string) (string, error) {
	old := legacyProjectionObject([]byte(before))
	if !legacyProjectionEnvelope(old) || !legacyProjectionHasMessages(old) {
		return next, nil
	}
	value := legacyProjectionObject([]byte(next))
	if !legacyProjectionEnvelope(value) {
		return "", domain.E("conversation_migration_required", "旧会话原文尚需保全，请先迁移会话记录，再整体替换正文格式；普通正文编辑仍可保存")
	}
	oldStudio, studio := legacyProjectionObject(old["studio"]), legacyProjectionObject(value["studio"])
	if studio == nil {
		studio = map[string]json.RawMessage{}
	}
	oldHistory, history := legacyProjectionArray(oldStudio["conversationHistory"]), legacyProjectionArray(studio["conversationHistory"])
	// Removed topics and shortened/rewritten messages remain readable through
	// the original topic identity. This does not copy an approval or a Run.
	for _, prior := range oldHistory {
		priorRow := legacyProjectionObject(prior)
		found := -1
		for i, row := range history {
			candidate := legacyProjectionObject(row)
			if legacyProjectionString(priorRow["id"]) != "" && legacyProjectionString(priorRow["id"]) == legacyProjectionString(candidate["id"]) && legacyProjectionString(priorRow["cardId"]) == legacyProjectionString(candidate["cardId"]) {
				found = i
				candidate["messages"] = preserveLegacyMessages(priorRow["messages"], candidate["messages"])
				history[i], _ = json.Marshal(candidate)
				break
			}
		}
		if found < 0 {
			history = append(history, prior)
		}
	}
	oldHeads, heads := legacyProjectionObject(oldStudio["conversationHeads"]), legacyProjectionObject(studio["conversationHeads"])
	if heads == nil {
		heads = map[string]json.RawMessage{}
	}
	protectCurrent := func(target string, prior, current json.RawMessage) json.RawMessage {
		if len(legacyProjectionArray(prior)) == 0 {
			return current
		}
		oldHead := legacyProjectionString(legacyProjectionObject(oldHeads[target])["id"])
		newHead := legacyProjectionString(legacyProjectionObject(heads[target])["id"])
		if oldHead != newHead {
			topic := oldHead
			if topic == "" {
				topic = "current:" + target
			}
			for _, raw := range history {
				row := legacyProjectionObject(raw)
				if legacyProjectionString(row["id"]) == topic && legacyProjectionString(row["cardId"]) == target && legacyMessagesPrefix(prior, row["messages"]) {
					return current // The full old topic was explicitly archived.
				}
			}
			if raw, ok := oldHeads[target]; ok {
				heads[target] = raw
			} else {
				delete(heads, target)
			}
		}
		return preserveLegacyMessages(prior, current)
	}
	if prior := old["messages"]; len(legacyProjectionArray(prior)) > 0 {
		value["messages"] = protectCurrent(entity, prior, value["messages"])
	}
	oldSessions, sessions := legacyProjectionObject(oldStudio["nodeSessions"]), legacyProjectionObject(studio["nodeSessions"])
	if sessions == nil {
		sessions = map[string]json.RawMessage{}
	}
	for target, raw := range oldSessions {
		prior := legacyProjectionObject(raw)
		if len(legacyProjectionArray(prior["messages"])) == 0 {
			continue
		}
		current := legacyProjectionObject(sessions[target])
		if current == nil {
			current = map[string]json.RawMessage{}
		}
		current["messages"] = protectCurrent(target, prior["messages"], current["messages"])
		sessions[target], _ = json.Marshal(current)
	}
	if len(oldHistory) > 0 || len(history) > 0 {
		studio["conversationHistory"], _ = json.Marshal(history)
	}
	if len(oldHeads) > 0 || len(heads) > 0 {
		studio["conversationHeads"], _ = json.Marshal(heads)
	}
	if len(oldSessions) > 0 || len(sessions) > 0 {
		studio["nodeSessions"], _ = json.Marshal(sessions)
	}
	if len(studio) > 0 {
		value["studio"], _ = json.Marshal(studio)
	}
	raw, err := json.Marshal(value)
	return string(raw), err
}

func legacyProjectionObject(raw []byte) map[string]json.RawMessage {
	var value map[string]json.RawMessage
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	return value
}
func legacyProjectionArray(raw []byte) []json.RawMessage {
	var value []json.RawMessage
	if json.Unmarshal(raw, &value) != nil {
		return nil
	}
	return value
}
func legacyProjectionString(raw []byte) string {
	var value string
	_ = json.Unmarshal(raw, &value)
	return value
}
func legacyProjectionEnvelope(v map[string]json.RawMessage) bool {
	return legacyProjectionString(v["format"]) == "orafo-script-v1"
}
func legacyProjectionHasMessages(v map[string]json.RawMessage) bool {
	if len(legacyProjectionArray(v["messages"])) > 0 {
		return true
	}
	studio := legacyProjectionObject(v["studio"])
	for _, row := range legacyProjectionArray(studio["conversationHistory"]) {
		if len(legacyProjectionArray(legacyProjectionObject(row)["messages"])) > 0 {
			return true
		}
	}
	for _, row := range legacyProjectionObject(studio["nodeSessions"]) {
		if len(legacyProjectionArray(legacyProjectionObject(row)["messages"])) > 0 {
			return true
		}
	}
	return false
}
func legacyMessagesPrefix(before, after json.RawMessage) bool {
	a, b := legacyProjectionArray(before), legacyProjectionArray(after)
	if len(b) < len(a) {
		return false
	}
	for i := range a {
		var x, y any
		if json.Unmarshal(a[i], &x) != nil || json.Unmarshal(b[i], &y) != nil || !reflect.DeepEqual(x, y) {
			return false
		}
	}
	return true
}
func preserveLegacyMessages(before, after json.RawMessage) json.RawMessage {
	if len(legacyProjectionArray(before)) > 0 && !legacyMessagesPrefix(before, after) {
		return before
	}
	return after
}
