package data

import (
	"encoding/json"
	"time"

	"orafo/internal/domain"
)

func (x *commandTx) propCanonSources() error {
	var input domain.Row
	if json.Unmarshal(x.c.Payload, &input) != nil {
		return domain.E("invalid_argument", "道具请求需要完整对象")
	}
	properties, present := input["properties"]
	if !present {
		return nil
	}
	raw, present := domain.DecodeRow(properties)["novelCanonSources"]
	if !present {
		return nil
	}
	next, err := domain.ParseNovelPropSources(raw)
	if err != nil {
		return err
	}
	prior := map[string]int{}
	if x.c.Type == "entity.update" {
		entity, err := x.load("entity", propReceiptEntity(x.c), false)
		if err != nil {
			return err
		}
		if old, ok := domain.DecodeRow(entity["properties"])["novelCanonSources"]; ok {
			previous, err := domain.ParseNovelPropSources(old)
			if err != nil {
				return err
			}
			for _, source := range previous {
				prior[string(marshalJSON(source))]++
			}
		}
	}
	for _, source := range next {
		key := string(marshalJSON(source))
		if prior[key] > 0 {
			prior[key]--
			continue // Editing a prop must not require its historical canon to stay current.
		}
		if err := x.currentPropCanonSource(source); err != nil {
			return err
		}
	}
	return nil
}

func (x *commandTx) currentPropCanonSource(source domain.NovelPropSource) error {
	invalid := func() error {
		return domain.E("scope_mismatch", "新增或修改的小说道具来源须绑定当前工程真实的原文、资料和核对记录")
	}
	if source.Scope.ProjectID != x.c.ProjectID || source.Scope.BranchID != x.c.BranchID || len(source.BasisRevisions) != 3 {
		return invalid()
	}
	script, err := x.load("entity", source.Scope.ScriptID, false)
	if err != nil {
		return err
	}
	if kind := domain.String(script, "type"); domain.String(script, "workspace_id") != x.p.WorkspaceID || kind != "script" && kind != "text" {
		return invalid()
	}
	seen := map[string]bool{}
	for id, revision := range source.BasisRevisions {
		if err := x.scoped(id); err != nil {
			return err
		}
		if x.c.ExpectedRevisions[id] != revision {
			return invalid()
		}
		note, err := x.load("entity", id, true)
		if err != nil {
			return err
		}
		if domain.String(note, "type") != "note" || domain.String(note, "workspace_id") != x.p.WorkspaceID {
			return invalid()
		}
		tagged := false
		if tags, ok := domain.DecodeRow(note["properties"])["tags"].([]any); ok {
			for _, tag := range tags {
				tagged = tagged || tag == "orafo:novel:v1"
			}
		}
		var envelope struct {
			Format string                `json:"format"`
			Scope  domain.NovelPropScope `json:"scope"`
			Kind   string                `json:"kind"`
			Key    string                `json:"key"`
			Value  json.RawMessage       `json:"value"`
		}
		if !tagged || json.Unmarshal([]byte(domain.String(note, "content")), &envelope) != nil || envelope.Format != "orafo:novel:v1" || envelope.Scope != source.Scope || envelope.Key != "active" || seen[envelope.Kind] {
			return invalid()
		}
		var value domain.Row
		if json.Unmarshal(envelope.Value, &value) != nil {
			return invalid()
		}
		switch envelope.Kind {
		case "source", "canon":
			if domain.Number(value, "version") != 1 || !domain.ValidSHA256(domain.String(value, "digest")) {
				return invalid()
			}
			parts, ok := value["parts"].([]any)
			if !ok || len(parts) == 0 || len(parts) > 1500 {
				return invalid()
			}
			for _, rawPart := range parts {
				part := domain.DecodeRow(rawPart)
				if domain.String(part, "key") == "" || !domain.ValidSHA256(domain.String(part, "digest")) {
					return invalid()
				}
			}
			if envelope.Kind == "canon" && domain.String(value, "digest") != source.CanonHash {
				return invalid()
			}
		case "canon-review":
			if domain.String(value, "hash") != source.CanonHash {
				return invalid()
			}
			if _, err := time.Parse(time.RFC3339Nano, domain.String(value, "reviewedAt")); err != nil {
				return invalid()
			}
		default:
			return invalid()
		}
		seen[envelope.Kind] = true
	}
	if !seen["source"] || !seen["canon"] || !seen["canon-review"] {
		return invalid()
	}
	return nil
}
