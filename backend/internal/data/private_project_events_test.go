package data

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestPrivateStorySeriesPublicEventRetainsCursorBasisWithoutPrivateBody(t *testing.T) {
	original := []byte(`{"commandId":"20000000-0000-4000-8000-000000000001","type":"story.series.save","projectRevision":9,"branchId":"20000000-0000-4000-8000-000000000002","branchHeadRevision":7,"changes":[{"resourceType":"storySeries","after":{"owner_actor_id":"secret-owner","document":{"title":"private title","members":["private-source"]}}}]}`)
	got, err := publicProjectEventPayload(original)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private title", "secret-owner", "private-source", "storySeries", "story.series.save"} {
		if bytes.Contains(got, []byte(secret)) {
			t.Fatalf("public event leaked %s", secret)
		}
	}
	var out struct {
		CommandID          string
		Type               string
		ProjectRevision    int64
		BranchID           string
		BranchHeadRevision int64
		Changes            []any
	}
	if json.Unmarshal(got, &out) != nil || out.ProjectRevision != 9 || out.BranchHeadRevision != 7 || out.CommandID == "" || out.BranchID == "" || out.Type != "project.metadata.changed" || out.Changes == nil || len(out.Changes) != 0 {
		t.Fatalf("lost revision basis: %s", got)
	}
	normal := []byte(`{"type":"entity.update","changes":[{"after":{"text":"exact public bytes"}}]}`)
	same, err := publicProjectEventPayload(normal)
	if err != nil || !bytes.Equal(same, normal) {
		t.Fatal("existing public event changed", err)
	}
	for _, bad := range []string{`{"type":"story.series.save"}`, `{"type":"story.series.save","commandId":42}`, `not-json`} {
		if _, err := publicProjectEventPayload([]byte(bad)); err == nil {
			t.Fatal("corrupt private event was exposed")
		}
	}
}
