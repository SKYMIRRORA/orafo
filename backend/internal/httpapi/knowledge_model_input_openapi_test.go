package httpapi

import (
	"encoding/json"
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
)

func knowledgeContractJSON(t *testing.T, v any) any {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	var out any
	if e = json.Unmarshal(b, &out); e != nil {
		t.Fatal(e)
	}
	return out
}

func TestKnowledgeModelInputOpenAPIPublishedClosedCommandAndBodyFreeReceipt(t *testing.T) {
	doc := OpenAPI()
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	paths := doc["paths"].(domain.Row)
	for path, method := range map[string]string{"/knowledge/memes/{id}/model-input/commands": "post", "/knowledge/memes/{id}/model-input/commands/{commandId}": "get"} {
		p, ok := paths[path].(domain.Row)
		if !ok || p[method] == nil {
			t.Fatal("missing actual permission route", path)
		}
		o := p[method].(domain.Row)
		if o["security"] == nil || o["responses"].(domain.Row)["403"] == nil {
			t.Fatal("permission route lacks current authorization contract", o)
		}
	}
	id := "11111111-1111-4111-8111-111111111111"
	until := time.Now().UTC().Add(time.Hour)
	request := data.KnowledgeModelInputCommand{CommandID: id, Action: "grant", ExpectedRevision: 2, Basis: "作者的明确模型输入许可", ValidUntil: &until}
	validate := dramaProductionValidator(t, schemas, ref("KnowledgeModelInputCommandRequest"))
	if e := validate.Validate(knowledgeContractJSON(t, request)); e != nil {
		t.Fatal("real grant DTO rejected", e)
	}
	for _, bad := range []map[string]any{
		{"commandId": id, "action": "grant", "expectedRevision": 2, "expectedPermissionRevision": 0, "basis": "explicit"},
		{"commandId": id, "action": "grant", "expectedRevision": 2, "expectedPermissionRevision": 0, "basis": " ", "validUntil": until.Format(time.RFC3339Nano)},
		{"commandId": id, "action": "withdraw", "expectedRevision": 2, "expectedPermissionRevision": 1, "basis": "forbidden extra body"},
		{"commandId": id, "action": "withdraw", "expectedRevision": 2, "expectedPermissionRevision": 1, "validUntil": nil},
	} {
		if validate.Validate(bad) == nil {
			t.Fatal("malformed/extra command accepted", bad)
		}
	}
	withdraw := data.KnowledgeModelInputCommand{CommandID: id, Action: "withdraw", ExpectedRevision: 3, ExpectedPermissionRevision: 1}
	if e := validate.Validate(knowledgeContractJSON(t, withdraw)); e != nil {
		t.Fatal("real withdraw DTO rejected", e)
	}
	validator := dramaProductionValidator(t, schemas, ref("KnowledgeModelInputCommandReceipt"))
	r := data.KnowledgeModelInputReceipt{CommandID: id, KnowledgeID: id, Action: "grant", SourceRevision: 3, PermissionRevision: 1, Status: "allowed", SourceDigest: data.Hash("source"), CreatedAt: time.Now().UTC()}
	body := knowledgeContractJSON(t, r).(map[string]any)
	if e := validator.Validate(body); e != nil {
		t.Fatal(e)
	}
	body["basis"] = "must never enter body-free receipt"
	if validator.Validate(body) == nil {
		t.Fatal("receipt accepts duplicated permission basis")
	}
}
