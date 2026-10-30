package data

import (
	"bytes"
	"encoding/json"
	"strings"

	"orafo/internal/domain"
)

// The editable graph, public events and portable historical audit share the
// same boundary: actor-private series metadata is not project-shared content.
// Imported audits remain immutable in SQL; only this outbound projection is
// filtered, including imports of older archives that already contained it.
func PortableArchiveAudit(source domain.Row) (domain.Row, error) {
	if source == nil {
		return nil, nil
	}
	clean, changed, e := portablePrivateJSON(source)
	if e != nil || !changed {
		return source, e
	}
	if clean == nil {
		return domain.Row{}, nil
	}
	raw, e := json.Marshal(clean)
	if e != nil {
		return nil, e
	}
	var out domain.Row
	if e = json.Unmarshal(raw, &out); e != nil {
		return nil, e
	}
	return out, nil
}

func portablePrivateSnapshot(source domain.Snapshot) (domain.Snapshot, error) {
	clean, changed, e := portablePrivateJSON(source)
	if e != nil || !changed {
		return source, e
	}
	raw, e := json.Marshal(clean)
	if e != nil {
		return domain.Snapshot{}, e
	}
	var out domain.Snapshot
	if e = json.Unmarshal(raw, &out); e != nil {
		return domain.Snapshot{}, e
	}
	return out, nil
}

func portablePrivateJSON(source any) (any, bool, error) {
	raw, e := json.Marshal(source)
	if e != nil {
		return nil, false, e
	}
	var tree any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if e = decoder.Decode(&tree); e != nil {
		return nil, false, e
	}
	clean, keep, changed, e := portablePrivateNode(tree, 0)
	if !keep {
		return nil, true, e
	}
	return clean, changed, e
}

func privateArchiveKey(key string) string {
	return strings.NewReplacer("_", "", "-", "", ".", "").Replace(strings.ToLower(key))
}

func portablePrivateNode(value any, depth int) (any, bool, bool, error) {
	if depth > 128 {
		return nil, false, false, domain.E("archive_limit", "原历史嵌套超出可安全投影的范围，未导出私有资料")
	}
	switch row := value.(type) {
	case []any:
		out := make([]any, 0, len(row))
		changed := false
		for _, item := range row {
			clean, keep, diff, e := portablePrivateNode(item, depth+1)
			if e != nil {
				return nil, false, false, e
			}
			changed = changed || diff || !keep
			if keep {
				out = append(out, clean)
			}
		}
		return out, true, changed, nil
	case map[string]any:
		if portableSnapshotTree(row) {
			return portableSnapshotHistory(row, depth)
		}
		commandType, _ := row["type"].(string)
		resourceType, _ := row["resourceType"].(string)
		if resourceType == "" {
			resourceType, _ = row["resource_type"].(string)
		}
		for key, item := range row {
			marker, _ := item.(string)
			if privateArchiveKey(key) == "type" && marker == domain.StorySeriesSaveCommand || privateArchiveKey(key) == "resourcetype" && (marker == "storySeries" || marker == "story_series") {
				return nil, false, true, nil
			}
		}
		out := make(map[string]any, len(row))
		changed := false
		for key, item := range row {
			name := privateArchiveKey(key)
			// A public entity mutation carries creator-authored structured
			// content/properties. Its payload or actual before/after row is
			// creative data, not a second collection of audit records.
			if name == "payload" && (commandType == "entity.create" || commandType == "entity.update") || (name == "before" || name == "after" || name == "snapshot") && resourceType == "entity" {
				out[key] = item
				continue
			}
			if name == "storyseries" || name == "storyseriesselection" {
				changed = true
				continue
			}
			// Some old provenance stores a serialized JSON snapshot or audit.
			// Decode only these known containers; manuscript and comment strings
			// remain exact text, even when they mention a private command name.
			if text, ok := item.(string); ok && serializedArchiveContainer(name) {
				clean, keep, diff, e := portableSerializedArchive(text, depth+1)
				if e != nil {
					return nil, false, false, e
				}
				if !keep {
					changed = true
					continue
				}
				if diff {
					out[key] = clean
					changed = true
					continue
				}
			}
			clean, keep, diff, e := portablePrivateNode(item, depth+1)
			if e != nil {
				return nil, false, false, e
			}
			changed = changed || diff || !keep
			if keep {
				out[key] = clean
			}
		}
		return out, true, changed, nil
	default:
		return value, true, false, nil
	}
}

func portableSnapshotTree(row map[string]any) bool {
	_, project := row["project"].(map[string]any)
	_, entities := row["entities"]
	_, history := row["history"]
	return project && entities && history
}

// Snapshot's editable data is already a closed domain graph. A JSON example
// in an entity is still creator-authored content even when it contains the
// same literal marker as an audit record. Only real historical collections
// are projected, recursively including checkpoint/review snapshots.
func portableSnapshotHistory(row map[string]any, depth int) (any, bool, bool, error) {
	out := make(map[string]any, len(row))
	changed := false
	for key, item := range row {
		switch privateArchiveKey(key) {
		case "history", "checkpoints", "reviews":
			clean, keep, diff, e := portablePrivateNode(item, depth+1)
			if e != nil {
				return nil, false, false, e
			}
			changed = changed || diff || !keep
			if keep {
				out[key] = clean
			}
		default:
			out[key] = item
		}
	}
	return out, true, changed, nil
}

// Decode only a known serialized container, including old JSON-string wrappers.
// Rebuild the same number of wrappers when filtering is necessary; an ordinary
// non-private serialized value retains its original whitespace and exact bytes.
func portableSerializedArchive(text string, depth int) (string, bool, bool, error) {
	if depth > 128 {
		return "", false, false, domain.E("archive_limit", "原历史嵌套超出可安全投影的范围，未导出私有资料")
	}
	if !json.Valid([]byte(text)) {
		return text, true, false, nil
	}
	var embedded any
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	if e := decoder.Decode(&embedded); e != nil {
		return "", false, false, e
	}
	if wrapped, ok := embedded.(string); ok {
		clean, keep, changed, e := portableSerializedArchive(wrapped, depth+1)
		if e != nil || !keep || !changed {
			return text, keep, changed, e
		}
		raw, e := json.Marshal(clean)
		return string(raw), true, true, e
	}
	switch embedded.(type) {
	case map[string]any, []any:
		clean, keep, changed, e := portablePrivateNode(embedded, depth+1)
		if e != nil || !keep || !changed {
			return text, keep, changed, e
		}
		raw, e := json.Marshal(clean)
		return string(raw), true, true, e
	}
	return text, true, false, nil
}

func serializedArchiveContainer(key string) bool {
	switch key {
	case "sourcesnapshot", "sourceaudit", "snapshot", "payload", "result", "changes", "semanticrequest", "deliveryrequestjson", "manifestjson":
		return true
	}
	return false
}
