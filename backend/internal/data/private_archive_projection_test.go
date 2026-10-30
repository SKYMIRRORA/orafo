package data

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"orafo/internal/domain"
)

func TestPortableArchivePrivateSeriesProjectionPreservesPublicEvidence(t *testing.T) {
	public := domain.Row{"id": "public-command", "type": "entity.update", "changes": []domain.Row{{"resourceType": "entity", "resourceId": "public-entity", "after": domain.Row{"content": "原话提到 story.series.save；并不是私人命令 😀"}}}, "exactNumeric": json.Number("9007199254740991")}
	private := domain.Row{"id": "private-command", "type": domain.StorySeriesSaveCommand, "payload": domain.Row{"title": "PRIVATE_SERIES_CANARY", "members": []string{"PRIVATE_PIN"}}}
	change := domain.Row{"resourceType": "storySeries", "resourceId": "private-resource", "after": private["payload"]}
	encoded, _ := json.Marshal(domain.Row{"commands": []domain.Row{public, private}})
	untouchedString := "  { \"type\": \"entity.update\", \"id\": \"exact-spaces\" }\n"
	source := domain.Row{"commands": []domain.Row{public, private}, "events": []domain.Row{{"type": "project.metadata.changed", "commandId": "original-notice-id", "projectRevision": 12}, {"type": domain.StorySeriesSaveCommand, "payload": private}}, "imports": []domain.Row{{"id": "original-import-id", "source_audit": domain.Row{"commands": []domain.Row{private, public}}, "sourceSnapshot": domain.Row{"history": []domain.Row{public, private}, "changes": []domain.Row{change, {"resource_type": "story_series", "after": private}}}, "sourceAudit": string(encoded), "snapshot": untouchedString}}, "unrelated": []any{"story.series.save", nil, true}, "modelBinding": domain.Row{"storySeriesSelection": domain.Row{"id": "PRIVATE_PIN"}, "story_series": private, "inputDigest": "unchanged-public-digest"}}
	original, _ := json.Marshal(source)
	got, e := PortableArchiveAudit(source)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(got)
	for _, secret := range []string{"PRIVATE_SERIES_CANARY", "PRIVATE_PIN", "private-command", "private-resource"} {
		if strings.Contains(string(raw), secret) {
			t.Fatal("outbound audit retained private series metadata", secret)
		}
	}
	for _, preserved := range []string{"public-command", "public-entity", "original-import-id", "original-notice-id", "unchanged-public-digest", "9007199254740991", "原话提到 story.series.save"} {
		if !strings.Contains(string(raw), preserved) {
			t.Fatal("ordinary audit identity, numbers or narrative changed", preserved)
		}
	}
	var clean map[string]any
	if e := json.Unmarshal(raw, &clean); e != nil {
		t.Fatal(e)
	}
	imports := clean["imports"].([]any)
	if imports[0].(map[string]any)["snapshot"] != untouchedString {
		t.Fatal("non-private serialized container bytes changed")
	}
	after, _ := json.Marshal(source)
	if string(original) != string(after) {
		t.Fatal("outbound projection mutated immutable input rows")
	}
	if same, e := PortableArchiveAudit(public); e != nil || !reflect.DeepEqual(same, public) {
		t.Fatal("ordinary audit was rewritten", e)
	}
}

func TestPortableArchiveSnapshotStripsNestedPrivateHistoryWithoutChangingOriginal(t *testing.T) {
	private := domain.Row{"type": domain.StorySeriesSaveCommand, "payload": domain.Row{"title": "PRIVATE_SNAPSHOT_CANARY"}}
	public := domain.Row{"commandId": "public-history-id", "type": "entity.update", "changes": []domain.Row{}}
	source := domain.Snapshot{History: []domain.Row{public, private}, Checkpoints: []domain.Row{{"id": "checkpoint-id", "snapshot": domain.Row{"history": []domain.Row{private, public}, "changes": []domain.Row{{"resourceType": "storySeries", "after": domain.Row{"title": "PRIVATE_SNAPSHOT_CANARY"}}}}}}}
	before, _ := json.Marshal(source)
	got, e := PortableArchiveSnapshot(source)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "PRIVATE_SNAPSHOT_CANARY") || !strings.Contains(string(raw), "public-history-id") || !strings.Contains(string(raw), "checkpoint-id") || len(got.History) != 1 {
		t.Fatal("private nested history escaped, or public canonical evidence was removed")
	}
	after, _ := json.Marshal(source)
	if string(before) != string(after) {
		t.Fatal("snapshot projection mutated its original input")
	}
}

func TestPortableArchivePrivateSerializedContainersAndDepthBound(t *testing.T) {
	for wrappers := 0; wrappers <= 4; wrappers++ {
		raw, _ := json.Marshal(domain.Row{"commands": []domain.Row{{"id": "private-command", "type": domain.StorySeriesSaveCommand, "payload": domain.Row{"title": "PRIVATE_WRAPPED_CANARY"}}, {"id": "public-command", "type": "entity.update"}}})
		serialized := string(raw)
		for n := 0; n < wrappers; n++ {
			raw, _ = json.Marshal(serialized)
			serialized = string(raw)
		}
		for _, key := range []string{"sourceAudit", "source_snapshot", "manifestJson", "semantic_request"} {
			source := domain.Row{key: serialized, "content": serialized, "id": "public-original-id"}
			got, e := PortableArchiveAudit(source)
			if e != nil {
				t.Fatal(wrappers, key, e)
			}
			if got["content"] != serialized || source[key] != serialized || got["id"] != "public-original-id" {
				t.Fatal("projection interpreted ordinary prose or mutated source", wrappers, key)
			}
			clean, ok := got[key].(string)
			if !ok {
				t.Fatal("known serialized container changed representation", wrappers, key)
			}
			for n := 0; n < wrappers; n++ {
				var next string
				if e := json.Unmarshal([]byte(clean), &next); e != nil {
					t.Fatal("original JSON string layers not preserved", wrappers, key, e)
				}
				clean = next
			}
			if strings.Contains(clean, "PRIVATE_WRAPPED_CANARY") || !strings.Contains(clean, "public-command") {
				t.Fatal("nested encoded private audit escaped, or public identity lost", wrappers, key)
			}
		}
	}
	deep := domain.Row{"type": domain.StorySeriesSaveCommand, "payload": domain.Row{"title": "PRIVATE_DEEP_CANARY"}}
	for n := 0; n < 130; n++ {
		deep = domain.Row{"sourceAudit": deep}
	}
	if _, e := PortableArchiveAudit(deep); errorCode(e) != "archive_limit" {
		t.Fatal("depth overflow exported a partial or unfiltered audit", e)
	}
}

func TestPortableArchivePreservesStructuredCreativeExamplesInSnapshotAndPublicAudit(t *testing.T) {
	example := domain.Row{"type": "story.series.save", "resourceType": "storySeries", "storySeries": domain.Row{"title": "AUTHOR_EXAMPLE_KEEP", "members": []any{}}, "history": []domain.Row{{"type": "story.series.save", "title": "AUTHOR_NESTED_EXAMPLE_KEEP"}}}
	entity := domain.Row{"id": "20000000-0000-4000-8000-000000000010", "type": "note", "revision": 3, "content": example, "properties": domain.Row{"richText": domain.Row{"type": "doc", "content": []domain.Row{{"type": "paragraph", "attrs": domain.Row{"example": example}}}}}}
	private := domain.Row{"type": domain.StorySeriesSaveCommand, "payload": domain.Row{"title": "ACTUAL_PRIVATE_RECORD_REMOVE"}}
	source := domain.Snapshot{Entities: []domain.Row{entity}, History: []domain.Row{private, {"type": "entity.update", "payload": domain.Row{"id": entity["id"], "content": example, "properties": entity["properties"]}, "changes": []domain.Row{{"resourceType": "entity", "resourceId": entity["id"], "before": entity, "after": entity}}}}}
	before, _ := json.Marshal(source)
	projected, e := PortableArchiveSnapshot(source)
	if e != nil {
		t.Fatal(e)
	}
	if !sameTextRevisionJSON(marshalJSON(projected.Entities), marshalJSON(source.Entities)) || len(projected.History) != 1 || !sameTextRevisionJSON(marshalJSON(projected.History[0]), marshalJSON(source.History[1])) {
		t.Fatal("marker-like structured creative content was removed from a real entity or its ordinary audit")
	}
	audit := domain.Row{"commands": source.History, "imports": []domain.Row{{"sourceSnapshot": source}}, "revisions": []domain.Row{{"resource_type": "entity", "snapshot": entity}}}
	got, e := PortableArchiveAudit(audit)
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "ACTUAL_PRIVATE_RECORD_REMOVE") {
		t.Fatal("real private record survived alongside public examples")
	}
	if strings.Count(string(raw), "AUTHOR_EXAMPLE_KEEP") != strings.Count(string(marshalJSON(audit)), "AUTHOR_EXAMPLE_KEEP") || strings.Count(string(raw), "AUTHOR_NESTED_EXAMPLE_KEEP") != strings.Count(string(marshalJSON(audit)), "AUTHOR_NESTED_EXAMPLE_KEEP") {
		t.Fatal("structured examples changed in ordinary commands, imported snapshot or entity revision")
	}
	after, _ := json.Marshal(source)
	if string(before) != string(after) {
		t.Fatal("privacy projection mutated original creator data")
	}
}
