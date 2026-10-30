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


func TestKnowledgeModelInputOpenAPIGrantIngestHonesty(t *testing.T) {
	doc := OpenAPI()
	paths := doc["paths"].(domain.Row)
	post := paths["/knowledge/memes/{id}/model-input/commands"].(domain.Row)["post"].(domain.Row)
	desc, _ := post["description"].(string)
	for _, need := range []string{
		"knowledge_retrieve_chunks",
		"knowledge_unavailable",
		"empty searchable body",
		"never fake-succeed",
		"Withdraw deletes",
		"No embeddings",
		"no dedicated chunk-status",
	} {
		if !knowledgeOpenAPIContains(desc, need) {
			t.Fatalf("grant OpenAPI description missing honesty phrase %q in %q", need, desc)
		}
	}
	resp400, _ := post["responses"].(domain.Row)["400"].(domain.Row)["description"].(string)
	for _, need := range []string{"knowledge_unavailable", "fake-succeed", "x-orafo-knowledge-error-codes"} {
		if !knowledgeOpenAPIContains(resp400, need) {
			t.Fatalf("grant 400 response missing %q in %q", need, resp400)
		}
	}
	if post["x-orafo-knowledge-error-codes"] == nil {
		t.Fatal("POST model-input/commands missing x-orafo-knowledge-error-codes")
	}
	sum, _ := post["summary"].(string)
	if !knowledgeOpenAPIContains(sum, "durable keyword retrieve index") {
		t.Fatalf("summary should mention durable keyword retrieve index: %q", sum)
	}
}

func knowledgeOpenAPIContains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})())
}
