package data

import (
	"encoding/json"
	"sort"
	"strings"

	"orafo/internal/domain"
)

// creationImportScriptContent handles only the persisted frontend envelope.
// Narrative text, messages, arbitrary JSON and UUID-looking prose are data;
// only the documented layout/reference positions are identity-bearing here.
// Importing an archive never grants permission to consume a saved launch intent.
func creationImportScriptContent(content string, ids map[string]string) string {
	var envelope map[string]json.RawMessage
	if json.Unmarshal([]byte(content), &envelope) != nil || envelope == nil {
		return content
	}
	var format string
	var text any
	if json.Unmarshal(envelope["format"], &format) != nil || format != "orafo-script-v1" || json.Unmarshal(envelope["text"], &text) != nil {
		return content
	}
	if _, ok := text.(string); !ok {
		return content
	}
	for _, alias := range []string{"studio", "scriptStudio"} {
		var studio map[string]json.RawMessage
		if json.Unmarshal(envelope[alias], &studio) != nil || studio == nil {
			continue
		}
		delete(studio, "pendingInstruction")
		delete(studio, "paintFirst")
		delete(studio, "reveal")
		remapValue := func(raw json.RawMessage) json.RawMessage {
			var old string
			if json.Unmarshal(raw, &old) == nil {
				if next := ids[old]; next != "" {
					mapped, _ := json.Marshal(next)
					return mapped
				}
			}
			return raw
		}
		if board, present := studio["board"]; present {
			studio["board"] = remapValue(board)
		}
		remapRows := func(field string, fields ...string) {
			var rows []json.RawMessage
			if raw, present := studio[field]; !present || json.Unmarshal(raw, &rows) != nil {
				return
			}
			for i, raw := range rows {
				var row map[string]json.RawMessage
				if json.Unmarshal(raw, &row) != nil || row == nil {
					continue
				}
				for _, key := range fields {
					if old, present := row[key]; present {
						row[key] = remapValue(old)
					}
				}
				rows[i], _ = json.Marshal(row)
			}
			studio[field], _ = json.Marshal(rows)
		}
		remapRows("boards", "id")
		for _, field := range []string{"boardNodes", "nodeSessions", "conversationHeads"} {
			var records map[string]json.RawMessage
			if raw, present := studio[field]; !present || json.Unmarshal(raw, &records) != nil || records == nil {
				continue
			}
			mapped := map[string]json.RawMessage{}
			keys := make([]string, 0, len(records))
			for key := range records {
				keys = append(keys, key)
			}
			sort.Strings(keys)
			// Unknown legacy keys remain inert data. A known graph identity wins
			// deterministically if a hand-built archive also supplied its new key.
			for _, key := range keys {
				if ids[key] == "" {
					mapped[key] = records[key]
				}
			}
			for _, key := range keys {
				if next := ids[key]; next != "" {
					mapped[next] = records[key]
				}
			}
			if field == "boardNodes" {
				for key, board := range mapped {
					mapped[key] = remapValue(board)
				}
			}
			studio[field], _ = json.Marshal(mapped)
		}
		remapRows("sequence", "from", "to")
		remapRows("conversationHistory", "cardId")
		envelope[alias], _ = json.Marshal(studio)
	}
	cleaned, err := json.Marshal(envelope)
	if err != nil {
		return content
	}
	return string(cleaned)
}

// A project snapshot may contain a legacy script envelope with browser chat
// embedded alongside its text (orafo-script-v1), plus snapshots of older review
// rounds. Those are not authoring facts and cannot travel through a fixed
// creation version, a private ZIP, or a new-project copy.
func creationAuthoringSnapshot(snapshot domain.Snapshot) domain.Snapshot {
	snapshot.History = []domain.Row{}
	snapshot.Checkpoints = []domain.Row{}
	snapshot.Reviews = []domain.Row{}
	snapshot.Comments = []domain.Row{}
	raw, _ := json.Marshal(snapshot)
	var tree any
	if json.Unmarshal(raw, &tree) != nil {
		return snapshot
	}
	cleaned := creationStripPrivate(tree)
	raw, _ = json.Marshal(cleaned)
	var out domain.Snapshot
	if json.Unmarshal(raw, &out) != nil {
		return snapshot
	}
	return out
}

func creationStripPrivate(value any) any {
	switch v := value.(type) {
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = creationStripPrivate(x)
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for key, x := range v {
			normalized := strings.NewReplacer("_", "", "-", "", ".", "").Replace(strings.ToLower(key))
			switch normalized {
			case "messages", "nodesessions", "conversationhistory", "conversationheads", "pendinginstruction", "paintfirst", "personalmemory", "personalmemories", "session", "sessions", "sessionid", "chat", "chathistory", "toolarguments", "toolresult", "rawrequest", "rawresponse", "frozenprompt":
				continue
			}
			// Preserve narrative text verbatim while stripping the known legacy
			// conversation container, including nested reference source snapshots.
			if normalized == "scriptstudio" || normalized == "studio" {
				if studio, ok := x.(map[string]any); ok {
					layout := map[string]any{"issues": []any{}}
					for _, field := range []string{"mode", "section", "task", "reveal", "canvasStarted", "onCanvas", "boards", "board", "boardNodes", "sequence"} {
						if item, exists := studio[field]; exists {
							layout[field] = creationStripPrivate(item)
						}
					}
					out[key] = layout
					continue
				}
			}
			if normalized == "content" {
				if text, ok := x.(string); ok {
					var legacy map[string]any
					if json.Unmarshal([]byte(text), &legacy) == nil && legacy["format"] == "orafo-script-v1" {
						legacy = creationStripPrivate(legacy).(map[string]any)
						body, _ := json.Marshal(legacy)
						out[key] = string(body)
						continue
					}
				}
			}
			out[key] = creationStripPrivate(x)
		}
		return out
	default:
		return value
	}
}
