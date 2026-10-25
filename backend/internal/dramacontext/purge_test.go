package dramacontext

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestContextRedactionKeepsIndependentTypedIdentity(t *testing.T) {
	raw := json.RawMessage(`{"taskId":"original","generation":2,"memoryInvalidated":false,"memorySelections":[{"entries":[{"memoryId":"memory-original"}]}],"knowledgeSelections":[{"schemaVersion":1,"pin":{"id":"preview-original","digest":"digest"},"entries":[{"knowledgeId":"knowledge-original","revision":2,"documentDigest":"doc","permissionRevision":1,"permissionDigest":"permission"}]}],"resources":[{"id":"artifact-original","data":{"text":"SECRET"}}],"manifest":{"text":"SECRET"},"frozen":{"content":"SECRET","objectRevision":3}}`)
	out := redact(raw, true)
	if strings.Contains(string(out), "SECRET") || !strings.Contains(string(out), "knowledge-original") || !strings.Contains(string(out), "memory-original") || strings.Contains(string(out), `"memoryPayloadDeleted":true`) || !strings.Contains(string(out), `"knowledgePayloadDeleted":true`) {
		t.Fatal(string(out))
	}
	q := sqlFor(`UPDATE runtime_attempts SET render=`+AttemptMetadataSQL+` WHERE run_id=$1`, true)
	for _, k := range []string{"'knowledgeIds'", "'knowledgeSelections'", "'memoryIds'", "'memoryRetrieval'", "'memoryHistoryRetrievals'"} {
		if !strings.Contains(q, k) {
			t.Fatal("lost independent actual-use identity", k)
		}
	}
	selector := sqlFor(`WHERE workspace_id=$1 AND p.project_id=$2 AND x->>'memoryId'=$3`, true)
	if selector != `WHERE workspace_id=$1 AND p.project_id::text LIKE $2 AND x->>'knowledgeId'=$3` {
		t.Fatal(selector)
	}
}

func TestMixedContextRedactionRetainsBothPriorDeletionFacts(t *testing.T) {
	for _, knowledgeFirst := range []bool{false, true} {
		original := json.RawMessage(`{"taskId":"original","frozen":{"objectRevision":1,"content":"SECRET"}}`)
		first := redact(original, knowledgeFirst)
		second := redact(first, !knowledgeFirst)
		var body map[string]any
		if json.Unmarshal(second, &body) != nil {
			t.Fatal(string(second))
		}
		frozen := body["frozen"].(map[string]any)
		if body["memoryPayloadDeleted"] != true || body["knowledgePayloadDeleted"] != true || frozen["memoryPayloadDeleted"] != true || frozen["knowledgePayloadDeleted"] != true || strings.Contains(string(second), "SECRET") {
			t.Fatal("mixed purge lost prior deletion fact", string(second))
		}
	}
	for _, knowledge := range []bool{false, true} {
		run := `UPDATE runtime_runs SET data=` + runMetadataSQL(knowledge) + ` WHERE id=$1`
		if sqlFor(run, true) != run {
			t.Fatal("Run metadata was renamed into duplicate keys")
		}
	}
}
