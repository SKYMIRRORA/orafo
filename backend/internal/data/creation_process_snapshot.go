package data

import (
	"encoding/json"
	"strings"

	"orafo/internal/domain"
)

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
