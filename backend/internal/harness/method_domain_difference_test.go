package harness

import (
	"encoding/json"
	"orafo/internal/domain"
	"strings"
	"testing"
)

func TestDomainMethodInstallPreviewIncludesCompleteContract(t *testing.T) {
	before := Skill{DomainExecution: &domain.MethodDomainExecutionV1{SchemaVersion: 1, Kind: "story-short", Story: &domain.StoryMethodExecutionV1{SchemaVersion: 1, Kind: "story-short", Adapter: "story-short-v1", PackageSHA256: strings.Repeat("a", 64), MaxShots: 36, Stages: domain.StoryMethodStageDefinitionsV1()}}}
	var after Skill
	if e := json.Unmarshal(marshal(before), &after); e != nil {
		t.Fatal(e)
	}
	after.DomainExecution.Story.Stages[2].Title = "明确首个样片审核"
	diff := methodDifferences(before, after, nil, nil)
	if len(diff) != 1 || diff[0].Kind != "domainExecution.changed" || diff[0].Name != "领域执行合同" || string(marshal(diff[0].Before)) != string(marshal(before.DomainExecution)) || string(marshal(diff[0].After)) != string(marshal(after.DomainExecution)) {
		t.Fatal("lost stage/domain contract difference", diff)
	}
	if unchanged := methodDifferences(before, before, nil, nil); len(unchanged) != 0 {
		t.Fatal(unchanged)
	}
	if removed := methodDifferences(before, Skill{}, nil, nil); len(removed) != 1 || removed[0].Kind != "domainExecution.changed" {
		t.Fatal("domain removal invisible", removed)
	}
}
