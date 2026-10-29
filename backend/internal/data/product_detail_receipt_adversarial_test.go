package data

import (
	"encoding/json"
	"testing"

	"orafo/internal/domain"
)

func adversarialProductDetailReceipt(kind string) (domain.Command, domain.Result, string) {
	entity, document, version := domain.ID(), domain.ID(), domain.ID()
	fields := map[string]domain.DetailValue{}
	for _, field := range domain.DetailFields("product", "identity") {
		fields[field.Key] = domain.DetailValue{Knowledge: "unknown"}
	}
	body := domain.DetailBody{SchemaVersion: 1, Name: "原商品资料", SourceNature: "recorded", SourceNote: "只保留作者明确确认的原资料", Fields: fields}
	command := domain.Command{SchemaVersion: 1, CommandID: domain.ID(), CorrelationID: domain.ID(), Type: kind, WorkspaceID: domain.ID(), ProjectID: domain.ID(), BranchID: domain.ID(), Actor: domain.Actor{Kind: "user", ID: domain.ID()}, Scope: domain.Scope{EntityIDs: []string{entity}}, ExpectedRevisions: map[string]int64{}}
	row := func(id string) domain.Row {
		return domain.Row{"id": id, "entity_id": entity, "workspace_id": command.WorkspaceID, "project_id": command.ProjectID, "branch_id": command.BranchID, "revision": 1}
	}
	doc := row(document)
	doc["kind"] = "identity"
	result := domain.Result{CommandID: command.CommandID, BranchID: command.BranchID}
	if kind == "entityDetails.save" {
		command.Payload = marshalJSON(domain.Row{"id": document, "entityId": entity, "kind": "identity", "body": body})
		doc["draft_version_id"] = version
		value := row(version)
		value["document_id"], value["kind"], value["body"], value["actor_id"] = document, "identity", body, command.Actor.ID
		value["source_snapshot"] = domain.Row{}
		value["content_hash"] = domain.DetailContentHash("identity", body, domain.Row{})
		result.Changes = []domain.Change{{ResourceType: "entityDetailDocument", ResourceID: document, After: doc}, {ResourceType: "entityDetailVersion", ResourceID: version, After: value}}
	} else {
		command.Payload = marshalJSON(domain.Row{"id": document, "versionId": version, "reason": "  根据原商品逐项核对  "})
		doc["confirmed_version_id"] = version
		decision := row(domain.ID())
		decision["document_id"], decision["version_id"], decision["action"] = document, version, "confirmed"
		decision["actor_id"], decision["reason"] = command.Actor.ID, "根据原商品逐项核对"
		result.Changes = []domain.Change{{ResourceType: "entityDetailDocument", ResourceID: document, After: doc}, {ResourceType: "entityDetailDecision", ResourceID: domain.String(decision, "id"), After: decision}}
	}
	return command, result, entity
}

func TestProductDetailReceiptAdversarialScopeCannotClaimAnotherSource(t *testing.T) {
	command, _, entity := adversarialProductDetailReceipt("entityDetails.save")
	if productDetailReceiptEntity(command) != entity {
		t.Fatal("valid original scope was not recognized")
	}
	for _, test := range []struct {
		name   string
		modify func(*domain.Command)
	}{
		{"no-scope", func(c *domain.Command) { c.Scope.EntityIDs = nil }},
		{"multiple-entities", func(c *domain.Command) { c.Scope.EntityIDs = []string{entity, domain.ID()} }},
		{"other-entity-payload", func(c *domain.Command) {
			var payload domain.Row
			_ = json.Unmarshal(c.Payload, &payload)
			payload["entityId"] = domain.ID()
			c.Payload = marshalJSON(payload)
		}},
		{"not-save-or-confirm", func(c *domain.Command) { c.Type = "entityDetails.withdraw" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			copy := command
			test.modify(&copy)
			if got := productDetailReceiptEntity(copy); got != "" {
				t.Fatal("another source claimed product receipt scope", got)
			}
		})
	}
}

func TestProductDetailReceiptAdversarialSaveMustProveTheActualDraft(t *testing.T) {
	command, original, entity := adversarialProductDetailReceipt("entityDetails.save")
	if !validProductScopedReceiptResult(command, original, entity) {
		t.Fatal("valid original save result rejected")
	}
	for _, test := range []struct {
		name   string
		modify func(*domain.Result)
	}{
		{"different-draft-pointer", func(r *domain.Result) { r.Changes[0].After["draft_version_id"] = domain.ID() }},
		{"different-document-kind", func(r *domain.Result) { r.Changes[0].After["kind"] = "variant" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			var changed domain.Result
			_ = json.Unmarshal(marshalJSON(original), &changed)
			test.modify(&changed)
			if validProductScopedReceiptResult(command, changed, entity) {
				t.Fatal("canonical save was accepted with a different actual draft", changed)
			}
		})
	}
}

func TestProductDetailReceiptAdversarialConfirmMustRetainTheAuthorsReason(t *testing.T) {
	command, result, entity := adversarialProductDetailReceipt("entityDetails.confirm")
	if !validProductScopedReceiptResult(command, result, entity) {
		t.Fatal("valid original confirmation rejected")
	}
	result.Changes[1].After["reason"] = "另一份未由此请求确认的理由"
	if validProductScopedReceiptResult(command, result, entity) {
		t.Fatal("same command was accepted with a different human confirmation reason")
	}
}
