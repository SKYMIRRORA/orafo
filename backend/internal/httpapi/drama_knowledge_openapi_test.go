package httpapi

import (
	"testing"
	"time"

	"orafo/internal/data"
	"orafo/internal/domain"
	"orafo/internal/harness"
)

func TestDramaKnowledgeOpenAPIPublicReferencesPreviewAndActualUsage(t *testing.T) {
	doc := OpenAPI()
	schemas := doc["components"].(domain.Row)["schemas"].(domain.Row)
	paths := doc["paths"].(domain.Row)
	for path, method := range map[string]string{"/runtime/drama-agents/v1/knowledge-sources": "get", "/runtime/drama-agents/v1/knowledge-preview": "post", "/runtime/drama-agents/v1/knowledge-previews/{previewID}": "get", "/runtime/drama-agents/v1/plans/{planID}/tasks/{taskID}/generations/{generation}/knowledge-usage": "get"} {
		item, ok := paths[path].(domain.Row)
		if !ok || item[method] == nil {
			t.Fatal("missing actual knowledge route", path)
		}
		op := item[method].(domain.Row)
		if op["responses"].(domain.Row)["424"] == nil || op["security"] == nil {
			t.Fatal("missing capability/auth contract", path)
		}
	}
	id := "11111111-1111-4111-8111-111111111111"
	hash := data.Hash("fixed source identity")
	reference := data.KnowledgeReference{KnowledgeID: id, Revision: 3, DocumentDigest: hash, PermissionRevision: 1, PermissionDigest: hash}
	selection := harness.DramaKnowledgeSelection{SchemaVersion: 1, Pin: harness.DramaKnowledgePreviewPin{ID: id, Digest: hash}, Entries: []data.KnowledgeReference{reference}}
	req := harness.DramaKnowledgePreviewRequest{ID: id, ProjectID: id, BranchID: id, TargetObjectID: id, TaskType: "episode.draft", Goal: "先展示证据，再制造误判", Entries: selection.Entries}
	validator := dramaProductionValidator(t, schemas, ref("DramaKnowledgePreviewRequest"))
	if e := validator.Validate(knowledgeContractJSON(t, req)); e != nil {
		t.Fatal("actual preview request rejected", e)
	}
	bad := knowledgeContractJSON(t, req).(map[string]any)
	bad["entries"].([]any)[0].(map[string]any)["permissionDigest"] = "URL-not-a-version"
	if validator.Validate(bad) == nil {
		t.Fatal("reference without exact permission hash accepted")
	}
	now := time.Now().UTC()
	expiry := now.Add(time.Hour)
	m := data.KnowledgeMeme{KnowledgeMemeInput: data.KnowledgeMemeInput{ID: id, Title: "原创知识夹具", Summary: "仅验证公开合同", ObservedAt: now.Add(-time.Hour).Format(time.RFC3339Nano), ExpiresAt: expiry.Format(time.RFC3339Nano), Tags: []string{}, Mechanism: "信息差", Characters: []string{}, Uses: []string{}, Pitfalls: []string{}, Sources: []data.MemeSource{{Title: "原作者", URL: "https://example.invalid/no-fetch"}}}, Status: "verified", VerifiedAt: now.Format(time.RFC3339Nano), Revision: 3, ModelInputPermission: &data.KnowledgeModelInputPermission{Status: "allowed", Revision: 1, Basis: "作者明确许可", ValidUntil: &expiry, GrantedBy: id, GrantedAt: &now, SourceDigest: hash}}
	preview := harness.DramaKnowledgePreview{ProjectID: id, BranchID: id, TargetObjectID: id, TaskType: "episode.draft", QueryDigest: hash, Usable: true, Selection: selection, Sources: []data.KnowledgeSource{{Reference: reference, Document: m}}, Caps: harness.DramaKnowledgeCaps{MaxEntries: 3, MaxCharacters: 12000}, BlockingCodes: []string{}, CreatedAt: now}
	validator = dramaProductionValidator(t, schemas, ref("DramaKnowledgePreview"))
	if e := validator.Validate(knowledgeContractJSON(t, preview)); e != nil {
		t.Fatal("actual current source/permission DTO rejected", e)
	}
	preview.Usable = false
	if validator.Validate(knowledgeContractJSON(t, preview)) == nil {
		t.Fatal("unusable preview still accepts source body")
	}
	preview.Sources = []data.KnowledgeSource{}
	if e := validator.Validate(knowledgeContractJSON(t, preview)); e != nil {
		t.Fatal("original unusable metadata preview rejected", e)
	}
	usage := harness.DramaKnowledgeUsage{PlanID: id, TaskID: id, Generation: 1, RunID: id, KnowledgeSelections: []harness.DramaKnowledgeSelection{selection}, KnowledgeInvalidated: true, KnowledgePayloadDeleted: true, Usages: []harness.DramaKnowledgeAttemptUsage{{OperationID: "original-run-step-1", Step: 1, AttemptStatus: "unknown_outcome", UsageCertainty: "", Selections: []harness.DramaKnowledgeSelection{selection}, KnowledgeIDs: []string{id}}}, Previews: []harness.DramaKnowledgePreviewMetadata{{Pin: selection.Pin, TaskType: "episode.draft", QueryDigest: hash, TargetObjectID: id, Usable: false}}}
	validator = dramaProductionValidator(t, schemas, ref("DramaKnowledgeUsage"))
	body := knowledgeContractJSON(t, usage).(map[string]any)
	if e := validator.Validate(body); e != nil {
		t.Fatal("actual unknown original-use metadata rejected", e)
	}
	body["sources"] = []any{knowledgeContractJSON(t, m)}
	if validator.Validate(body) == nil {
		t.Fatal("usage accepts private source body")
	}
}
